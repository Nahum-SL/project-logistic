package documents

import (
	"errors"
	"net/http"

	"project-logistic/backend/internal/platform/httpx"
)

const (
	messageStorageUnavailable = "file storage is not available"
	messageFileNotUploaded    = "file has not been uploaded"
	messageFileMismatch       = "uploaded file does not match the declared metadata"
)

// requestUpload issues a presigned upload for a new file. Nothing is stored
// by this call: the document is created later, referencing the returned key.
func (h *HTTPHandler) requestUpload(w http.ResponseWriter, r *http.Request) {
	if !httpx.IsJSONContentType(r.Header.Get("Content-Type")) {
		httpx.WriteError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}

	var input UploadRequestInput

	if err := httpx.DecodeJSON(w, r, &input); err != nil {
		var maxBytesError *http.MaxBytesError

		if errors.As(err, &maxBytesError) {
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}

		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}

	ticket, err := h.service.RequestUpload(r.Context(), input)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrStorageUnavailable):
			httpx.WriteError(w, http.StatusServiceUnavailable, messageStorageUnavailable)
		default:
			h.internalError(w, "request document upload", err)
		}

		return
	}

	noStore(w)
	httpx.WriteJSON(w, http.StatusCreated, ticket)
}

// download returns a short-lived presigned URL for the document's file.
func (h *HTTPHandler) download(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.ParsePathID(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid document ID")
		return
	}

	ticket, err := h.service.DownloadURL(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrNotFound):
			httpx.WriteError(w, http.StatusNotFound, "document not found")
		case errors.Is(err, ErrNoFile):
			httpx.WriteError(w, http.StatusNotFound, "document has no file")
		case errors.Is(err, ErrStorageUnavailable):
			httpx.WriteError(w, http.StatusServiceUnavailable, messageStorageUnavailable)
		default:
			h.internalError(w, "get document download URL", err)
		}

		return
	}

	noStore(w)
	httpx.WriteJSON(w, http.StatusOK, ticket)
}

// noStore keeps presigned URLs, which act as temporary credentials, out of
// browser and proxy caches.
func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
}
