ALTER TABLE app_settings
    ADD COLUMN app_name VARCHAR(80) NOT NULL DEFAULT 'Jaringanku' AFTER id;
