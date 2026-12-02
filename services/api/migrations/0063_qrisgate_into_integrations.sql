-- +goose Up
-- QRISGate digabung ke menu Integrasi (tab QRISGate). Role yang dulu melihat menu QRISGate kini melihat Integrasi;
-- izin per bagian tetap dijaga halaman & API (merchant:read / merchant:write).
INSERT INTO menu_role_access (menu_id, role_id, allowed)
SELECT '/dashboard/integrasi', role_id, true FROM menu_role_access WHERE menu_id = '/dashboard/qrisgate' AND allowed
ON CONFLICT (menu_id, role_id) DO UPDATE SET allowed = true;

DELETE FROM menu_items WHERE id = '/dashboard/qrisgate';

-- +goose Down
INSERT INTO menu_items (id, href, label_key, permission_code, platform_only, sort_order)
SELECT '/dashboard/qrisgate', '/dashboard/qrisgate', 'nav.qrisgate', 'merchant:read', false,
       COALESCE((SELECT sort_order FROM menu_items WHERE id = '/dashboard/sandbox'), 42) + 1
ON CONFLICT (id) DO NOTHING;
INSERT INTO menu_role_access (menu_id, role_id, allowed)
SELECT '/dashboard/qrisgate', r.id, r.scope = 'merchant' FROM roles r
ON CONFLICT (menu_id, role_id) DO NOTHING;
