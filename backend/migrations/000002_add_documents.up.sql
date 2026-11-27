CREATE TABLE documents (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    document_type VARCHAR(60) NOT NULL,
    document_number VARCHAR(100) NULL,
    title VARCHAR(200) NOT NULL,
    issue_date DATE NULL,
    expiration_date DATE NULL,
    original_filename VARCHAR(255) NULL,
    mime_type VARCHAR(127) NULL,
    file_size_bytes BIGINT UNSIGNED NULL,
    storage_key VARCHAR(500) NULL,
    checksum_sha256 CHAR(64) NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
        ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),
    KEY idx_documents_document_type (document_type),
    KEY idx_documents_document_number (document_number),
    KEY idx_documents_expiration_date (expiration_date),

    CONSTRAINT chk_documents_document_type
        CHECK (CHAR_LENGTH(TRIM(document_type)) > 0),

    CONSTRAINT chk_documents_title
        CHECK (CHAR_LENGTH(TRIM(title)) > 0),

    CONSTRAINT chk_documents_original_filename
        CHECK (
            original_filename IS NULL
            OR CHAR_LENGTH(TRIM(original_filename)) > 0
        ),

    CONSTRAINT chk_documents_storage_key
        CHECK (
            storage_key IS NULL
            OR CHAR_LENGTH(TRIM(storage_key)) > 0
        ),

    CONSTRAINT chk_documents_checksum_sha256
        CHECK (
            checksum_sha256 IS NULL
            OR checksum_sha256 REGEXP '^[0-9a-fA-F]{64}$'
        )
) ENGINE=InnoDB
  DEFAULT CHARACTER SET=utf8mb4
  COLLATE=utf8mb4_unicode_ci;


CREATE TABLE purchase_documents (
    purchase_id BIGINT UNSIGNED NOT NULL,
    document_id BIGINT UNSIGNED NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (purchase_id, document_id),
    KEY idx_purchase_documents_document_id (document_id),

    CONSTRAINT fk_purchase_documents_purchase
        FOREIGN KEY (purchase_id)
        REFERENCES purchases (id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT,

    CONSTRAINT fk_purchase_documents_document
        FOREIGN KEY (document_id)
        REFERENCES documents (id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT
) ENGINE=InnoDB
  DEFAULT CHARACTER SET=utf8mb4
  COLLATE=utf8mb4_unicode_ci;


CREATE TABLE vehicle_documents (
    vehicle_id BIGINT UNSIGNED NOT NULL,
    document_id BIGINT UNSIGNED NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (vehicle_id, document_id),
    KEY idx_vehicle_documents_document_id (document_id),

    CONSTRAINT fk_vehicle_documents_vehicle
        FOREIGN KEY (vehicle_id)
        REFERENCES vehicles (id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT,

    CONSTRAINT fk_vehicle_documents_document
        FOREIGN KEY (document_id)
        REFERENCES documents (id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT
) ENGINE=InnoDB
  DEFAULT CHARACTER SET=utf8mb4
  COLLATE=utf8mb4_unicode_ci;
