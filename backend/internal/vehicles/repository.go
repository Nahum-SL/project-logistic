package vehicles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	mysql "github.com/go-sql-driver/mysql"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

var _ VehicleRepository = (*Repository)(nil)

type scanner interface {
	Scan(dest ...any) error
}

const vehicleColumns = `
	id,
	purchase_item_id,
	identifier_type,
	vehicle_identifier,
	brand,
	model,
	manufacturing_year,
	color,
	created_at,
	updated_at
`

func scanVehicle(row scanner) (Vehicle, error) {
	var vehicle Vehicle
	var identifierType sql.NullString
	var vehicleIdentifier sql.NullString
	var brand sql.NullString
	var model sql.NullString
	var manufacturingYear sql.NullInt64
	var color sql.NullString

	err := row.Scan(
		&vehicle.ID,
		&vehicle.PurchaseItemID,
		&identifierType,
		&vehicleIdentifier,
		&brand,
		&model,
		&manufacturingYear,
		&color,
		&vehicle.CreatedAt,
		&vehicle.UpdatedAt,
	)
	if err != nil {
		return Vehicle{}, err
	}

	if identifierType.Valid {
		vehicle.IdentifierType = &identifierType.String
	}

	if vehicleIdentifier.Valid {
		vehicle.VehicleIdentifier = &vehicleIdentifier.String
	}

	if brand.Valid {
		vehicle.Brand = &brand.String
	}

	if model.Valid {
		vehicle.Model = &model.String
	}

	if manufacturingYear.Valid {
		if manufacturingYear.Int64 < 0 || manufacturingYear.Int64 > 9999 {
			return Vehicle{}, fmt.Errorf(
				"invalid manufacturing_year stored in database: %d",
				manufacturingYear.Int64,
			)
		}

		year := uint16(manufacturingYear.Int64)
		vehicle.ManufacturingYear = &year
	}

	if color.Valid {
		vehicle.Color = &color.String
	}

	return vehicle, nil
}

func (r *Repository) Create(ctx context.Context, vehicle Vehicle) (Vehicle, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Vehicle{}, fmt.Errorf("begin vehicle transaction: %w", err)
	}

	defer func() {
		_ = tx.Rollback()
	}()

	var quantity uint32

	err = tx.QueryRowContext(
		ctx,
		`
			SELECT quantity
			FROM purchase_items
			WHERE id = ?
			FOR UPDATE
		`,
		vehicle.PurchaseItemID,
	).Scan(&quantity)

	if errors.Is(err, sql.ErrNoRows) {
		return Vehicle{}, ErrPurchaseItemNotFound
	}

	if err != nil {
		return Vehicle{}, fmt.Errorf("lock purchase item: %w", err)
	}

	var currentCount uint64

	err = tx.QueryRowContext(
		ctx,
		`
			SELECT COUNT(*)
			FROM vehicles
			WHERE purchase_item_id = ?
		`,
		vehicle.PurchaseItemID,
	).Scan(&currentCount)

	if err != nil {
		return Vehicle{}, fmt.Errorf("count purchase item vehicles: %w", err)
	}

	if currentCount >= uint64(quantity) {
		return Vehicle{}, ErrQuantityExceeded
	}

	result, err := tx.ExecContext(
		ctx,
		`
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
		`,
		vehicle.PurchaseItemID,
		vehicle.IdentifierType,
		vehicle.VehicleIdentifier,
		vehicle.Brand,
		vehicle.Model,
		vehicle.ManufacturingYear,
		vehicle.Color,
	)

	if err != nil {
		return Vehicle{}, mapDatabaseError(err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return Vehicle{}, fmt.Errorf("get inserted vehicle ID: %w", err)
	}

	if id <= 0 {
		return Vehicle{}, fmt.Errorf("invalid inserted vehicle ID: %d", id)
	}

	created, err := getVehicleByID(ctx, tx, uint64(id))
	if err != nil {
		return Vehicle{}, fmt.Errorf("retrieve created vehicle: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Vehicle{}, fmt.Errorf("commit vehicle transaction: %w", err)
	}

	return created, nil
}

func (r *Repository) GetByID(ctx context.Context, id uint64) (Vehicle, error) {
	vehicle, err := scanVehicle(
		r.db.QueryRowContext(
			ctx,
			`
				SELECT `+vehicleColumns+`
				FROM vehicles
				WHERE id = ?
			`,
			id,
		),
	)

	if errors.Is(err, sql.ErrNoRows) {
		return Vehicle{}, ErrNotFound
	}

	if err != nil {
		return Vehicle{}, fmt.Errorf("get vehicle by ID: %w", err)
	}

	return vehicle, nil
}

func (r *Repository) List(
	ctx context.Context,
	params ListVehiclesParams,
) ([]Vehicle, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`
			SELECT `+vehicleColumns+`
			FROM vehicles
			ORDER BY id ASC
			LIMIT ? OFFSET ?
		`,
		params.Limit,
		params.Offset,
	)

	if err != nil {
		return nil, fmt.Errorf("list vehicles: %w", err)
	}

	defer rows.Close()

	vehicles, err := scanVehicles(rows)
	if err != nil {
		return nil, fmt.Errorf("scan vehicles: %w", err)
	}

	return vehicles, nil
}

func (r *Repository) ListByPurchaseItemID(
	ctx context.Context,
	purchaseItemID uint64,
	params ListVehiclesParams,
) ([]Vehicle, error) {
	var exists bool

	err := r.db.QueryRowContext(
		ctx,
		`
			SELECT EXISTS (
				SELECT 1
				FROM purchase_items
				WHERE id = ?
			)
		`,
		purchaseItemID,
	).Scan(&exists)

	if err != nil {
		return nil, fmt.Errorf("check purchase item existence: %w", err)
	}

	if !exists {
		return nil, ErrPurchaseItemNotFound
	}

	rows, err := r.db.QueryContext(
		ctx,
		`
			SELECT `+vehicleColumns+`
			FROM vehicles
			WHERE purchase_item_id = ?
			ORDER BY id ASC
			LIMIT ? OFFSET ?
		`,
		purchaseItemID,
		params.Limit,
		params.Offset,
	)

	if err != nil {
		return nil, fmt.Errorf("list purchase item vehicles: %w", err)
	}

	defer rows.Close()

	vehicles, err := scanVehicles(rows)
	if err != nil {
		return nil, fmt.Errorf("scan purchase item vehicles: %w", err)
	}

	return vehicles, nil
}

func scanVehicles(rows *sql.Rows) ([]Vehicle, error) {
	vehicles := make([]Vehicle, 0)

	for rows.Next() {
		vehicle, err := scanVehicle(rows)
		if err != nil {
			return nil, err
		}

		vehicles = append(vehicles, vehicle)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return vehicles, nil
}

func getVehicleByID(
	ctx context.Context,
	tx *sql.Tx,
	id uint64,
) (Vehicle, error) {
	vehicle, err := scanVehicle(
		tx.QueryRowContext(
			ctx,
			`
				SELECT `+vehicleColumns+`
				FROM vehicles
				WHERE id = ?
			`,
			id,
		),
	)

	if err != nil {
		return Vehicle{}, err
	}

	return vehicle, nil
}

func mapDatabaseError(err error) error {
	var mysqlErr *mysql.MySQLError

	if errors.As(err, &mysqlErr) {
		switch mysqlErr.Number {
		case 1062:
			return fmt.Errorf("%w: %v", ErrConflict, err)
		case 1452:
			return fmt.Errorf("%w: %v", ErrPurchaseItemNotFound, err)
		}
	}

	return err
}
