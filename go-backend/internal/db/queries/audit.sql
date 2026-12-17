-- name: InsertOperationLog :exec
INSERT INTO system_operation_log (
    user_id,
    username,
    name,
    operation,
    method,
    path,
    request_id,
    object_type,
    object_id,
    query_params,
    request_context,
    request_body,
    response_status,
    response_body,
    ip,
    browser,
    os,
    execution_time,
    status,
    error_msg
)
VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
    $11, $12, $13, $14, $15, $16, $17, $18, $19, $20
);
