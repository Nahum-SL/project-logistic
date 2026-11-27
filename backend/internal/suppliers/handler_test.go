package suppliers

import (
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

func newTestHTTPHandler(repo *fakeSupplierRepository) http.Handler {
	service := NewService(repo)
	return NewHTTPHandler(service, slog.New(slog.DiscardHandler))
}

func TestHTTPHandlerCreate(t *testing.T) {
	repo := &fakeSupplierRepository{}
	handler := newTestHTTPHandler(repo)

	body := `{"legal_name":"  ACME Corporation  ","email":"contact@acme.com"}`

	req := httptest.NewRequest(http.MethodPost, "/api/v1/suppliers", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, rec.Code, rec.Body.String())
	}

	var supplier Supplier
	if err := json.NewDecoder(rec.Body).Decode(&supplier); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if supplier.LegalName != "ACME Corporation" {
		t.Errorf("expected normalized legal name, got %q", supplier.LegalName)
	}

	if supplier.Email == nil || *supplier.Email != "contact@acme.com" {
		t.Errorf("unexpected email: %v", supplier.Email)
	}

	if repo.createCalls != 1 {
		t.Errorf("expected one repository call, got %d", repo.createCalls)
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
			body:        `{"legal_name":"ACME"}`,
			expected:    http.StatusUnsupportedMediaType,
		},
		{
			name:        "malformed JSON",
			contentType: "application/json",
			body:        `{"legal_name":`,
			expected:    http.StatusBadRequest,
		},
		{
			name:        "unknown field",
			contentType: "application/json",
			body:        `{"legal_name":"ACME","unexpected":"value"}`,
			expected:    http.StatusBadRequest,
		},
		{
			name:        "multiple JSON values",
			contentType: "application/json",
			body:        `{"legal_name":"ACME"} {"legal_name":"Other"}`,
			expected:    http.StatusBadRequest,
		},
		{
			name:        "empty legal name",
			contentType: "application/json",
			body:        `{"legal_name":"   "}`,
			expected:    http.StatusBadRequest,
		},
		{
			name:        "body too large",
			contentType: "application/json",
			body:        fmt.Sprintf(`{"legal_name":"%s"}`, strings.Repeat("a", httpx.MaxRequestBodyBytes)),
			expected:    http.StatusRequestEntityTooLarge,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeSupplierRepository{}
			handler := newTestHTTPHandler(repo)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/suppliers",
				strings.NewReader(tt.body),
			)
			req.Header.Set("Content-Type", tt.contentType)

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.expected {
				t.Fatalf("expected status %d, got %d: %s", tt.expected, rec.Code, rec.Body.String())
			}

			if repo.createCalls != 0 {
				t.Errorf("expected no repository calls, got %d", repo.createCalls)
			}
		})
	}
}

func TestHTTPHandlerCreateConflict(t *testing.T) {
	repo := &fakeSupplierRepository{
		createErr: ErrConflict,
	}
	handler := newTestHTTPHandler(repo)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/suppliers",
		strings.NewReader(`{"legal_name":"ACME","tax_id":"20123456789"}`),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d", http.StatusConflict, rec.Code)
	}
}

func TestHTTPHandlerGetByID(t *testing.T) {
	repo := &fakeSupplierRepository{
		getResult: Supplier{
			ID:        42,
			LegalName: "ACME Corporation",
			IsActive:  true,
		},
	}
	handler := newTestHTTPHandler(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/suppliers/42", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}

	if repo.getID != 42 {
		t.Errorf("expected repository ID 42, got %d", repo.getID)
	}
}

func TestHTTPHandlerGetByIDErrors(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		repoErr  error
		expected int
	}{
		{
			name:     "invalid ID",
			path:     "/api/v1/suppliers/abc",
			expected: http.StatusBadRequest,
		},
		{
			name:     "zero ID",
			path:     "/api/v1/suppliers/0",
			expected: http.StatusBadRequest,
		},
		{
			name:     "not found",
			path:     "/api/v1/suppliers/999",
			repoErr:  ErrNotFound,
			expected: http.StatusNotFound,
		},
		{
			name:     "internal error",
			path:     "/api/v1/suppliers/42",
			repoErr:  errors.New("database unavailable"),
			expected: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeSupplierRepository{
				getErr: tt.repoErr,
			}
			handler := newTestHTTPHandler(repo)

			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.expected {
				t.Fatalf("expected status %d, got %d: %s", tt.expected, rec.Code, rec.Body.String())
			}

			if tt.expected == http.StatusBadRequest && repo.getCalls != 0 {
				t.Errorf("expected no repository calls, got %d", repo.getCalls)
			}
		})
	}
}

func TestHTTPHandlerList(t *testing.T) {
	tests := []struct {
		name           string
		target         string
		expectedParams ListSuppliersParams
	}{
		{
			name:   "default pagination",
			target: "/api/v1/suppliers",
			expectedParams: ListSuppliersParams{
				Limit:  defaultLimit,
				Offset: 0,
			},
		},
		{
			name:   "custom pagination",
			target: "/api/v1/suppliers?limit=10&offset=20",
			expectedParams: ListSuppliersParams{
				Limit:  10,
				Offset: 20,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeSupplierRepository{
				listResult: []Supplier{},
			}
			handler := newTestHTTPHandler(repo)

			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
			}

			if repo.listParams != tt.expectedParams {
				t.Errorf("expected params %+v, got %+v", tt.expectedParams, repo.listParams)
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
			target:   "/api/v1/suppliers?limit=abc",
			expected: http.StatusBadRequest,
		},
		{
			name:     "repeated limit",
			target:   "/api/v1/suppliers?limit=10&limit=20",
			expected: http.StatusBadRequest,
		},
		{
			name:     "negative limit",
			target:   "/api/v1/suppliers?limit=-1",
			expected: http.StatusBadRequest,
		},
		{
			name:     "negative offset",
			target:   "/api/v1/suppliers?offset=-1",
			expected: http.StatusBadRequest,
		},
		{
			name:     "limit exceeds maximum",
			target:   "/api/v1/suppliers?limit=101",
			expected: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeSupplierRepository{}
			handler := newTestHTTPHandler(repo)

			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.expected {
				t.Fatalf("expected status %d, got %d: %s", tt.expected, rec.Code, rec.Body.String())
			}

			if repo.listCalls != 0 {
				t.Errorf("expected no repository calls, got %d", repo.listCalls)
			}
		})
	}
}
