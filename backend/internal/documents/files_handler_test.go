package documents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"project-logistic/backend/internal/platform/httpx"
	"project-logistic/backend/internal/platform/objectstore"
)

type filesHandlerFixture struct {
	handler http.Handler
	logs    *bytes.Buffer
}

func newFilesHandler(store ObjectStore, repository DocumentRepository) filesHandlerFixture {
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))

	return filesHandlerFixture{
		handler: NewHTTPHandler(newFilesService(store, repository), logger),
		logs:    logs,
	}
}

func (f filesHandlerFixture) do(method, target, contentType, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}

	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, request)

	return recorder
}

func filesOKStore() *filesFakeStore {
	return &filesFakeStore{
		presignUpload: func(_ context.Context, p objectstore.UploadParams) (objectstore.PresignedRequest, error) {
			return objectstore.PresignedRequest{
				URL: "http://localhost:4566/put", Method: "PUT",
				Headers:   map[string]string{"Content-Type": p.ContentType},
				ExpiresAt: time.Date(2026, time.November, 30, 12, 15, 0, 0, time.UTC),
			}, nil
		},
		presignDownload: func(context.Context, string, string) (objectstore.PresignedRequest, error) {
			return objectstore.PresignedRequest{
				URL:       "http://localhost:4566/get",
				ExpiresAt: time.Date(2026, time.November, 30, 12, 15, 0, 0, time.UTC),
			}, nil
		},
		stat: func(context.Context, string) (objectstore.ObjectInfo, error) {
			return objectstore.ObjectInfo{SizeBytes: 10}, nil
		},
	}
}

const filesValidUploadBody = `{"mime_type":"application/pdf","file_size_bytes":1234,` +
	`"checksum_sha256":"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"}`

func filesErrorMessage(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()

	var body httpx.ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not an error body: %q", recorder.Body.String())
	}

	return body.Error
}

func TestRequestUploadHandlerSuccess(t *testing.T) {
	fixture := newFilesHandler(filesOKStore(), nil)

	recorder := fixture.do(http.MethodPost, "/api/v1/documents/uploads", "application/json", filesValidUploadBody)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", recorder.Header().Get("Cache-Control"))
	}

	var ticket UploadTicket
	if err := json.Unmarshal(recorder.Body.Bytes(), &ticket); err != nil {
		t.Fatalf("invalid body: %v", err)
	}

	if !storageKeyPattern.MatchString(ticket.StorageKey) || ticket.UploadURL != "http://localhost:4566/put" ||
		ticket.Method != "PUT" || ticket.Headers["Content-Type"] != "application/pdf" {
		t.Errorf("unexpected ticket: %+v", ticket)
	}
}

func TestRequestUploadHandlerErrors(t *testing.T) {
	tests := []struct {
		name        string
		store       ObjectStore
		contentType string
		body        string
		wantStatus  int
		wantMessage string
	}{
		{"unsupported content type", filesOKStore(), "text/plain", filesValidUploadBody, http.StatusUnsupportedMediaType, "Content-Type must be application/json"},
		{"missing content type", filesOKStore(), "", filesValidUploadBody, http.StatusUnsupportedMediaType, "Content-Type must be application/json"},
		{"malformed JSON", filesOKStore(), "application/json", `{`, http.StatusBadRequest, "invalid JSON request body"},
		{"unknown field", filesOKStore(), "application/json", `{"storage_key":"x"}`, http.StatusBadRequest, "invalid JSON request body"},
		{"body too large", filesOKStore(), "application/json", `{"mime_type":"` + strings.Repeat("a", httpx.MaxRequestBodyBytes) + `"}`, http.StatusRequestEntityTooLarge, "request body too large"},
		{"validation error", filesOKStore(), "application/json", `{"mime_type":"text/html","file_size_bytes":1,"checksum_sha256":"` + strings.Repeat("a", 64) + `"}`, http.StatusBadRequest, "mime_type is not an allowed file type"},
		{"storage not configured", nil, "application/json", filesValidUploadBody, http.StatusServiceUnavailable, messageStorageUnavailable},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newFilesHandler(test.store, nil)

			recorder := fixture.do(http.MethodPost, "/api/v1/documents/uploads", test.contentType, test.body)

			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", recorder.Code, test.wantStatus, recorder.Body.String())
			}

			if !strings.Contains(filesErrorMessage(t, recorder), test.wantMessage) {
				t.Errorf("message = %q, want it to contain %q", filesErrorMessage(t, recorder), test.wantMessage)
			}
		})
	}
}

