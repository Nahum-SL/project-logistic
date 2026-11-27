package documents

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type mockDocumentRepository struct {
	createFn         func(context.Context, Document) (Document, error)
	getByIDFn        func(context.Context, uint64) (Document, error)
	listFn           func(context.Context, ListDocumentsParams) ([]Document, error)
	listByPurchaseFn func(context.Context, uint64, ListDocumentsParams) ([]Document, error)
	listByVehicleFn  func(context.Context, uint64, ListDocumentsParams) ([]Document, error)
}

func (m *mockDocumentRepository) Create(
	ctx context.Context,
	document Document,
) (Document, error) {
	if m.createFn != nil {
		return m.createFn(ctx, document)
	}

	return document, nil
}

func (m *mockDocumentRepository) GetByID(
	ctx context.Context,
	id uint64,
) (Document, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}

	return Document{}, ErrNotFound
}

func (m *mockDocumentRepository) List(
	ctx context.Context,
	params ListDocumentsParams,
) ([]Document, error) {
	if m.listFn != nil {
		return m.listFn(ctx, params)
	}

	return []Document{}, nil
}

func (m *mockDocumentRepository) ListByPurchaseID(
	ctx context.Context,
	purchaseID uint64,
	params ListDocumentsParams,
) ([]Document, error) {
	if m.listByPurchaseFn != nil {
		return m.listByPurchaseFn(ctx, purchaseID, params)
	}

	return []Document{}, nil
}

func (m *mockDocumentRepository) ListByVehicleID(
	ctx context.Context,
	vehicleID uint64,
	params ListDocumentsParams,
) ([]Document, error) {
	if m.listByVehicleFn != nil {
		return m.listByVehicleFn(ctx, vehicleID, params)
	}

	return []Document{}, nil
}

func stringPointer(value string) *string {
	return &value
}

func validCreateDocumentInput() CreateDocumentInput {
	return CreateDocumentInput{
		DocumentType:   "  Invoice  ",
		DocumentNumber: stringPointer("  INV-001  "),
		Title:          "  Purchase invoice  ",
		IssueDate:      stringPointer("2026-11-25"),
		ExpirationDate: stringPointer("2027-11-25"),
		MIMEType:       stringPointer("Application/PDF"),
		ChecksumSHA256: stringPointer(strings.Repeat("A", 64)),
		PurchaseIDs:    []uint64{1},
		VehicleIDs:     []uint64{2},
	}
}

func TestServiceCreate(t *testing.T) {
	repository := &mockDocumentRepository{
		createFn: func(_ context.Context, document Document) (Document, error) {
			return document, nil
		},
	}

	service := NewService(repository)

	document, err := service.Create(context.Background(), validCreateDocumentInput())
	if err != nil {
		t.Fatalf("create document: %v", err)
	}

	if document.DocumentType != "Invoice" {
		t.Errorf("expected normalized document type, got %q", document.DocumentType)
	}

	if document.Title != "Purchase invoice" {
		t.Errorf("expected normalized title, got %q", document.Title)
	}

	if document.DocumentNumber == nil || *document.DocumentNumber != "INV-001" {
		t.Errorf("unexpected document number: %v", document.DocumentNumber)
	}

	if document.MIMEType == nil || *document.MIMEType != "application/pdf" {
		t.Errorf("unexpected MIME type: %v", document.MIMEType)
	}

	if document.ChecksumSHA256 == nil ||
		*document.ChecksumSHA256 != strings.Repeat("a", 64) {
		t.Errorf("checksum was not normalized to lowercase: %v", document.ChecksumSHA256)
	}

	if document.IssueDate == nil ||
		document.IssueDate.Format("2006-01-02") != "2026-11-25" {
		t.Errorf("unexpected issue date: %v", document.IssueDate)
	}

	if document.ExpirationDate == nil ||
		document.ExpirationDate.Format("2006-01-02") != "2027-11-25" {
		t.Errorf("unexpected expiration date: %v", document.ExpirationDate)
	}

	if len(document.PurchaseIDs) != 1 || document.PurchaseIDs[0] != 1 {
		t.Errorf("unexpected purchase IDs: %v", document.PurchaseIDs)
	}

	if len(document.VehicleIDs) != 1 || document.VehicleIDs[0] != 2 {
		t.Errorf("unexpected vehicle IDs: %v", document.VehicleIDs)
	}
}

