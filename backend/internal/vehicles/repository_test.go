package vehicles

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	mysql "github.com/go-sql-driver/mysql"
)

var vehicleTestColumns = []string{
	"id",
	"purchase_item_id",
	"identifier_type",
	"vehicle_identifier",
	"brand",
	"model",
	"manufacturing_year",
	"color",
	"created_at",
	"updated_at",
}

func newMockRepository(t *testing.T) (*Repository, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create sqlmock database: %v", err)
	}

	t.Cleanup(func() {
		mock.ExpectClose()

		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet SQL expectations during cleanup: %v", err)
		}
	})

	return NewRepository(db), mock
}

func sqlQuery(query string) string {
	return regexp.QuoteMeta(strings.Join(strings.Fields(query), " "))
}

func vehicleRow(
	id uint64,
	purchaseItemID uint64,
	identifierType,
	vehicleIdentifier,
	brand,
	model,
	year,
	color any,
) *sqlmock.Rows {
	now := time.Date(
		2026, 11, 25, 12, 0, 0, 0, time.UTC,
	)

	return sqlmock.NewRows(vehicleTestColumns).AddRow(
		id,
		purchaseItemID,
		identifierType,
		vehicleIdentifier,
		brand,
		model,
		year,
		color,
		now,
		now,
	)
}

func validVehicle() Vehicle {
	identifierType := "VIN"
	identifier := "VIN-TEST-001"
	brand := "Toyota"
	model := "Hilux"
	year := uint16(2026)
	color := "White"

	return Vehicle{
		PurchaseItemID:    1,
		IdentifierType:    &identifierType,
		VehicleIdentifier: &identifier,
		Brand:             &brand,
		Model:             &model,
		ManufacturingYear: &year,
		Color:             &color,
	}
}

