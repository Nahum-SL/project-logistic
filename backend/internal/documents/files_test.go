package documents

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"project-logistic/backend/internal/platform/objectstore"
)

const (
	filesTestKey      = "documents/0b1c2d3e-4f5a-4b6c-8d7e-9f0a1b2c3d4e"
	filesTestChecksum = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

type filesFakeStore struct {
	presignUpload   func(context.Context, objectstore.UploadParams) (objectstore.PresignedRequest, error)
	presignDownload func(context.Context, string, string) (objectstore.PresignedRequest, error)
	stat            func(context.Context, string) (objectstore.ObjectInfo, error)

	statCalls int
}

func (f *filesFakeStore) PresignUpload(ctx context.Context, p objectstore.UploadParams) (objectstore.PresignedRequest, error) {
	return f.presignUpload(ctx, p)
}

func (f *filesFakeStore) PresignDownload(ctx context.Context, key, name string) (objectstore.PresignedRequest, error) {
	return f.presignDownload(ctx, key, name)
}

func (f *filesFakeStore) Stat(ctx context.Context, key string) (objectstore.ObjectInfo, error) {
	f.statCalls++
	return f.stat(ctx, key)
}

// filesFakeRepository is a minimal DocumentRepository for these tests.
type filesFakeRepository struct {
	createFn  func(context.Context, Document) (Document, error)
	getByIDFn func(context.Context, uint64) (Document, error)
}

func (r *filesFakeRepository) Create(ctx context.Context, d Document) (Document, error) {
	if r.createFn != nil {
		return r.createFn(ctx, d)
	}

	return d, nil
}

func (r *filesFakeRepository) GetByID(ctx context.Context, id uint64) (Document, error) {
	if r.getByIDFn != nil {
		return r.getByIDFn(ctx, id)
	}

	return Document{}, ErrNotFound
}

func (r *filesFakeRepository) List(context.Context, ListDocumentsParams) ([]Document, error) {
	return nil, nil
}

func (r *filesFakeRepository) ListByPurchaseID(context.Context, uint64, ListDocumentsParams) ([]Document, error) {
	return nil, nil
}

func (r *filesFakeRepository) ListByVehicleID(context.Context, uint64, ListDocumentsParams) ([]Document, error) {
	return nil, nil
}

func filesString(value string) *string { return &value }

func filesSize(value uint64) *uint64 { return &value }

func newFilesService(store ObjectStore, repository DocumentRepository) *Service {
	if repository == nil {
		repository = &filesFakeRepository{}
	}

	options := []Option{}
	if store != nil {
		options = append(options, WithObjectStore(store))
	}

	return NewService(repository, options...)
}

func filesValidUploadInput() UploadRequestInput {
	return UploadRequestInput{
		MIMEType:       "Application/PDF; charset=binary",
		FileSizeBytes:  1234,
		ChecksumSHA256: strings.ToUpper(filesTestChecksum),
	}
}

func TestRequestUploadReturnsSignedTicketForANewKey(t *testing.T) {
	expires := time.Date(2026, time.November, 30, 12, 15, 0, 0, time.UTC)

	var got objectstore.UploadParams

	store := &filesFakeStore{
		presignUpload: func(_ context.Context, p objectstore.UploadParams) (objectstore.PresignedRequest, error) {
			got = p
			return objectstore.PresignedRequest{
				URL: "http://localhost:4566/signed", Method: "PUT",
				Headers: map[string]string{"Content-Type": p.ContentType}, ExpiresAt: expires,
			}, nil
		},
	}

	ticket, err := newFilesService(store, nil).RequestUpload(context.Background(), filesValidUploadInput())
	if err != nil {
		t.Fatalf("RequestUpload: %v", err)
	}

	if !storageKeyPattern.MatchString(ticket.StorageKey) || got.Key != ticket.StorageKey {
		t.Errorf("key = %q (signed %q), want a generated documents/<uuid> key", ticket.StorageKey, got.Key)
	}

	if got.ContentType != "application/pdf" || got.SizeBytes != 1234 || got.ChecksumSHA256Hex != filesTestChecksum {
		t.Errorf("signed params were not normalized: %+v", got)
	}

	if ticket.UploadURL != "http://localhost:4566/signed" || ticket.Method != "PUT" ||
		ticket.Headers["Content-Type"] != "application/pdf" || !ticket.ExpiresAt.Equal(expires) {
		t.Errorf("unexpected ticket: %+v", ticket)
	}
}

func TestRequestUploadNeverReusesKeys(t *testing.T) {
	store := &filesFakeStore{
		presignUpload: func(context.Context, objectstore.UploadParams) (objectstore.PresignedRequest, error) {
			return objectstore.PresignedRequest{}, nil
		},
	}
	service := newFilesService(store, nil)

	seen := map[string]bool{}

	for range 50 {
		ticket, err := service.RequestUpload(context.Background(), filesValidUploadInput())
		if err != nil {
			t.Fatalf("RequestUpload: %v", err)
		}

		if seen[ticket.StorageKey] {
			t.Fatalf("duplicate key %q", ticket.StorageKey)
		}

		seen[ticket.StorageKey] = true

		if ticket.Headers == nil {
			t.Fatal("headers must be an empty map, not nil")
		}
	}
}

func TestRequestUploadValidation(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*UploadRequestInput)
	}{
		{"missing mime type", func(i *UploadRequestInput) { i.MIMEType = " " }},
		{"malformed mime type", func(i *UploadRequestInput) { i.MIMEType = "pdf" }},
		{"disallowed mime type", func(i *UploadRequestInput) { i.MIMEType = "text/html" }},
		{"executable mime type", func(i *UploadRequestInput) { i.MIMEType = "application/x-msdownload" }},
		{"zero size", func(i *UploadRequestInput) { i.FileSizeBytes = 0 }},
		{"size above the limit", func(i *UploadRequestInput) { i.FileSizeBytes = maxUploadBytes + 1 }},
		{"missing checksum", func(i *UploadRequestInput) { i.ChecksumSHA256 = "" }},
		{"short checksum", func(i *UploadRequestInput) { i.ChecksumSHA256 = "abc" }},
		{"non hexadecimal checksum", func(i *UploadRequestInput) { i.ChecksumSHA256 = strings.Repeat("g", 64) }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &filesFakeStore{}
			input := filesValidUploadInput()
			test.mutate(&input)

			_, err := newFilesService(store, nil).RequestUpload(context.Background(), input)
			if !errors.Is(err, ErrValidation) {
				t.Fatalf("error = %v, want ErrValidation", err)
			}
		})
	}
}