func TestServiceCreateValidation(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*CreateDocumentInput)
	}{
		{
			name: "missing document type",
			mutate: func(input *CreateDocumentInput) {
				input.DocumentType = " "
			},
		},
		{
			name: "document type too long",
			mutate: func(input *CreateDocumentInput) {
				input.DocumentType = strings.Repeat("a", 61)
			},
		},
		{
			name: "missing title",
			mutate: func(input *CreateDocumentInput) {
				input.Title = " "
			},
		},
		{
			name: "title too long",
			mutate: func(input *CreateDocumentInput) {
				input.Title = strings.Repeat("a", 201)
			},
		},
		{
			name: "no associations",
			mutate: func(input *CreateDocumentInput) {
				input.PurchaseIDs = nil
				input.VehicleIDs = nil
			},
		},
		{
			name: "zero purchase ID",
			mutate: func(input *CreateDocumentInput) {
				input.PurchaseIDs = []uint64{0}
			},
		},
		{
			name: "duplicate purchase IDs",
			mutate: func(input *CreateDocumentInput) {
				input.PurchaseIDs = []uint64{1, 1}
			},
		},
		{
			name: "too many purchase IDs",
			mutate: func(input *CreateDocumentInput) {
				input.PurchaseIDs = make([]uint64, maxAssociations+1)
				for i := range input.PurchaseIDs {
					input.PurchaseIDs[i] = uint64(i + 1)
				}
			},
		},
		{
			name: "zero vehicle ID",
			mutate: func(input *CreateDocumentInput) {
				input.VehicleIDs = []uint64{0}
			},
		},
		{
			name: "duplicate vehicle IDs",
			mutate: func(input *CreateDocumentInput) {
				input.VehicleIDs = []uint64{2, 2}
			},
		},
		{
			name: "too many vehicle IDs",
			mutate: func(input *CreateDocumentInput) {
				input.VehicleIDs = make([]uint64, maxAssociations+1)
				for i := range input.VehicleIDs {
					input.VehicleIDs[i] = uint64(i + 1)
				}
			},
		},
		{
			name: "document number too long",
			mutate: func(input *CreateDocumentInput) {
				input.DocumentNumber = stringPointer(strings.Repeat("a", 101))
			},
		},
		{
			name: "filename too long",
			mutate: func(input *CreateDocumentInput) {
				input.OriginalFilename = stringPointer(strings.Repeat("a", 256))
			},
		},
		{
			name: "invalid MIME type",
			mutate: func(input *CreateDocumentInput) {
				input.MIMEType = stringPointer("not-a-media-type")
			},
		},
		{
			name: "MIME type too long",
			mutate: func(input *CreateDocumentInput) {
				input.MIMEType = stringPointer(strings.Repeat("a", 128))
			},
		},
		{
			name: "storage key too long",
			mutate: func(input *CreateDocumentInput) {
				input.StorageKey = stringPointer(strings.Repeat("a", 501))
			},
		},
		{
			name: "checksum too short",
			mutate: func(input *CreateDocumentInput) {
				input.ChecksumSHA256 = stringPointer(strings.Repeat("a", 63))
			},
		},
		{
			name: "checksum too long",
			mutate: func(input *CreateDocumentInput) {
				input.ChecksumSHA256 = stringPointer(strings.Repeat("a", 65))
			},
		},
		{
			name: "checksum invalid character",
			mutate: func(input *CreateDocumentInput) {
				input.ChecksumSHA256 = stringPointer(strings.Repeat("g", 64))
			},
		},
		{
			name: "invalid issue date",
			mutate: func(input *CreateDocumentInput) {
				input.IssueDate = stringPointer("2026-02-30")
			},
		},
		{
			name: "issue date wrong format",
			mutate: func(input *CreateDocumentInput) {
				input.IssueDate = stringPointer("25/11/2026")
			},
		},
		{
			name: "invalid expiration date",
			mutate: func(input *CreateDocumentInput) {
				input.ExpirationDate = stringPointer("2026-13-01")
			},
		},
		{
			name: "expiration before issue date",
			mutate: func(input *CreateDocumentInput) {
				input.IssueDate = stringPointer("2026-11-25")
				input.ExpirationDate = stringPointer("2026-11-24")
			},
		},
		{
			name: "MIME type without subtype",
			mutate: func(input *CreateDocumentInput) {
				input.MIMEType = stringPointer("application/")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := validCreateDocumentInput()
			tt.mutate(&input)

			service := NewService(&mockDocumentRepository{
				createFn: func(
					_ context.Context,
					_ Document,
				) (Document, error) {
					t.Fatal("repository should not be called for invalid input")
					return Document{}, nil
				},
			})

			_, err := service.Create(context.Background(), input)
			if !errors.Is(err, ErrValidation) {
				t.Fatalf("expected ErrValidation, got %v", err)
			}
		})
	}
}

