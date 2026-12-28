BEGIN;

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

COMMIT;
