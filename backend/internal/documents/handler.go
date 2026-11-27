package documents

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
	handler := &HTTPHandler{
		service: service,
		logger:  logger,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/documents", handler.create)
	mux.HandleFunc("GET /api/v1/documents", handler.list)
	mux.HandleFunc("GET /api/v1/documents/{id}", handler.getByID)
	mux.HandleFunc(
		"GET /api/v1/purchases/{id}/documents",
		handler.listByPurchaseID,
	)
	mux.HandleFunc(
		"GET /api/v1/vehicles/{id}/documents",
		handler.listByVehicleID,
	)

	return mux
}

func (h *HTTPHandler) create(w http.ResponseWriter, r *http.Request) {
	if !isJSONContentType(r.Header.Get("Content-Type")) {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}

	var input CreateDocumentInput

	if err := decodeJSON(w, r, &input); err != nil {
		var maxBytesError *http.MaxBytesError

		if errors.As(err, &maxBytesError) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}

		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}

	document, err := h.service.Create(r.Context(), input)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrPurchaseNotFound):
			writeError(w, http.StatusUnprocessableEntity, "purchase not found")
		case errors.Is(err, ErrVehicleNotFound):
			writeError(w, http.StatusUnprocessableEntity, "vehicle not found")
		default:
			h.internalError(w, "create document", err)
		}
		return
	}

	writeJSON(w, http.StatusCreated, document)
}

func (h *HTTPHandler) getByID(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid document ID")
		return
	}

	document, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrNotFound):
			writeError(w, http.StatusNotFound, "document not found")
		default:
			h.internalError(w, "get document", err)
		}
		return
	}

	writeJSON(w, http.StatusOK, document)
}

func (h *HTTPHandler) list(w http.ResponseWriter, r *http.Request) {
	params, err := parseListParams(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	documents, err := h.service.List(r.Context(), params)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			h.internalError(w, "list documents", err)
		}
		return
	}

	writeJSON(w, http.StatusOK, documents)
}

func (h *HTTPHandler) listByPurchaseID(w http.ResponseWriter, r *http.Request) {
	purchaseID, err := parsePathID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid purchase ID")
		return
	}

	params, err := parseListParams(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	documents, err := h.service.ListByPurchaseID(r.Context(), purchaseID, params)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrPurchaseNotFound):
			writeError(w, http.StatusNotFound, "purchase not found")
		default:
			h.internalError(w, "list documents by purchase", err)
		}
		return
	}

	writeJSON(w, http.StatusOK, documents)
}

func (h *HTTPHandler) listByVehicleID(w http.ResponseWriter, r *http.Request) {
	vehicleID, err := parsePathID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid vehicle ID")
		return
	}

	params, err := parseListParams(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	documents, err := h.service.ListByVehicleID(r.Context(), vehicleID, params)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrVehicleNotFound):
			writeError(w, http.StatusNotFound, "vehicle not found")
		default:
			h.internalError(w, "list documents by vehicle", err)
		}
		return
	}

	writeJSON(w, http.StatusOK, documents)
}

func (h *HTTPHandler) internalError(
	w http.ResponseWriter,
	operation string,
	err error,
) {
	h.logger.Error(
		"document request failed",
		"operation", operation,
		"error", err,
	)

	writeError(w, http.StatusInternalServerError, "internal server error")
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return err
	}

	var extra any

	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("request body must contain only one JSON value")
		}

		return err
	}

	return nil
}

func isJSONContentType(value string) bool {
	mediaType, _, err := mime.ParseMediaType(value)

	return err == nil && strings.EqualFold(mediaType, "application/json")
}

func parsePathID(value string) (uint64, error) {
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil || id == 0 {
		return 0, fmt.Errorf("ID must be a positive integer")
	}

	return id, nil
}

func parseListParams(r *http.Request) (ListDocumentsParams, error) {
	limit, err := parseQueryInt(r, "limit")
	if err != nil {
		return ListDocumentsParams{}, err
	}

	offset, err := parseQueryInt(r, "offset")
	if err != nil {
		return ListDocumentsParams{}, err
	}

	return ListDocumentsParams{
		Limit:  limit,
		Offset: offset,
	}, nil
}

func parseQueryInt(r *http.Request, key string) (int, error) {
	values := r.URL.Query()[key]

	if len(values) == 0 {
		return 0, nil
	}

	if len(values) != 1 {
		return 0, fmt.Errorf("query parameter %q must not be repeated", key)
	}

	value, err := strconv.Atoi(values[0])
	if err != nil {
		return 0, fmt.Errorf("query parameter %q must be an integer", key)
	}

	return value, nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(value); err != nil {
		// The response may already have been partially written.
		// There is no safe HTTP recovery at this point.
		return
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{
		Error: message,
	})
}
