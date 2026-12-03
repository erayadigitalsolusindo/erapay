-- +goose Up
-- Penanda terakhir Listener terlihat hidup (heartbeat/tes); dibaca ARUS untuk peringatan "Listener mati".
ALTER TABLE qrisgate_accounts ADD COLUMN listener_seen_at timestamptz;

-- +goose Down
ALTER TABLE qrisgate_accounts DROP COLUMN listener_seen_at;
