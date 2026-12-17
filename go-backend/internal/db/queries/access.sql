-- name: ListAccessPermissionCodes :many
SELECT DISTINCT p.perm
FROM system_permissions p
INNER JOIN system_roles_to_system_permissions rp ON rp.permissions_id = p.id
INNER JOIN system_roles r ON r.id = rp.roles_id
INNER JOIN system_users_to_system_roles ur ON ur.roles_id = r.id
WHERE ur.users_id = $1
  AND r.status = 1
  AND p.perm IS NOT NULL
  AND p.perm <> ''
ORDER BY p.perm;

-- name: ListAccessMenuPermissions :many
SELECT DISTINCT
    p.id,
    p.name,
    p.type,
    p.route_name,
    p.route_path,
    p.component,
    p.sort,
    p.visible,
    p.icon,
    p.redirect,
    p.perm,
    p.keep_alive,
    p.always_show,
    p.params,
    p."desc" AS description,
    p.parent_id
FROM system_permissions p
INNER JOIN system_roles_to_system_permissions rp ON rp.permissions_id = p.id
INNER JOIN system_roles r ON r.id = rp.roles_id
INNER JOIN system_users_to_system_roles ur ON ur.roles_id = r.id
WHERE ur.users_id = $1
  AND r.status = 1
  AND p.type IN ('CATALOG', 'MENU', 'EXTLINK')
  AND p.visible = 1
ORDER BY p.sort, p.id;
