package product

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"gorm.io/gorm"
)

const maxBodyBytes = 1 << 20

type Handler struct {
	db *gorm.DB
}

func NewHandler(db *gorm.DB) *Handler {
	return &Handler{db: db}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/products", h.index)
	mux.HandleFunc("POST /api/products", h.store)
	mux.HandleFunc("GET /api/products/{id}", h.show)
	mux.HandleFunc("PUT /api/products/{id}", h.update)
	mux.HandleFunc("DELETE /api/products/{id}", h.destroy)

	mux.HandleFunc("/api/products", methodNotAllowed("GET, POST"))
	mux.HandleFunc("/api/products/{id}", methodNotAllowed("GET, PUT, DELETE"))
	mux.HandleFunc("/", notFound)

	return withJSON(mux)
}

func (h *Handler) index(w http.ResponseWriter, r *http.Request) {
	filter, errs := parseListFilter(r.URL.Query())
	if len(errs) > 0 {
		writeFieldErrors(w, errs)
		return
	}

	var total int64
	if err := h.filterQuery(filter).Count(&total).Error; err != nil {
		writeInternalError(w, "count products", err)
		return
	}

	products := make([]Product, 0)
	offset, ok := offsetForPage(filter.Page)
	if ok {
		err := h.filterQuery(filter).
			Order("id DESC").
			Offset(offset).
			Limit(perPage).
			Find(&products).Error
		if err != nil {
			writeInternalError(w, "list products", err)
			return
		}
	}

	writeJSON(w, http.StatusOK, newListResponse(products, total, filter.Page, r))
}

func (h *Handler) store(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}

	input, errs := validateProductBody(body)
	if len(errs) > 0 {
		writeFieldErrors(w, errs)
		return
	}

	exists, err := h.skuExists(input.SKU, 0)
	if err != nil {
		writeInternalError(w, "check sku", err)
		return
	}
	if exists {
		errs.add("sku", uniqueMessage("sku"))
		writeFieldErrors(w, errs)
		return
	}

	if input.IsActive == nil {
		value := true
		input.IsActive = &value
	}

	product := Product{
		SKU:      input.SKU,
		Name:     input.Name,
		Price:    input.Price,
		Stock:    input.Stock,
		IsActive: input.IsActive,
	}

	if err := h.db.Create(&product).Error; err != nil {
		if isUniqueViolation(err) {
			errs.add("sku", uniqueMessage("sku"))
			writeFieldErrors(w, errs)
			return
		}
		writeInternalError(w, "create product", err)
		return
	}

	writeJSON(w, http.StatusCreated, singleResponse{Data: newProductResponse(product)})
}

func (h *Handler) show(w http.ResponseWriter, r *http.Request) {
	product, found, err := h.findProduct(r.PathValue("id"))
	if err != nil {
		writeInternalError(w, "find product", err)
		return
	}
	if !found {
		writeProductNotFound(w, r.PathValue("id"))
		return
	}

	writeJSON(w, http.StatusOK, singleResponse{Data: newProductResponse(product)})
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	product, found, err := h.findProduct(r.PathValue("id"))
	if err != nil {
		writeInternalError(w, "find product", err)
		return
	}
	if !found {
		writeProductNotFound(w, r.PathValue("id"))
		return
	}

	body, ok := readBody(w, r)
	if !ok {
		return
	}

	input, errs := validateProductBody(body)
	if len(errs) > 0 {
		writeFieldErrors(w, errs)
		return
	}

	exists, err := h.skuExists(input.SKU, product.ID)
	if err != nil {
		writeInternalError(w, "check sku", err)
		return
	}
	if exists {
		errs.add("sku", uniqueMessage("sku"))
		writeFieldErrors(w, errs)
		return
	}

	product.SKU = input.SKU
	product.Name = input.Name
	product.Price = input.Price
	product.Stock = input.Stock
	if input.IsActive != nil {
		product.IsActive = input.IsActive
	}

	if err := h.db.Save(&product).Error; err != nil {
		if isUniqueViolation(err) {
			errs.add("sku", uniqueMessage("sku"))
			writeFieldErrors(w, errs)
			return
		}
		writeInternalError(w, "update product", err)
		return
	}

	var updated Product
	if err := h.db.First(&updated, product.ID).Error; err != nil {
		writeInternalError(w, "reload product", err)
		return
	}

	writeJSON(w, http.StatusOK, singleResponse{Data: newProductResponse(updated)})
}

