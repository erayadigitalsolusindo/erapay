-- +goose Up
-- Masuk ke tenant (impersonasi) lewat hak akses sendiri, bukan lagi rbac:manage: DEWA mengaturnya per role di panel.
INSERT INTO permissions (code) VALUES ('merchant:impersonate') ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_code)
SELECT r.id, 'merchant:impersonate' FROM roles r WHERE r.code = 'dewa'
ON CONFLICT (role_id, permission_code) DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission_code = 'merchant:impersonate';
DELETE FROM permissions WHERE code = 'merchant:impersonate';
