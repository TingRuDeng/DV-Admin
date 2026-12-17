-- name: GetSystemUserByID :one
SELECT
    id,
    created_at,
    updated_at,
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
    date_joined
FROM system_users
WHERE id = $1
LIMIT 1;

-- name: LockSystemUserByID :one
SELECT
    id,
    created_at,
    updated_at,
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
    date_joined
FROM system_users
WHERE id = $1
FOR UPDATE;

-- name: LockSystemUsersByIDs :many
SELECT
    id,
    created_at,
    updated_at,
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
    date_joined
FROM system_users
WHERE id = ANY($1::integer[])
ORDER BY id
FOR UPDATE;

-- name: UserUsernameExists :one
SELECT EXISTS(SELECT 1 FROM system_users WHERE username = $1);

-- name: UserMobileExists :one
SELECT EXISTS(SELECT 1 FROM system_users WHERE mobile = $1);

-- name: UserMobileUsedByOther :one
SELECT EXISTS(SELECT 1 FROM system_users WHERE mobile = $1 AND id <> $2);

-- name: InsertSystemUser :one
INSERT INTO system_users (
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
    dept_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING
    id, created_at, updated_at, username, password, name, name_pinyin,
    name_pinyin_initials, email, mobile, avatar, gender, is_active, is_superuser,
    is_staff, dept_id, last_login, first_name, last_name, date_joined;

-- name: UpdateSystemUser :one
UPDATE system_users
SET name = $2,
    name_pinyin = $3,
    name_pinyin_initials = $4,
    email = $5,
    mobile = $6,
    avatar = $7,
    gender = $8,
    is_active = $9,
    dept_id = $10,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING
    id, created_at, updated_at, username, password, name, name_pinyin,
    name_pinyin_initials, email, mobile, avatar, gender, is_active, is_superuser,
    is_staff, dept_id, last_login, first_name, last_name, date_joined;

-- name: UpdateUserPassword :exec
UPDATE system_users
SET password = $2,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: DeleteUserByID :exec
DELETE FROM system_users
WHERE id = $1;

-- name: ListUserRoleIDs :many
SELECT roles_id
FROM system_users_to_system_roles
WHERE users_id = $1
ORDER BY roles_id;

-- name: ListUserRoleIDsForUpdate :many
SELECT roles_id
FROM system_users_to_system_roles
WHERE users_id = $1
ORDER BY roles_id
FOR UPDATE;

-- name: DeleteUserRoles :exec
DELETE FROM system_users_to_system_roles
WHERE users_id = $1;

-- name: InsertUserRoles :exec
INSERT INTO system_users_to_system_roles (users_id, roles_id)
SELECT $1, unnest($2::integer[])
ON CONFLICT (users_id, roles_id) DO NOTHING;

-- name: ListUserRolesWithNamesByUserIDs :many
SELECT
    ur.users_id,
    r.id,
    r.name
FROM system_users_to_system_roles ur
INNER JOIN system_roles r ON r.id = ur.roles_id
WHERE ur.users_id = ANY($1::integer[])
ORDER BY ur.users_id, r.sort, r.id;

-- name: ListUserRolePermissionIDs :many
SELECT DISTINCT rp.permissions_id
FROM system_roles_to_system_permissions rp
INNER JOIN system_roles r ON r.id = rp.roles_id
INNER JOIN system_users_to_system_roles ur ON ur.roles_id = r.id
WHERE ur.users_id = $1
  AND r.status = 1
ORDER BY rp.permissions_id;

-- name: ListAllPermissionIDs :many
SELECT id
FROM system_permissions
ORDER BY id;

-- name: GetUserDeptIDByID :one
SELECT dept_id
FROM system_users
WHERE id = $1;

-- name: ListUserActiveRoleScopes :many
SELECT r.id, r.data_scope
FROM system_roles r
INNER JOIN system_users_to_system_roles ur ON ur.roles_id = r.id
WHERE ur.users_id = $1
  AND r.status = 1
ORDER BY r.id;

-- name: ListUserActiveRoleDeptIDs :many
SELECT r.id AS role_id, rd.departments_id
FROM system_roles r
INNER JOIN system_users_to_system_roles ur ON ur.roles_id = r.id
INNER JOIN system_roles_to_system_departments rd ON rd.roles_id = r.id
WHERE ur.users_id = $1
  AND r.status = 1
ORDER BY r.id, rd.departments_id;

-- name: ListSystemUsersByIDs :many
SELECT
    id,
    created_at,
    updated_at,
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
    date_joined
FROM system_users
WHERE id = ANY($1::integer[])
ORDER BY id;

-- name: ListExistingUsernames :many
SELECT username
FROM system_users
WHERE username = ANY($1::text[])
ORDER BY username;

-- name: ListExistingMobiles :many
SELECT mobile::text
FROM system_users
WHERE mobile = ANY($1::text[])
ORDER BY mobile;

-- name: ListActiveRoleIDsByIDs :many
SELECT id
FROM system_roles
WHERE id = ANY($1::integer[])
  AND status = 1
ORDER BY id
FOR UPDATE;
