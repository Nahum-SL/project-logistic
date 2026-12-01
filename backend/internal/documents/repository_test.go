package documents

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	mysql "github.com/go-sql-driver/mysql"
)

// sqlmock matches expectations as regular expressions against the query with
// whitespace collapsed, so these fragments identify each statement uniquely.
const (
	insertDocumentSQL      = "INSERT INTO documents"
	insertPurchaseLinksSQL = "INSERT INTO purchase_documents"
	insertVehicleLinksSQL  = "INSERT INTO vehicle_documents"
	selectDocumentByIDSQL  = "FROM documents WHERE id = "
	selectPurchaseLinksSQL = "FROM purchase_documents WHERE document_id IN"
	selectVehicleLinksSQL  = "FROM vehicle_documents WHERE document_id IN"
	listDocumentsSQL       = "FROM documents ORDER BY id DESC LIMIT"
	listByPurchaseSQL      = "INNER JOIN purchase_documents"
	listByVehicleSQL       = "INNER JOIN vehicle_documents"
)

var (
	testNow            = time.Date(2026, 11, 26, 10, 30, 0, 0, time.UTC)
	testIssueDate      = time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)
	testExpirationDate = time.Date(2027, 11, 25, 0, 0, 0, 0, time.UTC)
	testChecksum       = strings.Repeat("a", 64)

	purchaseExistsSQL = regexp.QuoteMeta(
		"SELECT EXISTS (SELECT 1 FROM purchases WHERE id = ?)",
	)
	vehicleExistsSQL = regexp.QuoteMeta(
		"SELECT EXISTS (SELECT 1 FROM vehicles WHERE id = ?)",
	)
)

func newDocumentRepositoryTest(t *testing.T) (*Repository, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create sqlmock database: %v", err)
	}

	t.Cleanup(func() {
		_ = db.Close()
	})

	return NewRepository(db), mock
}

func uint64Pointer(value uint64) *uint64 {
	return &value
}

func timePointer(value time.Time) *time.Time {
	return &value
}

func documentRows(values ...[]driver.Value) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{
		"id",
		"document_type",
		"document_number",
		"title",
		"issue_date",
		"expiration_date",
		"original_filename",
		"mime_type",
		"file_size_bytes",
		"storage_key",
		"checksum_sha256",
		"created_at",
		"updated_at",
	})

	for _, row := range values {
		rows.AddRow(row...)
	}

	return rows
}

func fullDocumentValues(id uint64) []driver.Value {
	return []driver.Value{
		id,
		"Invoice",
		"INV-001",
		"Purchase invoice",
		testIssueDate,
		testExpirationDate,
		"invoice.pdf",
		"application/pdf",
		uint64(2048),
		"documents/abc",
		testChecksum,
		testNow,
		testNow,
	}
}

func minimalDocumentValues(id uint64) []driver.Value {
	return []driver.Value{
		id,
		"Invoice",
		nil,
		"Purchase invoice",
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		testNow,
		testNow,
	}
}

// linkRows builds (document_id, related_id) rows; relatedColumn is
// "purchase_id" or "vehicle_id".
func linkRows(relatedColumn string, pairs ...[2]uint64) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"document_id", relatedColumn})

	for _, pair := range pairs {
		rows.AddRow(pair[0], pair[1])
	}

	return rows
}

func fullDocument() Document {
	return Document{
		DocumentType:     "Invoice",
		DocumentNumber:   stringPointer("INV-001"),
		Title:            "Purchase invoice",
		IssueDate:        timePointer(testIssueDate),
		ExpirationDate:   timePointer(testExpirationDate),
		OriginalFilename: stringPointer("invoice.pdf"),
		MIMEType:         stringPointer("application/pdf"),
		FileSizeBytes:    uint64Pointer(2048),
		StorageKey:       stringPointer("documents/abc"),
		ChecksumSHA256:   stringPointer(testChecksum),
		PurchaseIDs:      []uint64{10, 11},
		VehicleIDs:       []uint64{20},
	}
}

