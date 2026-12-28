-- name: ListRepositoriesToImport :many
SELECT
    uuid,
    name,
    ecosystem,
    repository_href,
    domain,
    org_id,
    last_import_repository_version,
    package_import_forced_at,
    package_count,
    version_count,
    build_count
FROM repositories
WHERE org_id = ANY(CAST(sqlc.arg(org_ids) AS text[]))
  AND ecosystem = ANY(CAST(sqlc.arg(ecosystems) AS text[]))
  AND (
    sqlc.arg(repository_name)::text = ''
    OR lower(name) = lower(sqlc.arg(repository_name)::text)
  )
ORDER BY org_id, name;

-- name: UpsertPackages :many
INSERT INTO packages (repository_uuid, package_group, name)
SELECT
    sqlc.arg(repo_uuid)::uuid,
    incoming.package_group,
    incoming.name
FROM (
    SELECT
        unnest(CAST(sqlc.arg(package_groups) AS text[])) AS package_group,
        unnest(CAST(sqlc.arg(names) AS text[])) AS name
) AS incoming
ON CONFLICT (repository_uuid, package_group, name) DO UPDATE
SET updated_at = now()
RETURNING uuid, package_group, name;

-- name: UpsertMavenPackageVersions :many
INSERT INTO maven_package_versions (
    package_uuid,
    repository_uuid,
    version,
    release,
    published_at,
    purl,
    upstream_version,
    project_url,
    license,
    summary,
    description,
    author,
    author_email
)
SELECT
    incoming.package_uuid,
    sqlc.arg(repo_uuid)::uuid,
    incoming.version,
    incoming.release,
    incoming.published_at,
    incoming.purl,
    incoming.upstream_version,
    incoming.project_url,
    incoming.license,
    incoming.summary,
    incoming.description,
    incoming.author,
    incoming.author_email
FROM (
    SELECT
        unnest(CAST(sqlc.arg(package_uuids) AS uuid[])) AS package_uuid,
        unnest(CAST(sqlc.arg(versions) AS text[])) AS version,
        unnest(CAST(sqlc.arg(releases) AS text[])) AS release,
        unnest(CAST(sqlc.arg(published_ats) AS text[])) AS published_at,
        unnest(CAST(sqlc.arg(purls) AS text[])) AS purl,
        unnest(CAST(sqlc.arg(upstream_versions) AS text[])) AS upstream_version,
        unnest(CAST(sqlc.arg(project_urls) AS text[])) AS project_url,
        unnest(CAST(sqlc.arg(licenses) AS text[])) AS license,
        unnest(CAST(sqlc.arg(summaries) AS text[])) AS summary,
        unnest(CAST(sqlc.arg(descriptions) AS text[])) AS description,
        unnest(CAST(sqlc.arg(authors) AS text[])) AS author,
        unnest(CAST(sqlc.arg(author_emails) AS text[])) AS author_email
) AS incoming
ON CONFLICT (package_uuid, version) DO UPDATE
SET
    release = EXCLUDED.release,
    published_at = EXCLUDED.published_at,
    purl = EXCLUDED.purl,
    upstream_version = EXCLUDED.upstream_version,
    project_url = EXCLUDED.project_url,
    license = EXCLUDED.license,
    summary = EXCLUDED.summary,
    description = EXCLUDED.description,
    author = EXCLUDED.author,
    author_email = EXCLUDED.author_email,
    updated_at = now()
RETURNING uuid, package_uuid, version;

-- name: UpsertPythonPackageVersions :many
INSERT INTO python_package_versions (
    package_uuid,
    repository_uuid,
    version,
    release,
    published_at,
    purl,
    upstream_version,
    project_url,
    license,
    summary,
    description,
    author,
    author_email
)
SELECT
    incoming.package_uuid,
    sqlc.arg(repo_uuid)::uuid,
    incoming.version,
    incoming.release,
    incoming.published_at,
    incoming.purl,
    incoming.upstream_version,
    incoming.project_url,
    incoming.license,
    incoming.summary,
    incoming.description,
    incoming.author,
    incoming.author_email
FROM (
    SELECT
        unnest(CAST(sqlc.arg(package_uuids) AS uuid[])) AS package_uuid,
        unnest(CAST(sqlc.arg(versions) AS text[])) AS version,
        unnest(CAST(sqlc.arg(releases) AS text[])) AS release,
        unnest(CAST(sqlc.arg(published_ats) AS text[])) AS published_at,
        unnest(CAST(sqlc.arg(purls) AS text[])) AS purl,
        unnest(CAST(sqlc.arg(upstream_versions) AS text[])) AS upstream_version,
        unnest(CAST(sqlc.arg(project_urls) AS text[])) AS project_url,
        unnest(CAST(sqlc.arg(licenses) AS text[])) AS license,
        unnest(CAST(sqlc.arg(summaries) AS text[])) AS summary,
        unnest(CAST(sqlc.arg(descriptions) AS text[])) AS description,
        unnest(CAST(sqlc.arg(authors) AS text[])) AS author,
        unnest(CAST(sqlc.arg(author_emails) AS text[])) AS author_email
) AS incoming
ON CONFLICT (package_uuid, version) DO UPDATE
SET
    release = EXCLUDED.release,
    published_at = EXCLUDED.published_at,
    purl = EXCLUDED.purl,
    upstream_version = EXCLUDED.upstream_version,
    project_url = EXCLUDED.project_url,
    license = EXCLUDED.license,
    summary = EXCLUDED.summary,
    description = EXCLUDED.description,
    author = EXCLUDED.author,
    author_email = EXCLUDED.author_email,
    updated_at = now()
