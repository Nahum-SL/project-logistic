package suppliers

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeSupplierRepository struct {
	createCalls int
	created     Supplier
	createErr   error

	getCalls  int
	getID     uint64
	getResult Supplier
	getErr    error

	listCalls  int
	listParams ListSuppliersParams
	listResult []Supplier
	listErr    error
}

func (f *fakeSupplierRepository) Create(
	_ context.Context,
	supplier Supplier,
) (Supplier, error) {
	f.createCalls++
	f.created = supplier

	return supplier, f.createErr
}

func (f *fakeSupplierRepository) GetByID(
	_ context.Context,
	id uint64,
) (Supplier, error) {
	f.getCalls++
	f.getID = id

	return f.getResult, f.getErr
}

func (f *fakeSupplierRepository) List(
	_ context.Context,
	params ListSuppliersParams,
) ([]Supplier, error) {
	f.listCalls++
	f.listParams = params

	return f.listResult, f.listErr
}

func TestServiceCreate(t *testing.T) {
	repository := &fakeSupplierRepository{}
	service := NewService(repository)

	input := CreateSupplierInput{
		TaxID:     "  20123456789  ",
		LegalName: "  Example Corporation  ",
		TradeName: "  Example  ",
		Email:     "  contact@example.com  ",
		Phone:     "  987654321  ",
	}

	supplier, err := service.Create(context.Background(), input)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if repository.createCalls != 1 {
		t.Fatalf("Create() repository calls = %d, want 1", repository.createCalls)
	}

	if supplier.LegalName != "Example Corporation" {
		t.Errorf("LegalName = %q, want %q", supplier.LegalName, "Example Corporation")
	}

	if supplier.TaxID == nil || *supplier.TaxID != "20123456789" {
		t.Errorf("TaxID = %v, want 20123456789", supplier.TaxID)
	}

	if supplier.TradeName == nil || *supplier.TradeName != "Example" {
		t.Errorf("TradeName = %v, want Example", supplier.TradeName)
	}

	if supplier.Email == nil || *supplier.Email != "contact@example.com" {
		t.Errorf("Email = %v, want contact@example.com", supplier.Email)
	}

	if supplier.Phone == nil || *supplier.Phone != "987654321" {
		t.Errorf("Phone = %v, want 987654321", supplier.Phone)
	}

	if !supplier.IsActive {
		t.Error("IsActive = false, want true")
	}
}

func TestServiceCreateOptionalFields(t *testing.T) {
	repository := &fakeSupplierRepository{}
	service := NewService(repository)

	input := CreateSupplierInput{
		LegalName: "Example Corporation",
		TaxID:     "   ",
		TradeName: "",
		Email:     " ",
		Phone:     "",
	}

	supplier, err := service.Create(context.Background(), input)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if supplier.TaxID != nil {
		t.Errorf("TaxID = %v, want nil", supplier.TaxID)
	}

	if supplier.TradeName != nil {
		t.Errorf("TradeName = %v, want nil", supplier.TradeName)
	}

	if supplier.Email != nil {
		t.Errorf("Email = %v, want nil", supplier.Email)
	}

	if supplier.Phone != nil {
		t.Errorf("Phone = %v, want nil", supplier.Phone)
	}
}

func TestServiceCreateValidation(t *testing.T) {
	tests := []struct {
		name  string
		input CreateSupplierInput
	}{
		{
			name: "empty legal name",
			input: CreateSupplierInput{
				LegalName: "   ",
			},
		},
		{
			name: "legal name too long",
			input: CreateSupplierInput{
				LegalName: strings.Repeat("a", maxLegalNameLength+1),
			},
		},
		{
			name: "tax ID too long",
			input: CreateSupplierInput{
				LegalName: "Example",
				TaxID:     strings.Repeat("1", maxTaxIDLength+1),
			},
		},
		{
			name: "trade name too long",
			input: CreateSupplierInput{
				LegalName: "Example",
				TradeName: strings.Repeat("a", maxTradeNameLength+1),
			},
		},
		{
			name: "invalid email",
			input: CreateSupplierInput{
				LegalName: "Example",
				Email:     "invalid-email",
			},
		},
		{
			name: "email with display name",
			input: CreateSupplierInput{
				LegalName: "Example",
				Email:     "Example <contact@example.com>",
			},
		},
		{
			name: "phone too long",
			input: CreateSupplierInput{
				LegalName: "Example",
				Phone:     strings.Repeat("1", maxPhoneLength+1),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := &fakeSupplierRepository{}
			service := NewService(repository)

			_, err := service.Create(context.Background(), tt.input)

			if !errors.Is(err, ErrValidation) {
				t.Errorf("Create() error = %v, want ErrValidation", err)
			}

			if repository.createCalls != 0 {
				t.Errorf(
					"repository Create() calls = %d, want 0",
					repository.createCalls,
				)
			}
		})
	}
}

