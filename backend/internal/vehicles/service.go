package vehicles

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	defaultPageLimit = 20
	maxPageLimit     = 100
)

type Service struct {
	repository VehicleRepository
}

func NewService(repository VehicleRepository) *Service {
	return &Service{
		repository: repository,
	}
}

func (s *Service) Create(
	ctx context.Context,
	input CreateVehicleInput,
) (Vehicle, error) {
	if input.PurchaseItemID == 0 {
		return Vehicle{}, fmt.Errorf(
			"%w: purchase_item_id is required",
			ErrValidation,
		)
	}

	identifierType := normalizeOptionalString(input.IdentifierType)
	vehicleIdentifier := normalizeOptionalString(input.VehicleIdentifier)

	if (identifierType == nil) != (vehicleIdentifier == nil) {
		return Vehicle{}, fmt.Errorf(
			"%w: identifier_type and vehicle_identifier must both be provided",
			ErrValidation,
		)
	}

	if err := validateOptionalString(
		"identifier_type",
		identifierType,
		30,
	); err != nil {
		return Vehicle{}, err
	}

	if err := validateOptionalString(
		"vehicle_identifier",
		vehicleIdentifier,
		100,
	); err != nil {
		return Vehicle{}, err
	}

	brand := normalizeOptionalString(input.Brand)
	model := normalizeOptionalString(input.Model)
	color := normalizeOptionalString(input.Color)

	if err := validateOptionalString("brand", brand, 100); err != nil {
		return Vehicle{}, err
	}

	if err := validateOptionalString("model", model, 150); err != nil {
		return Vehicle{}, err
	}

	if err := validateOptionalString("color", color, 60); err != nil {
		return Vehicle{}, err
	}

	if input.ManufacturingYear != nil &&
		*input.ManufacturingYear > 9999 {
		return Vehicle{}, fmt.Errorf(
			"%w: manufacturing_year must not exceed 9999",
			ErrValidation,
		)
	}

	vehicle := Vehicle{
		PurchaseItemID:    input.PurchaseItemID,
		IdentifierType:    identifierType,
		VehicleIdentifier: vehicleIdentifier,
		Brand:             brand,
		Model:             model,
		ManufacturingYear: input.ManufacturingYear,
		Color:             color,
	}

	return s.repository.Create(ctx, vehicle)
}

func (s *Service) GetByID(
	ctx context.Context,
	id uint64,
) (Vehicle, error) {
	if id == 0 {
		return Vehicle{}, fmt.Errorf(
			"%w: id must be greater than zero",
			ErrValidation,
		)
	}

	return s.repository.GetByID(ctx, id)
}

func (s *Service) List(
	ctx context.Context,
	params ListVehiclesParams,
) ([]Vehicle, error) {
	params, err := normalizePagination(params)
	if err != nil {
		return nil, err
	}

	return s.repository.List(ctx, params)
}

func (s *Service) ListByPurchaseItemID(
	ctx context.Context,
	purchaseItemID uint64,
	params ListVehiclesParams,
) ([]Vehicle, error) {
	if purchaseItemID == 0 {
		return nil, fmt.Errorf(
			"%w: purchase_item_id must be greater than zero",
			ErrValidation,
		)
	}

	params, err := normalizePagination(params)
	if err != nil {
		return nil, err
	}

	params.PurchaseItemID = purchaseItemID

	return s.repository.ListByPurchaseItemID(
		ctx,
		purchaseItemID,
		params,
	)
}

func normalizePagination(
	params ListVehiclesParams,
) (ListVehiclesParams, error) {
	if params.Limit == 0 {
		params.Limit = defaultPageLimit
	}

	if params.Limit < 1 || params.Limit > maxPageLimit {
		return ListVehiclesParams{}, fmt.Errorf(
			"%w: limit must be between 1 and %d",
			ErrValidation,
			maxPageLimit,
		)
	}

	if params.Offset < 0 {
		return ListVehiclesParams{}, fmt.Errorf(
			"%w: offset must not be negative",
			ErrValidation,
		)
	}

	return params, nil
}

func normalizeOptionalString(value *string) *string {
	if value == nil {
		return nil
	}

	normalized := strings.TrimSpace(*value)

	if normalized == "" {
		return nil
	}

	return &normalized
}

func validateOptionalString(
	field string,
	value *string,
	maxLength int,
) error {
	if value == nil {
		return nil
	}

	if utf8.RuneCountInString(*value) > maxLength {
		return fmt.Errorf(
			"%w: %s must not exceed %d characters",
			ErrValidation,
			field,
			maxLength,
		)
	}

	return nil
}