func TestRepositoryCreate(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(sqlmock.Sqlmock)
		wantErr    error
		wantAnyErr bool
		wantCommit bool
	}{
		{
			name: "success",
			setup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()

				mock.ExpectQuery(sqlQuery(`
					SELECT quantity
					FROM purchase_items
					WHERE id = ?
					FOR UPDATE
				`)).
					WithArgs(uint64(1)).
					WillReturnRows(
						sqlmock.NewRows([]string{"quantity"}).
							AddRow(uint32(2)),
					)

				mock.ExpectQuery(sqlQuery(`
					SELECT COUNT(*)
					FROM vehicles
					WHERE purchase_item_id = ?
				`)).
					WithArgs(uint64(1)).
					WillReturnRows(
						sqlmock.NewRows([]string{"COUNT(*)"}).
							AddRow(uint64(0)),
					)

				mock.ExpectExec(sqlQuery(`
					INSERT INTO vehicles (
						purchase_item_id,
						identifier_type,
						vehicle_identifier,
						brand,
						model,
						manufacturing_year,
						color
					)
					VALUES (?, ?, ?, ?, ?, ?, ?)
				`)).
					WithArgs(
						uint64(1),
						"VIN",
						"VIN-TEST-001",
						"Toyota",
						"Hilux",
						uint16(2026),
						"White",
					).
					WillReturnResult(sqlmock.NewResult(10, 1))

				mock.ExpectQuery(sqlQuery(`
					SELECT ` + vehicleColumns + `
					FROM vehicles
					WHERE id = ?
				`)).
					WithArgs(uint64(10)).
					WillReturnRows(
						vehicleRow(
							10,
							1,
							"VIN",
							"VIN-TEST-001",
							"Toyota",
							"Hilux",
							2026,
							"White",
						),
					)

				mock.ExpectCommit()
			},
			wantCommit: true,
		},
		{
			name: "purchase item not found",
			setup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()

				mock.ExpectQuery(sqlQuery(`
					SELECT quantity
					FROM purchase_items
					WHERE id = ?
					FOR UPDATE
				`)).
					WithArgs(uint64(1)).
					WillReturnError(sql.ErrNoRows)

				mock.ExpectRollback()
			},
			wantErr: ErrPurchaseItemNotFound,
		},
		{
			name: "database error locking purchase item",
			setup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()

				mock.ExpectQuery(sqlQuery(`
					SELECT quantity
					FROM purchase_items
					WHERE id = ?
					FOR UPDATE
				`)).
					WithArgs(uint64(1)).
					WillReturnError(errors.New("database unavailable"))

				mock.ExpectRollback()
			},
			wantAnyErr: true,
		},
		{
			name: "vehicle quantity exceeded",
			setup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()

				mock.ExpectQuery(sqlQuery(`
					SELECT quantity
					FROM purchase_items
					WHERE id = ?
					FOR UPDATE
				`)).
					WithArgs(uint64(1)).
					WillReturnRows(
						sqlmock.NewRows([]string{"quantity"}).
							AddRow(uint32(1)),
					)

				mock.ExpectQuery(sqlQuery(`
					SELECT COUNT(*)
					FROM vehicles
					WHERE purchase_item_id = ?
				`)).
					WithArgs(uint64(1)).
					WillReturnRows(
						sqlmock.NewRows([]string{"COUNT(*)"}).
							AddRow(uint64(1)),
					)

				mock.ExpectRollback()
			},
			wantErr: ErrQuantityExceeded,
		},
		{
			name: "count vehicles database error",
			setup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()

				mock.ExpectQuery(sqlQuery(`
					SELECT quantity
					FROM purchase_items
					WHERE id = ?
					FOR UPDATE
				`)).
					WithArgs(uint64(1)).
					WillReturnRows(
						sqlmock.NewRows([]string{"quantity"}).
							AddRow(uint32(2)),
					)

				mock.ExpectQuery(sqlQuery(`
					SELECT COUNT(*)
					FROM vehicles
					WHERE purchase_item_id = ?
				`)).
					WithArgs(uint64(1)).
					WillReturnError(errors.New("count failed"))

				mock.ExpectRollback()
			},
			wantAnyErr: true,
		},
		{
			name: "duplicate identifier",
			setup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()

				mock.ExpectQuery(sqlQuery(`
					SELECT quantity
					FROM purchase_items
					WHERE id = ?
					FOR UPDATE
				`)).
					WithArgs(uint64(1)).
					WillReturnRows(
						sqlmock.NewRows([]string{"quantity"}).
							AddRow(uint32(2)),
					)

				mock.ExpectQuery(sqlQuery(`
					SELECT COUNT(*)
					FROM vehicles
					WHERE purchase_item_id = ?
				`)).
					WithArgs(uint64(1)).
					WillReturnRows(
						sqlmock.NewRows([]string{"COUNT(*)"}).
							AddRow(uint64(0)),
					)

				mock.ExpectExec(sqlQuery(`
					INSERT INTO vehicles (
						purchase_item_id,
						identifier_type,
						vehicle_identifier,
						brand,
						model,
						manufacturing_year,
						color
					)
					VALUES (?, ?, ?, ?, ?, ?, ?)
				`)).
					WithArgs(
						uint64(1),
						"VIN",
						"VIN-TEST-001",
						"Toyota",
						"Hilux",
						uint16(2026),
						"White",
					).
					WillReturnError(
						&mysql.MySQLError{
							Number:  1062,
							Message: "Duplicate entry",
						},
					)

				mock.ExpectRollback()
			},
			wantErr: ErrConflict,
		},
		{
			name: "foreign key violation",
			setup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()

				mock.ExpectQuery(sqlQuery(`
					SELECT quantity
					FROM purchase_items
					WHERE id = ?
					FOR UPDATE
				`)).
					WithArgs(uint64(1)).
					WillReturnRows(
						sqlmock.NewRows([]string{"quantity"}).
							AddRow(uint32(2)),
					)

				mock.ExpectQuery(sqlQuery(`
					SELECT COUNT(*)
					FROM vehicles
					WHERE purchase_item_id = ?
				`)).
					WithArgs(uint64(1)).
					WillReturnRows(
						sqlmock.NewRows([]string{"COUNT(*)"}).
							AddRow(uint64(0)),
					)

				mock.ExpectExec(sqlQuery(`
					INSERT INTO vehicles (
						purchase_item_id,
						identifier_type,
						vehicle_identifier,
						brand,
						model,
						manufacturing_year,
						color
					)
					VALUES (?, ?, ?, ?, ?, ?, ?)
				`)).
					WithArgs(
						uint64(1),
						"VIN",
						"VIN-TEST-001",
						"Toyota",
						"Hilux",
						uint16(2026),
						"White",
					).
					WillReturnError(
						&mysql.MySQLError{
							Number:  1452,
							Message: "Foreign key constraint fails",
						},
					)

				mock.ExpectRollback()
			},
			wantErr: ErrPurchaseItemNotFound,
		},
		{
			name: "insert database error",
			setup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()

				mock.ExpectQuery(sqlQuery(`
					SELECT quantity
					FROM purchase_items
					WHERE id = ?
					FOR UPDATE
				`)).
					WithArgs(uint64(1)).
					WillReturnRows(
						sqlmock.NewRows([]string{"quantity"}).
							AddRow(uint32(2)),
					)

				mock.ExpectQuery(sqlQuery(`
					SELECT COUNT(*)
					FROM vehicles
					WHERE purchase_item_id = ?
				`)).
					WithArgs(uint64(1)).
					WillReturnRows(
						sqlmock.NewRows([]string{"COUNT(*)"}).
							AddRow(uint64(0)),
					)

				mock.ExpectExec(sqlQuery(`
					INSERT INTO vehicles (
						purchase_item_id,
						identifier_type,
						vehicle_identifier,
						brand,
						model,
						manufacturing_year,
						color
					)
					VALUES (?, ?, ?, ?, ?, ?, ?)
				`)).
					WithArgs(
						uint64(1),
						"VIN",
						"VIN-TEST-001",
						"Toyota",
						"Hilux",
						uint16(2026),
						"White",
					).
					WillReturnError(errors.New("insert failed"))

				mock.ExpectRollback()
			},
			wantAnyErr: true,
		},
		{
			name: "begin transaction error",
			setup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin().
					WillReturnError(errors.New("begin failed"))
			},
			wantAnyErr: true,
		},
		{
			name: "last insert ID error",
			setup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()

				expectVehicleCreatePrerequisites(mock)

				mock.ExpectExec(sqlQuery(`
            INSERT INTO vehicles (
                purchase_item_id,
                identifier_type,
                vehicle_identifier,
                brand,
                model,
                manufacturing_year,
                color
            )
            VALUES (?, ?, ?, ?, ?, ?, ?)
        `)).
					WithArgs(
						uint64(1),
						"VIN",
						"VIN-TEST-001",
						"Toyota",
						"Hilux",
						uint16(2026),
						"White",
					).
					WillReturnResult(
						sqlmock.NewErrorResult(errors.New("last insert ID failed")),
					)

				mock.ExpectRollback()
			},
			wantAnyErr: true,
		},
		{
			name: "retrieve created vehicle error",
			setup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()

				expectVehicleCreatePrerequisites(mock)

				mock.ExpectExec(sqlQuery(`
            INSERT INTO vehicles (
                purchase_item_id,
                identifier_type,
                vehicle_identifier,
                brand,
                model,
                manufacturing_year,
                color
            )
            VALUES (?, ?, ?, ?, ?, ?, ?)
        `)).
					WithArgs(
						uint64(1),
						"VIN",
						"VIN-TEST-001",
						"Toyota",
						"Hilux",
						uint16(2026),
						"White",
					).
					WillReturnResult(sqlmock.NewResult(10, 1))

				mock.ExpectQuery(sqlQuery(`
            SELECT ` + vehicleColumns + `
            FROM vehicles
            WHERE id = ?
        `)).
					WithArgs(uint64(10)).
					WillReturnError(errors.New("retrieve failed"))

				mock.ExpectRollback()
			},
			wantAnyErr: true,
		},
		{
			name: "commit transaction error",
			setup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()

				expectVehicleCreatePrerequisites(mock)

				mock.ExpectExec(sqlQuery(`
            INSERT INTO vehicles (
                purchase_item_id,
                identifier_type,
                vehicle_identifier,
                brand,
                model,
                manufacturing_year,
                color
            )
            VALUES (?, ?, ?, ?, ?, ?, ?)
        `)).
					WithArgs(
						uint64(1),
						"VIN",
						"VIN-TEST-001",
						"Toyota",
						"Hilux",
						uint16(2026),
						"White",
					).
					WillReturnResult(sqlmock.NewResult(10, 1))

				mock.ExpectQuery(sqlQuery(`
            SELECT ` + vehicleColumns + `
            FROM vehicles
            WHERE id = ?
        `)).
					WithArgs(uint64(10)).
					WillReturnRows(
						vehicleRow(
							10,
							1,
							"VIN",
							"VIN-TEST-001",
							"Toyota",
							"Hilux",
							2026,
							"White",
						),
					)

				mock.ExpectCommit().
					WillReturnError(errors.New("commit failed"))
			},
			wantAnyErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, mock := newMockRepository(t)
			tt.setup(mock)

			vehicle, err := repository.Create(
				context.Background(),
				validVehicle(),
			)

			switch {
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf(
						"expected error %v, got %v",
						tt.wantErr,
						err,
					)
				}

			case tt.wantAnyErr:
				if err == nil {
					t.Fatal("expected an error, got nil")
				}

			default:
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			}

			if tt.wantCommit {
				if vehicle.ID != 10 {
					t.Errorf("expected ID 10, got %d", vehicle.ID)
				}

				if vehicle.PurchaseItemID != 1 {
					t.Errorf(
						"expected purchase_item_id 1, got %d",
						vehicle.PurchaseItemID,
					)
				}

				if vehicle.Brand == nil || *vehicle.Brand != "Toyota" {
					t.Errorf("unexpected brand: %v", vehicle.Brand)
				}

				if vehicle.ManufacturingYear == nil ||
					*vehicle.ManufacturingYear != 2026 {
					t.Errorf(
						"unexpected manufacturing year: %v",
						vehicle.ManufacturingYear,
					)
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet SQL expectations: %v", err)
			}
		})
	}
}