func TestServiceCreateOptionalFields(t *testing.T) {
	service := NewService(&mockDocumentRepository{
		createFn: func(_ context.Context, document Document) (Document, error) {
			return document, nil
		},
	})

	input := validCreateDocumentInput()
	input.DocumentNumber = stringPointer(" ")
	input.IssueDate = stringPointer("")
	input.ExpirationDate = nil
	input.OriginalFilename = stringPointer(" ")
	input.MIMEType = stringPointer(" ")
	input.StorageKey = stringPointer("")
	input.ChecksumSHA256 = stringPointer("")

	document, err := service.Create(context.Background(), input)
	if err != nil {
		t.Fatalf("create document: %v", err)
	}

	if document.DocumentNumber != nil {
		t.Errorf("expected nil document number, got %v", document.DocumentNumber)
	}

	if document.IssueDate != nil {
		t.Errorf("expected nil issue date, got %v", document.IssueDate)
	}

	if document.ExpirationDate != nil {
		t.Errorf("expected nil expiration date, got %v", document.ExpirationDate)
	}

	if document.OriginalFilename != nil {
		t.Errorf("expected nil original filename, got %v", document.OriginalFilename)
	}

	if document.MIMEType != nil {
		t.Errorf("expected nil MIME type, got %v", document.MIMEType)
	}

	if document.StorageKey != nil {
		t.Errorf("expected nil storage key, got %v", document.StorageKey)
	}

	if document.ChecksumSHA256 != nil {
		t.Errorf("expected nil checksum, got %v", document.ChecksumSHA256)
	}
}

func TestServiceCreateRepositoryError(t *testing.T) {
	repositoryErr := errors.New("database unavailable")

	service := NewService(&mockDocumentRepository{
		createFn: func(_ context.Context, _ Document) (Document, error) {
			return Document{}, repositoryErr
		},
	})

	_, err := service.Create(context.Background(), validCreateDocumentInput())
	if !errors.Is(err, repositoryErr) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestServiceGetByID(t *testing.T) {
	tests := []struct {
		name       string
		id         uint64
		repository bool
		wantErr    error
	}{
		{
			name:    "zero ID",
			id:      0,
			wantErr: ErrValidation,
		},
		{
			name:       "valid ID",
			id:         1,
			repository: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := NewService(&mockDocumentRepository{
				getByIDFn: func(_ context.Context, id uint64) (Document, error) {
					if id != tt.id {
						t.Fatalf("unexpected ID: %d", id)
					}

					return Document{ID: id}, nil
				},
			})

			document, err := service.GetByID(context.Background(), tt.id)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected %v, got %v", tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("get document: %v", err)
			}

			if document.ID != tt.id {
				t.Errorf("expected ID %d, got %d", tt.id, document.ID)
			}
		})
	}
}