func expectInsertDocument(mock sqlmock.Sqlmock) {
	mock.ExpectExec(insertDocumentSQL).
		WithArgs(
			"Invoice",
			"INV-001",
			"Purchase invoice",
			testIssueDate,
			testExpirationDate,
			"invoice.pdf",
			"application/pdf",
			int64(2048),
			"documents/abc",
			testChecksum,
		).
		WillReturnResult(sqlmock.NewResult(1, 1))
}

func assertExpectations(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryCreate(t *testing.T) {
	repository, mock := newDocumentRepositoryTest(t)

	mock.ExpectBegin()

	expectInsertDocument(mock)

	mock.ExpectExec(insertPurchaseLinksSQL).
		WithArgs(int64(10), int64(1), int64(11), int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 2))

	mock.ExpectExec(insertVehicleLinksSQL).
		WithArgs(int64(20), int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery(selectDocumentByIDSQL).
		WithArgs(int64(1)).
		WillReturnRows(documentRows(fullDocumentValues(1)))

	mock.ExpectQuery(selectPurchaseLinksSQL).
		WithArgs(int64(1)).
		WillReturnRows(linkRows("purchase_id", [2]uint64{1, 10}, [2]uint64{1, 11}))

	mock.ExpectQuery(selectVehicleLinksSQL).
		WithArgs(int64(1)).
		WillReturnRows(linkRows("vehicle_id", [2]uint64{1, 20}))

	mock.ExpectCommit()

	created, err := repository.Create(context.Background(), fullDocument())
	if err != nil {
		t.Fatalf("create document: %v", err)
	}

	if created.ID != 1 {
		t.Errorf("expected ID 1, got %d", created.ID)
	}

	if created.DocumentNumber == nil || *created.DocumentNumber != "INV-001" {
		t.Errorf("unexpected document number: %v", created.DocumentNumber)
	}

	if created.FileSizeBytes == nil || *created.FileSizeBytes != 2048 {
		t.Errorf("unexpected file size: %v", created.FileSizeBytes)
	}

	if !slices.Equal(created.PurchaseIDs, []uint64{10, 11}) {
		t.Errorf("unexpected purchase IDs: %v", created.PurchaseIDs)
	}

	if !slices.Equal(created.VehicleIDs, []uint64{20}) {
		t.Errorf("unexpected vehicle IDs: %v", created.VehicleIDs)
	}

	assertExpectations(t, mock)
}

func TestRepositoryCreateWithoutAssociations(t *testing.T) {
	repository, mock := newDocumentRepositoryTest(t)

	document := fullDocument()
	document.PurchaseIDs = nil
	document.VehicleIDs = nil

	mock.ExpectBegin()

	expectInsertDocument(mock)

	// No association INSERT statements are expected when there is nothing to link.
	mock.ExpectQuery(selectDocumentByIDSQL).
		WithArgs(int64(1)).
		WillReturnRows(documentRows(fullDocumentValues(1)))

	mock.ExpectQuery(selectPurchaseLinksSQL).
		WithArgs(int64(1)).
		WillReturnRows(linkRows("purchase_id"))

	mock.ExpectQuery(selectVehicleLinksSQL).
		WithArgs(int64(1)).
		WillReturnRows(linkRows("vehicle_id"))

	mock.ExpectCommit()

	created, err := repository.Create(context.Background(), document)
	if err != nil {
		t.Fatalf("create document without associations: %v", err)
	}

	if created.PurchaseIDs == nil || len(created.PurchaseIDs) != 0 {
		t.Errorf("expected non-nil empty purchase IDs, got %#v", created.PurchaseIDs)
	}

	if created.VehicleIDs == nil || len(created.VehicleIDs) != 0 {
		t.Errorf("expected non-nil empty vehicle IDs, got %#v", created.VehicleIDs)
	}

	assertExpectations(t, mock)
}

func TestRepositoryCreateInsertFailureRollsBack(t *testing.T) {
	repository, mock := newDocumentRepositoryTest(t)

	mock.ExpectBegin()

	mock.ExpectExec(insertDocumentSQL).
		WillReturnError(errors.New("simulated document insertion failure"))

	mock.ExpectRollback()

	_, err := repository.Create(context.Background(), fullDocument())
	if err == nil {
		t.Fatal("expected an error when inserting the document")
	}

	if errors.Is(err, ErrPurchaseNotFound) || errors.Is(err, ErrVehicleNotFound) {
		t.Errorf("generic failure must not be reported as a missing parent: %v", err)
	}

	assertExpectations(t, mock)
}

func TestRepositoryCreateAssociationErrors(t *testing.T) {
	foreignKeyError := &mysql.MySQLError{
		Number:  1452,
		Message: "Cannot add or update a child row",
	}

	tests := []struct {
		name         string
		failPurchase bool
		wantErr      error
		notWantErr   error
	}{
		{
			name:         "purchase not found",
			failPurchase: true,
			wantErr:      ErrPurchaseNotFound,
			notWantErr:   ErrVehicleNotFound,
		},
		{
			name:         "vehicle not found",
			failPurchase: false,
			wantErr:      ErrVehicleNotFound,
			notWantErr:   ErrPurchaseNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, mock := newDocumentRepositoryTest(t)

			mock.ExpectBegin()

			expectInsertDocument(mock)

			if tt.failPurchase {
				mock.ExpectExec(insertPurchaseLinksSQL).
					WillReturnError(foreignKeyError)
			} else {
				mock.ExpectExec(insertPurchaseLinksSQL).
					WillReturnResult(sqlmock.NewResult(0, 2))

				mock.ExpectExec(insertVehicleLinksSQL).
					WillReturnError(foreignKeyError)
			}

			mock.ExpectRollback()

			_, err := repository.Create(context.Background(), fullDocument())

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("expected %v, got %v", tt.wantErr, err)
			}

			if errors.Is(err, tt.notWantErr) {
				t.Errorf("did not expect %v, got %v", tt.notWantErr, err)
			}

			assertExpectations(t, mock)
		})
	}
}