RETURNING uuid, package_uuid, version;

-- name: UpsertPythonPackageVersionsKeepMetadata :many
-- A version that is already stored keeps its metadata. Only published_at moves forward.
INSERT INTO python_package_versions (
    package_uuid,
    repository_uuid,
    version,
    release,
    published_at,
    purl,
    upstream_version,
    project_url,
    license,
    summary,
    description,
    author,
    author_email
)
SELECT
    incoming.package_uuid,
    sqlc.arg(repo_uuid)::uuid,
    incoming.version,
    incoming.release,
    incoming.published_at,
    incoming.purl,
    incoming.upstream_version,
    incoming.project_url,
    incoming.license,
    incoming.summary,
    incoming.description,
    incoming.author,
    incoming.author_email
FROM (
    SELECT
        unnest(CAST(sqlc.arg(package_uuids) AS uuid[])) AS package_uuid,
        unnest(CAST(sqlc.arg(versions) AS text[])) AS version,
        unnest(CAST(sqlc.arg(releases) AS text[])) AS release,
        unnest(CAST(sqlc.arg(published_ats) AS text[])) AS published_at,
        unnest(CAST(sqlc.arg(purls) AS text[])) AS purl,
        unnest(CAST(sqlc.arg(upstream_versions) AS text[])) AS upstream_version,
        unnest(CAST(sqlc.arg(project_urls) AS text[])) AS project_url,
        unnest(CAST(sqlc.arg(licenses) AS text[])) AS license,
        unnest(CAST(sqlc.arg(summaries) AS text[])) AS summary,
        unnest(CAST(sqlc.arg(descriptions) AS text[])) AS description,
        unnest(CAST(sqlc.arg(authors) AS text[])) AS author,
        unnest(CAST(sqlc.arg(author_emails) AS text[])) AS author_email
) AS incoming
ON CONFLICT (package_uuid, version) DO UPDATE
SET
    published_at = CASE
        WHEN COALESCE(NULLIF(EXCLUDED.published_at, '')::timestamptz, '-infinity'::timestamptz)
             > COALESCE(NULLIF(python_package_versions.published_at, '')::timestamptz, '-infinity'::timestamptz)
        THEN EXCLUDED.published_at
        ELSE python_package_versions.published_at
    END,
    updated_at = now()
RETURNING uuid, package_uuid, version;

-- name: DeleteMavenPackageVersionsExcept :exec
DELETE FROM maven_package_versions
WHERE repository_uuid = sqlc.arg(repo_uuid)
  AND NOT (uuid = ANY(COALESCE(CAST(sqlc.arg(keep_uuids) AS uuid[]), '{}'::uuid[])));

-- name: DeletePythonPackageVersionsExcept :exec
DELETE FROM python_package_versions
WHERE repository_uuid = sqlc.arg(repo_uuid)
  AND NOT (uuid = ANY(COALESCE(CAST(sqlc.arg(keep_uuids) AS uuid[]), '{}'::uuid[])));

-- name: DeletePackagesExcept :exec
DELETE FROM packages
WHERE repository_uuid = sqlc.arg(repo_uuid)
  AND NOT (uuid = ANY(COALESCE(CAST(sqlc.arg(keep_uuids) AS uuid[]), '{}'::uuid[])));

-- name: DeletePythonPackageVersionsByKey :exec
DELETE FROM python_package_versions AS versions
USING packages
WHERE versions.package_uuid = packages.uuid
  AND packages.repository_uuid = sqlc.arg(repo_uuid)
  AND (packages.package_group, packages.name, versions.version) IN (
      SELECT removed.package_group, removed.name, removed.version
      FROM (
          SELECT
              unnest(CAST(sqlc.arg(package_groups) AS text[])) AS package_group,
              unnest(CAST(sqlc.arg(names) AS text[])) AS name,
              unnest(CAST(sqlc.arg(versions) AS text[])) AS version
      ) AS removed
  );

