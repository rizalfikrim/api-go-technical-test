package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/gorm"

	"product-api/internal/database"
	"product-api/internal/product"
)

func setup(t *testing.T) (http.Handler, *gorm.DB) {
	t.Helper()

	db, err := database.Open(filepath.Join(t.TempDir(), "products.db"))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql database: %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	return product.NewHandler(db).Routes(), db
}

func request(t *testing.T, handler http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()

	var reader strings.Reader
	if body != "" {
		reader = *strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, &reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func decode(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response %q: %v", recorder.Body.String(), err)
	}
	return payload
}

func createProduct(t *testing.T, handler http.Handler, sku, name string, price, stock any, extra string) map[string]any {
	t.Helper()

	body := fmt.Sprintf(
		`{"sku":%q,"name":%q,"price":%v,"stock":%v%s}`,
		sku, name, price, stock, extra,
	)
	recorder := request(t, handler, http.MethodPost, "http://example.com/api/products", body)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create product %s: expected 201, got %d: %s", sku, recorder.Code, recorder.Body.String())
	}

	return decode(t, recorder)["data"].(map[string]any)
}

func dataList(t *testing.T, payload map[string]any) []any {
	t.Helper()

	items, ok := payload["data"].([]any)
	if !ok {
		t.Fatalf("expected data array, got %#v", payload["data"])
	}
	return items
}

func idOf(t *testing.T, item map[string]any) int {
	t.Helper()

	value, ok := item["id"].(float64)
	if !ok {
		t.Fatalf("expected numeric id, got %#v", item["id"])
	}
	return int(value)
}

func TestListEmptyAndPagination(t *testing.T) {
	handler, _ := setup(t)

	recorder := request(t, handler, http.MethodGet, "http://example.com/api/products", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("expected application/json, got %q", contentType)
	}

	payload := decode(t, recorder)
	if len(dataList(t, payload)) != 0 {
		t.Fatalf("expected empty data")
	}
	meta := payload["meta"].(map[string]any)
	if meta["per_page"].(float64) != 10 || meta["total"].(float64) != 0 || meta["current_page"].(float64) != 1 {
		t.Fatalf("unexpected empty meta: %#v", meta)
	}
	if meta["last_page"].(float64) != 1 || meta["from"] != nil || meta["to"] != nil {
		t.Fatalf("unexpected empty pagination positions: %#v", meta)
	}
	links := payload["links"].(map[string]any)
	if _, ok := links["first"].(string); !ok {
		t.Fatalf("expected first link string: %#v", links)
	}
	if links["prev"] != nil || links["next"] != nil {
		t.Fatalf("expected null prev/next on empty list: %#v", links)
	}
	if _, ok := meta["links"].([]any); !ok {
		t.Fatalf("expected meta.links array: %#v", meta)
	}

	var lastID int
	for i := 1; i <= 15; i++ {
		item := createProduct(t, handler, fmt.Sprintf("SKU-%02d", i), fmt.Sprintf("Produk %d", i), 1000+i, i, "")
		lastID = idOf(t, item)
	}

	firstPage := decode(t, request(t, handler, http.MethodGet, "http://example.com/api/products", ""))
	firstData := dataList(t, firstPage)
	if len(firstData) != 10 {
		t.Fatalf("expected 10 rows, got %d", len(firstData))
	}
	if idOf(t, firstData[0].(map[string]any)) != lastID {
		t.Fatalf("expected newest product first")
	}
	firstMeta := firstPage["meta"].(map[string]any)
	if firstMeta["last_page"].(float64) != 2 || firstMeta["total"].(float64) != 15 {
		t.Fatalf("unexpected first page meta: %#v", firstMeta)
	}
	if firstMeta["from"].(float64) != 1 || firstMeta["to"].(float64) != 10 {
		t.Fatalf("unexpected first page range: %#v", firstMeta)
	}

	secondPage := decode(t, request(t, handler, http.MethodGet, "http://example.com/api/products?page=2", ""))
	secondData := dataList(t, secondPage)
	if len(secondData) != 5 {
		t.Fatalf("expected 5 rows, got %d", len(secondData))
	}
	secondMeta := secondPage["meta"].(map[string]any)
	if secondMeta["current_page"].(float64) != 2 || secondMeta["total"].(float64) != 15 {
		t.Fatalf("unexpected second page meta: %#v", secondMeta)
	}
	if secondMeta["from"].(float64) != 11 || secondMeta["to"].(float64) != 15 {
		t.Fatalf("unexpected second page range: %#v", secondMeta)
	}
}

