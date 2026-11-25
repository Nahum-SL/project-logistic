package purchases

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	defaultCurrencyCode = "USD"
	defaultPageLimit    = 20
	maxPageLimit        = 100
)

type Service struct {
	repository PurchaseRepository
}

func NewService(repository PurchaseRepository) *Service {
	return &Service{
		repository: repository,
	}
}

func (s *Service) Create(ctx context.Context, input CreatePurchaseInput) (Purchase, error) {
	if input.SupplierID == 0 {
		return Purchase{}, fmt.Errorf("%w: supplier_id is required", ErrValidation)
	}

	currencyCode := strings.ToUpper(strings.TrimSpace(input.CurrencyCode))
	if currencyCode == "" {
		currencyCode = defaultCurrencyCode
	}

	if !isCurrencyCodeValid(currencyCode) {
		return Purchase{}, fmt.Errorf(
			"%w: currency_code must contain exactly three ASCII letters",
			ErrValidation,
		)
	}

	var exchangeRate *string

	if input.ExchangeRate != nil {
		normalized, err := normalizeDecimal(*input.ExchangeRate, 18, 6, false)
		if err != nil {
			return Purchase{}, fmt.Errorf("%w: exchange_rate %v", ErrValidation, err)
		}

		exchangeRate = &normalized
	}

	var purchaseDate *time.Time

	if input.PurchaseDate != nil {
		value := strings.TrimSpace(*input.PurchaseDate)

		parsed, err := time.Parse("2006-01-02", value)
		if err != nil {
			return Purchase{}, fmt.Errorf(
				"%w: purchase_date must use YYYY-MM-DD format",
				ErrValidation,
			)
		}

		purchaseDate = &parsed
	}

	items := make([]PurchaseItem, 0, len(input.Items))

	for i, item := range input.Items {
		description := strings.TrimSpace(item.Description)

		if description == "" {
			return Purchase{}, fmt.Errorf(
				"%w: items[%d].description is required",
				ErrValidation,
				i,
			)
		}

		if utf8.RuneCountInString(description) > 255 {
			return Purchase{}, fmt.Errorf(
				"%w: items[%d].description must not exceed 255 characters",
				ErrValidation,
				i,
			)
		}

		if item.Quantity == 0 {
			return Purchase{}, fmt.Errorf(
				"%w: items[%d].quantity must be greater than zero",
				ErrValidation,
				i,
			)
		}

		unitPrice, err := normalizeDecimal(item.UnitPrice, 15, 2, true)
		if err != nil {
			return Purchase{}, fmt.Errorf(
				"%w: items[%d].unit_price %v",
				ErrValidation,
				i,
				err,
			)
		}

		items = append(items, PurchaseItem{
			Description: description,
			Quantity:    item.Quantity,
			UnitPrice:   unitPrice,
		})
	}

	purchase := Purchase{
		SupplierID:   input.SupplierID,
		CurrencyCode: currencyCode,
		ExchangeRate: exchangeRate,
		PurchaseDate: purchaseDate,
		Items:        items,
	}

	return s.repository.Create(ctx, purchase)
}

func (s *Service) GetByID(ctx context.Context, id uint64) (Purchase, error) {
	if id == 0 {
		return Purchase{}, fmt.Errorf("%w: id must be greater than zero", ErrValidation)
	}

	return s.repository.GetByID(ctx, id)
}

func (s *Service) List(ctx context.Context, params ListPurchasesParams) ([]Purchase, error) {
	if params.Limit == 0 {
		params.Limit = defaultPageLimit
	}

	if params.Limit < 1 || params.Limit > maxPageLimit {
		return nil, fmt.Errorf(
			"%w: limit must be between 1 and %d",
			ErrValidation,
			maxPageLimit,
		)
	}

	if params.Offset < 0 {
		return nil, fmt.Errorf("%w: offset must not be negative", ErrValidation)
	}

	return s.repository.List(ctx, params)
}

func isCurrencyCodeValid(value string) bool {
	if len(value) != 3 {
		return false
	}

	for _, char := range value {
		if char < 'A' || char > 'Z' {
			return false
		}
	}

	return true
}

func normalizeDecimal(value string, precision, scale int, allowZero bool) (string, error) {
	value = strings.TrimSpace(value)

	if value == "" {
		return "", fmt.Errorf("must not be empty")
	}

	integerPart, fractionalPart, hasDecimal := strings.Cut(value, ".")

	if integerPart == "" || (hasDecimal && fractionalPart == "") {
		return "", fmt.Errorf("must be a valid decimal number")
	}

	if !containsASCIIDigits(integerPart) {
		return "", fmt.Errorf("must contain only decimal digits")
	}

	if hasDecimal && !containsASCIIDigits(fractionalPart) {
		return "", fmt.Errorf("must contain only decimal digits")
	}

	if len(fractionalPart) > scale {
		return "", fmt.Errorf("must not exceed %d decimal places", scale)
	}

	integerPart = strings.TrimLeft(integerPart, "0")
	if integerPart == "" {
		integerPart = "0"
	}

	maxIntegerDigits := precision - scale

	if len(integerPart) > maxIntegerDigits {
		return "", fmt.Errorf("exceeds the maximum supported value")
	}

	fractionalPart += strings.Repeat("0", scale-len(fractionalPart))

	isZero := integerPart == "0" && strings.Trim(fractionalPart, "0") == ""

	if !allowZero && isZero {
		return "", fmt.Errorf("must be greater than zero")
	}

	return integerPart + "." + fractionalPart, nil
}

func containsASCIIDigits(value string) bool {
	if value == "" {
		return false
	}

	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}

	return true
}