func TestRepositoryCreateAssociationGenericFailure(t *testing.T) {
	repository, mock := newDocumentRepositoryTest(t)

	mock.ExpectBegin()

	expectInsertDocument(mock)

	mock.ExpectExec(insertPurchaseLinksSQL).
		WillReturnError(&mysql.MySQLError{Number: 1213, Message: "deadlock"})

	mock.ExpectRollback()

	_, err := repository.Create(context.Background(), fullDocument())
	if err == nil {
		t.Fatal("expected an error")
	}

	if errors.Is(err, ErrPurchaseNotFound) {
		t.Errorf("a deadlock must not be reported as a missing purchase: %v", err)
	}

	assertExpectations(t, mock)
}

func TestRepositoryCreateCommitFailure(t *testing.T) {
	repository, mock := newDocumentRepositoryTest(t)

	document := fullDocument()
	document.PurchaseIDs = nil
	document.VehicleIDs = nil

	mock.ExpectBegin()

	expectInsertDocument(mock)

	mock.ExpectQuery(selectDocumentByIDSQL).
		WithArgs(int64(1)).
		WillReturnRows(documentRows(fullDocumentValues(1)))

	mock.ExpectQuery(selectPurchaseLinksSQL).
		WithArgs(int64(1)).
		WillReturnRows(linkRows("purchase_id"))

	mock.ExpectQuery(selectVehicleLinksSQL).
		WithArgs(int64(1)).
		WillReturnRows(linkRows("vehicle_id"))

	mock.ExpectCommit().
		WillReturnError(errors.New("simulated commit failure"))

	_, err := repository.Create(context.Background(), document)
	if err == nil {
		t.Fatal("expected an error when committing the transaction")
	}

	assertExpectations(t, mock)
}

