package vehicles

import (
	"context"
	"errors"
	"testing"
)

type mockRepository struct {
	createFn             func(context.Context, Vehicle) (Vehicle, error)
	getByIDFn            func(context.Context, uint64) (Vehicle, error)
	listFn               func(context.Context, ListVehiclesParams) ([]Vehicle, error)
	listByPurchaseItemFn func(context.Context, uint64, ListVehiclesParams) ([]Vehicle, error)
}

func (m *mockRepository) Create(
	ctx context.Context,
	vehicle Vehicle,
) (Vehicle, error) {
	return m.createFn(ctx, vehicle)
}

func (m *mockRepository) GetByID(
	ctx context.Context,
	id uint64,
) (Vehicle, error) {
	return m.getByIDFn(ctx, id)
}

func (m *mockRepository) List(
	ctx context.Context,
	params ListVehiclesParams,
) ([]Vehicle, error) {
	return m.listFn(ctx, params)
}

func (m *mockRepository) ListByPurchaseItemID(
	ctx context.Context,
	purchaseItemID uint64,
	params ListVehiclesParams,
) ([]Vehicle, error) {
	return m.listByPurchaseItemFn(ctx, purchaseItemID, params)
}

func TestServiceCreate(t *testing.T) {
	tests := []struct {
		name    string
		input   CreateVehicleInput
		wantErr error
	}{
		{
			name: "valid vehicle",
			input: CreateVehicleInput{
				PurchaseItemID: 1,
				IdentifierType: stringPointer("VIN"),
				VehicleIdentifier: stringPointer(
					"JT123456789012345",
				),
				Brand:             stringPointer("Toyota"),
				Model:             stringPointer("Hilux"),
				ManufacturingYear: uint16Pointer(2026),
				Color:             stringPointer("White"),
			},
		},
		{
			name: "optional fields omitted",
			input: CreateVehicleInput{
				PurchaseItemID: 1,
			},
		},
		{
			name: "normalizes optional fields",
			input: CreateVehicleInput{
				PurchaseItemID: 1,
				IdentifierType: stringPointer(" VIN "),
				VehicleIdentifier: stringPointer(
					" JT123456789012345 ",
				),
				Brand: stringPointer(" Toyota "),
				Model: stringPointer(" Hilux "),
				Color: stringPointer(" White "),
			},
		},
		{
			name: "empty optional fields become nil",
			input: CreateVehicleInput{
				PurchaseItemID:    1,
				IdentifierType:    stringPointer(" "),
				VehicleIdentifier: stringPointer(""),
				Brand:             stringPointer(" "),
				Model:             stringPointer(""),
				Color:             stringPointer("  "),
			},
		},
		{
			name: "missing purchase item ID",
			input: CreateVehicleInput{
				PurchaseItemID: 0,
			},
			wantErr: ErrValidation,
		},
		{
			name: "identifier type without identifier",
			input: CreateVehicleInput{
				PurchaseItemID: 1,
				IdentifierType: stringPointer("VIN"),
			},
			wantErr: ErrValidation,
		},
		{
			name: "identifier without type",
			input: CreateVehicleInput{
				PurchaseItemID: 1,
				VehicleIdentifier: stringPointer(
					"JT123456789012345",
				),
			},
			wantErr: ErrValidation,
		},
		{
			name: "identifier type too long",
			input: CreateVehicleInput{
				PurchaseItemID: 1,
				IdentifierType: stringPointer(
					"1234567890123456789012345678901",
				),
				VehicleIdentifier: stringPointer("123"),
			},
			wantErr: ErrValidation,
		},
		{
			name: "vehicle_identifier too long",
			input: CreateVehicleInput{
				PurchaseItemID:    1,
				IdentifierType:    stringPointer("VIN"),
				VehicleIdentifier: stringPointer(repeatString("1", 101)),
			},
			wantErr: ErrValidation,
		},
		{
			name: "brand too long",
			input: CreateVehicleInput{
				PurchaseItemID: 1,
				Brand: stringPointer(
					repeatString("a", 101),
				),
			},
			wantErr: ErrValidation,
		},
		{
			name: "model too long",
			input: CreateVehicleInput{
				PurchaseItemID: 1,
				Model: stringPointer(
					repeatString("a", 151),
				),
			},
			wantErr: ErrValidation,
		},
		{
			name: "color too long",
			input: CreateVehicleInput{
				PurchaseItemID: 1,
				Color: stringPointer(
					repeatString("a", 61),
				),
			},
			wantErr: ErrValidation,
		},
		{
			name: "year exceeds supported range",
			input: CreateVehicleInput{
				PurchaseItemID:    1,
				ManufacturingYear: uint16Pointer(10000),
			},
			wantErr: ErrValidation,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repositoryCalled := false

			repository := &mockRepository{
				createFn: func(
					_ context.Context,
					vehicle Vehicle,
				) (Vehicle, error) {
					repositoryCalled = true
					return vehicle, nil
				},
			}

			service := NewService(repository)

			result, err := service.Create(
				context.Background(),
				tt.input,
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf(
						"expected error %v, got %v",
						tt.wantErr,
						err,
					)
				}

				if repositoryCalled {
					t.Fatal("repository must not be called")
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !repositoryCalled {
				t.Fatal("repository was not called")
			}

			if result.PurchaseItemID != tt.input.PurchaseItemID {
				t.Errorf(
					"expected purchase_item_id %d, got %d",
					tt.input.PurchaseItemID,
					result.PurchaseItemID,
				)
			}

			if tt.name == "normalizes optional fields" {
				if result.Brand == nil || *result.Brand != "Toyota" {
					t.Errorf("brand was not normalized")
				}

				if result.Model == nil || *result.Model != "Hilux" {
					t.Errorf("model was not normalized")
				}

				if result.IdentifierType == nil ||
					*result.IdentifierType != "VIN" {
					t.Errorf("identifier_type was not normalized")
				}
			}

			if tt.name == "empty optional fields become nil" {
				if result.Brand != nil ||
					result.Model != nil ||
					result.Color != nil ||
					result.IdentifierType != nil ||
					result.VehicleIdentifier != nil {
					t.Errorf("empty values should be nil")
				}
			}
		})
	}
}

