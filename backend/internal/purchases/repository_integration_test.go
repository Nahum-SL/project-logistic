//go:build integration

package purchases_test

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"project-logistic/backend/internal/purchases"
	"project-logistic/backend/internal/testutil/mariadbtest"
)

// assertDecimal compares a DECIMAL returned as text by value, so the tests do
// not depend on the scale chosen in the migrations ("1234.5" vs "1234.50").
func assertDecimal(t *testing.T, field, got string, want float64) {
	t.Helper()

	parsed, err := strconv.ParseFloat(got, 64)
	if err != nil || math.Abs(parsed-want) > 1e-9 {
		t.Errorf("%s = %q, want %v", field, got, want)
	}
}

func TestRepositoryCreateStoresPurchaseWithItems(t *testing.T) {
	db := mariadbtest.DB(t)
	supplierID := mariadbtest.SeedSupplier(t, db)
	repo := purchases.NewRepository(db)

	rate := "3.7500"
	date := time.Date(2026, time.March, 15, 0, 0, 0, 0, time.UTC)

	created, err := repo.Create(context.Background(), purchases.Purchase{
		SupplierID:   supplierID,
		CurrencyCode: "USD",
		ExchangeRate: &rate,
		PurchaseDate: &date,
		Items: []purchases.PurchaseItem{
			{Description: "First item", Quantity: 2, UnitPrice: "1234.50"},
			{Description: "Second item", Quantity: 1, UnitPrice: "99.99"},
		},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if created.ID == 0 || created.SupplierID != supplierID || created.CurrencyCode != "USD" {
		t.Fatalf("unexpected purchase: %+v", created)
	}

	if created.ExchangeRate == nil {
		t.Fatal("exchange rate is nil")
	}

	assertDecimal(t, "exchange_rate", *created.ExchangeRate, 3.75)

	if created.PurchaseDate == nil ||
		created.PurchaseDate.Year() != 2026 ||
		created.PurchaseDate.Month() != time.March ||
		created.PurchaseDate.Day() != 15 {
		t.Fatalf("purchase date = %v, want 2026-03-15 (no timezone shift)", created.PurchaseDate)
	}

	if len(created.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(created.Items))
	}

	if created.Items[0].Description != "First item" || created.Items[0].Quantity != 2 ||
		created.Items[1].Description != "Second item" || created.Items[1].Quantity != 1 {
		t.Fatalf("items out of order or altered: %+v", created.Items)
	}

	assertDecimal(t, "items[0].unit_price", created.Items[0].UnitPrice, 1234.50)
	assertDecimal(t, "items[1].unit_price", created.Items[1].UnitPrice, 99.99)

	for _, item := range created.Items {
		if item.PurchaseID != created.ID || item.ID == 0 {
			t.Errorf("item not linked to the purchase: %+v", item)
		}
	}

	fetched, err := repo.GetByID(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("get by ID: %v", err)
	}

	if len(fetched.Items) != 2 || fetched.Items[0].ID != created.Items[0].ID {
		t.Fatalf("GetByID returned different items: %+v", fetched.Items)
	}
}

func TestRepositoryCreateOptionalFieldsAndNoItems(t *testing.T) {
	db := mariadbtest.DB(t)
	repo := purchases.NewRepository(db)

	created, err := repo.Create(context.Background(), purchases.Purchase{
		SupplierID:   mariadbtest.SeedSupplier(t, db),
		CurrencyCode: "PEN",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if created.ExchangeRate != nil || created.PurchaseDate != nil {
		t.Errorf("optional fields should be nil: %+v", created)
	}

	if created.Items == nil || len(created.Items) != 0 {
		t.Errorf("items = %#v, want empty non-nil slice", created.Items)
	}
}

func TestRepositoryCreateUnknownSupplier(t *testing.T) {
	db := mariadbtest.DB(t)
	repo := purchases.NewRepository(db)

	_, err := repo.Create(context.Background(), purchases.Purchase{
		SupplierID:   999999,
		CurrencyCode: "USD",
		Items:        []purchases.PurchaseItem{{Description: "x", Quantity: 1, UnitPrice: "1.00"}},
	})
	if !errors.Is(err, purchases.ErrSupplierNotFound) {
		t.Fatalf("error = %v, want ErrSupplierNotFound", err)
	}

	for _, table := range []string{"purchases", "purchase_items"} {
		if got := mariadbtest.Count(t, db, table); got != 0 {
			t.Errorf("%s has %d rows, want 0", table, got)
		}
	}
}

// The second item exceeds any DECIMAL column (66 integer digits; MariaDB
// allows at most 65), which strict mode rejects after the purchase header and
// the first item were already inserted. Everything must be rolled back.
func TestRepositoryCreateRollsBackWhenAnItemFails(t *testing.T) {
	db := mariadbtest.DB(t)
	supplierID := mariadbtest.SeedSupplier(t, db)
	repo := purchases.NewRepository(db)

	_, err := repo.Create(context.Background(), purchases.Purchase{
		SupplierID:   supplierID,
		CurrencyCode: "USD",
		Items: []purchases.PurchaseItem{
			{Description: "valid item", Quantity: 1, UnitPrice: "10.00"},
			{Description: "overflowing item", Quantity: 1, UnitPrice: strings.Repeat("9", 66)},
		},
	})
	if err == nil {
		t.Fatal("expected an error for the overflowing unit price")
	}

	if errors.Is(err, purchases.ErrSupplierNotFound) {
		t.Fatalf("an item failure must not be reported as a missing supplier: %v", err)
	}

	for _, table := range []string{"purchases", "purchase_items"} {
		if got := mariadbtest.Count(t, db, table); got != 0 {
			t.Errorf("%s has %d rows after rollback, want 0", table, got)
		}
	}
}

func TestRepositoryGetByIDNotFound(t *testing.T) {
	repo := purchases.NewRepository(mariadbtest.DB(t))

	if _, err := repo.GetByID(context.Background(), 999999); !errors.Is(err, purchases.ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestRepositoryListGroupsItemsPerPurchase(t *testing.T) {
	db := mariadbtest.DB(t)
	supplierID := mariadbtest.SeedSupplier(t, db)
	repo := purchases.NewRepository(db)

	itemCounts := []int{2, 0, 1}
	ids := make([]uint64, 0, len(itemCounts))

	for _, count := range itemCounts {
		items := make([]purchases.PurchaseItem, 0, count)
		for i := range count {
			items = append(items, purchases.PurchaseItem{
				Description: "item " + strconv.Itoa(i),
				Quantity:    1,
				UnitPrice:   "5.00",
			})
		}

		created, err := repo.Create(context.Background(), purchases.Purchase{
			SupplierID:   supplierID,
			CurrencyCode: "USD",
			Items:        items,
		})
		if err != nil {
			t.Fatalf("create: %v", err)
		}

		ids = append(ids, created.ID)
	}

	firstPage, err := repo.List(context.Background(), purchases.ListPurchasesParams{Limit: 2, Offset: 0})
	if err != nil {
		t.Fatalf("list first page: %v", err)
	}

	if len(firstPage) != 2 || firstPage[0].ID != ids[0] || firstPage[1].ID != ids[1] {
		t.Fatalf("first page = %+v, want purchases %v", firstPage, ids[:2])
	}

	if len(firstPage[0].Items) != 2 {
		t.Errorf("first purchase has %d items, want 2", len(firstPage[0].Items))
	}

	if firstPage[1].Items == nil || len(firstPage[1].Items) != 0 {
		t.Errorf("purchase without items = %#v, want empty non-nil slice", firstPage[1].Items)
	}

	secondPage, err := repo.List(context.Background(), purchases.ListPurchasesParams{Limit: 2, Offset: 2})
	if err != nil {
		t.Fatalf("list second page: %v", err)
	}

	if len(secondPage) != 1 || secondPage[0].ID != ids[2] || len(secondPage[0].Items) != 1 {
		t.Fatalf("second page = %+v", secondPage)
	}
}
