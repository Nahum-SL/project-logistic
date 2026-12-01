package documents

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"project-logistic/backend/internal/platform/objectstore"
)

const (
	storageKeyPrefix = "documents/"

	// maxUploadBytes caps the size of a single file. It is enforced in the
	// presigned signature, so S3 rejects a larger body.
	maxUploadBytes = 50 << 20
)

var (
	// ErrStorageUnavailable means object storage is not configured.
	ErrStorageUnavailable = errors.New("object storage is not configured")

	// ErrFileNotUploaded means the storage key does not point at an object.
	ErrFileNotUploaded = errors.New("file has not been uploaded")

	// ErrFileMismatch means the stored object differs from the declared metadata.
	ErrFileMismatch = errors.New("uploaded file does not match the declared metadata")

	// ErrNoFile means the document has no file attached.
	ErrNoFile = errors.New("document has no file")
)

// storageKeyPattern matches the keys this API issues: a fixed prefix and a
// version 4 UUID. Anything else is rejected before touching object storage.
var storageKeyPattern = regexp.MustCompile(
	`^documents/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
)

// allowedUploadMIMETypes is the allowlist of file types the API will sign an
// upload for. Extend it deliberately: every entry is a type clients may store.
var allowedUploadMIMETypes = map[string]struct{}{
	"application/pdf": {},
	"image/jpeg":      {},
	"image/png":       {},
	"image/tiff":      {},
}

// ObjectStore is the part of object storage the documents module needs.
type ObjectStore interface {
	PresignUpload(ctx context.Context, params objectstore.UploadParams) (objectstore.PresignedRequest, error)
	PresignDownload(ctx context.Context, key, filename string) (objectstore.PresignedRequest, error)
	Stat(ctx context.Context, key string) (objectstore.ObjectInfo, error)
}

// Option customizes a Service.
type Option func(*Service)

// WithObjectStore enables file uploads and downloads. Without it, the file
// endpoints report ErrStorageUnavailable and documents cannot carry a file.
func WithObjectStore(store ObjectStore) Option {
	return func(service *Service) {
		service.objects = store
	}
}

type UploadRequestInput struct {
	MIMEType       string `json:"mime_type"`
	FileSizeBytes  uint64 `json:"file_size_bytes"`
	ChecksumSHA256 string `json:"checksum_sha256"`
}

type UploadTicket struct {
	StorageKey string            `json:"storage_key"`
	UploadURL  string            `json:"upload_url"`
	Method     string            `json:"method"`
	Headers    map[string]string `json:"headers"`
	ExpiresAt  time.Time         `json:"expires_at"`
}

type DownloadTicket struct {
	DownloadURL string    `json:"download_url"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// RequestUpload validates the declared file and returns a presigned request the
// client uses to upload it straight to object storage. The key is generated
// here; clients never choose it.
func (s *Service) RequestUpload(ctx context.Context, input UploadRequestInput) (UploadTicket, error) {
	if s.objects == nil {
		return UploadTicket{}, ErrStorageUnavailable
	}

	mimeType, err := normalizeMIMEType(&input.MIMEType)
	if err != nil {
		return UploadTicket{}, err
	}

	if mimeType == nil {
		return UploadTicket{}, validationError("mime_type is required")
	}

	if _, allowed := allowedUploadMIMETypes[*mimeType]; !allowed {
		return UploadTicket{}, validationError("mime_type is not an allowed file type")
	}

	if input.FileSizeBytes == 0 || input.FileSizeBytes > maxUploadBytes {
		return UploadTicket{}, validationError(
			"file_size_bytes must be between 1 and %d", maxUploadBytes,
		)
	}

	checksum, err := normalizeChecksum(&input.ChecksumSHA256)
	if err != nil {
		return UploadTicket{}, err
	}

	if checksum == nil {
		return UploadTicket{}, validationError("checksum_sha256 is required")
	}

	key, err := s.generateKey()
	if err != nil {
		return UploadTicket{}, fmt.Errorf("generate storage key: %w", err)
	}

	request, err := s.objects.PresignUpload(ctx, objectstore.UploadParams{
		Key:               key,
		ContentType:       *mimeType,
		SizeBytes:         int64(input.FileSizeBytes),
		ChecksumSHA256Hex: *checksum,
	})
	if err != nil {
		return UploadTicket{}, fmt.Errorf("presign upload: %w", err)
	}

	headers := request.Headers
	if headers == nil {
		headers = map[string]string{}
	}

	return UploadTicket{
		StorageKey: key,
		UploadURL:  request.URL,
		Method:     request.Method,
		Headers:    headers,
		ExpiresAt:  request.ExpiresAt,
	}, nil
}

// DownloadURL returns a short-lived presigned URL for the document's file.
func (s *Service) DownloadURL(ctx context.Context, id uint64) (DownloadTicket, error) {
	document, err := s.GetByID(ctx, id)
	if err != nil {
		return DownloadTicket{}, err
	}

	if document.StorageKey == nil {
		return DownloadTicket{}, ErrNoFile
	}

	if s.objects == nil {
		return DownloadTicket{}, ErrStorageUnavailable
	}

	filename := ""
	if document.OriginalFilename != nil {
		filename = *document.OriginalFilename
	}

	request, err := s.objects.PresignDownload(ctx, *document.StorageKey, filename)
	if err != nil {
		return DownloadTicket{}, fmt.Errorf("presign download: %w", err)
	}

	return DownloadTicket{DownloadURL: request.URL, ExpiresAt: request.ExpiresAt}, nil
}

// verifyStoredFile checks, when the document references a file, that the key
// was issued by this API and that the object exists with the declared size and
// checksum. Missing size or checksum are filled in from the stored object,
// which is the source of truth.
func (s *Service) verifyStoredFile(ctx context.Context, document *Document) error {
	if document.StorageKey == nil {
		return nil
	}

	if !storageKeyPattern.MatchString(*document.StorageKey) {
		return validationError("storage_key must be a key issued by the upload endpoint")
	}

	if s.objects == nil {
		return ErrStorageUnavailable
	}

	info, err := s.objects.Stat(ctx, *document.StorageKey)
	if err != nil {
		if errors.Is(err, objectstore.ErrNotFound) {
			return ErrFileNotUploaded
		}

		return fmt.Errorf("inspect stored file: %w", err)
	}

	if info.SizeBytes < 0 {
		return fmt.Errorf("inspect stored file: negative size %d", info.SizeBytes)
	}

	size := uint64(info.SizeBytes)

	if document.FileSizeBytes != nil && *document.FileSizeBytes != size {
		return ErrFileMismatch
	}

	if document.FileSizeBytes == nil {
		document.FileSizeBytes = &size
	}

	if info.ChecksumSHA256Hex != "" {
		stored := strings.ToLower(info.ChecksumSHA256Hex)

		if document.ChecksumSHA256 != nil && *document.ChecksumSHA256 != stored {
			return ErrFileMismatch
		}

		if document.ChecksumSHA256 == nil {
			document.ChecksumSHA256 = &stored
		}
	}

	if contentType, err := normalizeMIMEType(&info.ContentType); err == nil && contentType != nil {
		if _, allowed := allowedUploadMIMETypes[*contentType]; !allowed {
			return ErrFileMismatch
		}

		if document.MIMEType != nil && *document.MIMEType != *contentType {
			return ErrFileMismatch
		}

		if document.MIMEType == nil {
			document.MIMEType = contentType
		}
	}
	return nil
}

func (s *Service) generateKey() (string, error) {
	if s.newKey != nil {
		return s.newKey()
	}

	return generateStorageKey()
}

// generateStorageKey returns "documents/<uuid v4>" using crypto/rand.
func generateStorageKey() (string, error) {
	var raw [16]byte

	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}

	raw[6] = (raw[6] & 0x0f) | 0x40 // version 4
	raw[8] = (raw[8] & 0x3f) | 0x80 // RFC 4122 variant

	return fmt.Sprintf("%s%x-%x-%x-%x-%x",
		storageKeyPrefix, raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16]), nil
}
