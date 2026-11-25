package purchases

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	mysql "github.com/go-sql-driver/mysql"
)

func newPurchaseRepositoryTest(t *testing.T) (*Repository, sqlmock.Sqlmock) {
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

func purchaseRows() *sqlmock.Rows {
	now := time.Date(2026, 11, 24, 10, 30, 0, 0, time.UTC)
	purchaseDate := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)

	return sqlmock.NewRows([]string{
		"id",
		"supplier_id",
		"currency_code",
		"exchange_rate",
		"purchase_date",
		"created_at",
		"updated_at",
	}).AddRow(
		uint64(1),
		uint64(10),
		"USD",
		nil,
		purchaseDate,
		now,
		now,
	)
}

func purchaseItemRows() *sqlmock.Rows {
	now := time.Date(2026, 11, 24, 10, 30, 0, 0, time.UTC)

	return sqlmock.NewRows([]string{
		"id",
		"purchase_id",
		"description",
		"quantity",
		"unit_price",
		"created_at",
		"updated_at",
	}).AddRow(
		uint64(1),
		uint64(1),
		"Toyota Corolla Cross",
		int64(2),
		"25000.00",
		now,
		now,
	)
}

func TestRepositoryCreate(t *testing.T) {
	repository, mock := newPurchaseRepositoryTest(t)

	purchase := Purchase{
		SupplierID:   10,
		CurrencyCode: "USD",
		Items: []PurchaseItem{
			{
				Description: "Toyota Corolla Cross",
				Quantity:    2,
				UnitPrice:   "25000.00",
			},
		},
	}

	mock.ExpectBegin()

	mock.ExpectExec("INSERT INTO purchases").
		WithArgs(int64(10), "USD", nil, nil).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectExec("INSERT INTO purchase_items").
		WithArgs(int64(1), "Toyota Corolla Cross", int64(2), "25000.00").
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectQuery("SELECT").
		WithArgs(int64(1)).
		WillReturnRows(purchaseRows())

	mock.ExpectQuery("SELECT").
		WithArgs(int64(1)).
		WillReturnRows(purchaseItemRows())

	mock.ExpectCommit()

	created, err := repository.Create(context.Background(), purchase)
	if err != nil {
		t.Fatalf("create purchase: %v", err)
	}

	if created.ID != 1 {
		t.Errorf("expected ID 1, got %d", created.ID)
	}

	if created.SupplierID != 10 {
		t.Errorf("expected supplier ID 10, got %d", created.SupplierID)
	}

	if created.CurrencyCode != "USD" {
		t.Errorf("expected currency USD, got %q", created.CurrencyCode)
	}

	if len(created.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(created.Items))
	}

	if created.Items[0].UnitPrice != "25000.00" {
		t.Errorf("expected unit price 25000.00, got %q", created.Items[0].UnitPrice)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryCreateWithoutItems(t *testing.T) {
	repository, mock := newPurchaseRepositoryTest(t)

	purchase := Purchase{
		SupplierID:   10,
		CurrencyCode: "USD",
		Items:        []PurchaseItem{},
	}

	mock.ExpectBegin()

	mock.ExpectExec("INSERT INTO purchases").
		WithArgs(int64(10), "USD", nil, nil).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectQuery("SELECT").
		WithArgs(int64(1)).
		WillReturnRows(purchaseRows())

	mock.ExpectQuery("SELECT").
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id",
			"purchase_id",
			"description",
			"quantity",
			"unit_price",
			"created_at",
			"updated_at",
		}))

	mock.ExpectCommit()

	created, err := repository.Create(context.Background(), purchase)
	if err != nil {
		t.Fatalf("create purchase without items: %v", err)
	}

	if created.Items == nil {
		t.Fatal("expected non-nil empty items slice")
	}

	if len(created.Items) != 0 {
		t.Errorf("expected 0 items, got %d", len(created.Items))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryCreateItemFailureRollsBack(t *testing.T) {
	repository, mock := newPurchaseRepositoryTest(t)

	purchase := Purchase{
		SupplierID:   10,
		CurrencyCode: "USD",
		Items: []PurchaseItem{
			{
				Description: "Toyota Corolla Cross",
				Quantity:    2,
				UnitPrice:   "25000.00",
			},
		},
	}

	mock.ExpectBegin()

	mock.ExpectExec("INSERT INTO purchases").
		WithArgs(int64(10), "USD", nil, nil).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectExec("INSERT INTO purchase_items").
		WillReturnError(errors.New("simulated item insertion failure"))

	mock.ExpectRollback()

	_, err := repository.Create(context.Background(), purchase)
	if err == nil {
		t.Fatal("expected an error when inserting purchase item")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryCreateSupplierNotFound(t *testing.T) {
	repository, mock := newPurchaseRepositoryTest(t)

	mock.ExpectBegin()

	mock.ExpectExec("INSERT INTO purchases").
		WillReturnError(&mysql.MySQLError{
			Number:  1452,
			Message: "Cannot add or update a child row",
		})

	mock.ExpectRollback()

	_, err := repository.Create(context.Background(), Purchase{
		SupplierID:   999,
		CurrencyCode: "USD",
		Items:        []PurchaseItem{},
	})

	if !errors.Is(err, ErrSupplierNotFound) {
		t.Errorf("expected ErrSupplierNotFound, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryCreateCommitFailure(t *testing.T) {
	repository, mock := newPurchaseRepositoryTest(t)

	mock.ExpectBegin()

	mock.ExpectExec("INSERT INTO purchases").
		WithArgs(int64(10), "USD", nil, nil).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectQuery("SELECT").
		WithArgs(int64(1)).
		WillReturnRows(purchaseRows())

	mock.ExpectQuery("SELECT").
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id",
			"purchase_id",
			"description",
			"quantity",
			"unit_price",
			"created_at",
			"updated_at",
		}))

	mock.ExpectCommit().
		WillReturnError(errors.New("simulated commit failure"))

	_, err := repository.Create(context.Background(), Purchase{
		SupplierID:   10,
		CurrencyCode: "USD",
		Items:        []PurchaseItem{},
	})

	if err == nil {
		t.Fatal("expected an error when committing transaction")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryGetByID(t *testing.T) {
	repository, mock := newPurchaseRepositoryTest(t)

	mock.ExpectQuery("SELECT").
		WithArgs(int64(1)).
		WillReturnRows(purchaseRows())

	mock.ExpectQuery("SELECT").
		WithArgs(int64(1)).
		WillReturnRows(purchaseItemRows())

	purchase, err := repository.GetByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("get purchase: %v", err)
	}

	if purchase.ID != 1 {
		t.Errorf("expected ID 1, got %d", purchase.ID)
	}

	if purchase.SupplierID != 10 {
		t.Errorf("expected supplier ID 10, got %d", purchase.SupplierID)
	}

	if purchase.ExchangeRate != nil {
		t.Errorf("expected nil exchange rate, got %q", *purchase.ExchangeRate)
	}

	if purchase.PurchaseDate == nil {
		t.Fatal("expected purchase date")
	}

	if purchase.PurchaseDate.Format("2006-01-02") != "2026-11-20" {
		t.Errorf("unexpected purchase date: %s", purchase.PurchaseDate.Format("2006-01-02"))
	}

	if len(purchase.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(purchase.Items))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryGetByIDNotFound(t *testing.T) {
	repository, mock := newPurchaseRepositoryTest(t)

	mock.ExpectQuery("SELECT").
		WithArgs(int64(999)).
		WillReturnError(sql.ErrNoRows)

	_, err := repository.GetByID(context.Background(), 999)

	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryGetByIDWithoutItems(t *testing.T) {
	repository, mock := newPurchaseRepositoryTest(t)

	mock.ExpectQuery("SELECT").
		WithArgs(int64(1)).
		WillReturnRows(purchaseRows())

	mock.ExpectQuery("SELECT").
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id",
			"purchase_id",
			"description",
			"quantity",
			"unit_price",
			"created_at",
			"updated_at",
		}))

	purchase, err := repository.GetByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("get purchase: %v", err)
	}

	if purchase.Items == nil {
		t.Fatal("expected non-nil empty items slice")
	}

	if len(purchase.Items) != 0 {
		t.Errorf("expected 0 items, got %d", len(purchase.Items))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryList(t *testing.T) {
	repository, mock := newPurchaseRepositoryTest(t)

	now := time.Date(2026, 11, 24, 10, 30, 0, 0, time.UTC)

	purchases := sqlmock.NewRows([]string{
		"id",
		"supplier_id",
		"currency_code",
		"exchange_rate",
		"purchase_date",
		"created_at",
		"updated_at",
	}).
		AddRow(uint64(1), uint64(10), "USD", nil, nil, now, now).
		AddRow(uint64(2), uint64(20), "USD", "3.750000", nil, now, now)

	mock.ExpectQuery("SELECT").
		WithArgs(int64(20), int64(0)).
		WillReturnRows(purchases)

	mock.ExpectQuery("(?s)SELECT.*FROM purchase_items").
		WithArgs(int64(1), int64(2)).
		WillReturnRows(purchaseItemRows().AddRow(
			uint64(2),
			uint64(2),
			"Toyota Hilux",
			int64(1),
			"35000.00",
			now,
			now,
		))

	result, err := repository.List(context.Background(), ListPurchasesParams{
		Limit:  20,
		Offset: 0,
	})
	if err != nil {
		t.Fatalf("list purchases: %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("expected 2 purchases, got %d", len(result))
	}

	if len(result[0].Items) != 1 {
		t.Errorf("expected 1 item in first purchase, got %d", len(result[0].Items))
	}

	if len(result[1].Items) != 1 {
		t.Errorf("expected 1 item in second purchase, got %d", len(result[1].Items))
	}

	if result[1].ExchangeRate == nil || *result[1].ExchangeRate != "3.750000" {
		t.Errorf("unexpected second purchase exchange rate: %v", result[1].ExchangeRate)
	}

	if result[0].Items[0].PurchaseID != 1 {
		t.Errorf("expected first item purchase ID 1, got %d", result[0].Items[0].PurchaseID)
	}

	if result[1].Items[0].PurchaseID != 2 {
		t.Errorf("expected second item purchase ID 2, got %d", result[1].Items[0].PurchaseID)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}

func TestRepositoryListEmpty(t *testing.T) {
	repository, mock := newPurchaseRepositoryTest(t)

	mock.ExpectQuery("SELECT").
		WithArgs(int64(20), int64(0)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id",
			"supplier_id",
			"currency_code",
			"exchange_rate",
			"purchase_date",
			"created_at",
			"updated_at",
		}))

	result, err := repository.List(context.Background(), ListPurchasesParams{
		Limit:  20,
		Offset: 0,
	})
	if err != nil {
		t.Fatalf("list purchases: %v", err)
	}

	if result == nil {
		t.Fatal("expected non-nil empty purchases slice")
	}

	if len(result) != 0 {
		t.Errorf("expected 0 purchases, got %d", len(result))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled SQL expectations: %v", err)
	}
}
