package seed

import (
	"path/filepath"
	"testing"

	"product-api/internal/database"
	"product-api/internal/product"
)

func TestRunSeedsIdempotently(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "seed.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql database: %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	items := catalog()
	total := len(items)
	expectedInactive := 0
	for _, entry := range items {
		if !entry.IsActive {
			expectedInactive++
		}
	}

	inserted, skipped, err := Run(db)
	if err != nil {
		t.Fatalf("first seed: %v", err)
	}
	if inserted != total || skipped != 0 {
		t.Fatalf("first seed: expected %d inserted and 0 skipped, got %d inserted and %d skipped", total, inserted, skipped)
	}

	var count int64
	if err := db.Unscoped().Model(&product.Product{}).Count(&count).Error; err != nil {
		t.Fatalf("count seeded products: %v", err)
	}
	if count != int64(total) {
		t.Fatalf("expected %d seeded products, got %d", total, count)
	}

	var inactive int64
	if err := db.Model(&product.Product{}).Where("is_active = ?", false).Count(&inactive).Error; err != nil {
		t.Fatalf("count inactive products: %v", err)
	}
	if inactive != int64(expectedInactive) {
		t.Fatalf("expected %d inactive products, got %d", expectedInactive, inactive)
	}

	var productSample product.Product
	if err := db.Where("sku = ?", "ELK-005").First(&productSample).Error; err != nil {
		t.Fatalf("find seeded sample: %v", err)
	}
	if productSample.Price.String() != "499999.99" {
		t.Fatalf("expected price 499999.99, got %s", productSample.Price.String())
	}
	if productSample.IsActive == nil || !*productSample.IsActive {
		t.Fatalf("expected ELK-005 to be active")
	}

	inserted, skipped, err = Run(db)
	if err != nil {
		t.Fatalf("second seed: %v", err)
	}
	if inserted != 0 || skipped != total {
		t.Fatalf("second seed: expected 0 inserted and %d skipped, got %d inserted and %d skipped", total, inserted, skipped)
	}

	var deleted product.Product
	if err := db.Where("sku = ?", "ELK-001").First(&deleted).Error; err != nil {
		t.Fatalf("find product to delete: %v", err)
	}
	if err := db.Delete(&deleted).Error; err != nil {
		t.Fatalf("soft delete seeded product: %v", err)
	}

	inserted, skipped, err = Run(db)
	if err != nil {
		t.Fatalf("third seed: %v", err)
	}
	if inserted != 0 || skipped != total {
		t.Fatalf("third seed: expected 0 inserted and %d skipped, got %d inserted and %d skipped", total, inserted, skipped)
	}

	if err := db.Unscoped().Model(&product.Product{}).Count(&count).Error; err != nil {
		t.Fatalf("count products after reseed: %v", err)
	}
	if count != int64(total) {
		t.Fatalf("expected %d total products including soft deleted, got %d", total, count)
	}
	if err := db.Model(&product.Product{}).Count(&count).Error; err != nil {
		t.Fatalf("count active-scope products after reseed: %v", err)
	}
	if count != int64(total-1) {
		t.Fatalf("expected %d visible products after soft delete, got %d", total-1, count)
	}
}
