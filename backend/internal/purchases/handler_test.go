package purchases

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

func newTestPurchaseHTTPHandler(repo *fakePurchaseRepository) http.Handler {
	service := NewService(repo)

	return NewHTTPHandler(
		service,
		slog.New(slog.DiscardHandler),
	)
}

func TestHTTPHandlerCreate(t *testing.T) {
	repo := &fakePurchaseRepository{
		createFn: func(_ context.Context, purchase Purchase) (Purchase, error) {
			purchase.ID = 42
			return purchase, nil
		},
	}

	handler := newTestPurchaseHTTPHandler(repo)

	body := `{
		"supplier_id": 10,
		"currency_code": "USD",
		"exchange_rate": "3.750000",
		"purchase_date": "2026-11-24",
		"items": [
			{
				"description": "Toyota Corolla Cross",
				"quantity": 2,
				"unit_price": "25000"
			}
		]
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/purchases",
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

	var purchase Purchase
	if err := json.NewDecoder(rec.Body).Decode(&purchase); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if purchase.ID != 42 {
		t.Errorf("expected purchase ID 42, got %d", purchase.ID)
	}

	if purchase.SupplierID != 10 {
		t.Errorf("expected supplier ID 10, got %d", purchase.SupplierID)
	}

	if purchase.CurrencyCode != "USD" {
		t.Errorf("expected currency USD, got %q", purchase.CurrencyCode)
	}

	if purchase.ExchangeRate == nil || *purchase.ExchangeRate != "3.750000" {
		t.Errorf("unexpected exchange rate: %v", purchase.ExchangeRate)
	}

	if len(purchase.Items) != 1 {
		t.Fatalf("expected 1 purchase item, got %d", len(purchase.Items))
	}

	if purchase.Items[0].Description != "Toyota Corolla Cross" {
		t.Errorf("unexpected description: %q", purchase.Items[0].Description)
	}

	if purchase.Items[0].UnitPrice != "25000.00" {
		t.Errorf("expected unit price 25000.00, got %q", purchase.Items[0].UnitPrice)
	}

	if !repo.created {
		t.Error("repository.Create() was not called")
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
			body:        `{"supplier_id":1}`,
			expected:    http.StatusUnsupportedMediaType,
		},
		{
			name:     "missing content type",
			body:     `{"supplier_id":1}`,
			expected: http.StatusUnsupportedMediaType,
		},
		{
			name:        "malformed JSON",
			contentType: "application/json",
			body:        `{"supplier_id":`,
			expected:    http.StatusBadRequest,
		},
		{
			name:        "unknown field",
			contentType: "application/json",
			body:        `{"supplier_id":1,"unexpected":"value"}`,
			expected:    http.StatusBadRequest,
		},
		{
			name:        "multiple JSON values",
			contentType: "application/json",
			body:        `{"supplier_id":1} {"supplier_id":2}`,
			expected:    http.StatusBadRequest,
		},
		{
			name:        "invalid trailing JSON",
			contentType: "application/json",
			body:        `{"supplier_id":1} invalid`,
			expected:    http.StatusBadRequest,
		},
		{
			name:        "body too large",
			contentType: "application/json",
			body: fmt.Sprintf(
				`{"supplier_id":1,"items":[],"padding":"%s"}`,
				strings.Repeat("a", httpx.MaxRequestBodyBytes),
			),
			expected: http.StatusRequestEntityTooLarge,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakePurchaseRepository{}
			handler := newTestPurchaseHTTPHandler(repo)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/purchases",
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

			if repo.created {
				t.Error("repository must not be called for invalid HTTP requests")
			}
		})
	}
}

func TestHTTPHandlerCreateValidation(t *testing.T) {
	repo := &fakePurchaseRepository{}
	handler := newTestPurchaseHTTPHandler(repo)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/purchases",
		strings.NewReader(`{}`),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusBadRequest,
			rec.Code,
			rec.Body.String(),
		)
	}

	var response httpx.ErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}

	if !strings.Contains(response.Error, "supplier_id is required") {
		t.Errorf("unexpected validation message: %q", response.Error)
	}

	if repo.created {
		t.Error("repository must not be called after service validation failure")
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
			name:            "supplier not found",
			repoErr:         ErrSupplierNotFound,
			expected:        http.StatusUnprocessableEntity,
			expectedMessage: "supplier not found",
		},
		{
			name:            "validation error",
			repoErr:         fmt.Errorf("%w: invalid currency", ErrValidation),
			expected:        http.StatusBadRequest,
			expectedMessage: "purchase validation failed: invalid currency",
		},
		{
			name:            "purchase not found",
			repoErr:         ErrNotFound,
			expected:        http.StatusNotFound,
			expectedMessage: "purchase not found",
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
			repo := &fakePurchaseRepository{
				createFn: func(_ context.Context, purchase Purchase) (Purchase, error) {
					return Purchase{}, tt.repoErr
				},
			}

			handler := newTestPurchaseHTTPHandler(repo)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/purchases",
				strings.NewReader(`{"supplier_id":1}`),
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

			if response.Error != tt.expectedMessage {
				t.Errorf(
					"expected error message %q, got %q",
					tt.expectedMessage,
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
	repo := &fakePurchaseRepository{
		getByIDFn: func(_ context.Context, id uint64) (Purchase, error) {
			return Purchase{
				ID:           id,
				SupplierID:   10,
				CurrencyCode: "USD",
				Items:        []PurchaseItem{},
			}, nil
		},
	}

	handler := newTestPurchaseHTTPHandler(repo)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/purchases/42",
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

	var purchase Purchase
	if err := json.NewDecoder(rec.Body).Decode(&purchase); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if purchase.ID != 42 {
		t.Errorf("expected ID 42, got %d", purchase.ID)
	}

	if purchase.SupplierID != 10 {
		t.Errorf("expected supplier ID 10, got %d", purchase.SupplierID)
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
			name:            "invalid ID",
			path:            "/api/v1/purchases/abc",
			expected:        http.StatusBadRequest,
			expectedMessage: "purchase ID must be a positive integer",
		},
		{
			name:            "zero ID",
			path:            "/api/v1/purchases/0",
			expected:        http.StatusBadRequest,
			expectedMessage: "purchase ID must be a positive integer",
		},
		{
			name:            "not found",
			path:            "/api/v1/purchases/999",
			repoErr:         ErrNotFound,
			expected:        http.StatusNotFound,
			expectedMessage: "purchase not found",
		},
		{
			name:            "internal error",
			path:            "/api/v1/purchases/42",
			repoErr:         errors.New("database unavailable"),
			expected:        http.StatusInternalServerError,
			expectedMessage: "internal server error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakePurchaseRepository{
				getByIDFn: func(_ context.Context, id uint64) (Purchase, error) {
					return Purchase{}, tt.repoErr
				},
			}

			handler := newTestPurchaseHTTPHandler(repo)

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
		})
	}
}

func TestHTTPHandlerList(t *testing.T) {
	tests := []struct {
		name           string
		target         string
		expectedParams ListPurchasesParams
	}{
		{
			name:   "default pagination",
			target: "/api/v1/purchases",
			expectedParams: ListPurchasesParams{
				Limit:  20,
				Offset: 0,
			},
		},
		{
			name:   "custom pagination",
			target: "/api/v1/purchases?limit=10&offset=20",
			expectedParams: ListPurchasesParams{
				Limit:  10,
				Offset: 20,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakePurchaseRepository{
				listFn: func(
					_ context.Context,
					params ListPurchasesParams,
				) ([]Purchase, error) {
					if params != tt.expectedParams {
						t.Errorf(
							"expected params %+v, got %+v",
							tt.expectedParams,
							params,
						)
					}

					return []Purchase{}, nil
				},
			}

			handler := newTestPurchaseHTTPHandler(repo)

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
		name   string
		target string
	}{
		{
			name:   "invalid limit",
			target: "/api/v1/purchases?limit=abc",
		},
		{
			name:   "invalid offset",
			target: "/api/v1/purchases?offset=abc",
		},
		{
			name:   "duplicate limit",
			target: "/api/v1/purchases?limit=10&limit=20",
		},
		{
			name:   "duplicate offset",
			target: "/api/v1/purchases?offset=10&offset=20",
		},
		{
			name:   "negative limit",
			target: "/api/v1/purchases?limit=-1",
		},
		{
			name:   "negative offset",
			target: "/api/v1/purchases?offset=-1",
		},
		{
			name:   "limit exceeds maximum",
			target: "/api/v1/purchases?limit=101",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakePurchaseRepository{}
			handler := newTestPurchaseHTTPHandler(repo)

			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf(
					"expected status %d, got %d: %s",
					http.StatusBadRequest,
					rec.Code,
					rec.Body.String(),
				)
			}

			if repo.listParams != (ListPurchasesParams{}) {
				t.Errorf(
					"repository must not be called for invalid query parameters, got %+v",
					repo.listParams,
				)
			}
		})
	}
}

func TestHTTPHandlerListErrors(t *testing.T) {
	repo := &fakePurchaseRepository{
		listFn: func(
			_ context.Context,
			_ ListPurchasesParams,
		) ([]Purchase, error) {
			return nil, errors.New("database unavailable")
		},
	}

	handler := newTestPurchaseHTTPHandler(repo)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/purchases",
		nil,
	)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusInternalServerError,
			rec.Code,
			rec.Body.String(),
		)
	}

	var response httpx.ErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}

	if response.Error != "internal server error" {
		t.Errorf("unexpected error response: %q", response.Error)
	}

	if strings.Contains(response.Error, "database unavailable") {
		t.Error("internal error details must not be exposed")
	}
}
