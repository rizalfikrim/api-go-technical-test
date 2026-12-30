package product

import (
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const perPage = 10

type productResponse struct {
	ID        uint   `json:"id"`
	SKU       string `json:"sku"`
	Name      string `json:"name"`
	Price     string `json:"price"`
	Stock     int64  `json:"stock"`
	IsActive  bool   `json:"is_active"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type paginationLinks struct {
	First string  `json:"first"`
	Last  string  `json:"last"`
	Prev  *string `json:"prev"`
	Next  *string `json:"next"`
}

type paginationMetaLink struct {
	URL    *string `json:"url"`
	Label  string  `json:"label"`
	Active bool    `json:"active"`
}

type paginationMeta struct {
	CurrentPage int                  `json:"current_page"`
	From        *int                 `json:"from"`
	LastPage    int                  `json:"last_page"`
	Links       []paginationMetaLink `json:"links"`
	Path        string               `json:"path"`
	PerPage     int                  `json:"per_page"`
	To          *int                 `json:"to"`
	Total       int64                `json:"total"`
}

type listResponse struct {
	Data  []productResponse `json:"data"`
	Links paginationLinks   `json:"links"`
	Meta  paginationMeta    `json:"meta"`
}

type singleResponse struct {
	Data productResponse `json:"data"`
}

func newProductResponse(product Product) productResponse {
	isActive := true
	if product.IsActive != nil {
		isActive = *product.IsActive
	}

	return productResponse{
		ID:        product.ID,
		SKU:       product.SKU,
		Name:      product.Name,
		Price:     product.Price.String(),
		Stock:     product.Stock,
		IsActive:  isActive,
		CreatedAt: formatTimestamp(product.CreatedAt),
		UpdatedAt: formatTimestamp(product.UpdatedAt),
	}
}

func formatTimestamp(value time.Time) string {
	return value.UTC().Format("2006-01-02T15:04:05.000000Z")
}

func newListResponse(products []Product, total int64, page int, request *http.Request) listResponse {
	data := make([]productResponse, 0, len(products))
	for _, product := range products {
		data = append(data, newProductResponse(product))
	}

	lastPage := 1
	if total > 0 {
		lastPage = int((total-1)/perPage) + 1
	}

	urls := newPageURLBuilder(request)
	first := urls.build(1)
	last := urls.build(lastPage)

	var prev *string
	if page > 1 {
		value := urls.build(page - 1)
		prev = &value
	}

	var next *string
	if page < lastPage {
		value := urls.build(page + 1)
		next = &value
	}

	var from, to *int
	if len(products) > 0 {
		start := (page-1)*perPage + 1
		end := start + len(products) - 1
		from = &start
		to = &end
	}

	metaLinks := make([]paginationMetaLink, 0, 8)
	metaLinks = append(metaLinks, paginationMetaLink{
		URL:    prev,
		Label:  "&laquo; Previous",
		Active: false,
	})

	for _, pageNumber := range pageWindow(page, lastPage) {
		if pageNumber == 0 {
			metaLinks = append(metaLinks, paginationMetaLink{
				URL:    nil,
				Label:  "...",
				Active: false,
			})
			continue
		}

		value := urls.build(pageNumber)
		metaLinks = append(metaLinks, paginationMetaLink{
			URL:    &value,
			Label:  strconv.Itoa(pageNumber),
			Active: pageNumber == page,
		})
	}

	metaLinks = append(metaLinks, paginationMetaLink{
		URL:    next,
		Label:  "Next &raquo;",
		Active: false,
	})

	return listResponse{
		Data: data,
		Links: paginationLinks{
			First: first,
			Last:  last,
			Prev:  prev,
			Next:  next,
		},
		Meta: paginationMeta{
			CurrentPage: page,
			From:        from,
			LastPage:    lastPage,
			Links:       metaLinks,
			Path:        urls.base,
			PerPage:     perPage,
			To:          to,
			Total:       total,
		},
	}
}

type pageURLBuilder struct {
	base  string
	query url.Values
}

func newPageURLBuilder(request *http.Request) pageURLBuilder {
	query := cloneQuery(request.URL.Query())
	query.Del("page")

	return pageURLBuilder{
		base:  requestBaseURL(request),
		query: query,
	}
}

func (b pageURLBuilder) build(page int) string {
	query := cloneQuery(b.query)
	query.Set("page", strconv.Itoa(page))
	return b.base + "?" + query.Encode()
}

func cloneQuery(values url.Values) url.Values {
	cloned := make(url.Values, len(values))
	for key, items := range values {
		cloned[key] = append([]string(nil), items...)
	}
	return cloned
}

func requestBaseURL(request *http.Request) string {
	scheme := "http"
	if request.TLS != nil {
		scheme = "https"
	}
	if forwarded := request.Header.Get("X-Forwarded-Proto"); forwarded != "" {
		if first, _, found := strings.Cut(forwarded, ","); found {
			scheme = strings.TrimSpace(first)
		} else {
			scheme = strings.TrimSpace(forwarded)
		}
	}

	host := request.Host
	if host == "" {
		host = "localhost"
	}

	return scheme + "://" + host + request.URL.Path
}

func pageWindow(current, last int) []int {
	if last <= 9 {
		pages := make([]int, 0, last)
		for page := 1; page <= last; page++ {
			pages = append(pages, page)
		}
		return pages
	}

	included := map[int]bool{
		1:        true,
		2:        true,
		last - 1: true,
		last:     true,
	}
	for page := current - 3; page <= current+3; page++ {
		if page >= 1 && page <= last {
			included[page] = true
		}
	}

	numbers := make([]int, 0, len(included))
	for page := range included {
		numbers = append(numbers, page)
	}
	sort.Ints(numbers)

	pages := make([]int, 0, len(numbers)+2)
	previous := 0
	for _, page := range numbers {
		if previous != 0 && page-previous > 1 {
			pages = append(pages, 0)
		}
		pages = append(pages, page)
		previous = page
	}
	return pages
}
