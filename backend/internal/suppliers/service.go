package suppliers

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"
)

const (
	minListLimit = 1
	maxListLimit = 100
	defaultLimit = 20

	maxTaxIDLength     = 20
	maxLegalNameLength = 200
	maxTradeNameLength = 200
	maxEmailLength     = 254
	maxPhoneLength     = 30
)

type Service struct {
	repository SupplierRepository
}

func NewService(repository SupplierRepository) *Service {
	return &Service{
		repository: repository,
	}
}

func (s *Service) Create(
	ctx context.Context,
	input CreateSupplierInput,
) (Supplier, error) {
	supplier, err := normalizeSupplierInput(input)
	if err != nil {
		return Supplier{}, err
	}

	return s.repository.Create(ctx, supplier)
}

func (s *Service) GetByID(
	ctx context.Context,
	id uint64,
) (Supplier, error) {
	if id == 0 {
		return Supplier{}, fmt.Errorf(
			"%w: id must be greater than zero",
			ErrValidation,
		)
	}

	return s.repository.GetByID(ctx, id)
}

func (s *Service) List(
	ctx context.Context,
	params ListSuppliersParams,
) ([]Supplier, error) {
	if params.Limit == 0 {
		params.Limit = defaultLimit
	}

	if params.Limit < minListLimit || params.Limit > maxListLimit {
		return nil, fmt.Errorf(
			"%w: limit must be between %d and %d",
			ErrValidation,
			minListLimit,
			maxListLimit,
		)
	}

	if params.Offset < 0 {
		return nil, fmt.Errorf(
			"%w: offset cannot be negative",
			ErrValidation,
		)
	}

	return s.repository.List(ctx, params)
}

func normalizeSupplierInput(
	input CreateSupplierInput,
) (Supplier, error) {
	legalName := strings.TrimSpace(input.LegalName)

	if legalName == "" {
		return Supplier{}, fmt.Errorf(
			"%w: legal_name is required",
			ErrValidation,
		)
	}

	if utf8.RuneCountInString(legalName) > maxLegalNameLength {
		return Supplier{}, fmt.Errorf(
			"%w: legal_name exceeds %d characters",
			ErrValidation,
			maxLegalNameLength,
		)
	}

	taxID, err := normalizeOptionalString(
		input.TaxID,
		maxTaxIDLength,
		"tax_id",
	)
	if err != nil {
		return Supplier{}, err
	}

	tradeName, err := normalizeOptionalString(
		input.TradeName,
		maxTradeNameLength,
		"trade_name",
	)
	if err != nil {
		return Supplier{}, err
	}

	email, err := normalizeOptionalString(
		input.Email,
		maxEmailLength,
		"email",
	)
	if err != nil {
		return Supplier{}, err
	}

	phone, err := normalizeOptionalString(
		input.Phone,
		maxPhoneLength,
		"phone",
	)
	if err != nil {
		return Supplier{}, err
	}

	if email != nil {
		address, err := mail.ParseAddress(*email)
		if err != nil || address.Address != *email {
			return Supplier{}, fmt.Errorf(
				"%w: email has an invalid format",
				ErrValidation,
			)
		}
	}

	return Supplier{
		TaxID:     taxID,
		LegalName: legalName,
		TradeName: tradeName,
		Email:     email,
		Phone:     phone,
		IsActive:  true,
	}, nil
}

func normalizeOptionalString(
	value string,
	maxLength int,
	field string,
) (*string, error) {
	normalized := strings.TrimSpace(value)

	if normalized == "" {
		return nil, nil
	}

	if utf8.RuneCountInString(normalized) > maxLength {
		return nil, fmt.Errorf(
			"%w: %s exceeds %d characters",
			ErrValidation,
			field,
			maxLength,
		)
	}

	return &normalized, nil
}