func TestRequestUploadAcceptsTheMaximumSize(t *testing.T) {
	store := &filesFakeStore{
		presignUpload: func(context.Context, objectstore.UploadParams) (objectstore.PresignedRequest, error) {
			return objectstore.PresignedRequest{}, nil
		},
	}
	input := filesValidUploadInput()
	input.FileSizeBytes = maxUploadBytes

	if _, err := newFilesService(store, nil).RequestUpload(context.Background(), input); err != nil {
		t.Fatalf("RequestUpload at the limit: %v", err)
	}
}

func TestRequestUploadWithoutStorage(t *testing.T) {
	_, err := newFilesService(nil, nil).RequestUpload(context.Background(), filesValidUploadInput())
	if !errors.Is(err, ErrStorageUnavailable) {
		t.Fatalf("error = %v, want ErrStorageUnavailable", err)
	}
}

func TestRequestUploadPropagatesStoreFailures(t *testing.T) {
	boom := errors.New("s3 down")
	store := &filesFakeStore{
		presignUpload: func(context.Context, objectstore.UploadParams) (objectstore.PresignedRequest, error) {
			return objectstore.PresignedRequest{}, boom
		},
	}

	_, err := newFilesService(store, nil).RequestUpload(context.Background(), filesValidUploadInput())
	if !errors.Is(err, boom) || errors.Is(err, ErrValidation) {
		t.Fatalf("error = %v, want the store error and not a validation error", err)
	}
}

func filesCreateInput(key *string) CreateDocumentInput {
	return CreateDocumentInput{
		DocumentType: "invoice", Title: "Invoice", PurchaseIDs: []uint64{1}, StorageKey: key,
	}
}

func TestCreateWithoutFileNeverTouchesStorage(t *testing.T) {
	store := &filesFakeStore{}

	if _, err := newFilesService(store, nil).Create(context.Background(), filesCreateInput(nil)); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if store.statCalls != 0 {
		t.Fatalf("Stat called %d times, want 0", store.statCalls)
	}
}

func TestCreateRejectsKeysNotIssuedByTheAPI(t *testing.T) {
	for _, key := range []string{
		"invoices/a.pdf",
		"../documents/" + filesTestKey,
		"documents/not-a-uuid",
		filesTestKey + "/extra",
		strings.ToUpper(filesTestKey),
		"documents/0b1c2d3e-4f5a-1b6c-8d7e-9f0a1b2c3d4e", // not a v4 UUID
	} {
		store := &filesFakeStore{}

		_, err := newFilesService(store, nil).Create(context.Background(), filesCreateInput(filesString(key)))
		if !errors.Is(err, ErrValidation) {
			t.Errorf("key %q: error = %v, want ErrValidation", key, err)
		}

		if store.statCalls != 0 {
			t.Errorf("key %q: storage was queried for an invalid key", key)
		}
	}
}

func TestCreateWithKeyWithoutStorage(t *testing.T) {
	_, err := newFilesService(nil, nil).Create(context.Background(), filesCreateInput(filesString(filesTestKey)))
	if !errors.Is(err, ErrStorageUnavailable) {
		t.Fatalf("error = %v, want ErrStorageUnavailable", err)
	}
}

