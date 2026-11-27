//go:build integration

package vehicles_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"project-logistic/backend/internal/testutil/mariadbtest"
	"project-logistic/backend/internal/vehicles"
)

// TestRepositoryCreateConcurrentQuantityLimit proves that the FOR UPDATE lock
// on the purchase item serializes the count-then-insert sequence: with
// quantity = 3 and 10 simultaneous requests, exactly 3 must succeed.
func TestRepositoryCreateConcurrentQuantityLimit(t *testing.T) {
	const (
		quantity = 3
		workers  = 10
	)

	db := mariadbtest.DB(t)
	itemID := mariadbtest.SeedPurchaseItem(t, db, mariadbtest.SeedPurchase(t, db), quantity)
	repo := vehicles.NewRepository(db)

	var (
		wg      sync.WaitGroup
		start   = make(chan struct{})
		results = make(chan error, workers)
	)

	for range workers {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start // release all goroutines together to maximize contention

			_, err := repo.Create(context.Background(), vehicles.Vehicle{PurchaseItemID: itemID})
			results <- err
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	var created, exceeded int

	for err := range results {
		switch {
		case err == nil:
			created++
		case errors.Is(err, vehicles.ErrQuantityExceeded):
			exceeded++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}

	if created != quantity || exceeded != workers-quantity {
		t.Fatalf("created=%d exceeded=%d, want %d and %d", created, exceeded, quantity, workers-quantity)
	}

	if got := mariadbtest.Count(t, db, "vehicles"); got != quantity {
		t.Fatalf("vehicles in database = %d, want %d", got, quantity)
	}
}

func TestRepositoryCreateUnknownPurchaseItem(t *testing.T) {
	db := mariadbtest.DB(t)
	repo := vehicles.NewRepository(db)

	_, err := repo.Create(context.Background(), vehicles.Vehicle{PurchaseItemID: 999999})
	if !errors.Is(err, vehicles.ErrPurchaseItemNotFound) {
		t.Fatalf("error = %v, want ErrPurchaseItemNotFound", err)
	}
}

func TestRepositoryCreateDuplicateIdentifier(t *testing.T) {
	db := mariadbtest.DB(t)
	itemID := mariadbtest.SeedPurchaseItem(t, db, mariadbtest.SeedPurchase(t, db), 2)
	repo := vehicles.NewRepository(db)

	identifierType, identifier := "VIN", "1HGCM82633A004352"
	input := vehicles.Vehicle{
		PurchaseItemID:    itemID,
		IdentifierType:    &identifierType,
		VehicleIdentifier: &identifier,
	}

	if _, err := repo.Create(context.Background(), input); err != nil {
		t.Fatalf("first create: %v", err)
	}

	if _, err := repo.Create(context.Background(), input); !errors.Is(err, vehicles.ErrConflict) {
		t.Fatalf("second create error = %v, want ErrConflict", err)
	}

	if got := mariadbtest.Count(t, db, "vehicles"); got != 1 {
		t.Fatalf("vehicles in database = %d, want 1", got)
	}
}
