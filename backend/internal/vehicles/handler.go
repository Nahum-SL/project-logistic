package vehicles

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
	mux.HandleFunc("POST /api/v1/vehicles", handler.create)
	mux.HandleFunc("GET /api/v1/vehicles", handler.list)
	mux.HandleFunc("GET /api/v1/vehicles/{id}", handler.getByID)
	mux.HandleFunc(
		"GET /api/v1/purchase-items/{id}/vehicles",
		handler.listByPurchaseItemID,
	)

	return mux
}

func (h *HTTPHandler) create(w http.ResponseWriter, r *http.Request) {
	if !httpx.IsJSONContentType(r.Header.Get("Content-Type")) {
		httpx.WriteError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}

	var input CreateVehicleInput

	if err := httpx.DecodeJSON(w, r, &input); err != nil {
		var maxBytesError *http.MaxBytesError

		if errors.As(err, &maxBytesError) {
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}

		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}

	vehicle, err := h.service.Create(r.Context(), input)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			httpx.WriteError(w, http.StatusBadRequest, err.Error())

		case errors.Is(err, ErrPurchaseItemNotFound):
			httpx.WriteError(w, http.StatusUnprocessableEntity, "purchase item not found")

		case errors.Is(err, ErrQuantityExceeded):
			httpx.WriteError(w, http.StatusConflict, "purchase item vehicle quantity exceeded")

		case errors.Is(err, ErrConflict):
			httpx.WriteError(w, http.StatusConflict, "vehicle identifier already exists")
		default:
			h.internalError(w, "create vehicle", err)
		}
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, vehicle)
}

func (h *HTTPHandler) getByID(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.ParsePathID(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vehicle ID")
		return
	}

	vehicle, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrNotFound):
			httpx.WriteError(w, http.StatusNotFound, "vehicle not found")
		default:
			h.internalError(w, "get vehicle", err)
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, vehicle)
}

func (h *HTTPHandler) list(w http.ResponseWriter, r *http.Request) {
	params, err := parseListParams(r)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	vehicles, err := h.service.List(r.Context(), params)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
		default:
			h.internalError(w, "list vehicles", err)
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, vehicles)
}

func (h *HTTPHandler) listByPurchaseItemID(
	w http.ResponseWriter,
	r *http.Request,
) {
	purchaseItemID, err := httpx.ParsePathID(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid purchase item ID")
		return
	}

	params, err := parseListParams(r)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	vehicles, err := h.service.ListByPurchaseItemID(
		r.Context(),
		purchaseItemID,
		params,
	)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrPurchaseItemNotFound):
			httpx.WriteError(w, http.StatusNotFound, "purchase item not found")
		default:
			h.internalError(w, "list vehicles by purchase item", err)
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, vehicles)
}

func (h *HTTPHandler) internalError(
	w http.ResponseWriter,
	operation string,
	err error,
) {
	h.logger.Error(
		"vehicle request failed",
		"operation", operation,
		"error", err,
	)

	httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
}

func parseListParams(r *http.Request) (ListVehiclesParams, error) {
	query := r.URL.Query()

	limit, err := httpx.ParseQueryInt(query, "limit")
	if err != nil {
		return ListVehiclesParams{}, err
	}

	offset, err := httpx.ParseQueryInt(query, "offset")
	if err != nil {
		return ListVehiclesParams{}, err
	}

	return ListVehiclesParams{
		Limit:  limit,
		Offset: offset,
	}, nil
}
