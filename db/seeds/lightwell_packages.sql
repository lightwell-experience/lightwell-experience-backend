-- Dev seed for Lightwell package coordinates (and a temporary mirror fill).
-- scripts/fixtures/lightwell_package_seed.tsv is the catalog content-sources
-- derives from Lightwell Network published versions plus the validated list.
-- This service has no vulnerability or advisory tables, so those coordinates
-- are stored resolved. create_lightwell_repo.sh loads this file, uploads the
-- catalog into Pulp, then import-lightwell-packages --force replaces the
-- Maven and Python mirror. npm rows stay in the catalog file: there is no
-- npm version table, and this import does not read npm.
--
-- Repository rows for org -3 must already exist.

BEGIN;

DELETE FROM packages
WHERE repository_uuid IN (
    SELECT uuid FROM repositories
    WHERE org_id = '-3'
        AND name IN (
            'lightwell/java/validated',
            'lightwell/java/remediated',
            'lightwell/java/predisclosure',
            'lightwell/python/validated',
            'lightwell/python/remediated',
            'lightwell/python/predisclosure',
            'lightwell/javascript/validated',
            'lightwell/javascript/remediated'
        )
);

CREATE TEMP TABLE seed_catalog (
    base_path text NOT NULL,
    ecosystem text NOT NULL,
    package_group text NOT NULL,
    package_name text NOT NULL,
    version text NOT NULL
) ON COMMIT DROP;

\copy seed_catalog (base_path, ecosystem, package_group, package_name, version) FROM 'scripts/fixtures/lightwell_package_seed.tsv' WITH (FORMAT text, DELIMITER E'\t')

DO $$
DECLARE
    missing integer;
BEGIN
    SELECT count(*) INTO missing
    FROM (
        SELECT DISTINCT 'lightwell/' || base_path AS repo_name
        FROM seed_catalog
        WHERE ecosystem IN ('maven', 'python')
    ) want
    LEFT JOIN repositories r
        ON r.org_id = '-3'
        AND r.name = want.repo_name
    WHERE r.uuid IS NULL;

    IF missing > 0 THEN
        RAISE EXCEPTION 'package seed requires imported org -3 repositories';
    END IF;
END $$;

INSERT INTO packages (
    repository_uuid,
    package_group,
    name
)
SELECT DISTINCT
    r.uuid,
    c.package_group,
    c.package_name
FROM seed_catalog c
JOIN repositories r
    ON r.org_id = '-3'
    AND r.name = 'lightwell/' || c.base_path
WHERE c.ecosystem IN ('maven', 'python');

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
    p.uuid,
    p.repository_uuid,
    c.version,
    CASE
        WHEN c.version ~* '[.+-]rhlw' THEN substring(c.version FROM '(?i)(rhlw.*)$')
        ELSE ''
    END,
    '2026-08-18T00:00:00Z',
    'pkg:maven/' || c.package_group || '/' || c.package_name || '@' || c.version,
    CASE
        WHEN c.version ~* '[.+-]rhlw' THEN regexp_replace(c.version, '(?i)[.+-]rhlw.*$', '')
        ELSE c.version
    END,
    'https://example.com/' || c.package_name,
    'Apache-2.0',
    'Seed summary for ' || c.package_name,
    'Seed description for ' || c.package_name,
    'Example Org',
    ''
FROM seed_catalog c
JOIN repositories r
    ON r.org_id = '-3'
    AND r.name = 'lightwell/' || c.base_path
JOIN packages p
    ON p.repository_uuid = r.uuid
    AND p.package_group = c.package_group
    AND p.name = c.package_name
WHERE c.ecosystem = 'maven';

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
    p.uuid,
    p.repository_uuid,
    c.version,
    CASE
        WHEN c.version ~* '[.+-]rhlw' THEN substring(c.version FROM '(?i)(rhlw.*)$')
        ELSE ''
    END,
    '2026-08-18T00:00:00Z',
    'pkg:pypi/' || c.package_name || '@' || c.version,
    CASE
        WHEN c.version ~* '[.+-]rhlw' THEN regexp_replace(c.version, '(?i)[.+-]rhlw.*$', '')
        ELSE c.version
    END,
    'https://example.com/' || c.package_name,
    'Apache-2.0',
    'Seed summary for ' || c.package_name,
    'Seed description for ' || c.package_name,
    'Example Author',
    'author@example.com'
FROM seed_catalog c
JOIN repositories r
    ON r.org_id = '-3'
    AND r.name = 'lightwell/' || c.base_path
JOIN packages p
    ON p.repository_uuid = r.uuid
    AND p.package_group = c.package_group
    AND p.name = c.package_name
WHERE c.ecosystem = 'python';

COMMIT;
