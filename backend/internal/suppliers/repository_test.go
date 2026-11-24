package suppliers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	mysql "github.com/go-sql-driver/mysql"
)

func newRepositoryTest(t *testing.T) (*Repository, sqlmock.Sqlmock) {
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

func supplierRows() *sqlmock.Rows {
	now := time.Date(2026, 11, 24, 10, 30, 0, 0, time.UTC)

	return sqlmock.NewRows([]string{
		"id",
		"tax_id",
		"legal_name",
		"trade_name",
		"email",
		"phone",
		"is_active",
		"created_at",
		"updated_at",
	}).AddRow(
		uint64(1),
		"20123456789",
		"Acme Corporation",
		"Acme",
		"contact@acme.com",
		nil,
		true,
		now,
		now,
	)
}

func TestRepositoryCreate(t *testing.T) {
	repository, mock := newRepositoryTest(t)

	taxID := "20123456789"
	tradeName := "Acme"
	email := "contact@acme.com"

	input := Supplier{
		TaxID:     &taxID,
		LegalName: "Acme Corporation",
		TradeName: &tradeName,
		Email:     &email,
		IsActive:  true,
	}

	mock.ExpectExec("INSERT INTO suppliers").
		WithArgs(
			&taxID,
			"Acme Corporation",
			&tradeName,
			&email,
			nil,
			true,
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectQuery("SELECT").
		WithArgs(uint64(1)).
		WillReturnRows(supplierRows())

	created, err := repository.Create(context.Background(), input)
	if err != nil {
		t.Fatalf("create supplier: %v", err)
	}

	if created.ID != 1 {
		t.Errorf("expected ID 1, got %d", created.ID)
	}

	if created.LegalName != input.LegalName {
		t.Errorf("expected legal name %q, got %q", input.LegalName, created.LegalName)
	}

	if created.Phone != nil {
		t.Errorf("expected nil phone, got %v", *created.Phone)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryCreateConflict(t *testing.T) {
	repository, mock := newRepositoryTest(t)

	mock.ExpectExec("INSERT INTO suppliers").
		WillReturnError(&mysql.MySQLError{
			Number:  1062,
			Message: "Duplicate entry",
		})

	_, err := repository.Create(context.Background(), Supplier{
		LegalName: "Acme Corporation",
		IsActive:  true,
	})

	if !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryGetByID(t *testing.T) {
	repository, mock := newRepositoryTest(t)

	mock.ExpectQuery("SELECT").
		WithArgs(uint64(1)).
		WillReturnRows(supplierRows())

	supplier, err := repository.GetByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("get supplier: %v", err)
	}

	if supplier.ID != 1 {
		t.Errorf("expected ID 1, got %d", supplier.ID)
	}

	if supplier.TaxID == nil || *supplier.TaxID != "20123456789" {
		t.Errorf("unexpected tax ID: %v", supplier.TaxID)
	}

	if supplier.Phone != nil {
		t.Errorf("expected nil phone, got %v", *supplier.Phone)
	}

	if !supplier.IsActive {
		t.Error("expected supplier to be active")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryGetByIDNotFound(t *testing.T) {
	repository, mock := newRepositoryTest(t)

	mock.ExpectQuery("SELECT").
		WithArgs(uint64(999)).
		WillReturnError(sql.ErrNoRows)

	_, err := repository.GetByID(context.Background(), 999)

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryList(t *testing.T) {
	repository, mock := newRepositoryTest(t)

	mock.ExpectQuery("SELECT").
		WithArgs(20, 0).
		WillReturnRows(supplierRows())

	suppliers, err := repository.List(
		context.Background(),
		ListSuppliersParams{
			Limit:  20,
			Offset: 0,
		},
	)
	if err != nil {
		t.Fatalf("list suppliers: %v", err)
	}

	if len(suppliers) != 1 {
		t.Fatalf("expected 1 supplier, got %d", len(suppliers))
	}

	if suppliers[0].LegalName != "Acme Corporation" {
		t.Errorf("unexpected legal name: %s", suppliers[0].LegalName)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryListEmpty(t *testing.T) {
	repository, mock := newRepositoryTest(t)

	mock.ExpectQuery("SELECT").
		WithArgs(20, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id",
			"tax_id",
			"legal_name",
			"trade_name",
			"email",
			"phone",
			"is_active",
			"created_at",
			"updated_at",
		}))

	suppliers, err := repository.List(
		context.Background(),
		ListSuppliersParams{
			Limit:  20,
			Offset: 0,
		},
	)
	if err != nil {
		t.Fatalf("list suppliers: %v", err)
	}

	if suppliers == nil {
		t.Fatal("expected non-nil empty slice")
	}

	if len(suppliers) != 0 {
		t.Errorf("expected 0 suppliers, got %d", len(suppliers))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestTranslateDatabaseError(t *testing.T) {
	originalErr := fmt.Errorf("connection failed")

	err := translateDatabaseError(originalErr)

	if !errors.Is(err, originalErr) {
		t.Fatal("expected original error to be preserved")
	}
}
