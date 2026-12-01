package documents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"project-logistic/backend/internal/platform/httpx"
)

const validCreateBody = `{
	"document_type": "Invoice",
	"title": "Purchase invoice",
	"purchase_ids": [1],
	"vehicle_ids": [2]
}`

func newHandlerTest(t *testing.T, repository DocumentRepository) (http.Handler, *bytes.Buffer) {
	t.Helper()

	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))

	return NewHTTPHandler(NewService(repository), logger), logs
}

// unexpectedCallsRepository fails the test if any repository method runs.
// Used when the handler or service must reject the request beforehand.
func unexpectedCallsRepository(t *testing.T) *mockDocumentRepository {
	t.Helper()

	return &mockDocumentRepository{
		createFn: func(context.Context, Document) (Document, error) {
			t.Error("unexpected repository call: Create")
			return Document{}, nil
		},
		getByIDFn: func(context.Context, uint64) (Document, error) {
			t.Error("unexpected repository call: GetByID")
			return Document{}, nil
		},
		listFn: func(context.Context, ListDocumentsParams) ([]Document, error) {
			t.Error("unexpected repository call: List")
			return nil, nil
		},
		listByPurchaseFn: func(context.Context, uint64, ListDocumentsParams) ([]Document, error) {
			t.Error("unexpected repository call: ListByPurchaseID")
			return nil, nil
		},
		listByVehicleFn: func(context.Context, uint64, ListDocumentsParams) ([]Document, error) {
			t.Error("unexpected repository call: ListByVehicleID")
			return nil, nil
		},
	}
}

func serve(handler http.Handler, request *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	return recorder
}

func jsonRequest(method, target, body string) *http.Request {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")

	return request
}

func errorMessage(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()

	var response httpx.ErrorResponse

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode error response %q: %v", recorder.Body.String(), err)
	}

	return response.Error
}

func assertStatus(t *testing.T, recorder *httptest.ResponseRecorder, want int) {
	t.Helper()

	if recorder.Code != want {
		t.Fatalf(
			"expected status %d, got %d (body: %s)",
			want,
			recorder.Code,
			strings.TrimSpace(recorder.Body.String()),
		)
	}
}

func TestHandlerCreate(t *testing.T) {
	var received Document

	handler, _ := newHandlerTest(t, &mockDocumentRepository{
		createFn: func(_ context.Context, document Document) (Document, error) {
			received = document
			document.ID = 7

			return document, nil
		},
	})

	recorder := serve(handler, jsonRequest(http.MethodPost, "/api/v1/documents", validCreateBody))

	assertStatus(t, recorder, http.StatusCreated)

	if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("unexpected Content-Type: %q", got)
	}

	var response Document

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.ID != 7 || response.DocumentType != "Invoice" {
		t.Errorf("unexpected response: %+v", response)
	}

	if len(received.PurchaseIDs) != 1 || received.PurchaseIDs[0] != 1 ||
		len(received.VehicleIDs) != 1 || received.VehicleIDs[0] != 2 {
		t.Errorf("service received unexpected associations: %+v", received)
	}
}

func TestHandlerCreateAcceptsJSONContentTypeWithCharset(t *testing.T) {
	handler, _ := newHandlerTest(t, &mockDocumentRepository{})

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/documents",
		strings.NewReader(validCreateBody),
	)
	request.Header.Set("Content-Type", "Application/JSON; charset=utf-8")

	assertStatus(t, serve(handler, request), http.StatusCreated)
}

func TestHandlerCreateRejectsUnsupportedContentType(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
	}{
		{name: "missing", contentType: ""},
		{name: "text plain", contentType: "text/plain"},
		{name: "form encoded", contentType: "application/x-www-form-urlencoded"},
		{name: "malformed", contentType: "application/json;;;"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, _ := newHandlerTest(t, unexpectedCallsRepository(t))

			request := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/documents",
				strings.NewReader(validCreateBody),
			)

			if tt.contentType != "" {
				request.Header.Set("Content-Type", tt.contentType)
			}

			recorder := serve(handler, request)

			assertStatus(t, recorder, http.StatusUnsupportedMediaType)
		})
	}
}

