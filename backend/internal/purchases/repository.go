package purchases

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	mysql "github.com/go-sql-driver/mysql"
)

const (
	createPurchaseQuery = `
		INSERT INTO purchases (
			supplier_id,
			currency_code,
			exchange_rate,
			purchase_date
		) VALUES (?, ?, ?, ?)
	`

	createPurchaseItemQuery = `
		INSERT INTO purchase_items (
			purchase_id,
			description,
			quantity,
			unit_price
		) VALUES (?, ?, ?, ?)
	`

	getPurchaseByIDQuery = `
		SELECT
			id,
			supplier_id,
			currency_code,
			exchange_rate,
			purchase_date,
			created_at,
			updated_at
		FROM purchases
		WHERE id = ?
	`

	getPurchaseItemsByIDQuery = `
		SELECT
			id,
			purchase_id,
			description,
			quantity,
			unit_price,
			created_at,
			updated_at
		FROM purchase_items
		WHERE purchase_id = ?
		ORDER BY id ASC
	`

	listPurchasesQuery = `
		SELECT
			id,
			supplier_id,
			currency_code,
			exchange_rate,
			purchase_date,
			created_at,
			updated_at
		FROM purchases
		ORDER BY id ASC
		LIMIT ? OFFSET ?
	`
)

type Repository struct {
	db *sql.DB
}

type dbtx interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

var _ PurchaseRepository = (*Repository)(nil)

func NewRepository(db *sql.DB) *Repository {
	return &Repository{
		db: db,
	}
}

