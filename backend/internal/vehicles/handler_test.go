package vehicles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"project-logistic/backend/internal/platform/httpx"
)

func newTestVehicleHTTPHandler(repo *mockRepository) http.Handler {
	if repo.createFn == nil {
		repo.createFn = func(context.Context, Vehicle) (Vehicle, error) {
			return Vehicle{}, nil
		}
	}

	if repo.getByIDFn == nil {
		repo.getByIDFn = func(context.Context, uint64) (Vehicle, error) {
			return Vehicle{}, nil
		}
	}

	if repo.listFn == nil {
		repo.listFn = func(context.Context, ListVehiclesParams) ([]Vehicle, error) {
			return []Vehicle{}, nil
		}
	}

	if repo.listByPurchaseItemFn == nil {
		repo.listByPurchaseItemFn = func(
			context.Context,
			uint64,
			ListVehiclesParams,
		) ([]Vehicle, error) {
			return []Vehicle{}, nil
		}
	}

	service := NewService(repo)

	return NewHTTPHandler(
		service,
		slog.New(slog.DiscardHandler),
	)
}

func TestHTTPHandlerCreate(t *testing.T) {
	repo := &mockRepository{
		createFn: func(_ context.Context, vehicle Vehicle) (Vehicle, error) {
			vehicle.ID = 42
			return vehicle, nil
		},
	}

	handler := newTestVehicleHTTPHandler(repo)

	body := `{
		"purchase_item_id": 1,
		"identifier_type": "VIN",
		"vehicle_identifier": "VIN-TEST-001",
		"brand": "Toyota",
		"model": "Hilux",
		"manufacturing_year": 2026,
		"color": "White"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/vehicles",
		strings.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusCreated,
			rec.Code,
			rec.Body.String(),
		)
	}

	var vehicle Vehicle
	if err := json.NewDecoder(rec.Body).Decode(&vehicle); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if vehicle.ID != 42 {
		t.Errorf("expected vehicle ID 42, got %d", vehicle.ID)
	}

	if vehicle.PurchaseItemID != 1 {
		t.Errorf(
			"expected purchase_item_id 1, got %d",
			vehicle.PurchaseItemID,
		)
	}

	if vehicle.Brand == nil || *vehicle.Brand != "Toyota" {
		t.Errorf("unexpected brand: %v", vehicle.Brand)
	}
}

func TestHTTPHandlerCreateRejectsInvalidRequests(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
		expected    int
	}{
		{
			name:        "unsupported content type",
			contentType: "text/plain",
			body:        `{"purchase_item_id":1}`,
			expected:    http.StatusUnsupportedMediaType,
		},
		{
			name:     "missing content type",
			body:     `{"purchase_item_id":1}`,
			expected: http.StatusUnsupportedMediaType,
		},
		{
			name:        "malformed JSON",
			contentType: "application/json",
			body:        `{"purchase_item_id":`,
			expected:    http.StatusBadRequest,
		},
		{
			name:        "unknown field",
			contentType: "application/json",
			body:        `{"purchase_item_id":1,"unexpected":"value"}`,
			expected:    http.StatusBadRequest,
		},
		{
			name:        "multiple JSON values",
			contentType: "application/json",
			body:        `{"purchase_item_id":1} {"purchase_item_id":2}`,
			expected:    http.StatusBadRequest,
		},
		{
			name:        "missing purchase item ID",
			contentType: "application/json",
			body:        `{}`,
			expected:    http.StatusBadRequest,
		},
		{
			name:        "incomplete identifier pair",
			contentType: "application/json",
			body:        `{"purchase_item_id":1,"identifier_type":"VIN"}`,
			expected:    http.StatusBadRequest,
		},
		{
			name:        "body too large",
			contentType: "application/json",
			body: fmt.Sprintf(
				`{"purchase_item_id":1,"brand":"%s"}`,
				strings.Repeat("a", httpx.MaxRequestBodyBytes),
			),
			expected: http.StatusRequestEntityTooLarge,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repositoryCalled := false

			repo := &mockRepository{
				createFn: func(
					_ context.Context,
					vehicle Vehicle,
				) (Vehicle, error) {
					repositoryCalled = true
					return vehicle, nil
				},
			}

			handler := newTestVehicleHTTPHandler(repo)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/vehicles",
				strings.NewReader(tt.body),
			)

			if tt.contentType != "" {
				req.Header.Set("Content-Type", tt.contentType)
			}

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.expected {
				t.Fatalf(
					"expected status %d, got %d: %s",
					tt.expected,
					rec.Code,
					rec.Body.String(),
				)
			}

			if repositoryCalled {
				t.Error("repository must not be called for invalid requests")
			}
		})
	}
}

func TestHTTPHandlerCreateErrors(t *testing.T) {
	tests := []struct {
		name            string
		repoErr         error
		expected        int
		expectedMessage string
	}{
		{
			name:            "purchase item not found",
			repoErr:         ErrPurchaseItemNotFound,
			expected:        http.StatusUnprocessableEntity,
			expectedMessage: "purchase item not found",
		},
		{
			name:            "quantity exceeded",
			repoErr:         ErrQuantityExceeded,
			expected:        http.StatusConflict,
			expectedMessage: "purchase item vehicle quantity exceeded",
		},
		{
			name: "duplicate identifier does not expose database details",
			repoErr: fmt.Errorf(
				"%w: Error 1062 (23000): Duplicate entry 'VIN-TEST-001' for key 'uq_vehicles_identifier'",
				ErrConflict,
			),
			expected:        http.StatusConflict,
			expectedMessage: "vehicle identifier already exists",
		},
		{
			name:     "validation error",
			repoErr:  ErrValidation,
			expected: http.StatusBadRequest,
		},
		{
			name:            "internal error",
			repoErr:         errors.New("database unavailable"),
			expected:        http.StatusInternalServerError,
			expectedMessage: "internal server error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockRepository{
				createFn: func(
					_ context.Context,
					vehicle Vehicle,
				) (Vehicle, error) {
					return Vehicle{}, tt.repoErr
				},
			}

			handler := newTestVehicleHTTPHandler(repo)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/vehicles",
				strings.NewReader(`{"purchase_item_id":1}`),
			)
			req.Header.Set("Content-Type", "application/json")

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.expected {
				t.Fatalf(
					"expected status %d, got %d: %s",
					tt.expected,
					rec.Code,
					rec.Body.String(),
				)
			}

			var response httpx.ErrorResponse
			if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
				t.Fatalf("decode error response: %v", err)
			}

			if tt.expectedMessage != "" &&
				response.Error != tt.expectedMessage {
				t.Errorf(
					"expected error message %q, got %q",
					tt.expectedMessage,
					response.Error,
				)
			}

			if strings.Contains(response.Error, "Error 1062") ||
				strings.Contains(response.Error, "Duplicate entry") ||
				strings.Contains(response.Error, "uq_vehicles_identifier") ||
				strings.Contains(response.Error, "VIN-TEST-001") {
				t.Errorf(
					"database details must not be exposed: %q",
					response.Error,
				)
			}

			if tt.expected == http.StatusInternalServerError &&
				strings.Contains(response.Error, "database unavailable") {
				t.Error("internal error details must not be exposed")
			}
		})
	}
}

func TestHTTPHandlerGetByID(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(
			_ context.Context,
			id uint64,
		) (Vehicle, error) {
			return Vehicle{
				ID:             id,
				PurchaseItemID: 1,
			}, nil
		},
	}

	handler := newTestVehicleHTTPHandler(repo)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/vehicles/42",
		nil,
	)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			rec.Code,
			rec.Body.String(),
		)
	}

	var vehicle Vehicle
	if err := json.NewDecoder(rec.Body).Decode(&vehicle); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if vehicle.ID != 42 {
		t.Errorf("expected ID 42, got %d", vehicle.ID)
	}
}

func TestHTTPHandlerGetByIDErrors(t *testing.T) {
	tests := []struct {
		name            string
		path            string
		repoErr         error
		expected        int
		expectedMessage string
	}{
		{
			name:     "invalid ID",
			path:     "/api/v1/vehicles/abc",
			expected: http.StatusBadRequest,
		},
		{
			name:     "zero ID",
			path:     "/api/v1/vehicles/0",
			expected: http.StatusBadRequest,
		},
		{
			name:            "not found",
			path:            "/api/v1/vehicles/999",
			repoErr:         ErrNotFound,
			expected:        http.StatusNotFound,
			expectedMessage: "vehicle not found",
		},
		{
			name:     "internal error",
			path:     "/api/v1/vehicles/42",
			repoErr:  errors.New("database unavailable"),
			expected: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockRepository{
				getByIDFn: func(
					_ context.Context,
					id uint64,
				) (Vehicle, error) {
					return Vehicle{}, tt.repoErr
				},
			}

			handler := newTestVehicleHTTPHandler(repo)

			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.expected {
				t.Fatalf(
					"expected status %d, got %d: %s",
					tt.expected,
					rec.Code,
					rec.Body.String(),
				)
			}

			if tt.expectedMessage != "" {
				var response httpx.ErrorResponse

				if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
					t.Fatalf("decode error response: %v", err)
				}

				if response.Error != tt.expectedMessage {
					t.Errorf(
						"expected error message %q, got %q",
						tt.expectedMessage,
						response.Error,
					)
				}
			}
		})
	}
}

func TestHTTPHandlerList(t *testing.T) {
	tests := []struct {
		name           string
		target         string
		expectedParams ListVehiclesParams
	}{
		{
			name:   "default pagination",
			target: "/api/v1/vehicles",
			expectedParams: ListVehiclesParams{
				Limit:  20,
				Offset: 0,
			},
		},
		{
			name:   "custom pagination",
			target: "/api/v1/vehicles?limit=10&offset=20",
			expectedParams: ListVehiclesParams{
				Limit:  10,
				Offset: 20,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockRepository{
				listFn: func(
					_ context.Context,
					params ListVehiclesParams,
				) ([]Vehicle, error) {
					if params != tt.expectedParams {
						t.Errorf(
							"expected params %+v, got %+v",
							tt.expectedParams,
							params,
						)
					}

					return []Vehicle{}, nil
				},
			}

			handler := newTestVehicleHTTPHandler(repo)

			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf(
					"expected status %d, got %d: %s",
					http.StatusOK,
					rec.Code,
					rec.Body.String(),
				)
			}

			if rec.Body.String() != "[]\n" {
				t.Errorf("expected empty JSON array, got %q", rec.Body.String())
			}
		})
	}
}

func TestHTTPHandlerListRejectsInvalidQuery(t *testing.T) {
	tests := []struct {
		name     string
		target   string
		expected int
	}{
		{
			name:     "invalid limit",
			target:   "/api/v1/vehicles?limit=abc",
			expected: http.StatusBadRequest,
		},
		{
			name:     "repeated limit",
			target:   "/api/v1/vehicles?limit=10&limit=20",
			expected: http.StatusBadRequest,
		},
		{
			name:     "negative limit",
			target:   "/api/v1/vehicles?limit=-1",
			expected: http.StatusBadRequest,
		},
		{
			name:     "negative offset",
			target:   "/api/v1/vehicles?offset=-1",
			expected: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repositoryCalled := false

			repo := &mockRepository{
				listFn: func(
					_ context.Context,
					_ ListVehiclesParams,
				) ([]Vehicle, error) {
					repositoryCalled = true
					return []Vehicle{}, nil
				},
			}

			handler := newTestVehicleHTTPHandler(repo)

			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.expected {
				t.Fatalf(
					"expected status %d, got %d",
					tt.expected,
					rec.Code,
				)
			}

			if repositoryCalled {
				t.Error("repository must not be called for invalid query parameters")
			}
		})
	}
}

func TestHTTPHandlerListErrors(t *testing.T) {
	repo := &mockRepository{
		listFn: func(
			_ context.Context,
			_ ListVehiclesParams,
		) ([]Vehicle, error) {
			return nil, errors.New("database unavailable")
		},
	}

	handler := newTestVehicleHTTPHandler(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/vehicles", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusInternalServerError,
			rec.Code,
		)
	}
}

func TestHTTPHandlerListByPurchaseItemID(t *testing.T) {
	repo := &mockRepository{
		listByPurchaseItemFn: func(
			_ context.Context,
			purchaseItemID uint64,
			params ListVehiclesParams,
		) ([]Vehicle, error) {
			if purchaseItemID != 15 {
				t.Errorf(
					"expected purchase item ID 15, got %d",
					purchaseItemID,
				)
			}

			expectedParams := ListVehiclesParams{
				PurchaseItemID: 15,
				Limit:          10,
				Offset:         20,
			}

			if params != expectedParams {
				t.Errorf(
					"expected params %+v, got %+v",
					expectedParams,
					params,
				)
			}

			return []Vehicle{}, nil
		},
	}

	handler := newTestVehicleHTTPHandler(repo)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/purchase-items/15/vehicles?limit=10&offset=20",
		nil,
	)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			rec.Code,
			rec.Body.String(),
		)
	}

	if rec.Body.String() != "[]\n" {
		t.Errorf("expected empty JSON array, got %q", rec.Body.String())
	}
}

func TestHTTPHandlerListByPurchaseItemIDErrors(t *testing.T) {
	tests := []struct {
		name            string
		path            string
		repoErr         error
		expected        int
		expectedMessage string
	}{
		{
			name:     "invalid purchase item ID",
			path:     "/api/v1/purchase-items/abc/vehicles",
			expected: http.StatusBadRequest,
		},
		{
			name:     "zero purchase item ID",
			path:     "/api/v1/purchase-items/0/vehicles",
			expected: http.StatusBadRequest,
		},
		{
			name: "purchase item not found",
			path: "/api/v1/purchase-items/999/vehicles",
			repoErr: fmt.Errorf(
				"%w: Error 1452 (23000): Cannot add or update a child row",
				ErrPurchaseItemNotFound,
			),
			expected:        http.StatusNotFound,
			expectedMessage: "purchase item not found",
		},
		{
			name:     "internal error",
			path:     "/api/v1/purchase-items/15/vehicles",
			repoErr:  errors.New("database unavailable"),
			expected: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repositoryCalled := false

			repo := &mockRepository{
				listByPurchaseItemFn: func(
					_ context.Context,
					_ uint64,
					_ ListVehiclesParams,
				) ([]Vehicle, error) {
					repositoryCalled = true
					return nil, tt.repoErr
				},
			}

			handler := newTestVehicleHTTPHandler(repo)

			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.expected {
				t.Fatalf(
					"expected status %d, got %d: %s",
					tt.expected,
					rec.Code,
					rec.Body.String(),
				)
			}

			if tt.expected == http.StatusBadRequest && repositoryCalled {
				t.Error("repository must not be called for invalid path IDs")
			}
		})
	}
}
