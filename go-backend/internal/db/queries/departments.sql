-- name: LockDepartmentTree :exec
SELECT pg_advisory_xact_lock(hashtextextended('dvadmin:dept-tree', 0));

-- name: ListDepartments :many
SELECT
    id,
    created_at,
    updated_at,
    name,
    status,
    sort,
    parent_id
FROM system_departments
ORDER BY sort, id;

-- name: ListDepartmentsFiltered :many
SELECT
    id,
    created_at,
    updated_at,
    name,
    status,
    sort,
    parent_id
FROM system_departments
WHERE ($1::text = '' OR name ILIKE '%' || $1::text || '%')
  AND ($2::integer = -1 OR status = $2::integer)
ORDER BY sort, id;

-- name: GetDepartmentByID :one
SELECT
    id,
    created_at,
    updated_at,
    name,
    status,
    sort,
    parent_id
FROM system_departments
WHERE id = $1
LIMIT 1;

-- name: LockDepartmentByID :one
SELECT
    id,
    created_at,
    updated_at,
    name,
    status,
    sort,
    parent_id
FROM system_departments
WHERE id = $1
FOR UPDATE;

-- name: DepartmentExists :one
SELECT EXISTS(SELECT 1 FROM system_departments WHERE id = $1);

-- name: CountDepartmentChildren :one
SELECT count(*)
FROM system_departments
WHERE parent_id = $1;

-- name: InsertDepartment :one
INSERT INTO system_departments (name, status, sort, parent_id)
VALUES ($1, $2, $3, $4)
RETURNING id, created_at, updated_at, name, status, sort, parent_id;

-- name: UpdateDepartment :one
UPDATE system_departments
SET name = $2,
    status = $3,
    sort = $4,
    parent_id = $5,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING id, created_at, updated_at, name, status, sort, parent_id;

-- name: DeleteDepartmentByID :exec
DELETE FROM system_departments
WHERE id = $1;

-- name: LockDepartmentsByIDs :many
SELECT
    id,
    created_at,
    updated_at,
    name,
    status,
    sort,
    parent_id
FROM system_departments
WHERE id = ANY($1::integer[])
ORDER BY id
FOR UPDATE;

-- name: HasDepartmentChildrenOutsideBatch :one
SELECT EXISTS(
    SELECT 1
    FROM system_departments
    WHERE parent_id = ANY($1::integer[])
      AND NOT (id = ANY($1::integer[]))
);

-- name: DetachDepartmentsParents :exec
UPDATE system_departments
SET parent_id = NULL
WHERE id = ANY($1::integer[]);

-- name: DeleteDepartmentsByIDs :exec
DELETE FROM system_departments
WHERE id = ANY($1::integer[]);

-- name: ListDepartmentParentPairs :many
SELECT id, parent_id
FROM system_departments
ORDER BY id;

-- name: ListDepartmentSubtreeIDs :many
WITH RECURSIVE dept_tree AS (
    SELECT d.id
    FROM system_departments d
    WHERE d.id = $1
    UNION
    SELECT d.id
    FROM system_departments d
    INNER JOIN dept_tree t ON d.parent_id = t.id
)
SELECT id
FROM dept_tree
ORDER BY id;

-- name: ListExistingDepartmentIDs :many
SELECT id
FROM system_departments
WHERE id = ANY($1::integer[])
ORDER BY id;

-- name: ListDepartmentNamesByIDs :many
SELECT id, name
FROM system_departments
WHERE id = ANY($1::integer[])
ORDER BY id;