func TestRepositoryGetByID(t *testing.T) {
	tests := []struct {
		name    string
		id      uint64
		rows    *sqlmock.Rows
		wantErr error
	}{
		{
			name: "success",
			id:   10,
			rows: vehicleRow(
				10,
				1,
				"VIN",
				"VIN-TEST-001",
				"Toyota",
				"Hilux",
				2026,
				"White",
			),
		},
		{
			name:    "not found",
			id:      999,
			rows:    sqlmock.NewRows(vehicleTestColumns),
			wantErr: ErrNotFound,
		},
		{
			name: "nullable fields",
			id:   11,
			rows: vehicleRow(
				11,
				1,
				nil,
				nil,
				nil,
				nil,
				nil,
				nil,
			),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, mock := newMockRepository(t)

			mock.ExpectQuery(sqlQuery(`
				SELECT ` + vehicleColumns + `
				FROM vehicles
				WHERE id = ?
			`)).
				WithArgs(tt.id).
				WillReturnRows(tt.rows)

			vehicle, err := repository.GetByID(
				context.Background(),
				tt.id,
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf(
						"expected error %v, got %v",
						tt.wantErr,
						err,
					)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if tt.name == "nullable fields" {
				if vehicle.Brand != nil ||
					vehicle.Model != nil ||
					vehicle.Color != nil ||
					vehicle.ManufacturingYear != nil {
					t.Errorf(
						"expected nullable fields to be nil: %+v",
						vehicle,
					)
				}
			}

			if tt.name == "nullable fields" {
				if vehicle.Brand != nil ||
					vehicle.Model != nil ||
					vehicle.Color != nil ||
					vehicle.ManufacturingYear != nil {
					t.Errorf(
						"expected nullable fields to be nil: %+v",
						vehicle,
					)
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet SQL expectations: %v", err)
			}
		})
	}
}

func TestRepositoryList(t *testing.T) {
	repository, mock := newMockRepository(t)

	mock.ExpectQuery(sqlQuery(`
		SELECT `+vehicleColumns+`
		FROM vehicles
		ORDER BY id ASC
		LIMIT ? OFFSET ?
	`)).
		WithArgs(20, 0).
		WillReturnRows(
			vehicleRow(
				1,
				1,
				"VIN",
				"VIN-001",
				"Toyota",
				"Hilux",
				2026,
				"White",
			).
				AddRow(
					2,
					1,
					"VIN",
					"VIN-002",
					"Toyota",
					"Corolla",
					2025,
					"Black",
					time.Now(),
					time.Now(),
				),
		)

	vehicles, err := repository.List(
		context.Background(),
		ListVehiclesParams{
			Limit:  20,
			Offset: 0,
		},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(vehicles) != 2 {
		t.Fatalf("expected 2 vehicles, got %d", len(vehicles))
	}

	if vehicles[0].ID != 1 || vehicles[1].ID != 2 {
		t.Errorf("unexpected order: %+v", vehicles)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet SQL expectations: %v", err)
	}
}

func TestRepositoryListByPurchaseItemID(t *testing.T) {
	tests := []struct {
		name         string
		exists       bool
		wantErr      error
		wantVehicles int
	}{
		{
			name:         "existing item with vehicles",
			exists:       true,
			wantVehicles: 1,
		},
		{
			name:    "purchase item not found",
			exists:  false,
			wantErr: ErrPurchaseItemNotFound,
		},
		{
			name:   "existing item without vehicles",
			exists: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, mock := newMockRepository(t)

			mock.ExpectQuery(sqlQuery(`
				SELECT EXISTS (
					SELECT 1
					FROM purchase_items
					WHERE id = ?
				)
			`)).
				WithArgs(uint64(1)).
				WillReturnRows(
					sqlmock.NewRows([]string{"EXISTS"}).
						AddRow(tt.exists),
				)

			if tt.exists {
				rows := sqlmock.NewRows(vehicleTestColumns)

				if tt.wantVehicles == 1 {
					rows.AddRow(
						1,
						1,
						"VIN",
						"VIN-001",
						"Toyota",
						"Hilux",
						2026,
						"White",
						time.Now(),
						time.Now(),
					)
				}

				mock.ExpectQuery(sqlQuery(`
					SELECT `+vehicleColumns+`
					FROM vehicles
					WHERE purchase_item_id = ?
					ORDER BY id ASC
					LIMIT ? OFFSET ?
				`)).
					WithArgs(uint64(1), 20, 0).
					WillReturnRows(rows)
			}

			vehicles, err := repository.ListByPurchaseItemID(
				context.Background(),
				1,
				ListVehiclesParams{
					Limit:  20,
					Offset: 0,
				},
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf(
						"expected error %v, got %v",
						tt.wantErr,
						err,
					)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(vehicles) != tt.wantVehicles {
				t.Errorf(
					"expected %d vehicles, got %d",
					tt.wantVehicles,
					len(vehicles),
				)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet SQL expectations: %v", err)
			}
		})
	}
}

func TestScanVehicleInvalidManufacturingYear(t *testing.T) {
	repository, mock := newMockRepository(t)

	mock.ExpectQuery(sqlQuery(`
		SELECT ` + vehicleColumns + `
		FROM vehicles
		WHERE id = ?
	`)).
		WithArgs(uint64(1)).
		WillReturnRows(
			vehicleRow(
				1,
				1,
				nil,
				nil,
				nil,
				nil,
				10000,
				nil,
			),
		)

	rows, err := repository.db.QueryContext(
		context.Background(),
		`
			SELECT `+vehicleColumns+`
			FROM vehicles
			WHERE id = ?
		`,
		1,
	)
	if err != nil {
		t.Fatalf("query vehicle: %v", err)
	}
	defer rows.Close()

	if !rows.Next() {
		t.Fatal("expected a vehicle row")
	}

	vehicle, err := scanVehicle(rows)

	if err == nil {
		t.Fatal("expected invalid manufacturing year error")
	}

	if vehicle.ID != 0 {
		t.Errorf("expected empty vehicle, got %+v", vehicle)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet SQL expectations: %v", err)
	}
}

func TestMapDatabaseError(t *testing.T) {
	tests := []struct {
		name         string
		input        error
		wantErr      error
		wantCommit   bool
		wantAnyError bool
	}{
		{
			name: "duplicate key",
			input: &mysql.MySQLError{
				Number: 1062,
			},
			wantErr: ErrConflict,
		},
		{
			name: "foreign key",
			input: &mysql.MySQLError{
				Number: 1452,
			},
			wantErr: ErrPurchaseItemNotFound,
		},
		{
			name:         "unmapped error",
			input:        errors.New("unexpected database error"),
			wantAnyError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := mapDatabaseError(tt.input)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf(
						"expected error %v, got %v",
						tt.wantErr,
						err,
					)
				}
			} else if err == nil {
				t.Fatal("expected database error")
			}
		})
	}
}

