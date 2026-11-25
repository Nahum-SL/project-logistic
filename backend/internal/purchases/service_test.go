package purchases

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
)

type fakePurchaseRepository struct {
	createFn  func(context.Context, Purchase) (Purchase, error)
	getByIDFn func(context.Context, uint64) (Purchase, error)
	listFn    func(context.Context, ListPurchasesParams) ([]Purchase, error)

	createdPurchase Purchase
	created         bool
	listParams      ListPurchasesParams
}

func (f *fakePurchaseRepository) Create(ctx context.Context, purchase Purchase) (Purchase, error) {
	f.created = true
	f.createdPurchase = purchase

	if f.createFn != nil {
		return f.createFn(ctx, purchase)
	}

	purchase.ID = 1
	return purchase, nil
}

func (f *fakePurchaseRepository) GetByID(ctx context.Context, id uint64) (Purchase, error) {
	if f.getByIDFn != nil {
		return f.getByIDFn(ctx, id)
	}

	return Purchase{ID: id}, nil
}

func (f *fakePurchaseRepository) List(ctx context.Context, params ListPurchasesParams) ([]Purchase, error) {
	f.listParams = params

	if f.listFn != nil {
		return f.listFn(ctx, params)
	}

	return []Purchase{}, nil
}

func TestServiceCreate(t *testing.T) {
	tests := []struct {
		name         string
		input        CreatePurchaseInput
		wantCurrency string
		wantRate     *string
		wantDate     *time.Time
		wantItems    []PurchaseItem
	}{
		{
			name: "create purchase with default currency and no items",
			input: CreatePurchaseInput{
				SupplierID: 1,
			},
			wantCurrency: "USD",
			wantItems:    []PurchaseItem{},
		},
		{
			name: "create purchase with normalized values",
			input: CreatePurchaseInput{
				SupplierID:   2,
				CurrencyCode: " usd ",
				ExchangeRate: stringPointer("3.750000"),
				PurchaseDate: stringPointer("2026-11-24"),
				Items: []CreatePurchaseItemInput{
					{
						Description: "  Toyota Corolla Cross  ",
						Quantity:    2,
						UnitPrice:   "25000",
					},
				},
			},
			wantCurrency: "USD",
			wantRate:     stringPointer("3.750000"),
			wantDate:     timePointer(time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)),
			wantItems: []PurchaseItem{
				{
					Description: "Toyota Corolla Cross",
					Quantity:    2,
					UnitPrice:   "25000.00",
				},
			},
		},
		{
			name: "create purchase with zero unit price",
			input: CreatePurchaseInput{
				SupplierID: 1,
				Items: []CreatePurchaseItemInput{
					{
						Description: "Promotional vehicle",
						Quantity:    1,
						UnitPrice:   "0",
					},
				},
			},
			wantCurrency: "USD",
			wantItems: []PurchaseItem{
				{
					Description: "Promotional vehicle",
					Quantity:    1,
					UnitPrice:   "0.00",
				},
			},
		},
		{
			name: "create purchase with empty items",
			input: CreatePurchaseInput{
				SupplierID: 1,
				Items:      []CreatePurchaseItemInput{},
			},
			wantCurrency: "USD",
			wantItems:    []PurchaseItem{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := &fakePurchaseRepository{}
			service := NewService(repository)

			got, err := service.Create(context.Background(), tt.input)
			if err != nil {
				t.Fatalf("Create() error = %v", err)
			}

			if !repository.created {
				t.Fatal("repository.Create() was not called")
			}

			if got.ID != 1 {
				t.Errorf("ID = %d, want 1", got.ID)
			}

			if repository.createdPurchase.CurrencyCode != tt.wantCurrency {
				t.Errorf(
					"CurrencyCode = %q, want %q",
					repository.createdPurchase.CurrencyCode,
					tt.wantCurrency,
				)
			}

			if !reflect.DeepEqual(repository.createdPurchase.ExchangeRate, tt.wantRate) {
				t.Errorf(
					"ExchangeRate = %v, want %v",
					repository.createdPurchase.ExchangeRate,
					tt.wantRate,
				)
			}

			if !reflect.DeepEqual(repository.createdPurchase.PurchaseDate, tt.wantDate) {
				t.Errorf(
					"PurchaseDate = %v, want %v",
					repository.createdPurchase.PurchaseDate,
					tt.wantDate,
				)
			}

			if !reflect.DeepEqual(repository.createdPurchase.Items, tt.wantItems) {
				t.Errorf(
					"Items = %+v, want %+v",
					repository.createdPurchase.Items,
					tt.wantItems,
				)
			}
		})
	}
}

