-- name: GetUserByUsername :one
SELECT
    id,
    username,
    password,
    name,
    name_pinyin,
    name_pinyin_initials,
    email,
    mobile,
    avatar,
    gender,
    is_active,
    is_superuser,
    is_staff,
    dept_id,
    last_login,
    first_name,
    last_name,
    date_joined,
    created_at,
    updated_at
FROM system_users
WHERE username = $1
LIMIT 1;

-- name: GetUserByMobile :one
SELECT
    id,
    username,
    password,
    name,
    name_pinyin,
    name_pinyin_initials,
    email,
    mobile,
    avatar,
    gender,
    is_active,
    is_superuser,
    is_staff,
    dept_id,
    last_login,
    first_name,
    last_name,
    date_joined,
    created_at,
    updated_at
FROM system_users
WHERE mobile = $1
LIMIT 1;

-- name: GetUserByID :one
SELECT
    id,
    username,
    password,
    name,
    name_pinyin,
    name_pinyin_initials,
    email,
    mobile,
    avatar,
    gender,
    is_active,
    is_superuser,
    is_staff,
    dept_id,
    last_login,
    first_name,
    last_name,
    date_joined,
    created_at,
    updated_at
FROM system_users
WHERE id = $1
LIMIT 1;

-- name: UpdateUserLastLogin :exec
UPDATE system_users
SET last_login = $2,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: GetDepartmentName :one
SELECT name
FROM system_departments
WHERE id = $1
LIMIT 1;

-- name: ListUserRoles :many
SELECT
    r.id,
    r.name,
    r.code,
    r.status,
    r.sort
FROM system_roles r
INNER JOIN system_users_to_system_roles ur ON ur.roles_id = r.id
WHERE ur.users_id = $1
ORDER BY r.sort, r.id;

-- name: ListUserRolesWithCodeByUserID :many
SELECT
    r.id,
    r.name,
    r.code,
    r.status,
    r.sort
FROM system_roles r
INNER JOIN system_users_to_system_roles ur ON ur.roles_id = r.id
WHERE ur.users_id = $1
ORDER BY r.sort, r.id;

-- name: UpdateUserProfile :one
UPDATE system_users
SET name = $2,
    name_pinyin = $3,
    name_pinyin_initials = $4,
    email = $5,
    mobile = $6,
    gender = $7,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING
    id,
    username,
    password,
    name,
    name_pinyin,
    name_pinyin_initials,
    email,
    mobile,
    avatar,
    gender,
    is_active,
    is_superuser,
    is_staff,
    dept_id,
    last_login,
    first_name,
    last_name,
    date_joined,
    created_at,
    updated_at;

-- name: UpdateUserAvatar :exec
UPDATE system_users
SET avatar = $2,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: ListUserPermissionCodes :many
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

-- name: ListUserMenuPermissions :many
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
