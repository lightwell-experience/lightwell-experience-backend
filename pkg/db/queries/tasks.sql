-- name: GetTask :one
SELECT
    id,
    org_id,
    account_id,
    token,
    type,
    payload,
    status,
    error,
    queued_at,
    started_at,
    finished_at,
    request_id,
    retries,
    next_retry_time,
    priority,
    object_uuid,
    object_type,
    cancel_attempted
FROM tasks
WHERE id = $1;
