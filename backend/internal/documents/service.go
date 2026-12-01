package documents

import (
	"context"
	"fmt"
	"mime"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	defaultPageLimit = 20
	maxPageLimit     = 100
	maxAssociations  = 100
)

type Service struct {
	repository DocumentRepository
	objects    ObjectStore // nil when object storage is not configured
	newKey     func() (string, error)
}

func NewService(repository DocumentRepository, options ...Option) *Service {
	service := &Service{repository: repository}

	for _, option := range options {
		option(service)
	}

	return service
}

func (s *Service) Create(
	ctx context.Context,
	input CreateDocumentInput,
) (Document, error) {
	documentType := strings.TrimSpace(input.DocumentType)
	if err := validateRequiredString("document_type", documentType, 60); err != nil {
		return Document{}, err
	}

	title := strings.TrimSpace(input.Title)
	if err := validateRequiredString("title", title, 200); err != nil {
		return Document{}, err
	}

	if len(input.PurchaseIDs) == 0 && len(input.VehicleIDs) == 0 {
		return Document{}, validationError(
			"at least one purchase_id or vehicle_id is required",
		)
	}

	if err := validateAssociationIDs("purchase_ids", input.PurchaseIDs); err != nil {
		return Document{}, err
	}

	if err := validateAssociationIDs("vehicle_ids", input.VehicleIDs); err != nil {
		return Document{}, err
	}

	documentNumber, err := normalizeOptionalString(
		"document_number",
		input.DocumentNumber,
		100,
	)
	if err != nil {
		return Document{}, err
	}

	originalFilename, err := normalizeOptionalString(
		"original_filename",
		input.OriginalFilename,
		255,
	)
	if err != nil {
		return Document{}, err
	}

	mimeType, err := normalizeMIMEType(input.MIMEType)
	if err != nil {
		return Document{}, err
	}

	storageKey, err := normalizeOptionalString(
		"storage_key",
		input.StorageKey,
		500,
	)
	if err != nil {
		return Document{}, err
	}

	checksum, err := normalizeChecksum(input.ChecksumSHA256)
	if err != nil {
		return Document{}, err
	}

	issueDate, err := parseOptionalDate("issue_date", input.IssueDate)
	if err != nil {
		return Document{}, err
	}

	expirationDate, err := parseOptionalDate("expiration_date", input.ExpirationDate)
	if err != nil {
		return Document{}, err
	}

	if issueDate != nil && expirationDate != nil && expirationDate.Before(*issueDate) {
		return Document{}, validationError("expiration_date must not be before issue_date")
	}

	document := Document{
		DocumentType:     documentType,
		DocumentNumber:   documentNumber,
		Title:            title,
		IssueDate:        issueDate,
		ExpirationDate:   expirationDate,
		OriginalFilename: originalFilename,
		MIMEType:         mimeType,
		FileSizeBytes:    input.FileSizeBytes,
		StorageKey:       storageKey,
		ChecksumSHA256:   checksum,
		PurchaseIDs:      append([]uint64(nil), input.PurchaseIDs...),
		VehicleIDs:       append([]uint64(nil), input.VehicleIDs...),
	}

	if err := s.verifyStoredFile(ctx, &document); err != nil {
		return Document{}, err
	}

	return s.repository.Create(ctx, document)
}

func (s *Service) GetByID(ctx context.Context, id uint64) (Document, error) {
	if id == 0 {
		return Document{}, validationError("id must be greater than zero")
	}

	return s.repository.GetByID(ctx, id)
}

func (s *Service) List(
	ctx context.Context,
	params ListDocumentsParams,
) ([]Document, error) {
	params, err := normalizeListParams(params)
	if err != nil {
		return nil, err
	}

	return s.repository.List(ctx, params)
}

func (s *Service) ListByPurchaseID(
	ctx context.Context,
	purchaseID uint64,
	params ListDocumentsParams,
) ([]Document, error) {
	if purchaseID == 0 {
		return nil, validationError("purchase_id must be greater than zero")
	}

	params, err := normalizeListParams(params)
	if err != nil {
		return nil, err
	}

	return s.repository.ListByPurchaseID(ctx, purchaseID, params)
}

