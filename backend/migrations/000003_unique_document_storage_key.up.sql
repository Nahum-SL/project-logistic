ALTER TABLE documents
    ADD UNIQUE KEY uq_documents_storage_key (storage_key);