package suppliers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	mysql "github.com/go-sql-driver/mysql"
)

const (
	createSupplierQuery = `
		INSERT INTO suppliers (
			tax_id,
			legal_name,
			trade_name,
			email,
			phone,
			is_active
		) VALUES (?, ?, ?, ?, ?, ?)
	`

	getSupplierByIDQuery = `
		SELECT
			id,
			tax_id,
			legal_name,
			trade_name,
			email,
			phone,
			is_active,
			created_at,
			updated_at
		FROM suppliers
		WHERE id = ?
	`

	listSuppliersQuery = `
		SELECT
			id,
			tax_id,
			legal_name,
			trade_name,
			email,
			phone,
			is_active,
			created_at,
			updated_at
		FROM suppliers
		ORDER BY id ASC
		LIMIT ? OFFSET ?
	`
)

type Repository struct {
	db *sql.DB
}

var _ SupplierRepository = (*Repository)(nil)

func NewRepository(db *sql.DB) *Repository {
	return &Repository{
		db: db,
	}
}

func (r *Repository) Create(
	ctx context.Context,
	supplier Supplier,
) (Supplier, error) {
	result, err := r.db.ExecContext(
		ctx,
		createSupplierQuery,
		supplier.TaxID,
		supplier.LegalName,
		supplier.TradeName,
		supplier.Email,
		supplier.Phone,
		supplier.IsActive,
	)
	if err != nil {
		return Supplier{}, translateDatabaseError(err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return Supplier{}, fmt.Errorf("get inserted supplier ID: %w", err)
	}

	if id <= 0 {
		return Supplier{}, fmt.Errorf("invalid inserted supplier ID: %d", id)
	}

	created, err := r.GetByID(ctx, uint64(id))
	if err != nil {
		return Supplier{}, fmt.Errorf("retrieve created supplier: %w", err)
	}

	return created, nil
}

func (r *Repository) GetByID(
	ctx context.Context,
	id uint64,
) (Supplier, error) {
	var supplier Supplier

	var taxID sql.NullString
	var tradeName sql.NullString
	var email sql.NullString
	var phone sql.NullString

	err := r.db.QueryRowContext(
		ctx,
		getSupplierByIDQuery,
		id,
	).Scan(
		&supplier.ID,
		&taxID,
		&supplier.LegalName,
		&tradeName,
		&email,
		&phone,
		&supplier.IsActive,
		&supplier.CreatedAt,
		&supplier.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Supplier{}, ErrNotFound
	}
	if err != nil {
		return Supplier{}, fmt.Errorf("query supplier by ID: %w", err)
	}

	supplier.TaxID = nullStringToPointer(taxID)
	supplier.TradeName = nullStringToPointer(tradeName)
	supplier.Email = nullStringToPointer(email)
	supplier.Phone = nullStringToPointer(phone)

	return supplier, nil
}

func (r *Repository) List(
	ctx context.Context,
	params ListSuppliersParams,
) ([]Supplier, error) {
	rows, err := r.db.QueryContext(
		ctx,
		listSuppliersQuery,
		params.Limit,
		params.Offset,
	)
	if err != nil {
		return nil, fmt.Errorf("query suppliers: %w", err)
	}
	defer rows.Close()

	suppliers := make([]Supplier, 0)

	for rows.Next() {
		var supplier Supplier

		var taxID sql.NullString
		var tradeName sql.NullString
		var email sql.NullString
		var phone sql.NullString

		if err := rows.Scan(
			&supplier.ID,
			&taxID,
			&supplier.LegalName,
			&tradeName,
			&email,
			&phone,
			&supplier.IsActive,
			&supplier.CreatedAt,
			&supplier.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan supplier: %w", err)
		}

		supplier.TaxID = nullStringToPointer(taxID)
		supplier.TradeName = nullStringToPointer(tradeName)
		supplier.Email = nullStringToPointer(email)
		supplier.Phone = nullStringToPointer(phone)

		suppliers = append(suppliers, supplier)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate suppliers: %w", err)
	}

	return suppliers, nil
}

func nullStringToPointer(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}

	return &value.String
}

func translateDatabaseError(err error) error {
	var mysqlErr *mysql.MySQLError

	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		return fmt.Errorf("%w: %w", ErrConflict, err)
	}

	return fmt.Errorf("database operation: %w", err)
}
