package seed

import (
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"product-api/internal/product"
)

type item struct {
	SKU      string
	Name     string
	Price    product.Money
	Stock    int64
	IsActive bool
}

func price(rupiah, sen int64) product.Money {
	return product.Money(rupiah*100 + sen)
}

func catalog() []item {
	return []item{
		{SKU: "ELK-001", Name: "Laptop 14 inci", Price: price(8_750_000, 0), Stock: 12, IsActive: true},
		{SKU: "ELK-002", Name: "Mouse Wireless", Price: price(125_000, 50), Stock: 40, IsActive: true},
		{SKU: "ELK-003", Name: "Keyboard Mekanik", Price: price(650_000, 0), Stock: 25, IsActive: true},
		{SKU: "ELK-004", Name: "Monitor 24 inci", Price: price(2_150_000, 0), Stock: 8, IsActive: true},
		{SKU: "ELK-005", Name: "Headset Bluetooth", Price: price(499_999, 99), Stock: 30, IsActive: true},
		{SKU: "ELK-006", Name: "Power Bank 20.000 mAh", Price: price(275_000, 0), Stock: 18, IsActive: true},
		{SKU: "ELK-007", Name: "Webcam Full HD", Price: price(389_000, 0), Stock: 0, IsActive: true},
		{SKU: "ELK-008", Name: "Speaker Portabel", Price: price(425_500, 0), Stock: 14, IsActive: false},
		{SKU: "ATK-001", Name: "Kertas HVS A4", Price: price(55_000, 0), Stock: 100, IsActive: true},
		{SKU: "ATK-002", Name: "Pulpen Gel", Price: price(12_500, 0), Stock: 200, IsActive: true},
		{SKU: "ATK-003", Name: "Buku Catatan", Price: price(35_000, 0), Stock: 75, IsActive: true},
		{SKU: "ATK-004", Name: "Stapler Sedang", Price: price(48_000, 0), Stock: 22, IsActive: true},
		{SKU: "ATK-005", Name: "Map Plastik", Price: price(8_500, 0), Stock: 150, IsActive: true},
		{SKU: "ATK-006", Name: "Tinta Printer", Price: price(95_000, 0), Stock: 16, IsActive: false},
		{SKU: "FUR-001", Name: "Kursi Kantor", Price: price(1_450_000, 0), Stock: 6, IsActive: true},
		{SKU: "FUR-002", Name: "Meja Kerja", Price: price(2_750_000, 0), Stock: 4, IsActive: true},
		{SKU: "FUR-003", Name: "Lemari Arsip", Price: price(1_980_000, 0), Stock: 3, IsActive: true},
		{SKU: "FUR-004", Name: "Rak Buku", Price: price(875_000, 0), Stock: 5, IsActive: true},
		{SKU: "FUR-005", Name: "Lampu Meja", Price: price(189_000, 0), Stock: 20, IsActive: false},
		{SKU: "KON-001", Name: "Kopi Arabika 200g", Price: price(85_000, 0), Stock: 50, IsActive: true},
		{SKU: "KON-002", Name: "Teh Hijau 100g", Price: price(45_000, 0), Stock: 60, IsActive: true},
		{SKU: "KON-003", Name: "Air Mineral 600ml", Price: price(3_500, 0), Stock: 300, IsActive: true},
		{SKU: "KON-004", Name: "Biskuit Cokelat", Price: price(18_000, 0), Stock: 80, IsActive: true},
		{SKU: "KON-005", Name: "Gula Aren 250g", Price: price(32_500, 0), Stock: 45, IsActive: false},
	}
}

func Run(db *gorm.DB) (inserted int, skipped int, err error) {
	items := catalog()
	records := make([]product.Product, 0, len(items))

	for _, entry := range items {
		active := entry.IsActive
		records = append(records, product.Product{
			SKU:      entry.SKU,
			Name:     entry.Name,
			Price:    entry.Price,
			Stock:    entry.Stock,
			IsActive: &active,
		})
	}

	result := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "sku"}},
		DoNothing: true,
	}).Create(&records)
	if result.Error != nil {
		return 0, 0, fmt.Errorf("seed products: %w", result.Error)
	}

	inserted = int(result.RowsAffected)
	if inserted > len(records) {
		inserted = len(records)
	}
	skipped = len(records) - inserted

	return inserted, skipped, nil
}
