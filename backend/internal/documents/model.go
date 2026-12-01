package documents

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound         = errors.New("document not found")
	ErrPurchaseNotFound = errors.New("purchase not found")
	ErrVehicleNotFound  = errors.New("vehicle not found")
	ErrValidation       = errors.New("document validation failed")
	ErrStorageKeyInUse  = errors.New("storage key is already linked to a document")
)

type Document struct {
	ID               uint64     `json:"id"`
	DocumentType     string     `json:"document_type"`
	DocumentNumber   *string    `json:"document_number"`
	Title            string     `json:"title"`
	IssueDate        *time.Time `json:"issue_date"`
	ExpirationDate   *time.Time `json:"expiration_date"`
	OriginalFilename *string    `json:"original_filename"`
	MIMEType         *string    `json:"mime_type"`
	FileSizeBytes    *uint64    `json:"file_size_bytes"`
	StorageKey       *string    `json:"storage_key"`
	ChecksumSHA256   *string    `json:"checksum_sha256"`
	PurchaseIDs      []uint64   `json:"purchase_ids"`
	VehicleIDs       []uint64   `json:"vehicle_ids"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type CreateDocumentInput struct {
	DocumentType     string   `json:"document_type"`
	DocumentNumber   *string  `json:"document_number"`
	Title            string   `json:"title"`
	IssueDate        *string  `json:"issue_date"`
	ExpirationDate   *string  `json:"expiration_date"`
	OriginalFilename *string  `json:"original_filename"`
	MIMEType         *string  `json:"mime_type"`
	FileSizeBytes    *uint64  `json:"file_size_bytes"`
	StorageKey       *string  `json:"storage_key"`
	ChecksumSHA256   *string  `json:"checksum_sha256"`
	PurchaseIDs      []uint64 `json:"purchase_ids"`
	VehicleIDs       []uint64 `json:"vehicle_ids"`
}

type ListDocumentsParams struct {
	Limit  int
	Offset int
}

type DocumentRepository interface {
	Create(ctx context.Context, document Document) (Document, error)
	GetByID(ctx context.Context, id uint64) (Document, error)
	List(ctx context.Context, params ListDocumentsParams) ([]Document, error)
	ListByPurchaseID(
		ctx context.Context,
		purchaseID uint64,
		params ListDocumentsParams,
	) ([]Document, error)
	ListByVehicleID(
		ctx context.Context,
		vehicleID uint64,
		params ListDocumentsParams,
	) ([]Document, error)
}
