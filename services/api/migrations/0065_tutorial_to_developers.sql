-- +goose Up
-- Halaman Tutorial dihapus; menunya diganti "Pengembang" yang membuka /developers (dokumentasi API).
INSERT INTO menu_items (id, href, label_key, permission_code, platform_only, sort_order)
SELECT '/developers', '/developers', 'nav.developers', NULL, false,
       COALESCE((SELECT sort_order FROM menu_items WHERE id = '/dashboard/tutorial'), 41)
ON CONFLICT (id) DO NOTHING;

INSERT INTO menu_role_access (menu_id, role_id, allowed)
SELECT '/developers', role_id, allowed FROM menu_role_access WHERE menu_id = '/dashboard/tutorial'
ON CONFLICT (menu_id, role_id) DO NOTHING;

DELETE FROM menu_role_access WHERE menu_id = '/dashboard/tutorial';
DELETE FROM menu_items WHERE id = '/dashboard/tutorial';

-- +goose Down
INSERT INTO menu_items (id, href, label_key, permission_code, platform_only, sort_order)
SELECT '/dashboard/tutorial', '/dashboard/tutorial', 'nav.tutorial', NULL, false,
       COALESCE((SELECT sort_order FROM menu_items WHERE id = '/developers'), 41)
ON CONFLICT (id) DO NOTHING;
INSERT INTO menu_role_access (menu_id, role_id, allowed)
SELECT '/dashboard/tutorial', role_id, allowed FROM menu_role_access WHERE menu_id = '/developers'
ON CONFLICT (menu_id, role_id) DO NOTHING;
DELETE FROM menu_role_access WHERE menu_id = '/developers';
DELETE FROM menu_items WHERE id = '/developers';