func TestSearchFilterAndQueryValidation(t *testing.T) {
	handler, _ := setup(t)

	for i := 1; i <= 12; i++ {
		createProduct(t, handler, fmt.Sprintf("PAGE-ACT-%02d", i), "Pagination Produk", 1000, 1, "")
	}
	for i := 1; i <= 3; i++ {
		createProduct(t, handler, fmt.Sprintf("PAGE-OFF-%02d", i), "Pagination Nonaktif", 1000, 1, `,"is_active":false`)
	}
	createProduct(t, handler, "ALPHA-001", "Produk Alpha", 1000, 1, "")
	createProduct(t, handler, "BETA-002", "Produk Beta", 1000, 1, "")

	search := decode(t, request(t, handler, http.MethodGet, "http://example.com/api/products?search=ALPHA", ""))
	searchData := dataList(t, search)
	if len(searchData) != 1 || searchData[0].(map[string]any)["sku"] != "ALPHA-001" {
		t.Fatalf("unexpected ALPHA search result: %#v", search)
	}

	search = decode(t, request(t, handler, http.MethodGet, "http://example.com/api/products?search=Beta", ""))
	searchData = dataList(t, search)
	if len(searchData) != 1 || searchData[0].(map[string]any)["sku"] != "BETA-002" {
		t.Fatalf("unexpected Beta search result: %#v", search)
	}

	search = decode(t, request(t, handler, http.MethodGet, "http://example.com/api/products?search=Tidak-Ada", ""))
	if len(dataList(t, search)) != 0 || search["meta"].(map[string]any)["total"].(float64) != 0 {
		t.Fatalf("expected no search results: %#v", search)
	}

	active := decode(t, request(t, handler, http.MethodGet, "http://example.com/api/products?is_active=1", ""))
	if active["meta"].(map[string]any)["total"].(float64) != 14 {
		t.Fatalf("expected 14 active products: %#v", active)
	}

	inactive := decode(t, request(t, handler, http.MethodGet, "http://example.com/api/products?is_active=0", ""))
	if inactive["meta"].(map[string]any)["total"].(float64) != 3 || len(dataList(t, inactive)) != 3 {
		t.Fatalf("expected 3 inactive products: %#v", inactive)
	}

	filtered := decode(t, request(t, handler, http.MethodGet, "http://example.com/api/products?search=Pagination&is_active=1", ""))
	if len(dataList(t, filtered)) != 10 || filtered["meta"].(map[string]any)["total"].(float64) != 12 {
		t.Fatalf("unexpected filtered result: %#v", filtered)
	}
	nextLink, ok := filtered["links"].(map[string]any)["next"].(string)
	if !ok {
		t.Fatalf("expected next link: %#v", filtered["links"])
	}
	for _, expected := range []string{"search=Pagination", "is_active=1", "page=2"} {
		if !strings.Contains(nextLink, expected) {
			t.Fatalf("next link %q does not contain %q", nextLink, expected)
		}
	}

	invalid := request(
		t,
		handler,
		http.MethodGet,
		"http://example.com/api/products?is_active=2&page=0&search="+strings.Repeat("a", 121),
		"",
	)
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", invalid.Code, invalid.Body.String())
	}
	errorsMap := decode(t, invalid)["errors"].(map[string]any)
	for _, field := range []string{"search", "is_active", "page"} {
		if _, exists := errorsMap[field]; !exists {
			t.Errorf("expected validation error for %s: %#v", field, errorsMap)
		}
	}
}