func TestServiceList(t *testing.T) {
	tests := []struct {
		name       string
		params     ListDocumentsParams
		wantLimit  int
		wantOffset int
		wantErr    bool
	}{
		{
			name:      "defaults",
			params:    ListDocumentsParams{},
			wantLimit: defaultPageLimit,
		},
		{
			name: "custom pagination",
			params: ListDocumentsParams{
				Limit:  50,
				Offset: 100,
			},
			wantLimit:  50,
			wantOffset: 100,
		},
		{
			name: "limit too small",
			params: ListDocumentsParams{
				Limit: -1,
			},
			wantErr: true,
		},
		{
			name: "limit too large",
			params: ListDocumentsParams{
				Limit: maxPageLimit + 1,
			},
			wantErr: true,
		},
		{
			name: "negative offset",
			params: ListDocumentsParams{
				Offset: -1,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repositoryCalled := false

			service := NewService(&mockDocumentRepository{
				listFn: func(
					_ context.Context,
					params ListDocumentsParams,
				) ([]Document, error) {
					repositoryCalled = true

					if params.Limit != tt.wantLimit {
						t.Errorf("expected limit %d, got %d", tt.wantLimit, params.Limit)
					}

					if params.Offset != tt.wantOffset {
						t.Errorf("expected offset %d, got %d", tt.wantOffset, params.Offset)
					}

					return []Document{}, nil
				},
			})

			_, err := service.List(context.Background(), tt.params)

			if tt.wantErr {
				if !errors.Is(err, ErrValidation) {
					t.Fatalf("expected ErrValidation, got %v", err)
				}

				if repositoryCalled {
					t.Fatal("repository should not be called for invalid params")
				}

				return
			}

			if err != nil {
				t.Fatalf("list documents: %v", err)
			}

			if !repositoryCalled {
				t.Fatal("expected repository to be called")
			}
		})
	}
}

func TestServiceListByPurchaseID(t *testing.T) {
	service := NewService(&mockDocumentRepository{
		listByPurchaseFn: func(
			_ context.Context,
			purchaseID uint64,
			params ListDocumentsParams,
		) ([]Document, error) {
			if purchaseID != 10 {
				t.Errorf("expected purchase ID 10, got %d", purchaseID)
			}

			if params.Limit != defaultPageLimit {
				t.Errorf("expected default limit %d, got %d", defaultPageLimit, params.Limit)
			}

			return []Document{}, nil
		},
	})

	_, err := service.ListByPurchaseID(
		context.Background(),
		10,
		ListDocumentsParams{},
	)
	if err != nil {
		t.Fatalf("list by purchase: %v", err)
	}
}

func TestServiceListByVehicleID(t *testing.T) {
	service := NewService(&mockDocumentRepository{
		listByVehicleFn: func(
			_ context.Context,
			vehicleID uint64,
			params ListDocumentsParams,
		) ([]Document, error) {
			if vehicleID != 20 {
				t.Errorf("expected vehicle ID 20, got %d", vehicleID)
			}

			if params.Limit != defaultPageLimit {
				t.Errorf("expected default limit %d, got %d", defaultPageLimit, params.Limit)
			}

			return []Document{}, nil
		},
	})

	_, err := service.ListByVehicleID(
		context.Background(),
		20,
		ListDocumentsParams{},
	)
	if err != nil {
		t.Fatalf("list by vehicle: %v", err)
	}
}

func TestServiceListByInvalidEntityID(t *testing.T) {
	tests := []struct {
		name string
		call func(*Service) error
	}{
		{
			name: "purchase ID zero",
			call: func(service *Service) error {
				_, err := service.ListByPurchaseID(
					context.Background(),
					0,
					ListDocumentsParams{},
				)
				return err
			},
		},
		{
			name: "vehicle ID zero",
			call: func(service *Service) error {
				_, err := service.ListByVehicleID(
					context.Background(),
					0,
					ListDocumentsParams{},
				)
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := NewService(&mockDocumentRepository{})

			err := tt.call(service)
			if !errors.Is(err, ErrValidation) {
				t.Fatalf("expected ErrValidation, got %v", err)
			}
		})
	}
}