func (h *Handler) destroy(w http.ResponseWriter, r *http.Request) {
	product, found, err := h.findProduct(r.PathValue("id"))
	if err != nil {
		writeInternalError(w, "find product", err)
		return
	}
	if !found {
		writeProductNotFound(w, r.PathValue("id"))
		return
	}

	if err := h.db.Delete(&product).Error; err != nil {
		writeInternalError(w, "delete product", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": nil})
}

func (h *Handler) filterQuery(filter listFilter) *gorm.DB {
	query := h.db.Model(&Product{})

	if filter.Search != "" {
		pattern := "%" + filter.Search + "%"
		query = query.Where("(sku LIKE ? OR name LIKE ?)", pattern, pattern)
	}
	if filter.IsActive != nil {
		query = query.Where("is_active = ?", *filter.IsActive)
	}

	return query
}

func (h *Handler) skuExists(sku string, excludeID uint) (bool, error) {
	query := h.db.Unscoped().Model(&Product{}).Where("sku = ?", sku)
	if excludeID != 0 {
		query = query.Where("id <> ?", excludeID)
	}

	var count int64
	if err := query.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (h *Handler) findProduct(rawID string) (Product, bool, error) {
	id, ok := parseID(rawID)
	if !ok {
		return Product{}, false, nil
	}

	var product Product
	err := h.db.First(&product, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Product{}, false, nil
	}
	if err != nil {
		return Product{}, false, err
	}
	return product, true, nil
}

func parseID(raw string) (uint, bool) {
	if raw == "" {
		return 0, false
	}

	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}
	if id > uint64(^uint(0)) {
		return 0, false
	}

	return uint(id), true
}

func offsetForPage(page int) (int, bool) {
	if page <= 1 {
		return 0, true
	}
	if page-1 > maxInt()/perPage {
		return 0, false
	}
	return (page - 1) * perPage, true
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeMessage(w, http.StatusUnprocessableEntity, "The request body is invalid.")
		return nil, false
	}
	return body, true
}

func withJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic: %v", recovered)
				writeMessage(w, http.StatusInternalServerError, "Server Error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func methodNotAllowed(allow string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allow)
		writeMessage(w, http.StatusMethodNotAllowed, "Method Not Allowed")
	}
}

func notFound(w http.ResponseWriter, r *http.Request) {
	writeMessage(w, http.StatusNotFound, "Not Found")
}

func writeProductNotFound(w http.ResponseWriter, rawID string) {
	writeMessage(w, http.StatusNotFound, fmt.Sprintf("No query results for model [App\\Models\\Product] %s", rawID))
}

func writeFieldErrors(w http.ResponseWriter, errs fieldErrors) {
	payloadErrors := make(map[string][]string, len(errs))
	for field, message := range errs {
		payloadErrors[field] = []string{message}
	}

	writeJSON(w, http.StatusUnprocessableEntity, struct {
		Message string              `json:"message"`
		Errors  map[string][]string `json:"errors"`
	}{
		Message: "The given data was invalid.",
		Errors:  payloadErrors,
	})
}

func writeMessage(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"message": message})
}

func writeInternalError(w http.ResponseWriter, operation string, err error) {
	log.Printf("%s: %v", operation, err)
	writeMessage(w, http.StatusInternalServerError, "Server Error")
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(payload); err != nil {
		log.Printf("encode response: %v", err)
		status = http.StatusInternalServerError
		buffer.Reset()
		buffer.WriteString(`{"message":"Server Error"}`)
	}

	data := bytes.TrimSuffix(buffer.Bytes(), []byte("\n"))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(data); err != nil {
		log.Printf("write response: %v", err)
	}
}

func isUniqueViolation(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	if err == nil {
		return false
	}

	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint failed") ||
		strings.Contains(message, "duplicate entry") ||
		strings.Contains(message, "duplicate key")
}