func TestServiceGetByID(t *testing.T) {
	tests := []struct {
		name    string
		id      uint64
		wantErr error
	}{
		{
			name: "valid ID",
			id:   1,
		},
		{
			name:    "zero ID",
			id:      0,
			wantErr: ErrValidation,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repositoryCalled := false

			repository := &mockRepository{
				getByIDFn: func(
					_ context.Context,
					id uint64,
				) (Vehicle, error) {
					repositoryCalled = true

					return Vehicle{
						ID: id,
					}, nil
				},
			}

			service := NewService(repository)

			vehicle, err := service.GetByID(
				context.Background(),
				tt.id,
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf(
						"expected error %v, got %v",
						tt.wantErr,
						err,
					)
				}

				if repositoryCalled {
					t.Fatal("repository must not be called")
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if vehicle.ID != tt.id {
				t.Errorf(
					"expected ID %d, got %d",
					tt.id,
					vehicle.ID,
				)
			}
		})
	}
}

func TestServiceList(t *testing.T) {
	tests := []struct {
		name    string
		params  ListVehiclesParams
		want    ListVehiclesParams
		wantErr error
	}{
		{
			name:   "default pagination",
			params: ListVehiclesParams{},
			want: ListVehiclesParams{
				Limit: 20,
			},
		},
		{
			name: "custom pagination",
			params: ListVehiclesParams{
				Limit:  50,
				Offset: 100,
			},
			want: ListVehiclesParams{
				Limit:  50,
				Offset: 100,
			},
		},
		{
			name: "limit below minimum",
			params: ListVehiclesParams{
				Limit: -1,
			},
			wantErr: ErrValidation,
		},
		{
			name: "limit above maximum",
			params: ListVehiclesParams{
				Limit: 101,
			},
			wantErr: ErrValidation,
		},
		{
			name: "negative offset",
			params: ListVehiclesParams{
				Limit:  10,
				Offset: -1,
			},
			wantErr: ErrValidation,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repositoryCalled := false

			repository := &mockRepository{
				listFn: func(
					_ context.Context,
					params ListVehiclesParams,
				) ([]Vehicle, error) {
					repositoryCalled = true

					if params != tt.want {
						t.Errorf(
							"expected params %+v, got %+v",
							tt.want,
							params,
						)
					}

					return []Vehicle{}, nil
				},
			}

			service := NewService(repository)

			_, err := service.List(
				context.Background(),
				tt.params,
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf(
						"expected error %v, got %v",
						tt.wantErr,
						err,
					)
				}

				if repositoryCalled {
					t.Fatal("repository must not be called")
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !repositoryCalled {
				t.Fatal("repository was not called")
			}
		})
	}
}

func TestServiceListByPurchaseItemID(t *testing.T) {
	repositoryCalled := false

	repository := &mockRepository{
		listByPurchaseItemFn: func(
			_ context.Context,
			purchaseItemID uint64,
			params ListVehiclesParams,
		) ([]Vehicle, error) {
			repositoryCalled = true

			if purchaseItemID != 5 {
				t.Errorf(
					"expected purchase_item_id 5, got %d",
					purchaseItemID,
				)
			}

			if params.Limit != 20 {
				t.Errorf(
					"expected default limit 20, got %d",
					params.Limit,
				)
			}

			if params.PurchaseItemID != 5 {
				t.Errorf("purchase_item_id not set in params")
			}

			return []Vehicle{}, nil
		},
	}

	service := NewService(repository)

	_, err := service.ListByPurchaseItemID(
		context.Background(),
		5,
		ListVehiclesParams{},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repositoryCalled {
		t.Fatal("repository was not called")
	}
}

func TestServiceListByPurchaseItemIDRejectsZero(t *testing.T) {
	repository := &mockRepository{}

	service := NewService(repository)

	_, err := service.ListByPurchaseItemID(
		context.Background(),
		0,
		ListVehiclesParams{},
	)

	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation, got %v", err)
	}
}

func stringPointer(value string) *string {
	return &value
}

func uint16Pointer(value uint16) *uint16 {
	return &value
}

func repeatString(value string, count int) string {
	result := ""

	for range count {
		result += value
	}

	return result
}