func TestCreateValidationDefaultsAndDuplicateSKU(t *testing.T) {
	handler, _ := setup(t)

	empty := request(t, handler, http.MethodPost, "http://example.com/api/products", "{}")
	if empty.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", empty.Code, empty.Body.String())
	}
	if contentType := empty.Header().Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("expected application/json, got %q", contentType)
	}
	emptyPayload := decode(t, empty)
	if _, ok := emptyPayload["message"].(string); !ok {
		t.Fatalf("expected message: %#v", emptyPayload)
	}
	emptyErrors := emptyPayload["errors"].(map[string]any)
	for _, field := range []string{"sku", "name", "price", "stock"} {
		if _, exists := emptyErrors[field]; !exists {
			t.Errorf("expected error for %s: %#v", field, emptyErrors)
		}
	}

	invalidBody := fmt.Sprintf(
		`{"sku":%q,"name":%q,"price":-1,"stock":-1,"is_active":"maybe"}`,
		strings.Repeat("A", 33), strings.Repeat("B", 121),
	)
	invalid := request(t, handler, http.MethodPost, "http://example.com/api/products", invalidBody)
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", invalid.Code, invalid.Body.String())
	}
	invalidErrors := decode(t, invalid)["errors"].(map[string]any)
	for _, field := range []string{"sku", "name", "price", "stock", "is_active"} {
		if _, exists := invalidErrors[field]; !exists {
			t.Errorf("expected error for %s: %#v", field, invalidErrors)
		}
	}

	for _, test := range []struct {
		body   string
		field  string
		reason string
	}{
		{
			body:   `{"sku":"DECIMAL","name":"Produk","price":"10.999","stock":1}`,
			field:  "price",
			reason: "decimal places",
		},
		{
			body:   `{"sku":"NONNUM","name":"Produk","price":"gratis","stock":1}`,
			field:  "price",
			reason: "non numeric price",
		},
		{
			body:   `{"sku":"FLOATSTOCK","name":"Produk","price":1000,"stock":1.5}`,
			field:  "stock",
			reason: "fractional stock",
		},
	} {
		recorder := request(t, handler, http.MethodPost, "http://example.com/api/products", test.body)
		if recorder.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: expected 422, got %d: %s", test.reason, recorder.Code, recorder.Body.String())
		}
		if _, exists := decode(t, recorder)["errors"].(map[string]any)[test.field]; !exists {
			t.Errorf("%s: expected error for %s", test.reason, test.field)
		}
	}

	created := createProduct(t, handler, "SKU-001", "Produk A", 15000, 10, "")
	if created["price"] != "15000.00" || created["is_active"] != true || created["stock"].(float64) != 10 {
		t.Fatalf("unexpected created product: %#v", created)
	}

	duplicate := request(
		t,
		handler,
		http.MethodPost,
		"http://example.com/api/products",
		`{"sku":"SKU-001","name":"Duplikat","price":1000,"stock":1}`,
	)
	if duplicate.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for duplicate sku, got %d: %s", duplicate.Code, duplicate.Body.String())
	}
	if _, exists := decode(t, duplicate)["errors"].(map[string]any)["sku"]; !exists {
		t.Fatalf("expected sku error")
	}

	inactive := createProduct(t, handler, "SKU-INACTIVE", "Produk Nonaktif", 2500.5, 0, `,"is_active":false`)
	if inactive["price"] != "2500.50" || inactive["is_active"] != false {
		t.Fatalf("unexpected inactive product: %#v", inactive)
	}

	listed := decode(t, request(t, handler, http.MethodGet, "http://example.com/api/products", ""))
	if listed["meta"].(map[string]any)["total"].(float64) != 2 {
		t.Fatalf("expected 2 products, got %#v", listed["meta"])
	}

	firstID := idOf(t, created)
	deleted := request(t, handler, http.MethodDelete, fmt.Sprintf("http://example.com/api/products/%d", firstID), "")
	if deleted.Code != http.StatusOK {
		t.Fatalf("expected 200 delete, got %d: %s", deleted.Code, deleted.Body.String())
	}
	if strings.TrimSpace(deleted.Body.String()) != "{\"data\":null}" {
		t.Fatalf("unexpected delete body: %q", deleted.Body.String())
	}

	reuse := request(
		t,
		handler,
		http.MethodPost,
		"http://example.com/api/products",
		`{"sku":"SKU-001","name":"Produk Baru","price":1000,"stock":1}`,
	)
	if reuse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for soft-deleted sku reuse, got %d: %s", reuse.Code, reuse.Body.String())
	}
	if _, exists := decode(t, reuse)["errors"].(map[string]any)["sku"]; !exists {
		t.Fatalf("expected sku error for soft-deleted sku reuse")
	}
}

