package suppliers

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound   = errors.New("supplier not found")
	ErrConflict   = errors.New("supplier already exists")
	ErrValidation = errors.New("supplier validation failed")
)

type Supplier struct {
	ID        uint64    `json:"id"`
	TaxID     *string   `json:"tax_id"`
	LegalName string    `json:"legal_name"`
	TradeName *string   `json:"trade_name"`
	Email     *string   `json:"email"`
	Phone     *string   `json:"phone"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreateSupplierInput struct {
	TaxID     string `json:"tax_id"`
	LegalName string `json:"legal_name"`
	TradeName string `json:"trade_name"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
}

type ListSuppliersParams struct {
	Limit  int
	Offset int
}

type SupplierRepository interface {
	Create(ctx context.Context, supplier Supplier) (Supplier, error)
	GetByID(ctx context.Context, id uint64) (Supplier, error)
	List(ctx context.Context, params ListSuppliersParams) ([]Supplier, error)
}
