-- name: LockMenuTree :exec
SELECT pg_advisory_xact_lock(hashtextextended('dvadmin:menu-tree', 0));

-- name: ListMenus :many
SELECT
    id,
    created_at,
    updated_at,
    name,
    type,
    route_name,
    route_path,
    component,
    sort,
    visible,
    icon,
    redirect,
    perm,
    keep_alive,
    always_show,
    params,
    "desc",
    parent_id
FROM system_permissions
ORDER BY sort, id;

-- name: GetMenuByID :one
SELECT
    id,
    created_at,
    updated_at,
    name,
    type,
    route_name,
    route_path,
    component,
    sort,
    visible,
    icon,
    redirect,
    perm,
    keep_alive,
    always_show,
    params,
    "desc",
    parent_id
FROM system_permissions
WHERE id = $1
LIMIT 1;

-- name: LockMenuByID :one
SELECT
    id,
    created_at,
    updated_at,
    name,
    type,
    route_name,
    route_path,
    component,
    sort,
    visible,
    icon,
    redirect,
    perm,
    keep_alive,
    always_show,
    params,
    "desc",
    parent_id
FROM system_permissions
WHERE id = $1
FOR UPDATE;

-- name: MenuExists :one
SELECT EXISTS(SELECT 1 FROM system_permissions WHERE id = $1);

-- name: CountMenuChildren :one
SELECT count(*)
FROM system_permissions
WHERE parent_id = $1;

-- name: InsertMenu :one
INSERT INTO system_permissions (
    name,
    type,
    route_name,
    route_path,
    component,
    sort,
    visible,
    icon,
    redirect,
    perm,
    keep_alive,
    always_show,
    params,
    "desc",
    parent_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING
    id, created_at, updated_at, name, type, route_name, route_path, component,
    sort, visible, icon, redirect, perm, keep_alive, always_show, params, "desc", parent_id;

-- name: UpdateMenu :one
UPDATE system_permissions
SET name = $2,
    type = $3,
    route_name = $4,
    route_path = $5,
    component = $6,
    sort = $7,
    visible = $8,
    icon = $9,
    redirect = $10,
    perm = $11,
    keep_alive = $12,
    always_show = $13,
    params = $14,
    "desc" = $15,
    parent_id = $16,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING
    id, created_at, updated_at, name, type, route_name, route_path, component,
    sort, visible, icon, redirect, perm, keep_alive, always_show, params, "desc", parent_id;

-- name: DeleteMenuByID :exec
DELETE FROM system_permissions
WHERE id = $1;

-- name: ListMenuPerms :many
SELECT perm
FROM system_permissions
WHERE perm IS NOT NULL
  AND perm <> ''
ORDER BY id;

-- name: LockExistingPermissionIDs :many
SELECT id
FROM system_permissions
WHERE id = ANY($1::integer[])
ORDER BY id
FOR UPDATE;

-- name: ListExistingPermissionIDs :many
SELECT id
FROM system_permissions
WHERE id = ANY($1::integer[])
ORDER BY id;

-- name: PermissionCodeExistsForIDs :one
SELECT EXISTS(
    SELECT 1
    FROM system_permissions
    WHERE id = ANY($1::integer[])
      AND perm = $2
);