func TestShowUpdateAndSoftDeleteLifecycle(t *testing.T) {
	handler, _ := setup(t)

	created := createProduct(t, handler, "DETAIL-001", "Produk Detail", 10000, 7, "")
	id := idOf(t, created)

	detail := request(t, handler, http.MethodGet, fmt.Sprintf("http://example.com/api/products/%d", id), "")
	if detail.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", detail.Code, detail.Body.String())
	}
	detailData := decode(t, detail)["data"].(map[string]any)
	if detailData["sku"] != "DETAIL-001" || detailData["price"] != "10000.00" || detailData["is_active"] != true {
		t.Fatalf("unexpected detail: %#v", detailData)
	}
	for _, key := range []string{"created_at", "updated_at"} {
		value, ok := detailData[key].(string)
		if !ok || !strings.HasSuffix(value, "Z") {
			t.Fatalf("expected UTC timestamp for %s, got %#v", key, detailData[key])
		}
	}

	missing := request(t, handler, http.MethodGet, "http://example.com/api/products/999999", "")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", missing.Code)
	}
	if _, ok := decode(t, missing)["message"].(string); !ok {
		t.Fatalf("expected 404 message")
	}

	invalidID := request(t, handler, http.MethodGet, "http://example.com/api/products/abc", "")
	if invalidID.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for invalid id, got %d", invalidID.Code)
	}

	updated := request(
		t,
		handler,
		http.MethodPut,
		fmt.Sprintf("http://example.com/api/products/%d", id),
		`{"sku":"DETAIL-001","name":"Nama Baru","price":25000.5,"stock":5}`,
	)
	if updated.Code != http.StatusOK {
		t.Fatalf("expected 200 update, got %d: %s", updated.Code, updated.Body.String())
	}
	updatedData := decode(t, updated)["data"].(map[string]any)
	if updatedData["sku"] != "DETAIL-001" || updatedData["name"] != "Nama Baru" ||
		updatedData["price"] != "25000.50" || updatedData["stock"].(float64) != 5 ||
		updatedData["is_active"] != true {
		t.Fatalf("unexpected updated product: %#v", updatedData)
	}

	other := createProduct(t, handler, "OTHER-002", "Produk Lain", 1000, 1, `,"is_active":false`)
	otherID := idOf(t, other)

	conflict := request(
		t,
		handler,
		http.MethodPut,
		fmt.Sprintf("http://example.com/api/products/%d", id),
		`{"sku":"OTHER-002","name":"Duplikat","price":1000,"stock":1}`,
	)
	if conflict.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for duplicate sku on update, got %d: %s", conflict.Code, conflict.Body.String())
	}
	if _, exists := decode(t, conflict)["errors"].(map[string]any)["sku"]; !exists {
		t.Fatalf("expected sku error on update")
	}

	// Update the second product; is_active=false must stay and omitted is_active must be preserved.
	preserved := request(
		t,
		handler,
		http.MethodPut,
		fmt.Sprintf("http://example.com/api/products/%d", otherID),
		`{"sku":"OTHER-002","name":"Tetap Nonaktif","price":1000,"stock":0}`,
	)
	if preserved.Code != http.StatusOK {
		t.Fatalf("expected 200 update preserving inactive, got %d: %s", preserved.Code, preserved.Body.String())
	}
	preservedData := decode(t, preserved)["data"].(map[string]any)
	if preservedData["is_active"] != false || preservedData["stock"].(float64) != 0 {
		t.Fatalf("expected inactive false and zero stock preserved: %#v", preservedData)
	}

	activated := request(
		t,
		handler,
		http.MethodPut,
		fmt.Sprintf("http://example.com/api/products/%d", otherID),
		`{"sku":"OTHER-002","name":"Menjadi Aktif","price":1000,"stock":0,"is_active":true}`,
	)
	if activated.Code != http.StatusOK || decode(t, activated)["data"].(map[string]any)["is_active"] != true {
		t.Fatalf("expected is_active true after update: %d %s", activated.Code, activated.Body.String())
	}

	missingValidation := request(
		t,
		handler,
		http.MethodPut,
		"http://example.com/api/products/999999",
		`{}`,
	)
	if missingValidation.Code != http.StatusNotFound {
		t.Fatalf("expected 404 before validation for missing product, got %d: %s", missingValidation.Code, missingValidation.Body.String())
	}

	deleted := request(t, handler, http.MethodDelete, fmt.Sprintf("http://example.com/api/products/%d", id), "")
	if deleted.Code != http.StatusOK {
		t.Fatalf("expected 200 delete, got %d: %s", deleted.Code, deleted.Body.String())
	}
	if body := strings.TrimSpace(deleted.Body.String()); body != `{"data":null}` {
		t.Fatalf("unexpected delete body: %q", body)
	}

	if recorder := request(t, handler, http.MethodGet, fmt.Sprintf("http://example.com/api/products/%d", id), ""); recorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", recorder.Code)
	}
	if recorder := request(t, handler, http.MethodPut, fmt.Sprintf("http://example.com/api/products/%d", id), `{"sku":"DETAIL-001","name":"Ubah","price":1000,"stock":1}`); recorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404 updating deleted product, got %d", recorder.Code)
	}
	if recorder := request(t, handler, http.MethodDelete, fmt.Sprintf("http://example.com/api/products/%d", id), ""); recorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting deleted product, got %d", recorder.Code)
	}

	list := decode(t, request(t, handler, http.MethodGet, "http://example.com/api/products", ""))
	for _, raw := range dataList(t, list) {
		if idOf(t, raw.(map[string]any)) == id {
			t.Fatalf("soft-deleted product appears in listing")
		}
	}
}

