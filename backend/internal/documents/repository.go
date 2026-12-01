package documents

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	mysql "github.com/go-sql-driver/mysql"
)

const (
	// mysqlErrNoReferencedRow is raised when an INSERT violates a foreign key
	// because the referenced parent row does not exist.
	mysqlErrNoReferencedRow = 1452
	mysqlErrDuplicateEntry  = 1062

	createDocumentQuery = `
		INSERT INTO documents (
			document_type,
			document_number,
			title,
			issue_date,
			expiration_date,
			original_filename,
			mime_type,
			file_size_bytes,
			storage_key,
			checksum_sha256
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	// Prefixes for multi-row association inserts. Only "(?, ?)" tuples are
	// appended at runtime; no caller-controlled text reaches the SQL string.
	insertPurchaseLinksQuery = `
		INSERT INTO purchase_documents (purchase_id, document_id) VALUES `
	insertVehicleLinksQuery = `
		INSERT INTO vehicle_documents (vehicle_id, document_id) VALUES `

	getDocumentByIDQuery = `
		SELECT
			id,
			document_type,
			document_number,
			title,
			issue_date,
			expiration_date,
			original_filename,
			mime_type,
			file_size_bytes,
			storage_key,
			checksum_sha256,
			created_at,
			updated_at
		FROM documents
		WHERE id = ?
	`

	listDocumentsQuery = `
		SELECT
			id,
			document_type,
			document_number,
			title,
			issue_date,
			expiration_date,
			original_filename,
			mime_type,
			file_size_bytes,
			storage_key,
			checksum_sha256,
			created_at,
			updated_at
		FROM documents
		ORDER BY id DESC
		LIMIT ? OFFSET ?
	`

	listDocumentsByPurchaseIDQuery = `
		SELECT
			d.id,
			d.document_type,
			d.document_number,
			d.title,
			d.issue_date,
			d.expiration_date,
			d.original_filename,
			d.mime_type,
			d.file_size_bytes,
			d.storage_key,
			d.checksum_sha256,
			d.created_at,
			d.updated_at
		FROM documents AS d
		INNER JOIN purchase_documents AS pd ON pd.document_id = d.id
		WHERE pd.purchase_id = ?
		ORDER BY d.id DESC
		LIMIT ? OFFSET ?
	`

	listDocumentsByVehicleIDQuery = `
		SELECT
			d.id,
			d.document_type,
			d.document_number,
			d.title,
			d.issue_date,
			d.expiration_date,
			d.original_filename,
			d.mime_type,
			d.file_size_bytes,
			d.storage_key,
			d.checksum_sha256,
			d.created_at,
			d.updated_at
		FROM documents AS d
		INNER JOIN vehicle_documents AS vd ON vd.document_id = d.id
		WHERE vd.vehicle_id = ?
		ORDER BY d.id DESC
		LIMIT ? OFFSET ?
	`

	purchaseExistsQuery = `SELECT EXISTS (SELECT 1 FROM purchases WHERE id = ?)`
	vehicleExistsQuery  = `SELECT EXISTS (SELECT 1 FROM vehicles WHERE id = ?)`

	// Association loaders: prefix + "?, ?, ..." placeholders + suffix.
	selectPurchaseLinksPrefix = `
		SELECT document_id, purchase_id
		FROM purchase_documents
		WHERE document_id IN (`
	selectVehicleLinksPrefix = `
		SELECT document_id, vehicle_id
		FROM vehicle_documents
		WHERE document_id IN (`
	selectPurchaseLinksSuffix = `)
		ORDER BY document_id ASC, purchase_id ASC
	`
	selectVehicleLinksSuffix = `)
		ORDER BY document_id ASC, vehicle_id ASC
	`
)

type Repository struct {
	db *sql.DB
}

type dbtx interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type rowScanner interface {
	Scan(dest ...any) error
}

var _ DocumentRepository = (*Repository)(nil)

func NewRepository(db *sql.DB) *Repository {
	return &Repository{
		db: db,
	}
}

func (r *Repository) Create(
	ctx context.Context,
	document Document,
) (Document, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Document{}, fmt.Errorf("begin document transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	result, err := tx.ExecContext(
		ctx,
		createDocumentQuery,
		document.DocumentType,
		document.DocumentNumber,
		document.Title,
		document.IssueDate,
		document.ExpirationDate,
		document.OriginalFilename,
		document.MIMEType,
		document.FileSizeBytes,
		document.StorageKey,
		document.ChecksumSHA256,
	)

	if err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) &&
			mysqlErr.Number == mysqlErrDuplicateEntry &&
			strings.Contains(mysqlErr.Message, "uq_documents_storage_key") {
			return Document{}, fmt.Errorf("%w: %w", ErrStorageKeyInUse, err)
		}

		return Document{}, fmt.Errorf("insert document: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return Document{}, fmt.Errorf("get inserted document ID: %w", err)
	}
	if id <= 0 {
		return Document{}, fmt.Errorf("invalid inserted document ID: %d", id)
	}

	documentID := uint64(id)

	if err := insertLinks(
		ctx,
		tx,
		insertPurchaseLinksQuery,
		document.PurchaseIDs,
		documentID,
		ErrPurchaseNotFound,
	); err != nil {
		return Document{}, fmt.Errorf("link document to purchases: %w", err)
	}

	if err := insertLinks(
		ctx,
		tx,
		insertVehicleLinksQuery,
		document.VehicleIDs,
		documentID,
		ErrVehicleNotFound,
	); err != nil {
		return Document{}, fmt.Errorf("link document to vehicles: %w", err)
	}

	created, err := getDocumentByID(ctx, tx, documentID)
	if err != nil {
		return Document{}, fmt.Errorf("retrieve created document: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Document{}, fmt.Errorf("commit document transaction: %w", err)
	}

	return created, nil
}

func (r *Repository) GetByID(
	ctx context.Context,
	id uint64,
) (Document, error) {
	return getDocumentByID(ctx, r.db, id)
}

func (r *Repository) List(
	ctx context.Context,
	params ListDocumentsParams,
) ([]Document, error) {
	return listDocuments(
		ctx,
		r.db,
		listDocumentsQuery,
		params.Limit,
		params.Offset,
	)
}

func (r *Repository) ListByPurchaseID(
	ctx context.Context,
	purchaseID uint64,
	params ListDocumentsParams,
) ([]Document, error) {
	exists, err := rowExists(ctx, r.db, purchaseExistsQuery, purchaseID)
	if err != nil {
		return nil, fmt.Errorf("check purchase existence: %w", err)
	}
	if !exists {
		return nil, ErrPurchaseNotFound
	}

	return listDocuments(
		ctx,
		r.db,
		listDocumentsByPurchaseIDQuery,
		purchaseID,
		params.Limit,
		params.Offset,
	)
}

func (r *Repository) ListByVehicleID(
	ctx context.Context,
	vehicleID uint64,
	params ListDocumentsParams,
) ([]Document, error) {
	exists, err := rowExists(ctx, r.db, vehicleExistsQuery, vehicleID)
	if err != nil {
		return nil, fmt.Errorf("check vehicle existence: %w", err)
	}
	if !exists {
		return nil, ErrVehicleNotFound
	}

	return listDocuments(
		ctx,
		r.db,
		listDocumentsByVehicleIDQuery,
		vehicleID,
		params.Limit,
		params.Offset,
	)
}

func getDocumentByID(
	ctx context.Context,
	queryer dbtx,
	id uint64,
) (Document, error) {
	document, err := scanDocument(
		queryer.QueryRowContext(ctx, getDocumentByIDQuery, id),
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Document{}, ErrNotFound
	}
	if err != nil {
		return Document{}, fmt.Errorf("query document by ID: %w", err)
	}

	documents := []Document{document}

	if err := loadAssociations(ctx, queryer, documents); err != nil {
		return Document{}, err
	}

	return documents[0], nil
}

func listDocuments(
	ctx context.Context,
	queryer dbtx,
	query string,
	args ...any,
) ([]Document, error) {
	rows, err := queryer.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query documents: %w", err)
	}
	defer rows.Close()

	documents := make([]Document, 0)

	for rows.Next() {
		document, err := scanDocument(rows)
		if err != nil {
			return nil, fmt.Errorf("scan document: %w", err)
		}

		documents = append(documents, document)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate documents: %w", err)
	}

	// Release the connection before issuing the association queries.
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close document rows: %w", err)
	}

	if len(documents) == 0 {
		return documents, nil
	}

	if err := loadAssociations(ctx, queryer, documents); err != nil {
		return nil, err
	}

	return documents, nil
}

// scanDocument scans nullable columns straight into pointer fields.
// database/sql sets the pointer to nil on SQL NULL and allocates otherwise,
// which also avoids sql.NullInt64 overflowing on BIGINT UNSIGNED values.
func scanDocument(scanner rowScanner) (Document, error) {
	var document Document

	err := scanner.Scan(
		&document.ID,
		&document.DocumentType,
		&document.DocumentNumber,
		&document.Title,
		&document.IssueDate,
		&document.ExpirationDate,
		&document.OriginalFilename,
		&document.MIMEType,
		&document.FileSizeBytes,
		&document.StorageKey,
		&document.ChecksumSHA256,
		&document.CreatedAt,
		&document.UpdatedAt,
	)
	if err != nil {
		return Document{}, err
	}

	// Non-nil so the JSON response renders [] instead of null.
	document.PurchaseIDs = make([]uint64, 0)
	document.VehicleIDs = make([]uint64, 0)

	return document, nil
}

// loadAssociations fills PurchaseIDs and VehicleIDs for all documents using
// one grouped query per association table, avoiding the N+1 pattern.
func loadAssociations(
	ctx context.Context,
	queryer dbtx,
	documents []Document,
) error {
	indexes := make(map[uint64]int, len(documents))
	args := make([]any, len(documents))

	for i, document := range documents {
		indexes[document.ID] = i
		args[i] = document.ID
	}

	placeholders := placeholderList(len(documents))

	if err := loadLinks(
		ctx,
		queryer,
		selectPurchaseLinksPrefix+placeholders+selectPurchaseLinksSuffix,
		args,
		indexes,
		func(document *Document, id uint64) {
			document.PurchaseIDs = append(document.PurchaseIDs, id)
		},
		documents,
	); err != nil {
		return fmt.Errorf("load purchase associations: %w", err)
	}

	if err := loadLinks(
		ctx,
		queryer,
		selectVehicleLinksPrefix+placeholders+selectVehicleLinksSuffix,
		args,
		indexes,
		func(document *Document, id uint64) {
			document.VehicleIDs = append(document.VehicleIDs, id)
		},
		documents,
	); err != nil {
		return fmt.Errorf("load vehicle associations: %w", err)
	}

	return nil
}

func loadLinks(
	ctx context.Context,
	queryer dbtx,
	query string,
	args []any,
	indexes map[uint64]int,
	assign func(document *Document, id uint64),
	documents []Document,
) error {
	rows, err := queryer.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("query links: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var documentID, relatedID uint64

		if err := rows.Scan(&documentID, &relatedID); err != nil {
			return fmt.Errorf("scan link: %w", err)
		}

		index, exists := indexes[documentID]
		if !exists {
			return fmt.Errorf("link references unexpected document ID %d", documentID)
		}

		assign(&documents[index], relatedID)
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate links: %w", err)
	}

	return nil
}

// insertLinks inserts (relatedID, documentID) pairs with a single multi-row
// statement. notFound is the domain error returned when the foreign key check
// fails, so no parsing of the driver's error message is needed.
func insertLinks(
	ctx context.Context,
	queryer dbtx,
	queryPrefix string,
	relatedIDs []uint64,
	documentID uint64,
	notFound error,
) error {
	if len(relatedIDs) == 0 {
		return nil
	}

	tuples := make([]string, len(relatedIDs))
	args := make([]any, 0, len(relatedIDs)*2)

	for i, relatedID := range relatedIDs {
		tuples[i] = "(?, ?)"
		args = append(args, relatedID, documentID)
	}

	_, err := queryer.ExecContext(
		ctx,
		queryPrefix+strings.Join(tuples, ", "),
		args...,
	)
	if err != nil {
		return translateLinkError(err, notFound)
	}

	return nil
}

func rowExists(
	ctx context.Context,
	queryer dbtx,
	query string,
	id uint64,
) (bool, error) {
	var exists bool

	if err := queryer.QueryRowContext(ctx, query, id).Scan(&exists); err != nil {
		return false, err
	}

	return exists, nil
}

func placeholderList(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

func translateLinkError(err error, notFound error) error {
	var mysqlErr *mysql.MySQLError

	if errors.As(err, &mysqlErr) && mysqlErr.Number == mysqlErrNoReferencedRow {
		return fmt.Errorf("%w: %w", notFound, err)
	}

	return fmt.Errorf("database operation: %w", err)
}
