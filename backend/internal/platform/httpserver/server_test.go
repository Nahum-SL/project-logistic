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
