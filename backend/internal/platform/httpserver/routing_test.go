package httpserver

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

type alwaysHealthyDB struct{}

func (alwaysHealthyDB) PingContext(context.Context) error { return nil }

func markerHandler(name string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, name)
	})
}

func TestNewHandlerRoutesDocumentSubresources(t *testing.T) {
	handler := NewHandler(
		alwaysHealthyDB{},
		slog.New(slog.NewJSONHandler(io.Discard, nil)),
		markerHandler("suppliers"),
		markerHandler("purchases"),
		markerHandler("vehicles"),
		markerHandler("documents"),
	)

	tests := []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodPost, "/api/v1/documents", "documents"},
		{http.MethodGet, "/api/v1/documents", "documents"},
		{http.MethodGet, "/api/v1/documents/1", "documents"},
		{http.MethodGet, "/api/v1/purchases/1/documents", "documents"},
		{http.MethodGet, "/api/v1/vehicles/1/documents", "documents"},
		// Any method reaches the documents module so it can answer 405 itself.
		{http.MethodPost, "/api/v1/purchases/1/documents", "documents"},
		// Existing routes must keep going to their own modules.
		{http.MethodGet, "/api/v1/purchases", "purchases"},
		{http.MethodGet, "/api/v1/purchases/1", "purchases"},
		{http.MethodGet, "/api/v1/vehicles", "vehicles"},
		{http.MethodGet, "/api/v1/vehicles/1", "vehicles"},
		{http.MethodGet, "/api/v1/purchase-items/1/vehicles", "vehicles"},
		{http.MethodGet, "/api/v1/suppliers/1", "suppliers"},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			recorder := httptest.NewRecorder()

			handler.ServeHTTP(recorder, httptest.NewRequest(tt.method, tt.path, nil))

			if got := recorder.Body.String(); got != tt.want {
				t.Errorf("expected route to reach %q, reached %q", tt.want, got)
			}
		})
	}
}
