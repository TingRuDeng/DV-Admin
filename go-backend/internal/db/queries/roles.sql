-- name: CountRoles :one
SELECT count(*)
FROM system_roles
WHERE ($1::text = '' OR name ILIKE '%' || $1::text || '%');

-- name: ListRolesPage :many
SELECT
    id,
    created_at,
    updated_at,
    name,
    code,
    status,
    sort,
    is_default,
    "desc",
    data_scope
FROM system_roles
WHERE ($1::text = '' OR name ILIKE '%' || $1::text || '%')
ORDER BY sort, id
LIMIT $2 OFFSET $3;

-- name: GetRoleByID :one
SELECT
    id,
    created_at,
    updated_at,
    name,
    code,
    status,
    sort,
    is_default,
    "desc",
    data_scope
FROM system_roles
WHERE id = $1
LIMIT 1;

-- name: LockRoleByID :one
SELECT
    id,
    created_at,
    updated_at,
    name,
    code,
    status,
    sort,
    is_default,
    "desc",
    data_scope
FROM system_roles
WHERE id = $1
FOR UPDATE;

-- name: GetRoleIDByName :one
SELECT id
FROM system_roles
WHERE name = $1
LIMIT 1;

-- name: InsertRole :one
INSERT INTO system_roles (name, code, status, sort, is_default, "desc", data_scope)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, created_at, updated_at, name, code, status, sort, is_default, "desc", data_scope;

-- name: UpdateRole :one
UPDATE system_roles
SET name = $2,
    code = $3,
    status = $4,
    sort = $5,
    is_default = $6,
    "desc" = $7,
    data_scope = $8,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING id, created_at, updated_at, name, code, status, sort, is_default, "desc", data_scope;

-- name: DeleteRoleByID :exec
DELETE FROM system_roles
WHERE id = $1;

-- name: LockRolesByIDs :many
SELECT
    id,
    created_at,
    updated_at,
    name,
    code,
    status,
    sort,
    is_default,
    "desc",
    data_scope
FROM system_roles
WHERE id = ANY($1::integer[])
ORDER BY id
FOR UPDATE;

-- name: ListRolePermissionIDs :many
SELECT permissions_id
FROM system_roles_to_system_permissions
WHERE roles_id = $1
ORDER BY permissions_id;

-- name: ListRolePermissionIDsForUpdate :many
SELECT permissions_id
FROM system_roles_to_system_permissions
WHERE roles_id = $1
ORDER BY permissions_id
FOR UPDATE;

-- name: ListRoleDeptIDs :many
SELECT departments_id
FROM system_roles_to_system_departments
WHERE roles_id = $1
ORDER BY departments_id;

-- name: ListRoleDeptIDsForUpdate :many
SELECT departments_id
FROM system_roles_to_system_departments
WHERE roles_id = $1
ORDER BY departments_id
FOR UPDATE;

-- name: LockRolePermissionRelationsByRoleIDs :many
SELECT roles_id, permissions_id
FROM system_roles_to_system_permissions
WHERE roles_id = ANY($1::integer[])
ORDER BY roles_id, permissions_id
FOR UPDATE;

-- name: LockRoleDeptRelationsByRoleIDs :many
SELECT roles_id, departments_id
FROM system_roles_to_system_departments
WHERE roles_id = ANY($1::integer[])
ORDER BY roles_id, departments_id
FOR UPDATE;

-- name: ListRolePermissionPairsByRoleIDs :many
SELECT roles_id, permissions_id
FROM system_roles_to_system_permissions
WHERE roles_id = ANY($1::integer[])
ORDER BY roles_id, permissions_id;

-- name: ListRoleDeptPairsByRoleIDs :many
SELECT roles_id, departments_id
FROM system_roles_to_system_departments
WHERE roles_id = ANY($1::integer[])
ORDER BY roles_id, departments_id;

-- name: DeleteRolePermissions :exec
DELETE FROM system_roles_to_system_permissions
WHERE roles_id = $1;

-- name: InsertRolePermissions :exec
INSERT INTO system_roles_to_system_permissions (roles_id, permissions_id)
SELECT $1, unnest($2::integer[])
ON CONFLICT (roles_id, permissions_id) DO NOTHING;

-- name: DeleteRoleDepartments :exec
DELETE FROM system_roles_to_system_departments
WHERE roles_id = $1;

-- name: InsertRoleDepartments :exec
INSERT INTO system_roles_to_system_departments (roles_id, departments_id)
SELECT $1, unnest($2::integer[])
ON CONFLICT (roles_id, departments_id) DO NOTHING;

-- name: ListRoleUserIDs :many
SELECT DISTINCT users_id
FROM system_users_to_system_roles
WHERE roles_id = $1
ORDER BY users_id;

-- name: LockRoleHolderUserIDs :many
SELECT u.id
FROM system_users u
WHERE EXISTS (
    SELECT 1
    FROM system_users_to_system_roles ur
    WHERE ur.users_id = u.id
      AND ur.roles_id = $1
)
ORDER BY u.id
FOR UPDATE;

-- name: ListRoleMenuItems :many
SELECT p.id, p.name, p.type
FROM system_permissions p
INNER JOIN system_roles_to_system_permissions rp ON rp.permissions_id = p.id
WHERE rp.roles_id = $1
  AND p.type IN ('CATALOG', 'MENU')
ORDER BY p.sort, p.id;

-- name: ListRoleOptions :many
SELECT id, name
FROM system_roles
WHERE status = 1
ORDER BY sort, id;

-- name: LockGrantBoundary :exec
SELECT pg_advisory_xact_lock(hashtextextended('dvadmin:grant-boundary', 0));

-- name: ListRolesByIDs :many
SELECT
    id,
    created_at,
    updated_at,
    name,
    code,
    status,
    sort,
    is_default,
    "desc",
    data_scope
FROM system_roles
WHERE id = ANY($1::integer[])
ORDER BY id;

-- name: GetDefaultActiveRoleForUpdate :one
SELECT
    id,
    created_at,
    updated_at,
    name,
    code,
    status,
    sort,
    is_default,
    "desc",
    data_scope
FROM system_roles
WHERE is_default = 1
  AND status = 1
ORDER BY id
LIMIT 1
FOR UPDATE;
