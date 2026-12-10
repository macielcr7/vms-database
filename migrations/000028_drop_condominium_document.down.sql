ALTER TABLE condominiums
    ADD COLUMN document VARCHAR(30) NULL AFTER name,
    ADD INDEX idx_condominiums_document (document);