func TestNormalizeMIMEType(t *testing.T) {
	tests := []struct {
		input    string
		expected string
		wantErr  bool
	}{
		{
			input:    "Application/PDF",
			expected: "application/pdf",
		},
		{
			input:    "text/plain; charset=utf-8",
			expected: "text/plain",
		},
		{
			input:   "invalid",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			value, err := normalizeMIMEType(stringPointer(tt.input))

			if tt.wantErr {
				if !errors.Is(err, ErrValidation) {
					t.Fatalf("expected ErrValidation, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("normalize MIME type: %v", err)
			}

			if value == nil || *value != tt.expected {
				t.Fatalf("expected %q, got %v", tt.expected, value)
			}
		})
	}
}

func TestParseOptionalDate(t *testing.T) {
	tests := []struct {
		input   string
		wantErr bool
	}{
		{input: "2026-11-26"},
		{input: "2024-02-29"},
		{input: "2026-02-30", wantErr: true},
		{input: "2026-1-1", wantErr: true},
		{input: "invalid", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			value, err := parseOptionalDate("date", stringPointer(tt.input))

			if tt.wantErr {
				if !errors.Is(err, ErrValidation) {
					t.Fatalf("expected ErrValidation, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("parse date: %v", err)
			}

			if value == nil {
				t.Fatal("expected parsed date")
			}

			if value.Format("2006-01-02") != tt.input {
				t.Errorf("expected %s, got %s", tt.input, value.Format("2006-01-02"))
			}
		})
	}
}

func TestValidateAssociationIDs(t *testing.T) {
	tests := []struct {
		name  string
		ids   []uint64
		valid bool
	}{
		{
			name:  "empty",
			ids:   nil,
			valid: true,
		},
		{
			name:  "unique positive IDs",
			ids:   []uint64{1, 2, 3},
			valid: true,
		},
		{
			name:  "zero",
			ids:   []uint64{0},
			valid: false,
		},
		{
			name:  "duplicate",
			ids:   []uint64{1, 1},
			valid: false,
		},
		{
			name: "maximum allowed",
			ids: func() []uint64 {
				ids := make([]uint64, maxAssociations)
				for i := range ids {
					ids[i] = uint64(i + 1)
				}
				return ids
			}(),
			valid: true,
		},
		{
			name: "exceeds maximum",
			ids: func() []uint64 {
				ids := make([]uint64, maxAssociations+1)
				for i := range ids {
					ids[i] = uint64(i + 1)
				}
				return ids
			}(),
			valid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateAssociationIDs("ids", tt.ids)

			if tt.valid && err != nil {
				t.Fatalf("expected valid IDs, got %v", err)
			}

			if !tt.valid && !errors.Is(err, ErrValidation) {
				t.Fatalf("expected ErrValidation, got %v", err)
			}
		})
	}
}

func TestServiceCreateCopiesAssociationSlices(t *testing.T) {
	input := validCreateDocumentInput()

	service := NewService(&mockDocumentRepository{
		createFn: func(_ context.Context, document Document) (Document, error) {
			return document, nil
		},
	})

	document, err := service.Create(context.Background(), input)
	if err != nil {
		t.Fatalf("create document: %v", err)
	}

	input.PurchaseIDs[0] = 999
	input.VehicleIDs[0] = 999

	if document.PurchaseIDs[0] != 1 {
		t.Errorf("purchase IDs should be copied, got %v", document.PurchaseIDs)
	}

	if document.VehicleIDs[0] != 2 {
		t.Errorf("vehicle IDs should be copied, got %v", document.VehicleIDs)
	}
}

func TestServiceListRepositoryError(t *testing.T) {
	repositoryErr := errors.New("query failed")

	service := NewService(&mockDocumentRepository{
		listFn: func(
			_ context.Context,
			_ ListDocumentsParams,
		) ([]Document, error) {
			return nil, repositoryErr
		},
	})

	_, err := service.List(context.Background(), ListDocumentsParams{})
	if !errors.Is(err, repositoryErr) {
		t.Fatalf("expected repository error, got %v", err)
	}
}