func TestServiceCreateRepositoryError(t *testing.T) {
	expectedErr := errors.New("database unavailable")

	repository := &fakeSupplierRepository{
		createErr: expectedErr,
	}

	service := NewService(repository)

	_, err := service.Create(context.Background(), CreateSupplierInput{
		LegalName: "Example",
	})

	if !errors.Is(err, expectedErr) {
		t.Errorf("Create() error = %v, want %v", err, expectedErr)
	}
}

func TestServiceGetByID(t *testing.T) {
	expected := Supplier{
		ID:        42,
		LegalName: "Example",
	}

	repository := &fakeSupplierRepository{
		getResult: expected,
	}

	service := NewService(repository)

	supplier, err := service.GetByID(context.Background(), 42)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if repository.getCalls != 1 {
		t.Fatalf("GetByID() repository calls = %d, want 1", repository.getCalls)
	}

	if repository.getID != 42 {
		t.Errorf("repository ID = %d, want 42", repository.getID)
	}

	if supplier.ID != expected.ID {
		t.Errorf("supplier ID = %d, want %d", supplier.ID, expected.ID)
	}
}

func TestServiceGetByIDValidation(t *testing.T) {
	repository := &fakeSupplierRepository{}
	service := NewService(repository)

	_, err := service.GetByID(context.Background(), 0)

	if !errors.Is(err, ErrValidation) {
		t.Errorf("GetByID() error = %v, want ErrValidation", err)
	}

	if repository.getCalls != 0 {
		t.Errorf("repository GetByID() calls = %d, want 0", repository.getCalls)
	}
}

func TestServiceList(t *testing.T) {
	tests := []struct {
		name       string
		params     ListSuppliersParams
		wantParams ListSuppliersParams
	}{
		{
			name: "default pagination",
			params: ListSuppliersParams{
				Limit: 0,
			},
			wantParams: ListSuppliersParams{
				Limit:  defaultLimit,
				Offset: 0,
			},
		},
		{
			name: "custom pagination",
			params: ListSuppliersParams{
				Limit:  50,
				Offset: 100,
			},
			wantParams: ListSuppliersParams{
				Limit:  50,
				Offset: 100,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := &fakeSupplierRepository{}
			service := NewService(repository)

			_, err := service.List(context.Background(), tt.params)
			if err != nil {
				t.Fatalf("List() error = %v", err)
			}

			if repository.listParams != tt.wantParams {
				t.Errorf(
					"List() params = %+v, want %+v",
					repository.listParams,
					tt.wantParams,
				)
			}
		})
	}
}

func TestServiceListValidation(t *testing.T) {
	tests := []struct {
		name   string
		params ListSuppliersParams
	}{
		{
			name: "negative limit",
			params: ListSuppliersParams{
				Limit: -1,
			},
		},
		{
			name: "limit too large",
			params: ListSuppliersParams{
				Limit: maxListLimit + 1,
			},
		},
		{
			name: "negative offset",
			params: ListSuppliersParams{
				Limit:  20,
				Offset: -1,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := &fakeSupplierRepository{}
			service := NewService(repository)

			_, err := service.List(context.Background(), tt.params)

			if !errors.Is(err, ErrValidation) {
				t.Errorf("List() error = %v, want ErrValidation", err)
			}

			if repository.listCalls != 0 {
				t.Errorf("repository List() calls = %d, want 0", repository.listCalls)
			}
		})
	}
}