func TestRepositoryListDatabaseError(t *testing.T) {
	repository, mock := newMockRepository(t)

	mock.ExpectQuery(sqlQuery(`
		SELECT `+vehicleColumns+`
		FROM vehicles
		ORDER BY id ASC
		LIMIT ? OFFSET ?
	`)).
		WithArgs(20, 0).
		WillReturnError(errors.New("query failed"))

	_, err := repository.List(
		context.Background(),
		ListVehiclesParams{
			Limit:  20,
			Offset: 0,
		},
	)

	if err == nil {
		t.Fatal("expected error")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet SQL expectations: %v", err)
	}
}

func TestRepositoryListByPurchaseItemDatabaseError(t *testing.T) {
	repository, mock := newMockRepository(t)

	mock.ExpectQuery(sqlQuery(`
		SELECT EXISTS (
			SELECT 1
			FROM purchase_items
			WHERE id = ?
		)
	`)).
		WithArgs(uint64(1)).
		WillReturnError(errors.New("existence check failed"))

	_, err := repository.ListByPurchaseItemID(
		context.Background(),
		1,
		ListVehiclesParams{
			Limit:  20,
			Offset: 0,
		},
	)

	if err == nil {
		t.Fatal("expected error")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet SQL expectations: %v", err)
	}
}

func expectVehicleCreatePrerequisites(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(sqlQuery(`
        SELECT quantity
        FROM purchase_items
        WHERE id = ?
        FOR UPDATE
    `)).
		WithArgs(uint64(1)).
		WillReturnRows(
			sqlmock.NewRows([]string{"quantity"}).
				AddRow(uint32(2)),
		)

	mock.ExpectQuery(sqlQuery(`
        SELECT COUNT(*)
        FROM vehicles
        WHERE purchase_item_id = ?
    `)).
		WithArgs(uint64(1)).
		WillReturnRows(
			sqlmock.NewRows([]string{"COUNT(*)"}).
				AddRow(uint64(0)),
		)
}
