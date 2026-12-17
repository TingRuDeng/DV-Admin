-- name: InsertNotice :one
INSERT INTO system_notices (
    title,
    content,
    type,
    level,
    target_type,
    target_user_ids,
    publisher_id,
    publisher_name,
    publish_status
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING
    id, created_at, updated_at, title, content, type, level, target_type,
    target_user_ids, publisher_id, publisher_name, publish_status, publish_time, revoke_time;

-- name: GetNoticeByID :one
SELECT
    id, created_at, updated_at, title, content, type, level, target_type,
    target_user_ids, publisher_id, publisher_name, publish_status, publish_time, revoke_time
FROM system_notices
WHERE id = $1
LIMIT 1;

-- name: LockNoticeByID :one
SELECT
    id, created_at, updated_at, title, content, type, level, target_type,
    target_user_ids, publisher_id, publisher_name, publish_status, publish_time, revoke_time
FROM system_notices
WHERE id = $1
FOR UPDATE;

-- name: ListNoticesByIDs :many
SELECT
    id, created_at, updated_at, title, content, type, level, target_type,
    target_user_ids, publisher_id, publisher_name, publish_status, publish_time, revoke_time
FROM system_notices
WHERE id = ANY($1::integer[])
ORDER BY id;

-- name: UpdateNotice :one
UPDATE system_notices
SET title = $2,
    content = $3,
    type = $4,
    level = $5,
    target_type = $6,
    target_user_ids = $7,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING
    id, created_at, updated_at, title, content, type, level, target_type,
    target_user_ids, publisher_id, publisher_name, publish_status, publish_time, revoke_time;

-- name: PublishNotice :one
UPDATE system_notices
SET publish_status = 1,
    publish_time = $2,
    revoke_time = NULL,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING
    id, created_at, updated_at, title, content, type, level, target_type,
    target_user_ids, publisher_id, publisher_name, publish_status, publish_time, revoke_time;

-- name: RevokeNotice :one
UPDATE system_notices
SET publish_status = -1,
    revoke_time = $2,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING
    id, created_at, updated_at, title, content, type, level, target_type,
    target_user_ids, publisher_id, publisher_name, publish_status, publish_time, revoke_time;

-- name: DeleteNoticeByID :exec
DELETE FROM system_notices
WHERE id = $1;

-- name: MarkNoticeRead :exec
INSERT INTO system_notice_reads (notice_id, user_id)
VALUES ($1, $2)
ON CONFLICT (notice_id, user_id) DO NOTHING;

-- name: MarkVisiblePublishedNoticesRead :exec
INSERT INTO system_notice_reads (notice_id, user_id)
SELECT n.id, $1
FROM system_notices n
WHERE n.publish_status = 1
  AND (
      n.target_type = 1
      OR n.target_user_ids @> jsonb_build_array($1::integer)
  )
ON CONFLICT (notice_id, user_id) DO NOTHING;

-- name: ListNoticeReadIDs :many
SELECT notice_id
FROM system_notice_reads
WHERE user_id = $1
  AND notice_id = ANY($2::integer[])
ORDER BY notice_id;