func (r *Repository) Create(
	ctx context.Context,
	purchase Purchase,
) (Purchase, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Purchase{}, fmt.Errorf("begin purchase transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	result, err := tx.ExecContext(
		ctx,
		createPurchaseQuery,
		purchase.SupplierID,
		purchase.CurrencyCode,
		purchase.ExchangeRate,
		purchase.PurchaseDate,
	)
	if err != nil {
		return Purchase{}, translatePurchaseDatabaseError(err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return Purchase{}, fmt.Errorf("get inserted purchase ID: %w", err)
	}
	if id <= 0 {
		return Purchase{}, fmt.Errorf("invalid inserted purchase ID: %d", id)
	}

	for i, item := range purchase.Items {
		_, err := tx.ExecContext(
			ctx,
			createPurchaseItemQuery,
			uint64(id),
			item.Description,
			item.Quantity,
			item.UnitPrice,
		)
		if err != nil {
			return Purchase{}, fmt.Errorf(
				"insert purchase item %d: %w",
				i,
				translatePurchaseDatabaseError(err),
			)
		}
	}

	created, err := getPurchaseByID(ctx, tx, uint64(id))
	if err != nil {
		return Purchase{}, fmt.Errorf("retrieve created purchase: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Purchase{}, fmt.Errorf("commit purchase transaction: %w", err)
	}

	return created, nil
}

func (r *Repository) GetByID(
	ctx context.Context,
	id uint64,
) (Purchase, error) {
	return getPurchaseByID(ctx, r.db, id)
}

func getPurchaseByID(
	ctx context.Context,
	queryer dbtx,
	id uint64,
) (Purchase, error) {
	var purchase Purchase
	var exchangeRate sql.NullString
	var purchaseDate sql.NullTime

	err := queryer.QueryRowContext(
		ctx,
		getPurchaseByIDQuery,
		id,
	).Scan(
		&purchase.ID,
		&purchase.SupplierID,
		&purchase.CurrencyCode,
		&exchangeRate,
		&purchaseDate,
		&purchase.CreatedAt,
		&purchase.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Purchase{}, ErrNotFound
	}
	if err != nil {
		return Purchase{}, fmt.Errorf("query purchase by ID: %w", err)
	}

	if exchangeRate.Valid {
		purchase.ExchangeRate = &exchangeRate.String
	}

	if purchaseDate.Valid {
		date := purchaseDate.Time
		purchase.PurchaseDate = &date
	}

	items, err := getPurchaseItems(ctx, queryer, id)
	if err != nil {
		return Purchase{}, fmt.Errorf("query purchase items: %w", err)
	}

	purchase.Items = items

	return purchase, nil
}

func getPurchaseItems(
	ctx context.Context,
	queryer dbtx,
	purchaseID uint64,
) ([]PurchaseItem, error) {
	rows, err := queryer.QueryContext(
		ctx,
		getPurchaseItemsByIDQuery,
		purchaseID,
	)
	if err != nil {
		return nil, fmt.Errorf("query purchase items: %w", err)
	}
	defer rows.Close()

	items := make([]PurchaseItem, 0)

	for rows.Next() {
		var item PurchaseItem

		if err := rows.Scan(
			&item.ID,
			&item.PurchaseID,
			&item.Description,
			&item.Quantity,
			&item.UnitPrice,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan purchase item: %w", err)
		}

		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate purchase items: %w", err)
	}

	return items, nil
}

func (r *Repository) List(
	ctx context.Context,
	params ListPurchasesParams,
) ([]Purchase, error) {
	rows, err := r.db.QueryContext(
		ctx,
		listPurchasesQuery,
		params.Limit,
		params.Offset,
	)
	if err != nil {
		return nil, fmt.Errorf("query purchases: %w", err)
	}
	defer rows.Close()

	purchases := make([]Purchase, 0)

	for rows.Next() {
		purchase, err := scanPurchase(rows)
		if err != nil {
			return nil, fmt.Errorf("scan purchase: %w", err)
		}

		purchases = append(purchases, purchase)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate purchases: %w", err)
	}

	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close purchase rows: %w", err)
	}

	if len(purchases) == 0 {
		return purchases, nil
	}

	if err := r.loadPurchaseItems(ctx, purchases); err != nil {
		return nil, err
	}

	return purchases, nil
}

func scanPurchase(rows *sql.Rows) (Purchase, error) {
	var purchase Purchase
	var exchangeRate sql.NullString
	var purchaseDate sql.NullTime

	err := rows.Scan(
		&purchase.ID,
		&purchase.SupplierID,
		&purchase.CurrencyCode,
		&exchangeRate,
		&purchaseDate,
		&purchase.CreatedAt,
		&purchase.UpdatedAt,
	)
	if err != nil {
		return Purchase{}, err
	}

	if exchangeRate.Valid {
		purchase.ExchangeRate = &exchangeRate.String
	}

	if purchaseDate.Valid {
		date := purchaseDate.Time
		purchase.PurchaseDate = &date
	}

	purchase.Items = make([]PurchaseItem, 0)

	return purchase, nil
}

func (r *Repository) loadPurchaseItems(
	ctx context.Context,
	purchases []Purchase,
) error {
	placeholders := make([]string, len(purchases))
	args := make([]any, len(purchases))

	purchaseIndexes := make(map[uint64]int, len(purchases))

	for i, purchase := range purchases {
		placeholders[i] = "?"
		args[i] = purchase.ID
		purchaseIndexes[purchase.ID] = i
	}

	query := `
		SELECT
			id,
			purchase_id,
			description,
			quantity,
			unit_price,
			created_at,
			updated_at
		FROM purchase_items
		WHERE purchase_id IN (` + strings.Join(placeholders, ", ") + `)
		ORDER BY purchase_id ASC, id ASC
	`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("query purchase items: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var item PurchaseItem

		if err := rows.Scan(
			&item.ID,
			&item.PurchaseID,
			&item.Description,
			&item.Quantity,
			&item.UnitPrice,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return fmt.Errorf("scan purchase item: %w", err)
		}

		index, exists := purchaseIndexes[item.PurchaseID]
		if !exists {
			return fmt.Errorf(
				"purchase item references unexpected purchase ID %d",
				item.PurchaseID,
			)
		}

		purchases[index].Items = append(
			purchases[index].Items,
			item,
		)
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate purchase items: %w", err)
	}

	return nil
}

func translatePurchaseDatabaseError(err error) error {
	var mysqlErr *mysql.MySQLError

	if errors.As(err, &mysqlErr) {
		switch mysqlErr.Number {
		case 1452:
			return fmt.Errorf("%w: %w", ErrSupplierNotFound, err)
		}
	}

	return fmt.Errorf("database operation: %w", err)
}
