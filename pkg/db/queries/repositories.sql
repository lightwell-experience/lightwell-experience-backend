-- name: UpsertRepository :one
INSERT INTO repositories (
    uuid,
    name,
    ecosystem,
    security_level,
    repository_href,
    base_path,
    distribution_url,
    domain,
    org_id,
    feature_name,
    osv_path,
    status
) VALUES (
    sqlc.arg(repository_uuid),
    sqlc.arg(name),
    sqlc.arg(ecosystem),
    sqlc.arg(security_level),
    sqlc.arg(repository_href),
    sqlc.arg(base_path),
    sqlc.arg(distribution_url),
    sqlc.arg(domain),
    sqlc.arg(org_id),
    sqlc.arg(feature_name),
    sqlc.arg(osv_path),
    sqlc.arg(status)
)
ON CONFLICT (org_id, name) DO UPDATE SET
    ecosystem = EXCLUDED.ecosystem,
    security_level = EXCLUDED.security_level,
    repository_href = EXCLUDED.repository_href,
    base_path = EXCLUDED.base_path,
    distribution_url = EXCLUDED.distribution_url,
    domain = EXCLUDED.domain,
    feature_name = EXCLUDED.feature_name,
    osv_path = EXCLUDED.osv_path,
    status = EXCLUDED.status,
    updated_at = now()
RETURNING
    uuid,
    name,
    ecosystem,
    security_level,
    repository_href,
    base_path,
    distribution_url,
    domain,
    org_id,
    feature_name,
    osv_path,
    last_import_repository_version,
    package_import_forced_at,
    package_count,
    version_count,
    build_count,
    status,
    created_at,
    updated_at;

-- name: ListRepositories :many
SELECT
    uuid,
    ecosystem,
    security_level,
    name,
    repository_href
FROM repositories
WHERE org_id = sqlc.arg(org_id)
  AND (sqlc.narg(name)::text IS NULL OR name = sqlc.narg(name)::text)
  AND (sqlc.narg(ecosystem)::text IS NULL OR ecosystem = sqlc.narg(ecosystem)::text)
  AND (
    sqlc.narg(search)::text IS NULL
    OR name ILIKE ('%' || sqlc.narg(search)::text || '%')
    OR distribution_url ILIKE ('%' || sqlc.narg(search)::text || '%')
  )
  AND NOT (name = ANY(sqlc.arg(ignored_names)::text[]))
  AND (
    NOT sqlc.arg(apply_entitlements)::bool
    OR btrim(feature_name) = ''
    OR EXISTS (
      SELECT 1
      FROM unnest(string_to_array(feature_name, ',')) AS t(token)
      WHERE btrim(token) <> ''
        AND btrim(token) = ANY(sqlc.arg(entitled_features)::text[])
    )
  )
ORDER BY
  CASE
    WHEN sqlc.arg(sort_column)::text = 'name' AND NOT sqlc.arg(sort_desc)::bool THEN name
    WHEN sqlc.arg(sort_column)::text = 'ecosystem' AND NOT sqlc.arg(sort_desc)::bool THEN ecosystem
    WHEN sqlc.arg(sort_column)::text = 'security_level' AND NOT sqlc.arg(sort_desc)::bool THEN security_level
  END ASC,
  CASE
    WHEN sqlc.arg(sort_column)::text = 'name' AND sqlc.arg(sort_desc)::bool THEN name
    WHEN sqlc.arg(sort_column)::text = 'ecosystem' AND sqlc.arg(sort_desc)::bool THEN ecosystem
    WHEN sqlc.arg(sort_column)::text = 'security_level' AND sqlc.arg(sort_desc)::bool THEN security_level
  END DESC,
  name ASC,
  uuid ASC
LIMIT sqlc.arg(page_limit)::int
OFFSET sqlc.arg(page_offset)::int;

-- name: CountRepositories :one
SELECT count(*)::bigint AS count
FROM repositories
WHERE org_id = sqlc.arg(org_id)
  AND (sqlc.narg(name)::text IS NULL OR name = sqlc.narg(name)::text)
  AND (sqlc.narg(ecosystem)::text IS NULL OR ecosystem = sqlc.narg(ecosystem)::text)
  AND (
    sqlc.narg(search)::text IS NULL
    OR name ILIKE ('%' || sqlc.narg(search)::text || '%')
    OR distribution_url ILIKE ('%' || sqlc.narg(search)::text || '%')
  )
  AND NOT (name = ANY(sqlc.arg(ignored_names)::text[]))
  AND (
    NOT sqlc.arg(apply_entitlements)::bool
    OR btrim(feature_name) = ''
    OR EXISTS (
      SELECT 1
      FROM unnest(string_to_array(feature_name, ',')) AS t(token)
      WHERE btrim(token) <> ''
        AND btrim(token) = ANY(sqlc.arg(entitled_features)::text[])
    )
  );
