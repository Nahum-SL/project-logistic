package vehicles

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound             = errors.New("vehicle not found")
	ErrPurchaseItemNotFound = errors.New("purchase item not found")
	ErrQuantityExceeded     = errors.New("purchase item vehicle quantity exceeded")
	ErrConflict             = errors.New("vehicle identifier already exists")
	ErrValidation           = errors.New("vehicle validation failed")
)

type Vehicle struct {
	ID                uint64    `json:"id"`
	PurchaseItemID    uint64    `json:"purchase_item_id"`
	IdentifierType    *string   `json:"identifier_type"`
	VehicleIdentifier *string   `json:"vehicle_identifier"`
	Brand             *string   `json:"brand"`
	Model             *string   `json:"model"`
	ManufacturingYear *uint16   `json:"manufacturing_year"`
	Color             *string   `json:"color"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type CreateVehicleInput struct {
	PurchaseItemID    uint64  `json:"purchase_item_id"`
	IdentifierType    *string `json:"identifier_type"`
	VehicleIdentifier *string `json:"vehicle_identifier"`
	Brand             *string `json:"brand"`
	Model             *string `json:"model"`
	ManufacturingYear *uint16 `json:"manufacturing_year"`
	Color             *string `json:"color"`
}

type ListVehiclesParams struct {
	PurchaseItemID uint64
	Limit          int
	Offset         int
}

type VehicleRepository interface {
	Create(ctx context.Context, vehicle Vehicle) (Vehicle, error)
	GetByID(ctx context.Context, id uint64) (Vehicle, error)
	List(ctx context.Context, params ListVehiclesParams) ([]Vehicle, error)
	ListByPurchaseItemID(
		ctx context.Context,
		purchaseItemID uint64,
		params ListVehiclesParams,
	) ([]Vehicle, error)
}