func TestServiceCreateValidation(t *testing.T) {
	tests := []struct {
		name  string
		input CreatePurchaseInput
	}{
		{
			name: "missing supplier",
			input: CreatePurchaseInput{
				CurrencyCode: "USD",
			},
		},
		{
			name: "invalid currency length",
			input: CreatePurchaseInput{
				SupplierID:   1,
				CurrencyCode: "US",
			},
		},
		{
			name: "invalid currency characters",
			input: CreatePurchaseInput{
				SupplierID:   1,
				CurrencyCode: "U$D",
			},
		},
		{
			name: "negative exchange rate",
			input: CreatePurchaseInput{
				SupplierID:   1,
				ExchangeRate: stringPointer("-1"),
			},
		},
		{
			name: "zero exchange rate",
			input: CreatePurchaseInput{
				SupplierID:   1,
				ExchangeRate: stringPointer("0"),
			},
		},
		{
			name: "exchange rate with excessive precision",
			input: CreatePurchaseInput{
				SupplierID:   1,
				ExchangeRate: stringPointer("3.1234567"),
			},
		},
		{
			name: "exchange rate exceeding precision",
			input: CreatePurchaseInput{
				SupplierID:   1,
				ExchangeRate: stringPointer("1000000000000"),
			},
		},
		{
			name: "invalid purchase date",
			input: CreatePurchaseInput{
				SupplierID:   1,
				PurchaseDate: stringPointer("24-11-2026"),
			},
		},
		{
			name: "invalid calendar date",
			input: CreatePurchaseInput{
				SupplierID:   1,
				PurchaseDate: stringPointer("2026-02-30"),
			},
		},
		{
			name: "empty item description",
			input: CreatePurchaseInput{
				SupplierID: 1,
				Items: []CreatePurchaseItemInput{
					{
						Description: "   ",
						Quantity:    1,
						UnitPrice:   "100",
					},
				},
			},
		},
		{
			name: "description exceeding maximum length",
			input: CreatePurchaseInput{
				SupplierID: 1,
				Items: []CreatePurchaseItemInput{
					{
						Description: string(make([]byte, 256)),
						Quantity:    1,
						UnitPrice:   "100",
					},
				},
			},
		},
		{
			name: "zero quantity",
			input: CreatePurchaseInput{
				SupplierID: 1,
				Items: []CreatePurchaseItemInput{
					{
						Description: "Vehicle",
						Quantity:    0,
						UnitPrice:   "100",
					},
				},
			},
		},
		{
			name: "negative unit price",
			input: CreatePurchaseInput{
				SupplierID: 1,
				Items: []CreatePurchaseItemInput{
					{
						Description: "Vehicle",
						Quantity:    1,
						UnitPrice:   "-100",
					},
				},
			},
		},
		{
			name: "unit price with excessive precision",
			input: CreatePurchaseInput{
				SupplierID: 1,
				Items: []CreatePurchaseItemInput{
					{
						Description: "Vehicle",
						Quantity:    1,
						UnitPrice:   "100.123",
					},
				},
			},
		},
		{
			name: "unit price exceeding precision",
			input: CreatePurchaseInput{
				SupplierID: 1,
				Items: []CreatePurchaseItemInput{
					{
						Description: "Vehicle",
						Quantity:    1,
						UnitPrice:   "10000000000000",
					},
				},
			},
		},
		{
			name: "unit price with invalid decimal",
			input: CreatePurchaseInput{
				SupplierID: 1,
				Items: []CreatePurchaseItemInput{
					{
						Description: "Vehicle",
						Quantity:    1,
						UnitPrice:   "100.2.3",
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := &fakePurchaseRepository{}
			service := NewService(repository)

			_, err := service.Create(context.Background(), tt.input)

			if !errors.Is(err, ErrValidation) {
				t.Errorf("Create() error = %v, want ErrValidation", err)
			}

			if repository.created {
				t.Error("repository.Create() must not be called for invalid input")
			}
		})
	}
}

func TestServiceCreateRepositoryError(t *testing.T) {
	expectedErr := errors.New("database unavailable")

	repository := &fakePurchaseRepository{
		createFn: func(context.Context, Purchase) (Purchase, error) {
			return Purchase{}, expectedErr
		},
	}

	service := NewService(repository)

	_, err := service.Create(context.Background(), CreatePurchaseInput{
		SupplierID: 1,
	})

	if !errors.Is(err, expectedErr) {
		t.Errorf("Create() error = %v, want %v", err, expectedErr)
	}
}

func TestServiceGetByID(t *testing.T) {
	t.Run("valid ID", func(t *testing.T) {
		repository := &fakePurchaseRepository{}
		service := NewService(repository)

		got, err := service.GetByID(context.Background(), 10)
		if err != nil {
			t.Fatalf("GetByID() error = %v", err)
		}

		if got.ID != 10 {
			t.Errorf("ID = %d, want 10", got.ID)
		}
	})

	t.Run("zero ID", func(t *testing.T) {
		repository := &fakePurchaseRepository{}
		service := NewService(repository)

		_, err := service.GetByID(context.Background(), 0)

		if !errors.Is(err, ErrValidation) {
			t.Errorf("GetByID() error = %v, want ErrValidation", err)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		expectedErr := ErrNotFound

		repository := &fakePurchaseRepository{
			getByIDFn: func(context.Context, uint64) (Purchase, error) {
				return Purchase{}, expectedErr
			},
		}

		service := NewService(repository)

		_, err := service.GetByID(context.Background(), 10)

		if !errors.Is(err, expectedErr) {
			t.Errorf("GetByID() error = %v, want %v", err, expectedErr)
		}
	})
}

func TestServiceList(t *testing.T) {
	tests := []struct {
		name      string
		params    ListPurchasesParams
		wantLimit int
		wantErr   bool
	}{
		{
			name:      "default pagination",
			params:    ListPurchasesParams{},
			wantLimit: 20,
		},
		{
			name: "custom pagination",
			params: ListPurchasesParams{
				Limit:  50,
				Offset: 100,
			},
			wantLimit: 50,
		},
		{
			name: "maximum limit",
			params: ListPurchasesParams{
				Limit: 100,
			},
			wantLimit: 100,
		},
		{
			name: "limit below minimum",
			params: ListPurchasesParams{
				Limit: -1,
			},
			wantErr: true,
		},
		{
			name: "limit above maximum",
			params: ListPurchasesParams{
				Limit: 101,
			},
			wantErr: true,
		},
		{
			name: "negative offset",
			params: ListPurchasesParams{
				Limit:  10,
				Offset: -1,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := &fakePurchaseRepository{}
			service := NewService(repository)

			_, err := service.List(context.Background(), tt.params)

			if tt.wantErr {
				if !errors.Is(err, ErrValidation) {
					t.Errorf("List() error = %v, want ErrValidation", err)
				}

				return
			}

			if err != nil {
				t.Fatalf("List() error = %v", err)
			}

			if repository.listParams.Limit != tt.wantLimit {
				t.Errorf(
					"Limit = %d, want %d",
					repository.listParams.Limit,
					tt.wantLimit,
				)
			}
		})
	}
}

func TestNormalizeDecimal(t *testing.T) {
	tests := []struct {
		value     string
		precision int
		scale     int
		allowZero bool
		want      string
		wantErr   bool
	}{
		{"25000", 15, 2, true, "25000.00", false},
		{"25000.5", 15, 2, true, "25000.50", false},
		{"00025000.50", 15, 2, true, "25000.50", false},
		{"0", 15, 2, true, "0.00", false},
		{"0.000001", 18, 6, false, "0.000001", false},
		{"9999999999999.99", 15, 2, true, "9999999999999.99", false},
		{"10000000000000", 15, 2, true, "", true},
		{"1.001", 15, 2, true, "", true},
		{"-1", 15, 2, true, "", true},
		{".50", 15, 2, true, "", true},
		{"1.", 15, 2, true, "", true},
		{"1.2.3", 15, 2, true, "", true},
		{"", 15, 2, true, "", true},
		{"0", 18, 6, false, "", true},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s_precision_%d", tt.value, tt.precision), func(t *testing.T) {
			got, err := normalizeDecimal(
				tt.value,
				tt.precision,
				tt.scale,
				tt.allowZero,
			)

			if tt.wantErr {
				if err == nil {
					t.Fatalf("normalizeDecimal() expected an error")
				}

				return
			}

			if err != nil {
				t.Fatalf("normalizeDecimal() error = %v", err)
			}

			if got != tt.want {
				t.Errorf("normalizeDecimal() = %q, want %q", got, tt.want)
			}
		})
	}
}

func stringPointer(value string) *string {
	return &value
}

func timePointer(value time.Time) *time.Time {
	return &value
}