func TestHandlerCreateRejectsInvalidBody(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "empty body", body: ""},
		{name: "malformed JSON", body: `{"title":`},
		{name: "unknown field", body: `{"document_type":"Invoice","title":"x","purchase_ids":[1],"unexpected":true}`},
		{name: "multiple JSON values", body: validCreateBody + validCreateBody},
		{name: "trailing garbage", body: validCreateBody + `garbage`},
		{name: "wrong field type", body: `{"document_type":"Invoice","title":123,"purchase_ids":[1]}`},
		{name: "negative file size", body: `{"document_type":"Invoice","title":"x","purchase_ids":[1],"file_size_bytes":-1}`},
		{name: "negative association ID", body: `{"document_type":"Invoice","title":"x","purchase_ids":[-1]}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, _ := newHandlerTest(t, unexpectedCallsRepository(t))

			recorder := serve(handler, jsonRequest(http.MethodPost, "/api/v1/documents", tt.body))

			assertStatus(t, recorder, http.StatusBadRequest)

			if got := errorMessage(t, recorder); got != "invalid JSON request body" {
				t.Errorf("unexpected error message: %q", got)
			}
		})
	}
}

func TestHandlerCreateRejectsOversizedBody(t *testing.T) {
	handler, _ := newHandlerTest(t, unexpectedCallsRepository(t))

	body := fmt.Sprintf(
		`{"document_type":"Invoice","title":%q,"purchase_ids":[1]}`,
		strings.Repeat("a", httpx.MaxRequestBodyBytes),
	)

	recorder := serve(handler, jsonRequest(http.MethodPost, "/api/v1/documents", body))

	assertStatus(t, recorder, http.StatusRequestEntityTooLarge)

	if got := errorMessage(t, recorder); got != "request body too large" {
		t.Errorf("unexpected error message: %q", got)
	}
}

func TestHandlerCreateValidationError(t *testing.T) {
	handler, _ := newHandlerTest(t, unexpectedCallsRepository(t))

	body := `{"document_type":"Invoice","title":"   ","purchase_ids":[1]}`

	recorder := serve(handler, jsonRequest(http.MethodPost, "/api/v1/documents", body))

	assertStatus(t, recorder, http.StatusBadRequest)

	if got := errorMessage(t, recorder); !strings.Contains(got, "title is required") {
		t.Errorf("unexpected error message: %q", got)
	}
}

func TestHandlerCreateDomainErrors(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantMessage string
	}{
		{
			name:        "storage key in use",
			err:         ErrStorageKeyInUse,
			wantStatus:  http.StatusConflict,
			wantMessage: "storage key is already linked to a document",
		},
		{
			name:        "purchase not found",
			err:         ErrPurchaseNotFound,
			wantStatus:  http.StatusUnprocessableEntity,
			wantMessage: "purchase not found",
		},
		{
			name:        "vehicle not found",
			err:         ErrVehicleNotFound,
			wantStatus:  http.StatusUnprocessableEntity,
			wantMessage: "vehicle not found",
		},
		{
			name:        "wrapped purchase not found hides driver details",
			err:         fmt.Errorf("%w: Error 1452: constraint fails", ErrPurchaseNotFound),
			wantStatus:  http.StatusUnprocessableEntity,
			wantMessage: "purchase not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, _ := newHandlerTest(t, &mockDocumentRepository{
				createFn: func(context.Context, Document) (Document, error) {
					return Document{}, tt.err
				},
			})

			recorder := serve(handler, jsonRequest(http.MethodPost, "/api/v1/documents", validCreateBody))

			assertStatus(t, recorder, tt.wantStatus)

			if got := errorMessage(t, recorder); got != tt.wantMessage {
				t.Errorf("expected message %q, got %q", tt.wantMessage, got)
			}
		})
	}
}

func TestHandlerDoesNotExposeInternalErrors(t *testing.T) {
	const secret = "sensitive database detail"

	tests := []struct {
		name    string
		request func() *http.Request
	}{
		{
			name: "create",
			request: func() *http.Request {
				return jsonRequest(http.MethodPost, "/api/v1/documents", validCreateBody)
			},
		},
		{
			name: "get by ID",
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "/api/v1/documents/1", nil)
			},
		},
		{
			name: "list",
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "/api/v1/documents", nil)
			},
		},
		{
			name: "list by purchase",
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "/api/v1/purchases/1/documents", nil)
			},
		},
		{
			name: "list by vehicle",
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "/api/v1/vehicles/1/documents", nil)
			},
		},
	}

	failure := errors.New(secret)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, logs := newHandlerTest(t, &mockDocumentRepository{
				createFn: func(context.Context, Document) (Document, error) {
					return Document{}, failure
				},
				getByIDFn: func(context.Context, uint64) (Document, error) {
					return Document{}, failure
				},
				listFn: func(context.Context, ListDocumentsParams) ([]Document, error) {
					return nil, failure
				},
				listByPurchaseFn: func(context.Context, uint64, ListDocumentsParams) ([]Document, error) {
					return nil, failure
				},
				listByVehicleFn: func(context.Context, uint64, ListDocumentsParams) ([]Document, error) {
					return nil, failure
				},
			})

			recorder := serve(handler, tt.request())

			assertStatus(t, recorder, http.StatusInternalServerError)

			if got := errorMessage(t, recorder); got != "internal server error" {
				t.Errorf("unexpected public message: %q", got)
			}

			if strings.Contains(recorder.Body.String(), secret) {
				t.Error("internal error details leaked into the response")
			}

			if !strings.Contains(logs.String(), secret) {
				t.Error("internal error must be logged with its details")
			}
		})
	}
}

func TestHandlerGetByID(t *testing.T) {
	handler, _ := newHandlerTest(t, &mockDocumentRepository{
		getByIDFn: func(_ context.Context, id uint64) (Document, error) {
			if id != 42 {
				t.Errorf("expected ID 42, got %d", id)
			}

			return Document{
				ID:          id,
				Title:       "Invoice",
				PurchaseIDs: []uint64{1},
				VehicleIDs:  []uint64{},
			}, nil
		},
	})

	recorder := serve(handler, httptest.NewRequest(http.MethodGet, "/api/v1/documents/42", nil))

	assertStatus(t, recorder, http.StatusOK)

	var response Document

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.ID != 42 {
		t.Errorf("expected ID 42, got %d", response.ID)
	}

	// Empty associations must serialize as [] and not as null.
	if !strings.Contains(recorder.Body.String(), `"vehicle_ids":[]`) {
		t.Errorf("expected empty vehicle_ids array, got %s", recorder.Body.String())
	}
}

func TestHandlerGetByIDInvalidID(t *testing.T) {
	for _, id := range []string{"abc", "0", "-1", "1.5", "18446744073709551616"} {
		t.Run(id, func(t *testing.T) {
			handler, _ := newHandlerTest(t, unexpectedCallsRepository(t))

			recorder := serve(handler, httptest.NewRequest(
				http.MethodGet,
				"/api/v1/documents/"+id,
				nil,
			))

			assertStatus(t, recorder, http.StatusBadRequest)

			if got := errorMessage(t, recorder); got != "invalid document ID" {
				t.Errorf("unexpected error message: %q", got)
			}
		})
	}
}

func TestHandlerGetByIDNotFound(t *testing.T) {
	handler, _ := newHandlerTest(t, &mockDocumentRepository{})

	recorder := serve(handler, httptest.NewRequest(http.MethodGet, "/api/v1/documents/999", nil))

	assertStatus(t, recorder, http.StatusNotFound)

	if got := errorMessage(t, recorder); got != "document not found" {
		t.Errorf("unexpected error message: %q", got)
	}
}

func TestHandlerListPagination(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		wantLimit  int
		wantOffset int
	}{
		{name: "defaults", query: "", wantLimit: defaultPageLimit, wantOffset: 0},
		{name: "custom", query: "?limit=50&offset=100", wantLimit: 50, wantOffset: 100},
		{name: "maximum limit", query: "?limit=100", wantLimit: 100, wantOffset: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			handler, _ := newHandlerTest(t, &mockDocumentRepository{
				listFn: func(_ context.Context, params ListDocumentsParams) ([]Document, error) {
					called = true

					if params.Limit != tt.wantLimit || params.Offset != tt.wantOffset {
						t.Errorf("unexpected params: %+v", params)
					}

					return []Document{}, nil
				},
			})

			recorder := serve(handler, httptest.NewRequest(
				http.MethodGet,
				"/api/v1/documents"+tt.query,
				nil,
			))

			assertStatus(t, recorder, http.StatusOK)

			if !called {
				t.Error("expected repository to be called")
			}

			if got := strings.TrimSpace(recorder.Body.String()); got != "[]" {
				t.Errorf("expected an empty JSON array, got %q", got)
			}
		})
	}
}

func TestHandlerListInvalidQuery(t *testing.T) {
	queries := []string{
		"?limit=abc",
		"?limit=1&limit=2",
		"?offset=1&offset=2",
		"?offset=abc",
		"?limit=",
		"?limit=0.5",
		"?limit=-1",
		"?limit=101",
		"?offset=-1",
	}

	targets := []string{
		"/api/v1/documents",
		"/api/v1/purchases/1/documents",
		"/api/v1/vehicles/1/documents",
	}

	for _, target := range targets {
		for _, query := range queries {
			t.Run(target+query, func(t *testing.T) {
				handler, _ := newHandlerTest(t, unexpectedCallsRepository(t))

				recorder := serve(handler, httptest.NewRequest(
					http.MethodGet,
					target+query,
					nil,
				))

				assertStatus(t, recorder, http.StatusBadRequest)
			})
		}
	}
}

func TestHandlerListByParent(t *testing.T) {
	tests := []struct {
		name        string
		pathPrefix  string
		invalidID   string
		notFoundErr error
		notFoundMsg string
		repository  func(call func(id uint64, params ListDocumentsParams), err error) *mockDocumentRepository
	}{
		{
			name:        "purchase",
			pathPrefix:  "/api/v1/purchases/",
			invalidID:   "invalid purchase ID",
			notFoundErr: ErrPurchaseNotFound,
			notFoundMsg: "purchase not found",
			repository: func(call func(uint64, ListDocumentsParams), err error) *mockDocumentRepository {
				return &mockDocumentRepository{
					listByPurchaseFn: func(_ context.Context, id uint64, params ListDocumentsParams) ([]Document, error) {
						call(id, params)
						return []Document{{ID: 1}}, err
					},
				}
			},
		},
		{
			name:        "vehicle",
			pathPrefix:  "/api/v1/vehicles/",
			invalidID:   "invalid vehicle ID",
			notFoundErr: ErrVehicleNotFound,
			notFoundMsg: "vehicle not found",
			repository: func(call func(uint64, ListDocumentsParams), err error) *mockDocumentRepository {
				return &mockDocumentRepository{
					listByVehicleFn: func(_ context.Context, id uint64, params ListDocumentsParams) ([]Document, error) {
						call(id, params)
						return []Document{{ID: 1}}, err
					},
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name+" success", func(t *testing.T) {
			var gotID uint64
			var gotParams ListDocumentsParams

			handler, _ := newHandlerTest(t, tt.repository(
				func(id uint64, params ListDocumentsParams) {
					gotID, gotParams = id, params
				},
				nil,
			))

			recorder := serve(handler, httptest.NewRequest(
				http.MethodGet,
				tt.pathPrefix+"10/documents?limit=5&offset=10",
				nil,
			))

			assertStatus(t, recorder, http.StatusOK)

			if gotID != 10 || gotParams.Limit != 5 || gotParams.Offset != 10 {
				t.Errorf("unexpected repository arguments: id=%d params=%+v", gotID, gotParams)
			}
		})

		t.Run(tt.name+" invalid ID", func(t *testing.T) {
			handler, _ := newHandlerTest(t, unexpectedCallsRepository(t))

			for _, id := range []string{"abc", "0", "-1"} {
				recorder := serve(handler, httptest.NewRequest(
					http.MethodGet,
					tt.pathPrefix+id+"/documents",
					nil,
				))

				assertStatus(t, recorder, http.StatusBadRequest)

				if got := errorMessage(t, recorder); got != tt.invalidID {
					t.Errorf("id %q: unexpected error message %q", id, got)
				}
			}
		})

		t.Run(tt.name+" parent not found", func(t *testing.T) {
			handler, _ := newHandlerTest(t, tt.repository(
				func(uint64, ListDocumentsParams) {},
				fmt.Errorf("%w: driver detail", tt.notFoundErr),
			))

			recorder := serve(handler, httptest.NewRequest(
				http.MethodGet,
				tt.pathPrefix+"999/documents",
				nil,
			))

			assertStatus(t, recorder, http.StatusNotFound)

			if got := errorMessage(t, recorder); got != tt.notFoundMsg {
				t.Errorf("expected message %q, got %q", tt.notFoundMsg, got)
			}
		})
	}
}

func TestHandlerMethodNotAllowed(t *testing.T) {
	tests := []struct {
		method string
		target string
	}{
		{method: http.MethodDelete, target: "/api/v1/documents/1"},
		{method: http.MethodPut, target: "/api/v1/documents/1"},
		{method: http.MethodPost, target: "/api/v1/purchases/1/documents"},
		{method: http.MethodPost, target: "/api/v1/vehicles/1/documents"},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.target, func(t *testing.T) {
			handler, _ := newHandlerTest(t, unexpectedCallsRepository(t))

			recorder := serve(handler, httptest.NewRequest(tt.method, tt.target, nil))

			assertStatus(t, recorder, http.StatusMethodNotAllowed)
		})
	}
}