func (s *Service) ListByVehicleID(
	ctx context.Context,
	vehicleID uint64,
	params ListDocumentsParams,
) ([]Document, error) {
	if vehicleID == 0 {
		return nil, validationError("vehicle_id must be greater than zero")
	}

	params, err := normalizeListParams(params)
	if err != nil {
		return nil, err
	}

	return s.repository.ListByVehicleID(ctx, vehicleID, params)
}

func normalizeListParams(params ListDocumentsParams) (ListDocumentsParams, error) {
	if params.Limit == 0 {
		params.Limit = defaultPageLimit
	}

	if params.Limit < 1 || params.Limit > maxPageLimit {
		return ListDocumentsParams{}, validationError(
			"limit must be between 1 and %d",
			maxPageLimit,
		)
	}

	if params.Offset < 0 {
		return ListDocumentsParams{}, validationError("offset must not be negative")
	}

	return params, nil
}

func validateRequiredString(name, value string, maxLength int) error {
	if value == "" {
		return validationError("%s is required", name)
	}

	if utf8.RuneCountInString(value) > maxLength {
		return validationError("%s must not exceed %d characters", name, maxLength)
	}

	return nil
}

func normalizeOptionalString(
	name string,
	value *string,
	maxLength int,
) (*string, error) {
	if value == nil {
		return nil, nil
	}

	normalized := strings.TrimSpace(*value)
	if normalized == "" {
		return nil, nil
	}

	if utf8.RuneCountInString(normalized) > maxLength {
		return nil, validationError(
			"%s must not exceed %d characters",
			name,
			maxLength,
		)
	}

	return &normalized, nil
}

func validateAssociationIDs(name string, ids []uint64) error {
	if len(ids) > maxAssociations {
		return validationError(
			"%s must not contain more than %d IDs",
			name,
			maxAssociations,
		)
	}

	seen := make(map[uint64]struct{}, len(ids))

	for _, id := range ids {
		if id == 0 {
			return validationError("%s must contain only positive IDs", name)
		}

		if _, exists := seen[id]; exists {
			return validationError("%s must not contain duplicate IDs", name)
		}

		seen[id] = struct{}{}
	}

	return nil
}

func parseOptionalDate(name string, value *string) (*time.Time, error) {
	if value == nil {
		return nil, nil
	}

	normalized := strings.TrimSpace(*value)
	if normalized == "" {
		return nil, nil
	}

	parsed, err := time.Parse("2006-01-02", normalized)
	if err != nil || parsed.Format("2006-01-02") != normalized {
		return nil, validationError("%s must use YYYY-MM-DD format", name)
	}

	return &parsed, nil
}

func normalizeMIMEType(value *string) (*string, error) {
	normalized, err := normalizeOptionalString("mime_type", value, 127)
	if err != nil || normalized == nil {
		return normalized, err
	}

	// ParseMediaType returns the media type already lowercased and with
	// parameters (e.g. "; charset=utf-8") stripped.
	mediaType, _, parseErr := mime.ParseMediaType(*normalized)
	if parseErr != nil {
		return nil, validationError("mime_type must be a valid media type")
	}

	// ParseMediaType accepts a bare token such as "invalid" or "inline".
	// A document MIME type must be a full type/subtype pair.
	mainType, subType, found := strings.Cut(mediaType, "/")
	if !found || mainType == "" || subType == "" {
		return nil, validationError("mime_type must use the type/subtype format")
	}

	return &mediaType, nil
}

func normalizeChecksum(value *string) (*string, error) {
	normalized, err := normalizeOptionalString("checksum_sha256", value, 64)
	if err != nil || normalized == nil {
		return normalized, err
	}

	if len(*normalized) != 64 {
		return nil, validationError("checksum_sha256 must contain exactly 64 hexadecimal characters")
	}

	for _, char := range *normalized {
		if !isASCIIHex(char) {
			return nil, validationError("checksum_sha256 must contain only hexadecimal characters")
		}
	}

	lowercase := strings.ToLower(*normalized)

	return &lowercase, nil
}

func isASCIIHex(value rune) bool {
	return (value >= '0' && value <= '9') ||
		(value >= 'a' && value <= 'f') ||
		(value >= 'A' && value <= 'F')
}

func validationError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrValidation, fmt.Sprintf(format, args...))
}
