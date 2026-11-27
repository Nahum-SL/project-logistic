//go:build integration

package documents_test

import (
	"context"
	"errors"
	"testing"

	"project-logistic/backend/internal/documents"
	"project-logistic/backend/internal/testutil/mariadbtest"
)

func baseDocument() documents.Document {
	return documents.Document{DocumentType: "invoice", Title: "Integration test document"}
}

func TestRepositoryCreateLinksAndReadsBack(t *testing.T) {
	db := mariadbtest.DB(t)
	purchaseID := mariadbtest.SeedPurchase(t, db)
	vehicleID := mariadbtest.SeedVehicle(t, db, mariadbtest.SeedPurchaseItem(t, db, purchaseID, 1))
	repo := documents.NewRepository(db)

	input := baseDocument()
	input.PurchaseIDs = []uint64{purchaseID}
	input.VehicleIDs = []uint64{vehicleID}

	created, err := repo.Create(context.Background(), input)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if len(created.PurchaseIDs) != 1 || created.PurchaseIDs[0] != purchaseID ||
		len(created.VehicleIDs) != 1 || created.VehicleIDs[0] != vehicleID {
		t.Fatalf("associations = %v / %v", created.PurchaseIDs, created.VehicleIDs)
	}

	byPurchase, err := repo.ListByPurchaseID(context.Background(), purchaseID, documents.ListDocumentsParams{Limit: 10})
	if err != nil || len(byPurchase) != 1 || byPurchase[0].ID != created.ID {
		t.Fatalf("ListByPurchaseID = %+v, %v", byPurchase, err)
	}

	byVehicle, err := repo.ListByVehicleID(context.Background(), vehicleID, documents.ListDocumentsParams{Limit: 10})
	if err != nil || len(byVehicle) != 1 || byVehicle[0].ID != created.ID {
		t.Fatalf("ListByVehicleID = %+v, %v", byVehicle, err)
	}
}

// A failing foreign key in the second link statement must roll back the
// document row and the links already inserted in the same transaction.
func TestRepositoryCreateRollsBackOnUnknownVehicle(t *testing.T) {
	db := mariadbtest.DB(t)
	purchaseID := mariadbtest.SeedPurchase(t, db)
	repo := documents.NewRepository(db)

	input := baseDocument()
	input.PurchaseIDs = []uint64{purchaseID}
	input.VehicleIDs = []uint64{999999}

	_, err := repo.Create(context.Background(), input)
	if !errors.Is(err, documents.ErrVehicleNotFound) {
		t.Fatalf("error = %v, want ErrVehicleNotFound", err)
	}

	for _, table := range []string{"documents", "purchase_documents", "vehicle_documents"} {
		if got := mariadbtest.Count(t, db, table); got != 0 {
			t.Errorf("%s has %d rows after rollback, want 0", table, got)
		}
	}
}

func TestRepositoryCreateUnknownPurchase(t *testing.T) {
	db := mariadbtest.DB(t)
	repo := documents.NewRepository(db)

	input := baseDocument()
	input.PurchaseIDs = []uint64{999999}

	if _, err := repo.Create(context.Background(), input); !errors.Is(err, documents.ErrPurchaseNotFound) {
		t.Fatalf("error = %v, want ErrPurchaseNotFound", err)
	}

	if got := mariadbtest.Count(t, db, "documents"); got != 0 {
		t.Fatalf("documents = %d, want 0", got)
	}
}
