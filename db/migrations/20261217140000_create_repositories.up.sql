BEGIN;

-- One repositories row replaces content-sources repositories plus repository_configurations.
-- Uniqueness is (org_id, name). A shared distribution URL must not merge prod and demo.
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

COMMIT;
