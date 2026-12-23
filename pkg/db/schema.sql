-- sqlc snapshot of the database schema.
-- Keep this aligned with db/migrations.

CREATE TABLE tasks (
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

CREATE INDEX tasks_account_id ON tasks (account_id);

CREATE INDEX tasks_multi_idx ON tasks (org_id, object_uuid, object_type, status, type);

CREATE INDEX idx_tasks_ready_status ON tasks (started_at, status)
    WHERE started_at IS NULL AND (status <> 'canceled' OR status IS NULL);

CREATE INDEX idx_tasks_priority_queued ON tasks (priority DESC, queued_at ASC)
    WHERE started_at IS NULL AND (status <> 'canceled' OR status IS NULL);

CREATE INDEX idx_tasks_type_ready ON tasks (type, started_at, status)
    WHERE started_at IS NULL AND (status <> 'canceled' OR status IS NULL);

CREATE INDEX idx_tasks_dependency_check ON tasks (id, finished_at)
    WHERE finished_at IS NULL;

CREATE TABLE task_dependencies (
    task_id uuid NOT NULL REFERENCES tasks (id) ON DELETE CASCADE,
    dependency_id uuid NOT NULL REFERENCES tasks (id) ON DELETE CASCADE
);

CREATE INDEX idx_task_dependencies_task_id ON task_dependencies (task_id);

CREATE INDEX idx_task_dependencies_dependency_id ON task_dependencies (dependency_id);

CREATE TABLE task_heartbeats (
    token uuid PRIMARY KEY,
    id uuid REFERENCES tasks (id) ON DELETE CASCADE,
    heartbeat timestamptz NOT NULL,

    CONSTRAINT token_is_never_uuid_nil
        CHECK (token <> '00000000-0000-0000-0000-000000000000'::uuid)
);

CREATE VIEW ready_tasks AS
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

-- One row replaces content-sources repositories plus repository_configurations.
-- Uniqueness is (org_id, name). distribution_url is not unique.
CREATE TABLE repositories (
    uuid uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL,
    ecosystem text NOT NULL,
    security_level text NOT NULL,
    repository_href text NOT NULL DEFAULT '',
    base_path text NOT NULL,
    distribution_url text NOT NULL,
    domain text NOT NULL,
    org_id text NOT NULL,
    feature_name text NOT NULL DEFAULT '',
    osv_path text NOT NULL DEFAULT '',
    last_import_repository_version text NOT NULL DEFAULT '',
    package_import_forced_at text NOT NULL DEFAULT '',
    package_count integer NOT NULL DEFAULT 0,
    version_count integer NOT NULL DEFAULT 0,
    build_count integer NOT NULL DEFAULT 0,
    status text NOT NULL DEFAULT 'Valid',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT repositories_org_id_name_key UNIQUE (org_id, name)
);

-- One package row per repository, group, and name. Every ecosystem uses this table.
-- package_group is the Maven groupId. Python leaves it empty.
CREATE TABLE packages (
    uuid uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    repository_uuid uuid NOT NULL REFERENCES repositories (uuid) ON DELETE CASCADE,
    package_group text NOT NULL DEFAULT '',
    name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT packages_repository_group_name_key UNIQUE (repository_uuid, package_group, name)
);

CREATE TABLE maven_package_versions (
    uuid uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    package_uuid uuid NOT NULL REFERENCES packages (uuid) ON DELETE CASCADE,
    repository_uuid uuid NOT NULL REFERENCES repositories (uuid) ON DELETE CASCADE,
    version text NOT NULL,
    release text NOT NULL DEFAULT '',
    published_at text NOT NULL DEFAULT '',
    purl text NOT NULL DEFAULT '',
    upstream_version text NOT NULL DEFAULT '',
    project_url text NOT NULL DEFAULT '',
    license text NOT NULL DEFAULT '',
    summary text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    author text NOT NULL DEFAULT '',
    author_email text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT maven_package_versions_package_version_key UNIQUE (package_uuid, version)
);

CREATE INDEX maven_package_versions_repository_uuid_idx ON maven_package_versions (repository_uuid);

CREATE TABLE python_package_versions (
    uuid uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    package_uuid uuid NOT NULL REFERENCES packages (uuid) ON DELETE CASCADE,
    repository_uuid uuid NOT NULL REFERENCES repositories (uuid) ON DELETE CASCADE,
    version text NOT NULL,
    release text NOT NULL DEFAULT '',
    published_at text NOT NULL DEFAULT '',
    purl text NOT NULL DEFAULT '',
    upstream_version text NOT NULL DEFAULT '',
    project_url text NOT NULL DEFAULT '',
    license text NOT NULL DEFAULT '',
    summary text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    author text NOT NULL DEFAULT '',
    author_email text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT python_package_versions_package_version_key UNIQUE (package_uuid, version)
);

CREATE INDEX python_package_versions_repository_uuid_idx ON python_package_versions (repository_uuid);

-- Python distribution files written by package import.
-- relative_path stays empty: the Pulp Python content API does not return one.
-- size stays null when Pulp omits it.
CREATE TABLE package_files (
    uuid uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    python_package_version_uuid uuid NOT NULL REFERENCES python_package_versions (uuid) ON DELETE CASCADE,
    filename text NOT NULL,
    packagetype text NOT NULL DEFAULT '',
    python_version text NOT NULL DEFAULT '',
    sha256 text NOT NULL DEFAULT '',
    size bigint,
    relative_path text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT package_files_version_filename_key UNIQUE (python_package_version_uuid, filename)
);
