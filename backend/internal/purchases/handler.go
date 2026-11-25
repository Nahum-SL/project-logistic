package purchases

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

const maxRequestBodyBytes = 1 << 20

type HTTPHandler struct {
	service *Service
	logger  *slog.Logger
}

type errorResponse struct {
	Error string `json:"error"`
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
	mux.HandleFunc("POST /api/v1/purchases", handler.create)
	mux.HandleFunc("GET /api/v1/purchases", handler.list)
	mux.HandleFunc("GET /api/v1/purchases/{id}", handler.getByID)

	return mux
}

func (h *HTTPHandler) create(w http.ResponseWriter, r *http.Request) {
	if !isJSONContentType(r.Header.Get("Content-Type")) {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}

	var input CreatePurchaseInput

	if err := decodeJSON(w, r, &input); err != nil {
		var maxBytesError *http.MaxBytesError

		if errors.As(err, &maxBytesError) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body is too large")
			return
		}

		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}

	purchase, err := h.service.Create(r.Context(), input)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, purchase)
}

func (h *HTTPHandler) getByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if err != nil || id == 0 {
		writeError(w, http.StatusBadRequest, "purchase ID must be a positive integer")
		return
	}

	purchase, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, purchase)
}

func (h *HTTPHandler) list(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	limit, err := parseQueryInt(query, "limit")
	if err != nil {
		writeError(w, http.StatusBadRequest, "limit must be a valid integer")
		return
	}

	offset, err := parseQueryInt(query, "offset")
	if err != nil {
		writeError(w, http.StatusBadRequest, "offset must be a valid integer")
		return
	}

	purchases, err := h.service.List(r.Context(), ListPurchasesParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, purchases)
}

func (h *HTTPHandler) writeServiceError(
	w http.ResponseWriter,
	r *http.Request,
	err error,
) {
	switch {
	case errors.Is(err, ErrValidation):
		writeError(w, http.StatusBadRequest, err.Error())

	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "purchase not found")

	case errors.Is(err, ErrSupplierNotFound):
		writeError(w, http.StatusUnprocessableEntity, "supplier not found")

	default:
		h.logger.ErrorContext(
			r.Context(),
			"purchase request failed",
			"error", err,
		)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("decode request body: %w", err)
	}

	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request body must contain a single JSON value")
		}

		return fmt.Errorf("decode trailing JSON: %w", err)
	}

	return nil
}

func isJSONContentType(value string) bool {
	mediaType, _, err := mime.ParseMediaType(value)
	return err == nil && strings.EqualFold(mediaType, "application/json")
}

func parseQueryInt(query map[string][]string, key string) (int, error) {
	values, exists := query[key]
	if !exists {
		return 0, nil
	}

	if len(values) != 1 {
		return 0, fmt.Errorf("%s must appear only once", key)
	}

	value, err := strconv.Atoi(values[0])
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}

	return value, nil
}

func writeJSON(w http.ResponseWriter, status int, response any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(response); err != nil {
		return
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{
		Error: message,
	})
}
