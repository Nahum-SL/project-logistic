package purchases

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound         = errors.New("purchase not found")
	ErrSupplierNotFound = errors.New("supplier not found")
	ErrValidation       = errors.New("purchase validation failed")
)

type Purchase struct {
	ID           uint64         `json:"id"`
	SupplierID   uint64         `json:"supplier_id"`
	CurrencyCode string         `json:"currency_code"`
	ExchangeRate *string        `json:"exchange_rate"`
	PurchaseDate *time.Time     `json:"purchase_date"`
	Items        []PurchaseItem `json:"items"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

type PurchaseItem struct {
	ID          uint64    `json:"id"`
	PurchaseID  uint64    `json:"purchase_id"`
	Description string    `json:"description"`
	Quantity    uint32    `json:"quantity"`
	UnitPrice   string    `json:"unit_price"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CreatePurchaseInput struct {
	SupplierID   uint64                    `json:"supplier_id"`
	CurrencyCode string                    `json:"currency_code"`
	ExchangeRate *string                   `json:"exchange_rate"`
	PurchaseDate *string                   `json:"purchase_date"`
	Items        []CreatePurchaseItemInput `json:"items"`
}

type CreatePurchaseItemInput struct {
	Description string `json:"description"`
	Quantity    uint32 `json:"quantity"`
	UnitPrice   string `json:"unit_price"`
}

type ListPurchasesParams struct {
	Limit  int
	Offset int
}

type PurchaseRepository interface {
	Create(ctx context.Context, purchase Purchase) (Purchase, error)
	GetByID(ctx context.Context, id uint64) (Purchase, error)
	List(ctx context.Context, params ListPurchasesParams) ([]Purchase, error)
}