func TestCreateVerifiesTheStoredFile(t *testing.T) {
	stat := func(info objectstore.ObjectInfo, err error) func(context.Context, string) (objectstore.ObjectInfo, error) {
		return func(context.Context, string) (objectstore.ObjectInfo, error) { return info, err }
	}

	tests := []struct {
		name    string
		stat    func(context.Context, string) (objectstore.ObjectInfo, error)
		size    *uint64
		sum     *string
		wantErr error
	}{
		{"object missing", stat(objectstore.ObjectInfo{}, objectstore.ErrNotFound), nil, nil, ErrFileNotUploaded},
		{"size differs", stat(objectstore.ObjectInfo{SizeBytes: 10}, nil), filesSize(11), nil, ErrFileMismatch},
		{"checksum differs", stat(objectstore.ObjectInfo{SizeBytes: 10, ChecksumSHA256Hex: strings.Repeat("a", 64)}, nil), nil, filesString(filesTestChecksum), ErrFileMismatch},
		{"matching size and checksum", stat(objectstore.ObjectInfo{SizeBytes: 10, ChecksumSHA256Hex: filesTestChecksum}, nil), filesSize(10), filesString(filesTestChecksum), nil},
		{"checksum compared case-insensitively", stat(objectstore.ObjectInfo{SizeBytes: 10, ChecksumSHA256Hex: strings.ToUpper(filesTestChecksum)}, nil), nil, filesString(filesTestChecksum), nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &filesFakeStore{stat: test.stat}
			input := filesCreateInput(filesString(filesTestKey))
			input.FileSizeBytes = test.size
			input.ChecksumSHA256 = test.sum

			_, err := newFilesService(store, nil).Create(context.Background(), input)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestCreateFillsSizeAndChecksumFromTheStoredFile(t *testing.T) {
	store := &filesFakeStore{
		stat: func(context.Context, string) (objectstore.ObjectInfo, error) {
			return objectstore.ObjectInfo{SizeBytes: 777, ChecksumSHA256Hex: strings.ToUpper(filesTestChecksum)}, nil
		},
	}

	var saved Document

	repository := &filesFakeRepository{
		createFn: func(_ context.Context, d Document) (Document, error) {
			saved = d
			return d, nil
		},
	}

	if _, err := newFilesService(store, repository).Create(context.Background(), filesCreateInput(filesString(filesTestKey))); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if saved.FileSizeBytes == nil || *saved.FileSizeBytes != 777 {
		t.Errorf("size = %v, want 777 from the stored object", saved.FileSizeBytes)
	}

	if saved.ChecksumSHA256 == nil || *saved.ChecksumSHA256 != filesTestChecksum {
		t.Errorf("checksum = %v, want the stored checksum in lowercase", saved.ChecksumSHA256)
	}
}

func TestCreatePropagatesUnexpectedStorageErrors(t *testing.T) {
	boom := errors.New("s3 down")
	store := &filesFakeStore{
		stat: func(context.Context, string) (objectstore.ObjectInfo, error) {
			return objectstore.ObjectInfo{}, boom
		},
	}

	_, err := newFilesService(store, nil).Create(context.Background(), filesCreateInput(filesString(filesTestKey)))
	if !errors.Is(err, boom) || errors.Is(err, ErrFileNotUploaded) {
		t.Fatalf("error = %v, want the original storage error", err)
	}
}

func TestDownloadURL(t *testing.T) {
	expires := time.Date(2026, time.November, 30, 12, 15, 0, 0, time.UTC)

	withFile := Document{ID: 5, StorageKey: filesString(filesTestKey), OriginalFilename: filesString("factura.pdf")}
	withoutFile := Document{ID: 6}

	repository := &filesFakeRepository{
		getByIDFn: func(_ context.Context, id uint64) (Document, error) {
			switch id {
			case 5:
				return withFile, nil
			case 6:
				return withoutFile, nil
			}

			return Document{}, ErrNotFound
		},
	}

	var gotKey, gotName string

	store := &filesFakeStore{
		presignDownload: func(_ context.Context, key, name string) (objectstore.PresignedRequest, error) {
			gotKey, gotName = key, name
			return objectstore.PresignedRequest{URL: "http://localhost:4566/get", ExpiresAt: expires}, nil
		},
	}
	service := newFilesService(store, repository)

	ticket, err := service.DownloadURL(context.Background(), 5)
	if err != nil {
		t.Fatalf("DownloadURL: %v", err)
	}

	if ticket.DownloadURL != "http://localhost:4566/get" || !ticket.ExpiresAt.Equal(expires) ||
		gotKey != filesTestKey || gotName != "factura.pdf" {
		t.Errorf("ticket = %+v, key = %q, name = %q", ticket, gotKey, gotName)
	}

	if _, err := service.DownloadURL(context.Background(), 6); !errors.Is(err, ErrNoFile) {
		t.Errorf("document without file: error = %v, want ErrNoFile", err)
	}

	if _, err := service.DownloadURL(context.Background(), 7); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown document: error = %v, want ErrNotFound", err)
	}

	if _, err := service.DownloadURL(context.Background(), 0); !errors.Is(err, ErrValidation) {
		t.Errorf("zero ID: error = %v, want ErrValidation", err)
	}

	if _, err := newFilesService(nil, repository).DownloadURL(context.Background(), 5); !errors.Is(err, ErrStorageUnavailable) {
		t.Errorf("no storage: error = %v, want ErrStorageUnavailable", err)
	}
}
