package documents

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
	handler := &HTTPHandler{
		service: service,
		logger:  logger,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/documents", handler.create)
	mux.HandleFunc("POST /api/v1/documents/uploads", handler.requestUpload)
	mux.HandleFunc("GET /api/v1/documents/{id}/download", handler.download)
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
	if !httpx.IsJSONContentType(r.Header.Get("Content-Type")) {
		httpx.WriteError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}

	var input CreateDocumentInput

	if err := httpx.DecodeJSON(w, r, &input); err != nil {
		var maxBytesError *http.MaxBytesError

		if errors.As(err, &maxBytesError) {
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}

		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}

	document, err := h.service.Create(r.Context(), input)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrPurchaseNotFound):
			httpx.WriteError(w, http.StatusUnprocessableEntity, "purchase not found")
		case errors.Is(err, ErrVehicleNotFound):
			httpx.WriteError(w, http.StatusUnprocessableEntity, "vehicle not found")
		case errors.Is(err, ErrFileNotUploaded):
			httpx.WriteError(w, http.StatusUnprocessableEntity, messageFileNotUploaded)
		case errors.Is(err, ErrFileMismatch):
			httpx.WriteError(w, http.StatusUnprocessableEntity, messageFileMismatch)
		case errors.Is(err, ErrStorageUnavailable):
			httpx.WriteError(w, http.StatusServiceUnavailable, messageStorageUnavailable)
		case errors.Is(err, ErrStorageKeyInUse):
			httpx.WriteError(w, http.StatusConflict, "storage key is already linked to a document")
		default:
			h.internalError(w, "create document", err)
		}
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, document)
}

func (h *HTTPHandler) getByID(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.ParsePathID(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid document ID")
		return
	}

	document, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrNotFound):
			httpx.WriteError(w, http.StatusNotFound, "document not found")
		default:
			h.internalError(w, "get document", err)
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, document)
}

func (h *HTTPHandler) list(w http.ResponseWriter, r *http.Request) {
	params, err := parseListParams(r)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	documents, err := h.service.List(r.Context(), params)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
		default:
			h.internalError(w, "list documents", err)
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, documents)
}

func (h *HTTPHandler) listByPurchaseID(w http.ResponseWriter, r *http.Request) {
	purchaseID, err := httpx.ParsePathID(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid purchase ID")
		return
	}

	params, err := parseListParams(r)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	documents, err := h.service.ListByPurchaseID(r.Context(), purchaseID, params)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrPurchaseNotFound):
			httpx.WriteError(w, http.StatusNotFound, "purchase not found")
		default:
			h.internalError(w, "list documents by purchase", err)
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, documents)
}

func (h *HTTPHandler) listByVehicleID(w http.ResponseWriter, r *http.Request) {
	vehicleID, err := httpx.ParsePathID(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vehicle ID")
		return
	}

	params, err := parseListParams(r)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	documents, err := h.service.ListByVehicleID(r.Context(), vehicleID, params)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrVehicleNotFound):
			httpx.WriteError(w, http.StatusNotFound, "vehicle not found")
		default:
			h.internalError(w, "list documents by vehicle", err)
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, documents)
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

	httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
}

func parseListParams(r *http.Request) (ListDocumentsParams, error) {
	query := r.URL.Query()

	limit, err := httpx.ParseQueryInt(query, "limit")
	if err != nil {
		return ListDocumentsParams{}, err
	}

	offset, err := httpx.ParseQueryInt(query, "offset")
	if err != nil {
		return ListDocumentsParams{}, err
	}

	return ListDocumentsParams{
		Limit:  limit,
		Offset: offset,
	}, nil
}
