package product

import (
	"time"

	"gorm.io/gorm"
)

type Product struct {
	ID        uint           `gorm:"column:id;primaryKey;autoIncrement"`
	SKU       string         `gorm:"column:sku;type:varchar(32);not null;uniqueIndex:idx_products_sku"`
	Name      string         `gorm:"column:name;type:varchar(120);not null"`
	Price     Money          `gorm:"column:price;type:decimal(14,2);not null;check:chk_products_price_non_negative,price >= 0"`
	Stock     int64          `gorm:"column:stock;type:integer;not null;check:chk_products_stock_non_negative,stock >= 0"`
	IsActive  *bool          `gorm:"column:is_active;type:boolean;not null;default:true"`
	CreatedAt time.Time      `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time      `gorm:"column:updated_at;autoUpdateTime"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index:idx_products_deleted_at"`
}

func (Product) TableName() string {
	return "products"
}