func TestRepositoryGetByID(t *testing.T) {
	repository, mock := newDocumentRepositoryTest(t)

	mock.ExpectQuery(selectDocumentByIDSQL).
		WithArgs(int64(1)).
		WillReturnRows(documentRows(fullDocumentValues(1)))

	mock.ExpectQuery(selectPurchaseLinksSQL).
		WithArgs(int64(1)).
		WillReturnRows(linkRows("purchase_id", [2]uint64{1, 10}))

	mock.ExpectQuery(selectVehicleLinksSQL).
		WithArgs(int64(1)).
		WillReturnRows(linkRows("vehicle_id", [2]uint64{1, 20}, [2]uint64{1, 21}))

	document, err := repository.GetByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("get document: %v", err)
	}

	if document.IssueDate == nil ||
		document.IssueDate.Format("2006-01-02") != "2026-11-25" {
		t.Errorf("unexpected issue date: %v", document.IssueDate)
	}

	if document.ChecksumSHA256 == nil || *document.ChecksumSHA256 != testChecksum {
		t.Errorf("unexpected checksum: %v", document.ChecksumSHA256)
	}

	if !slices.Equal(document.PurchaseIDs, []uint64{10}) {
		t.Errorf("unexpected purchase IDs: %v", document.PurchaseIDs)
	}

	if !slices.Equal(document.VehicleIDs, []uint64{20, 21}) {
		t.Errorf("unexpected vehicle IDs: %v", document.VehicleIDs)
	}

	assertExpectations(t, mock)
}

func TestRepositoryGetByIDNullableFields(t *testing.T) {
	repository, mock := newDocumentRepositoryTest(t)

	mock.ExpectQuery(selectDocumentByIDSQL).
		WithArgs(int64(1)).
		WillReturnRows(documentRows(minimalDocumentValues(1)))

	mock.ExpectQuery(selectPurchaseLinksSQL).
		WithArgs(int64(1)).
		WillReturnRows(linkRows("purchase_id"))

	mock.ExpectQuery(selectVehicleLinksSQL).
		WithArgs(int64(1)).
		WillReturnRows(linkRows("vehicle_id"))

	document, err := repository.GetByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("get document: %v", err)
	}

	if document.DocumentNumber != nil ||
		document.IssueDate != nil ||
		document.ExpirationDate != nil ||
		document.OriginalFilename != nil ||
		document.MIMEType != nil ||
		document.FileSizeBytes != nil ||
		document.StorageKey != nil ||
		document.ChecksumSHA256 != nil {
		t.Errorf("expected every nullable field to be nil, got %+v", document)
	}

	if document.PurchaseIDs == nil || document.VehicleIDs == nil {
		t.Error("expected non-nil empty association slices")
	}

	assertExpectations(t, mock)
}

func TestRepositoryGetByIDNotFound(t *testing.T) {
	repository, mock := newDocumentRepositoryTest(t)

	mock.ExpectQuery(selectDocumentByIDSQL).
		WithArgs(int64(999)).
		WillReturnError(sql.ErrNoRows)

	_, err := repository.GetByID(context.Background(), 999)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}

	assertExpectations(t, mock)
}

func TestRepositoryGetByIDUnexpectedLink(t *testing.T) {
	repository, mock := newDocumentRepositoryTest(t)

	mock.ExpectQuery(selectDocumentByIDSQL).
		WithArgs(int64(1)).
		WillReturnRows(documentRows(fullDocumentValues(1)))

	// The link belongs to a document that was never requested.
	mock.ExpectQuery(selectPurchaseLinksSQL).
		WithArgs(int64(1)).
		WillReturnRows(linkRows("purchase_id", [2]uint64{99, 10}))

	_, err := repository.GetByID(context.Background(), 1)
	if err == nil {
		t.Fatal("expected an error for a link to an unexpected document")
	}

	if errors.Is(err, ErrNotFound) {
		t.Errorf("an integrity problem must not be reported as not found: %v", err)
	}

	assertExpectations(t, mock)
}

