BEGIN;

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE IF NOT EXISTS tasks (
    id uuid PRIMARY KEY,
    org_id text,
    account_id text,
    token uuid,
    type text NOT NULL,
    payload jsonb,
    status text,
    error text,
    queued_at timestamptz,
    started_at timestamptz,
    finished_at timestamptz,
    request_id text,
    retries integer NOT NULL DEFAULT 0,
    next_retry_time timestamptz,
    priority integer NOT NULL DEFAULT 0,
    object_uuid uuid,
    object_type text,
    cancel_attempted boolean NOT NULL DEFAULT false,

    CONSTRAINT not_finished_when_not_started
        CHECK (finished_at IS NULL OR started_at IS NOT NULL),
    CONSTRAINT chronologic_started_at
        CHECK (started_at IS NULL OR queued_at <= started_at),
    CONSTRAINT chronologic_finished_at
        CHECK (finished_at IS NULL OR started_at <= finished_at),
    CONSTRAINT token_is_never_uuid_nil
        CHECK (token IS NULL OR token <> '00000000-0000-0000-0000-000000000000'::uuid),
    CONSTRAINT token_is_set_when_started
        CHECK (started_at IS NULL OR token IS NOT NULL),
    CONSTRAINT non_null_obj_type_if_uuid
        CHECK (
            ((object_uuid <> '00000000-0000-0000-0000-000000000000'::uuid) AND (object_type IS NOT NULL))
            OR
            ((object_uuid = '00000000-0000-0000-0000-000000000000'::uuid) AND (object_type IS NULL))
        )
);

CREATE INDEX IF NOT EXISTS tasks_account_id ON tasks (account_id);

CREATE INDEX IF NOT EXISTS tasks_multi_idx ON tasks (org_id, object_uuid, object_type, status, type);

CREATE INDEX IF NOT EXISTS idx_tasks_ready_status ON tasks (started_at, status)
    WHERE started_at IS NULL AND (status <> 'canceled' OR status IS NULL);

CREATE INDEX IF NOT EXISTS idx_tasks_priority_queued ON tasks (priority DESC, queued_at ASC)
    WHERE started_at IS NULL AND (status <> 'canceled' OR status IS NULL);

CREATE INDEX IF NOT EXISTS idx_tasks_type_ready ON tasks (type, started_at, status)
    WHERE started_at IS NULL AND (status <> 'canceled' OR status IS NULL);

CREATE INDEX IF NOT EXISTS idx_tasks_dependency_check ON tasks (id, finished_at)
    WHERE finished_at IS NULL;

CREATE TABLE IF NOT EXISTS task_dependencies (
    task_id uuid NOT NULL REFERENCES tasks (id) ON DELETE CASCADE,
    dependency_id uuid NOT NULL REFERENCES tasks (id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_task_dependencies_task_id ON task_dependencies (task_id);

CREATE INDEX IF NOT EXISTS idx_task_dependencies_dependency_id ON task_dependencies (dependency_id);

CREATE TABLE IF NOT EXISTS task_heartbeats (
    token uuid PRIMARY KEY,
    id uuid REFERENCES tasks (id) ON DELETE CASCADE,
    heartbeat timestamptz NOT NULL,

    CONSTRAINT token_is_never_uuid_nil
        CHECK (token <> '00000000-0000-0000-0000-000000000000'::uuid)
);

CREATE OR REPLACE VIEW ready_tasks AS
SELECT *
FROM tasks
WHERE started_at IS NULL
  AND (status <> 'canceled' OR status IS NULL)
  AND id NOT IN (
      SELECT task_id
      FROM task_dependencies
      JOIN tasks ON dependency_id = id
      WHERE finished_at IS NULL
  )
ORDER BY priority DESC, queued_at ASC;

COMMIT;