func TestRequestUploadHandlerHidesInternalErrors(t *testing.T) {
	store := filesOKStore()
	store.presignUpload = func(context.Context, objectstore.UploadParams) (objectstore.PresignedRequest, error) {
		return objectstore.PresignedRequest{}, errors.New("dial tcp 10.0.0.5:4566: secret-internal-detail")
	}
	fixture := newFilesHandler(store, nil)

	recorder := fixture.do(http.MethodPost, "/api/v1/documents/uploads", "application/json", filesValidUploadBody)

	if recorder.Code != http.StatusInternalServerError || filesErrorMessage(t, recorder) != "internal server error" {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	if strings.Contains(recorder.Body.String(), "secret-internal-detail") {
		t.Error("internal error detail leaked to the client")
	}

	if !strings.Contains(fixture.logs.String(), "secret-internal-detail") {
		t.Error("internal error detail was not logged")
	}
}

func filesDocumentsRepository() *filesFakeRepository {
	return &filesFakeRepository{
		getByIDFn: func(_ context.Context, id uint64) (Document, error) {
			switch id {
			case 5:
				return Document{ID: 5, StorageKey: filesString(filesTestKey), OriginalFilename: filesString("factura.pdf")}, nil
			case 6:
				return Document{ID: 6}, nil
			}

			return Document{}, ErrNotFound
		},
	}
}

func TestDownloadHandler(t *testing.T) {
	tests := []struct {
		name        string
		store       ObjectStore
		target      string
		wantStatus  int
		wantMessage string
	}{
		{"unknown document", filesOKStore(), "/api/v1/documents/7/download", http.StatusNotFound, "document not found"},
		{"document without file", filesOKStore(), "/api/v1/documents/6/download", http.StatusNotFound, "document has no file"},
		{"non numeric ID", filesOKStore(), "/api/v1/documents/abc/download", http.StatusBadRequest, "invalid document ID"},
		{"zero ID", filesOKStore(), "/api/v1/documents/0/download", http.StatusBadRequest, "invalid document ID"},
		{"storage not configured", nil, "/api/v1/documents/5/download", http.StatusServiceUnavailable, messageStorageUnavailable},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newFilesHandler(test.store, filesDocumentsRepository())

			recorder := fixture.do(http.MethodGet, test.target, "", "")

			if recorder.Code != test.wantStatus || filesErrorMessage(t, recorder) != test.wantMessage {
				t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestDownloadHandlerSuccess(t *testing.T) {
	fixture := newFilesHandler(filesOKStore(), filesDocumentsRepository())

	recorder := fixture.do(http.MethodGet, "/api/v1/documents/5/download", "", "")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", recorder.Header().Get("Cache-Control"))
	}

	var ticket DownloadTicket
	if err := json.Unmarshal(recorder.Body.Bytes(), &ticket); err != nil || ticket.DownloadURL != "http://localhost:4566/get" {
		t.Fatalf("ticket = %+v, err = %v", ticket, err)
	}
}

func TestDownloadHandlerHidesInternalErrors(t *testing.T) {
	store := filesOKStore()
	store.presignDownload = func(context.Context, string, string) (objectstore.PresignedRequest, error) {
		return objectstore.PresignedRequest{}, errors.New("secret-internal-detail")
	}
	fixture := newFilesHandler(store, filesDocumentsRepository())

	recorder := fixture.do(http.MethodGet, "/api/v1/documents/5/download", "", "")

	if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "secret-internal-detail") {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestCreateHandlerMapsFileErrors(t *testing.T) {
	body := `{"document_type":"invoice","title":"Invoice","purchase_ids":[1],"storage_key":"` + filesTestKey + `"}`

	tests := []struct {
		name        string
		store       ObjectStore
		statError   error
		wantStatus  int
		wantMessage string
	}{
		{"file not uploaded", filesOKStore(), objectstore.ErrNotFound, http.StatusUnprocessableEntity, messageFileNotUploaded},
		{"storage not configured", nil, nil, http.StatusServiceUnavailable, messageStorageUnavailable},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := test.store
			if fake, ok := store.(*filesFakeStore); ok && test.statError != nil {
				fake.stat = func(context.Context, string) (objectstore.ObjectInfo, error) {
					return objectstore.ObjectInfo{}, test.statError
				}
			}

			fixture := newFilesHandler(store, nil)

			recorder := fixture.do(http.MethodPost, "/api/v1/documents", "application/json", body)

			if recorder.Code != test.wantStatus || filesErrorMessage(t, recorder) != test.wantMessage {
				t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestCreateHandlerReportsAFileMismatch(t *testing.T) {
	store := filesOKStore() // the stored object has 10 bytes
	fixture := newFilesHandler(store, nil)
	body := `{"document_type":"invoice","title":"Invoice","purchase_ids":[1],"file_size_bytes":11,"storage_key":"` + filesTestKey + `"}`

	recorder := fixture.do(http.MethodPost, "/api/v1/documents", "application/json", body)

	if recorder.Code != http.StatusUnprocessableEntity || filesErrorMessage(t, recorder) != messageFileMismatch {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestFileEndpointsRejectUnsupportedMethods(t *testing.T) {
	fixture := newFilesHandler(filesOKStore(), filesDocumentsRepository())

	for _, request := range []struct{ method, target string }{
		{http.MethodPost, "/api/v1/documents/5/download"},
		{http.MethodDelete, "/api/v1/documents/5/download"},
		{http.MethodPut, "/api/v1/documents/uploads"},
	} {
		recorder := fixture.do(request.method, request.target, "application/json", "{}")

		if recorder.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s: status = %d, want 405", request.method, request.target, recorder.Code)
		}
	}
}