func TestRepositoryList(t *testing.T) {
	repository, mock := newDocumentRepositoryTest(t)

	mock.ExpectQuery(listDocumentsSQL).
		WithArgs(int64(20), int64(0)).
		WillReturnRows(documentRows(
			fullDocumentValues(2),
			minimalDocumentValues(1),
		))

	// One grouped query per association table, in the order returned above.
	mock.ExpectQuery(selectPurchaseLinksSQL).
		WithArgs(int64(2), int64(1)).
		WillReturnRows(linkRows(
			"purchase_id",
			[2]uint64{1, 11},
			[2]uint64{2, 10},
		))

	mock.ExpectQuery(selectVehicleLinksSQL).
		WithArgs(int64(2), int64(1)).
		WillReturnRows(linkRows("vehicle_id", [2]uint64{2, 20}))

	result, err := repository.List(
		context.Background(),
		ListDocumentsParams{Limit: 20, Offset: 0},
	)
	if err != nil {
		t.Fatalf("list documents: %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("expected 2 documents, got %d", len(result))
	}

	if result[0].ID != 2 || result[1].ID != 1 {
		t.Fatalf("expected IDs [2 1], got [%d %d]", result[0].ID, result[1].ID)
	}

	if !slices.Equal(result[0].PurchaseIDs, []uint64{10}) ||
		!slices.Equal(result[0].VehicleIDs, []uint64{20}) {
		t.Errorf("unexpected associations for document 2: %+v", result[0])
	}

	if !slices.Equal(result[1].PurchaseIDs, []uint64{11}) {
		t.Errorf("unexpected purchase IDs for document 1: %v", result[1].PurchaseIDs)
	}

	if result[1].VehicleIDs == nil || len(result[1].VehicleIDs) != 0 {
		t.Errorf("expected non-nil empty vehicle IDs, got %#v", result[1].VehicleIDs)
	}

	assertExpectations(t, mock)
}

func TestRepositoryListEmpty(t *testing.T) {
	repository, mock := newDocumentRepositoryTest(t)

	mock.ExpectQuery(listDocumentsSQL).
		WithArgs(int64(20), int64(0)).
		WillReturnRows(documentRows())

	// No association queries are expected for an empty page.
	result, err := repository.List(
		context.Background(),
		ListDocumentsParams{Limit: 20, Offset: 0},
	)
	if err != nil {
		t.Fatalf("list documents: %v", err)
	}

	if result == nil {
		t.Fatal("expected non-nil empty documents slice")
	}

	if len(result) != 0 {
		t.Errorf("expected 0 documents, got %d", len(result))
	}

	assertExpectations(t, mock)
}

func TestRepositoryListQueryFailure(t *testing.T) {
	repository, mock := newDocumentRepositoryTest(t)

	mock.ExpectQuery(listDocumentsSQL).
		WithArgs(int64(20), int64(0)).
		WillReturnError(errors.New("simulated query failure"))

	_, err := repository.List(
		context.Background(),
		ListDocumentsParams{Limit: 20, Offset: 0},
	)
	if err == nil {
		t.Fatal("expected an error when the list query fails")
	}

	assertExpectations(t, mock)
}

func TestRepositoryListByParent(t *testing.T) {
	tests := []struct {
		name        string
		existsSQL   string
		listSQL     string
		notFoundErr error
		call        func(*Repository, uint64) ([]Document, error)
	}{
		{
			name:        "purchase",
			existsSQL:   purchaseExistsSQL,
			listSQL:     listByPurchaseSQL,
			notFoundErr: ErrPurchaseNotFound,
			call: func(r *Repository, id uint64) ([]Document, error) {
				return r.ListByPurchaseID(
					context.Background(),
					id,
					ListDocumentsParams{Limit: 20, Offset: 0},
				)
			},
		},
		{
			name:        "vehicle",
			existsSQL:   vehicleExistsSQL,
			listSQL:     listByVehicleSQL,
			notFoundErr: ErrVehicleNotFound,
			call: func(r *Repository, id uint64) ([]Document, error) {
				return r.ListByVehicleID(
					context.Background(),
					id,
					ListDocumentsParams{Limit: 20, Offset: 0},
				)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name+" found", func(t *testing.T) {
			repository, mock := newDocumentRepositoryTest(t)

			mock.ExpectQuery(tt.existsSQL).
				WithArgs(int64(10)).
				WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(int64(1)))

			mock.ExpectQuery(tt.listSQL).
				WithArgs(int64(10), int64(20), int64(0)).
				WillReturnRows(documentRows(fullDocumentValues(1)))

			mock.ExpectQuery(selectPurchaseLinksSQL).
				WithArgs(int64(1)).
				WillReturnRows(linkRows("purchase_id", [2]uint64{1, 10}))

			mock.ExpectQuery(selectVehicleLinksSQL).
				WithArgs(int64(1)).
				WillReturnRows(linkRows("vehicle_id", [2]uint64{1, 20}))

			result, err := tt.call(repository, 10)
			if err != nil {
				t.Fatalf("list documents by %s: %v", tt.name, err)
			}

			if len(result) != 1 || result[0].ID != 1 {
				t.Fatalf("unexpected result: %+v", result)
			}

			if !slices.Equal(result[0].PurchaseIDs, []uint64{10}) ||
				!slices.Equal(result[0].VehicleIDs, []uint64{20}) {
				t.Errorf("unexpected associations: %+v", result[0])
			}

			assertExpectations(t, mock)
		})

		t.Run(tt.name+" not found", func(t *testing.T) {
			repository, mock := newDocumentRepositoryTest(t)

			mock.ExpectQuery(tt.existsSQL).
				WithArgs(int64(999)).
				WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(int64(0)))

			// The documents query must not run for a missing parent.
			_, err := tt.call(repository, 999)
			if !errors.Is(err, tt.notFoundErr) {
				t.Errorf("expected %v, got %v", tt.notFoundErr, err)
			}

			assertExpectations(t, mock)
		})

		t.Run(tt.name+" existence check failure", func(t *testing.T) {
			repository, mock := newDocumentRepositoryTest(t)

			mock.ExpectQuery(tt.existsSQL).
				WithArgs(int64(10)).
				WillReturnError(errors.New("simulated existence check failure"))

			_, err := tt.call(repository, 10)
			if err == nil {
				t.Fatal("expected an error")
			}

			if errors.Is(err, tt.notFoundErr) {
				t.Errorf("a database failure must not be reported as not found: %v", err)
			}

			assertExpectations(t, mock)
		})
	}
}

func TestPlaceholderList(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{n: 1, want: "?"},
		{n: 3, want: "?, ?, ?"},
	}

	for _, tt := range tests {
		if got := placeholderList(tt.n); got != tt.want {
			t.Errorf("placeholderList(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestRepositoryCreateDuplicateStorageKey(t *testing.T) {
	repository, mock := newDocumentRepositoryTest(t)

	mock.ExpectBegin()
	mock.ExpectExec(insertDocumentSQL).
		WillReturnError(&mysql.MySQLError{
			Number:  1062,
			Message: "Duplicate entry 'documents/x' for key 'uq_documents_storage_key'",
		})
	mock.ExpectRollback()

	_, err := repository.Create(context.Background(), Document{
		DocumentType: "Invoice", Title: "t", StorageKey: filesString(filesTestKey),
	})
	if !errors.Is(err, ErrStorageKeyInUse) {
		t.Fatalf("error = %v, want ErrStorageKeyInUse", err)
	}
}