-- name: DeletePythonPackageFilesByKey :exec
DELETE FROM package_files AS files
USING python_package_versions AS versions
JOIN packages ON packages.uuid = versions.package_uuid
WHERE files.python_package_version_uuid = versions.uuid
  AND packages.repository_uuid = sqlc.arg(repo_uuid)
  AND (packages.package_group, packages.name, versions.version, files.filename) IN (
      SELECT removed.package_group, removed.name, removed.version, removed.filename
      FROM (
          SELECT
              unnest(CAST(sqlc.arg(package_groups) AS text[])) AS package_group,
              unnest(CAST(sqlc.arg(names) AS text[])) AS name,
              unnest(CAST(sqlc.arg(versions) AS text[])) AS version,
              unnest(CAST(sqlc.arg(filenames) AS text[])) AS filename
      ) AS removed
  );

-- name: DeletePythonPackageFilesForVersions :exec
DELETE FROM package_files
WHERE python_package_version_uuid = ANY(COALESCE(CAST(sqlc.arg(version_uuids) AS uuid[]), '{}'::uuid[]));

-- name: UpsertPythonPackageFiles :exec
INSERT INTO package_files (
    python_package_version_uuid,
    filename,
    packagetype,
    python_version,
    sha256,
    size,
    relative_path
)
SELECT
    incoming.version_uuid,
    incoming.filename,
    incoming.packagetype,
    incoming.python_version,
    incoming.sha256,
    CASE WHEN incoming.has_size THEN incoming.size_bytes ELSE NULL END,
    incoming.relative_path
FROM (
    SELECT
        unnest(CAST(sqlc.arg(version_uuids) AS uuid[])) AS version_uuid,
        unnest(CAST(sqlc.arg(filenames) AS text[])) AS filename,
        unnest(CAST(sqlc.arg(packagetypes) AS text[])) AS packagetype,
        unnest(CAST(sqlc.arg(python_versions) AS text[])) AS python_version,
        unnest(CAST(sqlc.arg(sha256s) AS text[])) AS sha256,
        unnest(CAST(sqlc.arg(sizes) AS bigint[])) AS size_bytes,
        unnest(CAST(sqlc.arg(has_sizes) AS bool[])) AS has_size,
        unnest(CAST(sqlc.arg(relative_paths) AS text[])) AS relative_path
) AS incoming
ON CONFLICT (python_package_version_uuid, filename) DO UPDATE
SET
    packagetype = EXCLUDED.packagetype,
    python_version = EXCLUDED.python_version,
    sha256 = EXCLUDED.sha256,
    size = EXCLUDED.size,
    relative_path = EXCLUDED.relative_path,
    updated_at = now();

-- name: DeleteEmptyPackages :exec
DELETE FROM packages
WHERE packages.repository_uuid = sqlc.arg(repo_uuid)
  AND (packages.package_group, packages.name) IN (
      SELECT removed.package_group, removed.name
      FROM (
          SELECT
              unnest(CAST(sqlc.arg(package_groups) AS text[])) AS package_group,
              unnest(CAST(sqlc.arg(names) AS text[])) AS name
      ) AS removed
  )
  AND NOT EXISTS (
      SELECT 1 FROM maven_package_versions WHERE maven_package_versions.package_uuid = packages.uuid
  )
  AND NOT EXISTS (
      SELECT 1 FROM python_package_versions WHERE python_package_versions.package_uuid = packages.uuid
  );

-- name: CountStoredPackages :one
SELECT count(*)::int AS package_count
FROM packages
WHERE packages.repository_uuid = sqlc.arg(repo_uuid);

-- name: CountStoredVersions :one
SELECT count(DISTINCT (packages.package_group, packages.name, version_rows.upstream_version))::int AS version_count
FROM (
    SELECT maven_package_versions.package_uuid, maven_package_versions.upstream_version
    FROM maven_package_versions
    WHERE maven_package_versions.repository_uuid = sqlc.arg(repo_uuid)
    UNION ALL
    SELECT python_package_versions.package_uuid, python_package_versions.upstream_version
    FROM python_package_versions
    WHERE python_package_versions.repository_uuid = sqlc.arg(repo_uuid)
) AS version_rows
JOIN packages ON packages.uuid = version_rows.package_uuid;

-- name: CountStoredBuilds :one
SELECT (
    (SELECT count(*) FROM maven_package_versions WHERE maven_package_versions.repository_uuid = sqlc.arg(repo_uuid))
    +
    (SELECT count(*) FROM python_package_versions WHERE python_package_versions.repository_uuid = sqlc.arg(repo_uuid))
)::int AS build_count;

-- name: UpdateRepositoryCounts :exec
UPDATE repositories
SET
    package_count = sqlc.arg(package_count_value),
    version_count = sqlc.arg(version_count_value),
    build_count = sqlc.arg(build_count_value),
    updated_at = now()
WHERE uuid = sqlc.arg(repo_uuid);

-- name: UpdateLastImportRepositoryVersion :exec
UPDATE repositories
SET
    last_import_repository_version = sqlc.arg(version_token),
    package_import_forced_at = CASE
        WHEN sqlc.arg(force_request)::text = '' THEN package_import_forced_at
        ELSE sqlc.arg(force_request)
    END,
    updated_at = now()
WHERE uuid = sqlc.arg(repo_uuid);
