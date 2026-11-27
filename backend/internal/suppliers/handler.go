package suppliers

import (
	"errors"
	"log/slog"
	"net/http"

	"project-logistic/backend/internal/platform/httpx"
)

type HTTPHandler struct {
	service *Service
	logger  *slog.Logger
}

func NewHTTPHandler(service *Service, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}

	handler := &HTTPHandler{
		service: service,
		logger:  logger,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/suppliers", handler.create)
	mux.HandleFunc("GET /api/v1/suppliers", handler.list)
	mux.HandleFunc("GET /api/v1/suppliers/{id}", handler.getByID)

	return mux
}

func (h *HTTPHandler) create(w http.ResponseWriter, r *http.Request) {
	if !httpx.IsJSONContentType(r.Header.Get("Content-Type")) {
		httpx.WriteError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}

	var input CreateSupplierInput

	if err := httpx.DecodeJSON(w, r, &input); err != nil {
		var maxBytesError *http.MaxBytesError

		if errors.As(err, &maxBytesError) {
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "request body is too large")
			return
		}

		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}

	supplier, err := h.service.Create(r.Context(), input)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, supplier)
}

func (h *HTTPHandler) getByID(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.ParsePathID(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "supplier ID must be a positive integer")
		return
	}

	supplier, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, supplier)
}

func (h *HTTPHandler) list(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	limit, err := httpx.ParseQueryInt(query, "limit")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "limit must be a valid integer")
		return
	}

	offset, err := httpx.ParseQueryInt(query, "offset")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "offset must be a valid integer")
		return
	}

	suppliers, err := h.service.List(r.Context(), ListSuppliersParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, suppliers)
}

func (h *HTTPHandler) writeServiceError(
	w http.ResponseWriter,
	r *http.Request,
	err error,
) {
	switch {
	case errors.Is(err, ErrValidation):
		httpx.WriteError(w, http.StatusBadRequest, err.Error())

	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "supplier not found")

	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "supplier already exists")

	default:
		h.logger.ErrorContext(
			r.Context(),
			"supplier request failed",
			"error", err,
		)
		httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}
