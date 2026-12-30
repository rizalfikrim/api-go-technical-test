package product

import (
	"database/sql/driver"
	"net/url"
	"strings"
	"testing"
)

func TestValidateProductBodyDefaultsAndExplicitValues(t *testing.T) {
	input, errs := validateProductBody([]byte(`{
		"sku": "SKU-001",
		"name": "Produk A",
		"price": 15000,
		"stock": 10
	}`))
	if len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}
	if input.SKU != "SKU-001" || input.Name != "Produk A" {
		t.Fatalf("unexpected string fields: %+v", input)
	}
	if input.Price != Money(1500000) {
		t.Fatalf("expected price 1500000 cents, got %d", input.Price)
	}
	if input.Price.String() != "15000.00" {
		t.Fatalf("expected formatted price 15000.00, got %q", input.Price.String())
	}
	if input.Stock != 10 {
		t.Fatalf("expected stock 10, got %d", input.Stock)
	}
	if input.IsActive != nil {
		t.Fatalf("expected omitted is_active to stay nil before handler default")
	}

	input, errs = validateProductBody([]byte(`{
		"sku": "SKU-002",
		"name": "Produk B",
		"price": 2500.5,
		"stock": 0,
		"is_active": false
	}`))
	if len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}
	if input.Price != Money(250050) || input.Price.String() != "2500.50" {
		t.Fatalf("unexpected price: %d %q", input.Price, input.Price.String())
	}
	if input.Stock != 0 {
		t.Fatalf("expected stock 0, got %d", input.Stock)
	}
	if input.IsActive == nil || *input.IsActive {
		t.Fatalf("expected explicit is_active=false")
	}
}

func TestValidateProductBodyRejectsInvalidPayloads(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		fields []string
	}{
		{
			name:   "empty object requires all fields",
			body:   `{}`,
			fields: []string{"sku", "name", "price", "stock"},
		},
		{
			name:   "malformed json behaves like empty request",
			body:   `{`,
			fields: []string{"sku", "name", "price", "stock"},
		},
		{
			name: "invalid lengths and values",
			body: `{
				"sku": "` + strings.Repeat("A", 33) + `",
				"name": "` + strings.Repeat("B", 121) + `",
				"price": -1,
				"stock": -1,
				"is_active": "maybe"
			}`,
			fields: []string{"sku", "name", "price", "stock", "is_active"},
		},
		{
			name:   "too many decimal places",
			body:   `{"sku":"SKU","name":"Produk","price":"10.999","stock":1}`,
			fields: []string{"price"},
		},
		{
			name:   "non numeric price",
			body:   `{"sku":"SKU","name":"Produk","price":"gratis","stock":1}`,
			fields: []string{"price"},
		},
		{
			name:   "fractional stock",
			body:   `{"sku":"SKU","name":"Produk","price":1000,"stock":1.5}`,
			fields: []string{"stock"},
		},
		{
			name:   "price above decimal column maximum",
			body:   `{"sku":"SKU","name":"Produk","price":1000000000000,"stock":1}`,
			fields: []string{"price"},
		},
		{
			name:   "null optional field is not a boolean",
			body:   `{"sku":"SKU","name":"Produk","price":1000,"stock":1,"is_active":null}`,
			fields: []string{"is_active"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, errs := validateProductBody([]byte(test.body))
			for _, field := range test.fields {
				if _, exists := errs[field]; !exists {
					t.Errorf("expected error for %s, got %v", field, errs)
				}
			}
		})
	}
}

func TestValidateProductBodyAcceptsBoundariesAndNumericStrings(t *testing.T) {
	input, errs := validateProductBody([]byte(`{
		"sku": "  SKU-MAX  ",
		"name": "Produk Maksimal",
		"price": "999999999999.99",
		"stock": "0",
		"is_active": "1"
	}`))
	if len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}
	if input.SKU != "SKU-MAX" {
		t.Fatalf("expected trimmed sku, got %q", input.SKU)
	}
	if input.Price != MaxPriceCents {
		t.Fatalf("expected max price, got %d", input.Price)
	}
	if input.IsActive == nil || !*input.IsActive {
		t.Fatalf("expected is_active true")
	}

	input, errs = validateProductBody([]byte(`{
		"sku": "SKU-MAX-NUMBER",
		"name": "Produk Maksimal Numerik",
		"price": 999999999999.99,
		"stock": 1
	}`))
	if len(errs) != 0 {
		t.Fatalf("expected no errors for maximum JSON number, got %v", errs)
	}
	if input.Price != MaxPriceCents {
		t.Fatalf("expected max numeric price, got %d (%s)", input.Price, input.Price.String())
	}
}

func TestParseListFilter(t *testing.T) {
	filter, errs := parseListFilter(url.Values{
		"search":    {"  Produk  "},
		"is_active": {"1"},
		"page":      {"2"},
	})
	if len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}
	if filter.Search != "Produk" {
		t.Fatalf("expected trimmed search, got %q", filter.Search)
	}
	if filter.IsActive == nil || !*filter.IsActive {
		t.Fatalf("expected is_active=true")
	}
	if filter.Page != 2 {
		t.Fatalf("expected page 2, got %d", filter.Page)
	}

	_, errs = parseListFilter(url.Values{
		"search":    {strings.Repeat("a", 121)},
		"is_active": {"2"},
		"page":      {"0"},
	})
	for _, field := range []string{"search", "is_active", "page"} {
		if _, exists := errs[field]; !exists {
			t.Errorf("expected error for %s, got %v", field, errs)
		}
	}
}

func TestMoneyValueAndScan(t *testing.T) {
	money := Money(250050)
	value, err := money.Value()
	if err != nil {
		t.Fatalf("value error: %v", err)
	}
	if value != driver.Value("2500.50") {
		t.Fatalf("unexpected driver value: %#v", value)
	}

	var scanned Money
	for _, test := range []struct {
		source any
		want   string
	}{
		{source: int64(2500), want: "2500.00"},
		{source: float64(2500.5), want: "2500.50"},
		{source: "2500.50", want: "2500.50"},
		{source: []byte("2500.50"), want: "2500.50"},
	} {
		if err := scanned.Scan(test.source); err != nil {
			t.Fatalf("scan %#v failed: %v", test.source, err)
		}
		if scanned.String() != test.want {
			t.Fatalf("scan %#v: expected %s, got %s", test.source, test.want, scanned.String())
		}
	}
}
