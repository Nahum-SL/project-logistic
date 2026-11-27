package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

type mockDBPinger struct {
	err error
}

func (m mockDBPinger) PingContext(context.Context) error {
	return m.err
}

func TestHealthLive(t *testing.T) {
	handler := NewHandler(
		mockDBPinger{err: errors.New("database unavailable")},
		slog.New(slog.DiscardHandler),
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		http.NotFoundHandler(),
	)

	req := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if got := rec.Body.String(); got != "{\"status\":\"ok\"}\n" {
		t.Fatalf("unexpected response body: %s", got)
	}
}

func TestHealthReady(t *testing.T) {
	tests := []struct {
		name           string
		dbError        error
		expectedStatus int
		expectedBody   string
	}{
		{
			name:           "database available",
			expectedStatus: http.StatusOK,
			expectedBody:   "{\"status\":\"ok\"}\n",
		},
		{
			name:           "database unavailable",
			dbError:        errors.New("connection refused"),
			expectedStatus: http.StatusServiceUnavailable,
			expectedBody:   "{\"status\":\"unavailable\"}\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewHandler(
				mockDBPinger{err: tt.dbError},
				slog.New(slog.DiscardHandler),
				http.NotFoundHandler(),
				http.NotFoundHandler(),
				http.NotFoundHandler(),
				http.NotFoundHandler(),
			)

			req := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Fatalf(
					"expected status %d, got %d",
					tt.expectedStatus,
					rec.Code,
				)
			}

			if got := rec.Body.String(); got != tt.expectedBody {
				t.Fatalf(
					"expected body %q, got %q",
					tt.expectedBody,
					got,
				)
			}
		})
	}
}

func TestHealthReadyRejectsUnsupportedMethod(t *testing.T) {
	handler := NewHandler(
		mockDBPinger{},
		slog.New(slog.DiscardHandler),
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		http.NotFoundHandler(),
	)

	req := httptest.NewRequest(http.MethodPost, "/health/ready", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusMethodNotAllowed,
			rec.Code,
		)
	}
}

func TestVehicleRoutesAreMounted(t *testing.T) {
	vehicleHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	handler := NewHandler(
		mockDBPinger{},
		slog.New(slog.DiscardHandler),
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		vehicleHandler,
		http.NotFoundHandler(),
	)

	tests := []struct {
		name string
		path string
	}{
		{
			name: "vehicle collection",
			path: "/api/v1/vehicles",
		},
		{
			name: "vehicle resource",
			path: "/api/v1/vehicles/1",
		},
		{
			name: "purchase item vehicles",
			path: "/api/v1/purchase-items/1/vehicles",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusNoContent {
				t.Fatalf(
					"expected status %d, got %d",
					http.StatusNoContent,
					rec.Code,
				)
			}
		})
	}
}

func TestBusinessRoutesAreDispatchedToTheirOwnHandlers(t *testing.T) {
	supplierHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})

	purchaseHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})

	vehicleHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	documentHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	handler := NewHandler(
		mockDBPinger{},
		slog.New(slog.DiscardHandler),
		supplierHandler,
		purchaseHandler,
		vehicleHandler,
		documentHandler,
	)

	tests := []struct {
		name           string
		path           string
		expectedStatus int
	}{
		{
			name:           "supplier collection",
			path:           "/api/v1/suppliers",
			expectedStatus: http.StatusCreated,
		},
		{
			name:           "supplier resource",
			path:           "/api/v1/suppliers/1",
			expectedStatus: http.StatusCreated,
		},
		{
			name:           "purchase collection",
			path:           "/api/v1/purchases",
			expectedStatus: http.StatusAccepted,
		},
		{
			name:           "purchase resource",
			path:           "/api/v1/purchases/1",
			expectedStatus: http.StatusAccepted,
		},
		{
			name:           "vehicle collection",
			path:           "/api/v1/vehicles",
			expectedStatus: http.StatusNoContent,
		},
		{
			name:           "vehicle resource",
			path:           "/api/v1/vehicles/1",
			expectedStatus: http.StatusNoContent,
		},
		{
			name:           "purchase item vehicles",
			path:           "/api/v1/purchase-items/1/vehicles",
			expectedStatus: http.StatusNoContent,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Fatalf(
					"expected status %d, got %d",
					tt.expectedStatus,
					rec.Code,
				)
			}
		})
	}
}