func TestSchemaAndDatabaseConstraints(t *testing.T) {
	_, db := setup(t)

	rows, err := db.Raw("PRAGMA table_info('products')").Rows()
	if err != nil {
		t.Fatalf("table_info: %v", err)
	}
	defer rows.Close()

	columns := map[string]struct {
		columnType   string
		notNull      int
		defaultValue string
	}{}
	for rows.Next() {
		var (
			cid          int
			name         string
			columnType   string
			notNull      int
			defaultValue any
			primaryKey   int
		)
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			t.Fatalf("scan column: %v", err)
		}
		columns[name] = struct {
			columnType   string
			notNull      int
			defaultValue string
		}{
			columnType:   strings.ToLower(columnType),
			notNull:      notNull,
			defaultValue: fmt.Sprint(defaultValue),
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("column rows: %v", err)
	}
	_ = rows.Close()

	for _, name := range []string{"id", "sku", "name", "price", "stock", "is_active", "created_at", "updated_at", "deleted_at"} {
		if _, exists := columns[name]; !exists {
			t.Errorf("missing column %s", name)
		}
	}
	if !strings.Contains(columns["price"].columnType, "decimal(14,2)") {
		t.Errorf("expected decimal(14,2) price column, got %q", columns["price"].columnType)
	}
	for _, name := range []string{"sku", "name", "price", "stock"} {
		if columns[name].notNull != 1 {
			t.Errorf("expected %s to be NOT NULL", name)
		}
	}
	if columns["is_active"].defaultValue == "" || columns["is_active"].defaultValue == "<nil>" {
		t.Errorf("expected is_active to have a default value, got %q", columns["is_active"].defaultValue)
	}

	indexRows, err := db.Raw("PRAGMA index_list('products')").Rows()
	if err != nil {
		t.Fatalf("index_list: %v", err)
	}
	defer indexRows.Close()

	uniqueIndexes := make([]string, 0)
	for indexRows.Next() {
		var (
			seq     int
			name    string
			unique  int
			origin  string
			partial int
		)
		if err := indexRows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
			t.Fatalf("scan index: %v", err)
		}
		if unique == 1 {
			uniqueIndexes = append(uniqueIndexes, name)
		}
	}
	if err := indexRows.Err(); err != nil {
		t.Fatalf("index rows: %v", err)
	}
	_ = indexRows.Close()

	foundUniqueSKU := false
	for _, indexName := range uniqueIndexes {
		infoQuery := fmt.Sprintf("PRAGMA index_info('%s')", strings.ReplaceAll(indexName, "'", "''"))
		infoRows, err := db.Raw(infoQuery).Rows()
		if err != nil {
			t.Fatalf("index_info: %v", err)
		}
		for infoRows.Next() {
			var (
				seqNo int
				cid   int
				col   string
			)
			if err := infoRows.Scan(&seqNo, &cid, &col); err != nil {
				_ = infoRows.Close()
				t.Fatalf("scan index_info: %v", err)
			}
			if col == "sku" {
				foundUniqueSKU = true
			}
		}
		_ = infoRows.Close()
	}
	if !foundUniqueSKU {
		t.Fatalf("expected unique index on products.sku")
	}
}
