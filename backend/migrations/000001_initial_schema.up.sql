
CREATE TABLE suppliers (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    tax_id VARCHAR(20) NULL,
    legal_name VARCHAR(200) NOT NULL,
    trade_name VARCHAR(200) NULL,
    email VARCHAR(254) NULL,
    phone VARCHAR(30) NULL,
    is_active TINYINT(1) NOT NULL DEFAULT 1,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
        ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),
    UNIQUE KEY uq_suppliers_tax_id (tax_id),
    KEY idx_suppliers_legal_name (legal_name),

    CONSTRAINT chk_suppliers_legal_name
        CHECK (CHAR_LENGTH(TRIM(legal_name)) > 0)
) ENGINE=InnoDB
  DEFAULT CHARACTER SET=utf8mb4
  COLLATE=utf8mb4_unicode_ci;


CREATE TABLE purchases (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    supplier_id BIGINT UNSIGNED NOT NULL,
    currency_code CHAR(3) NOT NULL,
    exchange_rate DECIMAL(18,6) NULL,
    purchase_date DATE NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
        ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),
    KEY idx_purchases_supplier_id (supplier_id),
    KEY idx_purchases_purchase_date (purchase_date),

    CONSTRAINT fk_purchases_supplier
        FOREIGN KEY (supplier_id)
        REFERENCES suppliers (id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT,

    CONSTRAINT chk_purchases_exchange_rate
        CHECK (exchange_rate IS NULL OR exchange_rate > 0)
) ENGINE=InnoDB
  DEFAULT CHARACTER SET=utf8mb4
  COLLATE=utf8mb4_unicode_ci;

CREATE TABLE purchase_items (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    purchase_id BIGINT UNSIGNED NOT NULL,
    description VARCHAR(255) NOT NULL,
    quantity INT UNSIGNED NOT NULL,
    unit_price DECIMAL(15,2) NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
        ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),
    KEY idx_purchase_items_purchase_id (purchase_id),

    CONSTRAINT fk_purchase_items_purchase
        FOREIGN KEY (purchase_id)
        REFERENCES purchases (id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT,

    CONSTRAINT chk_purchase_items_quantity
        CHECK (quantity > 0),

    CONSTRAINT chk_purchase_items_unit_price
        CHECK (unit_price >= 0),

    CONSTRAINT chk_purchase_items_description
        CHECK (CHAR_LENGTH(TRIM(description)) > 0)
) ENGINE=InnoDB
  DEFAULT CHARACTER SET=utf8mb4
  COLLATE=utf8mb4_unicode_ci;


CREATE TABLE vehicles (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    purchase_item_id BIGINT UNSIGNED NOT NULL,
    identifier_type VARCHAR(30) NULL,
    vehicle_identifier VARCHAR(100) NULL,
    brand VARCHAR(100) NULL,
    model VARCHAR(150) NULL,
    manufacturing_year SMALLINT UNSIGNED NULL,
    color VARCHAR(60) NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
        ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),
    UNIQUE KEY uq_vehicles_identifier (
        identifier_type,
        vehicle_identifier
    ),
    KEY idx_vehicles_purchase_item_id (purchase_item_id),

    CONSTRAINT fk_vehicles_purchase_item
        FOREIGN KEY (purchase_item_id)
        REFERENCES purchase_items (id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT,

    CONSTRAINT chk_vehicles_identifier_pair
        CHECK (
            (identifier_type IS NULL AND vehicle_identifier IS NULL)
            OR
            (
                identifier_type IS NOT NULL
                AND vehicle_identifier IS NOT NULL
                AND CHAR_LENGTH(TRIM(identifier_type)) > 0
                AND CHAR_LENGTH(TRIM(vehicle_identifier)) > 0
            )
        )
) ENGINE=InnoDB
  DEFAULT CHARACTER SET=utf8mb4
  COLLATE=utf8mb4_unicode_ci;