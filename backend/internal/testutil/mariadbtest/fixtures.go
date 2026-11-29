//go:build integration

package mariadbtest

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

// The Seed functions insert minimal rows with plain SQL, so a module's tests
// can build the parents they need without importing another business module.
// Each returns the generated ID and fails the test on error.

// SeedSupplier inserts a supplier and returns its ID.
func SeedSupplier(t testing.TB, db *sql.DB) uint64 {
	t.Helper()

	return insertRow(t, db,
		"INSERT INTO suppliers (legal_name) VALUES (?)", "Test supplier")
}

// SeedPurchase inserts a supplier and a purchase for it and returns the purchase ID.
func SeedPurchase(t testing.TB, db *sql.DB) uint64 {
	t.Helper()

	return insertRow(t, db,
		"INSERT INTO purchases (supplier_id, currency_code) VALUES (?, 'USD')",
		SeedSupplier(t, db))
}

// SeedPurchaseItem inserts an item with the given quantity and returns its ID.
func SeedPurchaseItem(t testing.TB, db *sql.DB, purchaseID uint64, quantity uint32) uint64 {
	t.Helper()

	return insertRow(t, db,
		`INSERT INTO purchase_items (purchase_id, description, quantity, unit_price)
		 VALUES (?, 'Test item', ?, 1000.00)`,
		purchaseID, quantity)
}

// SeedVehicle inserts a vehicle without identifier for the item and returns its ID.
func SeedVehicle(t testing.TB, db *sql.DB, purchaseItemID uint64) uint64 {
	t.Helper()

	return insertRow(t, db,
		"INSERT INTO vehicles (purchase_item_id) VALUES (?)", purchaseItemID)
}

// Count returns the number of rows in table. The table name is concatenated
// into the query, so it must be a constant written in test code.
func Count(t testing.TB, db *sql.DB, table string) int {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var count int

	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&count); err != nil {
		t.Fatalf("count rows of %s: %v", table, err)
	}

	return count
}

func insertRow(t testing.TB, db *sql.DB, query string, args ...any) uint64 {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	result, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		t.Fatalf("seed row: %v", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("read seeded ID: %v", err)
	}

	return uint64(id)
}
