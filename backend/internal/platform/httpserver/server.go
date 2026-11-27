package httpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

const (
	readinessTimeout = 3 * time.Second

	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 15 * time.Second
	idleTimeout       = 60 * time.Second
)

type DBPinger interface {
	PingContext(ctx context.Context) error
}

type healthResponse struct {
	Status string `json:"status"`
}

func NewHandler(
	db DBPinger,
	logger *slog.Logger,
	supplierHandler http.Handler,
	purchaseHandler http.Handler,
	vehicleHandler http.Handler,
	documentHandler http.Handler,
) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, healthResponse{
			Status: "ok",
		})
	})

	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
		defer cancel()

		if err := db.PingContext(ctx); err != nil {
			logger.ErrorContext(
				r.Context(),
				"database readiness check failed",
				"error", err,
			)

			writeJSON(w, http.StatusServiceUnavailable, healthResponse{
				Status: "unavailable",
			})
			return
		}

		writeJSON(w, http.StatusOK, healthResponse{
			Status: "ok",
		})
	})

	mux.Handle("/api/v1/suppliers", supplierHandler)
	mux.Handle("/api/v1/suppliers/", supplierHandler)

	mux.Handle("/api/v1/purchases", purchaseHandler)
	mux.Handle("/api/v1/purchases/", purchaseHandler)

	mux.Handle("/api/v1/vehicles", vehicleHandler)
	mux.Handle("/api/v1/vehicles/", vehicleHandler)

	mux.Handle("/api/v1/purchase-items/", vehicleHandler)

	mux.Handle("/api/v1/documents", documentHandler)
	mux.Handle("/api/v1/documents/", documentHandler)

	// Sub-resources owned by the documents module. These patterns are more
	// specific than the "/api/v1/purchases/" and "/api/v1/vehicles/" prefixes
	// above, so ServeMux routes them to the documents handler.
	mux.Handle("/api/v1/purchases/{id}/documents", documentHandler)
	mux.Handle("/api/v1/vehicles/{id}/documents", documentHandler)

	return mux
}

func New(port string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              port,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

func writeJSON(w http.ResponseWriter, status int, response healthResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(response); err != nil {
		// The response may already be partially written.
		// There is no safe recovery at this point.
		return
	}
}
