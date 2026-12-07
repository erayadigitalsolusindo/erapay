-- +goose Up
-- Pengamanan API key (docs/prd/api.md [api-sec]). Semua bawaan lama: key tetap Bearer biasa.
ALTER TABLE api_keys
    ADD COLUMN key_type            text NOT NULL DEFAULT 'external' CHECK (key_type IN ('external','ecosystem')),
    ADD COLUMN hmac_mode           text NOT NULL DEFAULT 'bearer' CHECK (hmac_mode IN ('bearer','hmac_optional','hmac_required')),
    ADD COLUMN hmac_secret_enc     bytea,                       -- AES-GCM (secretbox), aad = id key; server harus bisa menghitung ulang
    ADD COLUMN ip_allowlist        text[] NOT NULL DEFAULT '{}', -- CIDR; kosong = tidak dibatasi
    ADD COLUMN last_ip             text,
    ADD COLUMN pending_key_type    text CHECK (pending_key_type IN ('external','ecosystem')),
    ADD COLUMN pending_key_type_by uuid REFERENCES users(id),   -- maker; checker harus orang lain
    ADD CONSTRAINT api_keys_hmac_needs_secret CHECK (hmac_mode = 'bearer' OR hmac_secret_enc IS NOT NULL);

-- +goose Down
ALTER TABLE api_keys
    DROP CONSTRAINT api_keys_hmac_needs_secret,
    DROP COLUMN pending_key_type_by, DROP COLUMN pending_key_type, DROP COLUMN last_ip,
    DROP COLUMN ip_allowlist, DROP COLUMN hmac_secret_enc, DROP COLUMN hmac_mode, DROP COLUMN key_type;
