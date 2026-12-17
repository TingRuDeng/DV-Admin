-- name: GetOIDCIdentityByIssuerSubject :one
SELECT
    id,
    issuer,
    subject,
    user_id,
    email,
    last_login_at
FROM oauth_oidc_identities
WHERE issuer = $1 AND subject = $2
LIMIT 1;

-- name: ListNonSuperUsersByEmailInsensitive :many
SELECT
    id,
    username,
    password,
    name,
    email,
    mobile,
    avatar,
    gender,
    is_active,
    is_superuser,
    is_staff,
    dept_id,
    created_at,
    updated_at
FROM system_users
WHERE is_superuser = false
  AND LOWER(email) = LOWER($1)
ORDER BY id
LIMIT 2;

-- name: HasOIDCIdentityForIssuerAndUser :one
SELECT EXISTS (
    SELECT 1
    FROM oauth_oidc_identities
    WHERE issuer = $1 AND user_id = $2
) AS identity_exists;

-- name: UsernameExists :one
SELECT EXISTS (
    SELECT 1
    FROM system_users
    WHERE username = $1
) AS username_exists;

-- name: GetDefaultOIDCRoleForUpdate :one
SELECT id
FROM system_roles
WHERE is_default = 1 AND status = 1
ORDER BY id
LIMIT 1
FOR UPDATE;

-- name: InsertOIDCUser :one
INSERT INTO system_users (username, password, name, email, is_active)
VALUES ($1, $2, $3, $4, 1)
RETURNING id;

-- name: InsertOIDCUserRole :exec
INSERT INTO system_users_to_system_roles (users_id, roles_id)
VALUES ($1, $2)
ON CONFLICT (users_id, roles_id) DO NOTHING;

-- name: InsertOIDCIdentity :one
INSERT INTO oauth_oidc_identities (issuer, subject, user_id, email)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: UpdateOIDCIdentityLastLogin :exec
UPDATE oauth_oidc_identities
SET last_login_at = $3
WHERE issuer = $1 AND subject = $2;

-- name: UpdateOIDCUserLastLogin :exec
UPDATE system_users
SET last_login = $2
WHERE id = $1;
