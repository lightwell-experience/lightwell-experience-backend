#!/usr/bin/env bash
#
# Creates the Lightwell and demo Pulp domains and the allowlist distributions,
# imports them, loads the package catalog, uploads it into Pulp, and mirrors
# Maven and Python back into the package tables. The catalog matches
# content-sources: validated coordinates, plus the remediated and predisclosure
# rebuilds derived from Lightwell Network published versions. npm content is
# uploaded to Pulp and left there; this service does not import npm yet.
# Demo distributions stay empty of packages.
#
# Idempotent: an existing distribution matched by base_path is reused.
#
# Usage:
#   ./scripts/create_lightwell_repo.sh [--remote-url URL]
#
# Auth defaults to basic auth (PULP_USER/PULP_PASS). Set PULP_CLIENT_CERT to
# use a client certificate instead, and leave PULP_USER empty in that case.

set -euo pipefail

PULP_URL="${PULP_URL:-https://localhost:8443}"
PULP_USER="${PULP_USER:-}"
PULP_PASS="${PULP_PASS:-}"
PULP_CLIENT_CERT="${PULP_CLIENT_CERT:-}"
PULP_CLIENT_KEY="${PULP_CLIENT_KEY:-}"
PULP_CA_CERT="${PULP_CA_CERT:-}"
DOMAIN="${DOMAIN:-lightwell}"
DEMO_DOMAIN="${DEMO_DOMAIN:-public-lightwell-demo}"
REMOTE_URL="${REMOTE_URL:-https://repo.maven.apache.org/maven2/}"
PYTHON_REMOTE_URL="${PYTHON_REMOTE_URL:-https://pypi.org/simple/}"
NPM_REMOTE_URL="${NPM_REMOTE_URL:-https://registry.npmjs.org}"
MAVEN_VERSIONED="${MAVEN_VERSIONED:-false}"
API_ROOT="/api/pulp"
SUFFIX="$(date +%s)"
REPO_DIR="$(cd "$(dirname "$0")/.."; pwd)"
LIGHTWELL_JSON="${REPO_DIR}/pkg/external_repos/lightwell_repos.json"
LIGHTWELL_DEMO_JSON="${REPO_DIR}/pkg/external_repos/lightwell_demo_repos.json"
LIGHTWELL_SEED_PSQL="${LIGHTWELL_SEED_PSQL:-sslmode=disable dbname=lightwell user=lightwell host=localhost port=5433 password=lightwell}"
PYTHON_WHEEL_DIR="${REPO_DIR}/scripts/fixtures/python_wheels"
PACKAGE_SEED_TSV="${REPO_DIR}/scripts/fixtures/lightwell_package_seed.tsv"
export LIGHTWELL_SEED_PSQL

if ! command -v jq >/dev/null 2>&1; then
  echo "ERROR: jq is required" >&2
  exit 1
fi

# Default to basic auth. A client certificate is used only when the username is empty.
if [[ -z "$PULP_USER" && -z "$PULP_CLIENT_CERT" ]]; then
  PULP_USER="admin"
  PULP_PASS="password"
fi

while [[ $# -gt 0 ]]; do
  case "$1" in
    --remote-url) REMOTE_URL="$2"; shift 2 ;;
    *) echo "Unknown option: $1" >&2; exit 1 ;;
  esac
done

pulp_url() {
  local path="$1"
  printf '%s/%s\n' "${PULP_URL%/}" "${path#/}"
}

pulp_api() {
  local method="$1"
  local path="$2"
  local body="${3:-}"

  local -a args
  args=(-s -k -X "${method}" -H "Content-Type: application/json")
  if [[ -n "$PULP_CLIENT_CERT" ]]; then
    args+=(--cert "${PULP_CLIENT_CERT}")
    if [[ -n "$PULP_CLIENT_KEY" ]]; then
      args+=(--key "${PULP_CLIENT_KEY}")
    fi
    if [[ -n "$PULP_CA_CERT" ]]; then
      args+=(--cacert "${PULP_CA_CERT}")
    fi
  else
    args+=(-u "${PULP_USER}:${PULP_PASS}")
  fi

  if [[ -n "$body" ]]; then
    args+=(-d "$body")
  fi

  curl "${args[@]}" "$(pulp_url "$path")"
}

pulp_create() {
  local label="$1"
  local path="$2"
  local body="$3"
  local field="$4"

  local response
  response=$(pulp_api POST "$path" "$body")

  RESULT=$(echo "$response" | jq -r "$field")

  if [[ "$RESULT" == "null" || -z "$RESULT" ]]; then
    echo "ERROR: Failed to create ${label}:" >&2
    echo "$response" | jq . >&2
    exit 1
  fi
}

wait_for_task() {
  local task_href="$1"
  local max_attempts=60
  local state=""
  local i

  for ((i = 1; i <= max_attempts; i++)); do
    local task_response
    task_response=$(pulp_api GET "$task_href")
    state=$(echo "$task_response" | jq -r '.state')

    case "$state" in
      completed)
        return 0
        ;;
      failed|canceled|canceling)
        echo "ERROR: Task ${state}:" >&2
        echo "$task_response" | jq '.error' >&2
        exit 1
        ;;
      *)
        printf "    [%d/%d] state=%s\r" "$i" "$max_attempts" "$state"
        sleep .5
        ;;
    esac
  done

  echo "ERROR: Timed out waiting for task after ${max_attempts} attempts." >&2
  exit 1
}

# Like wait_for_task but returns 1 on failure instead of exiting.
wait_for_task_or_warn() {
  local task_href="$1"
  local max_attempts=60
  local state=""
  local i

  for ((i = 1; i <= max_attempts; i++)); do
    local task_response
    task_response=$(pulp_api GET "$task_href")
    state=$(echo "$task_response" | jq -r '.state')

    case "$state" in
      completed)
        return 0
        ;;
      failed|canceled|canceling)
        echo "WARN: Task ${state}:" >&2
        echo "$task_response" | jq '.error' >&2
        return 1
        ;;
      *)
        printf "    [%d/%d] state=%s\r" "$i" "$max_attempts" "$state"
        sleep .5
        ;;
    esac
  done

  echo "WARN: Timed out waiting for task after ${max_attempts} attempts." >&2
  return 1
}

# Uploads a Maven POM and returns the artifact pulp_href in RESULT.
#   upload_maven_pom <DOMAIN_NAME> <RELATIVE_PATH> <POM_BODY>
upload_maven_pom() {
  local domain_name="$1"
  local relative_path="$2"
  local pom_body="$3"

  local tmp
  tmp="$(mktemp)"
  printf '%s' "$pom_body" >"$tmp"

  local -a args
  args=(-s -k -X POST)
  if [[ -n "$PULP_CLIENT_CERT" ]]; then
    args+=(--cert "${PULP_CLIENT_CERT}")
    if [[ -n "$PULP_CLIENT_KEY" ]]; then
      args+=(--key "${PULP_CLIENT_KEY}")
    fi
    if [[ -n "$PULP_CA_CERT" ]]; then
      args+=(--cacert "${PULP_CA_CERT}")
    fi
  elif [[ -n "$PULP_USER" ]]; then
    args+=(-u "${PULP_USER}:${PULP_PASS}")
  fi
  args+=(-F "file=@${tmp};filename=$(basename "$relative_path")" -F "relative_path=${relative_path}" -F "overwrite=true")

  local response
  response=$(curl "${args[@]}" "$(pulp_url "${API_ROOT}/${domain_name}/api/v3/content/maven/artifact/")")
  rm -f "$tmp"

  RESULT=$(echo "$response" | jq -r '.pulp_href // empty')
  if [[ -n "$RESULT" && "$RESULT" != "null" ]]; then
    return 0
  fi

  local task_href
  task_href=$(echo "$response" | jq -r '.task // empty')
  if [[ -z "$task_href" || "$task_href" == "null" ]]; then
    echo "ERROR: Failed to upload ${relative_path}:" >&2
    echo "$response" | jq . >&2
    exit 1
  fi
  wait_for_task "$task_href"
  local task_response
  task_response=$(pulp_api GET "$task_href")
  RESULT=$(echo "$task_response" | jq -r '.created_resources[0] // empty')
  if [[ -z "$RESULT" || "$RESULT" == "null" ]]; then
    echo "ERROR: Upload task for ${relative_path} created no resources:" >&2
    echo "$task_response" | jq . >&2
    exit 1
  fi
}

# Removes all content units from a Pulp repository (maven, python, or npm).
#   clear_repository_content <REPO_HREF>
clear_repository_content() {
  local repo_href="$1"
  local body
  body=$(jq -n '{remove_content_units: ["*"]}')
  pulp_create "repository modify" "${repo_href}modify/" "$body" '.task'
  echo "    Clearing existing content in ${repo_href}..."
  if ! wait_for_task_or_warn "$RESULT"; then
    echo "ERROR: Failed to clear repository ${repo_href}" >&2
    exit 1
  fi
}

# Uploads a per-repo Maven marker POM so pulp_maven prefix metadata stays unique
# across repos/domains. Sets RESULT to the artifact href.
#   upload_maven_repo_marker <DOMAIN_NAME> <BASE_PATH>
upload_maven_repo_marker() {
  local domain_name="$1"
  local base_path="$2"
  local marker_slug
  marker_slug=$(printf '%s-%s' "$domain_name" "$base_path" | tr -c 'a-zA-Z0-9' '-')
  upload_maven_pom "$domain_name" \
    "csseed/${marker_slug}/marker/1.0.0/marker-1.0.0.pom" \
    "<?xml version=\"1.0\"?>
<project>
  <modelVersion>4.0.0</modelVersion>
  <groupId>csseed.${marker_slug}</groupId>
  <artifactId>marker</artifactId>
  <version>1.0.0</version>
</project>
"
}

# BASE_PATH gives each repo a uniquely-namespaced marker package.
# pulp_maven derives prefixes.txt from the first two segments of each group id.
# A second domain seeding identical content can collide on that file. The marker
# keeps the prefix unique. Catalog paths are filled later from the package seed.
#   seed_maven_packages <DOMAIN_NAME> <REPO_HREF> <BASE_PATH>
seed_maven_packages() {
  local domain_name="$1"
  local repo_href="$2"
  local base_path="$3"

  local pkg_json pkg_count
  pkg_json=$(pulp_api GET "${repo_href}packages/?limit=1")
  pkg_count=$(echo "$pkg_json" | jq -r '.count // 0')
  if [[ "$pkg_count" != "0" && "$pkg_count" != "null" ]]; then
    echo "    Maven catalog already has ${pkg_count} package(s); skipping seed."
    return 0
  fi

  echo "    Seeding per-repo Maven marker..."

  local -a content_hrefs=()
  upload_maven_repo_marker "$domain_name" "$base_path"
  content_hrefs+=("$RESULT")

  local body
  body=$(jq -n --args '{add_content_units: $ARGS.positional}' "${content_hrefs[@]}")

  local attempt
  for attempt in 1 2; do
    pulp_create "repository modify" "${repo_href}modify/" "$body" '.task'
    echo "    Waiting for modify task (attempt ${attempt})..."
    if wait_for_task_or_warn "$RESULT"; then
      echo "    Seeded marker package into ${base_path}."
      return 0
    fi
    sleep .5
  done
  echo "WARN: Maven marker seed failed for ${repo_href}; packages/ may be empty." >&2
}

# Uploads a Python wheel into a repository if missing.
#   upload_python_wheel <DOMAIN_NAME> <REPO_HREF> <WHEEL_PATH>
upload_python_wheel() {
  local domain_name="$1"
  local repo_href="$2"
  local artifact="$3"

  local filename encoded_filename repo_version encoded_version existing response task_href
  filename=$(basename "$artifact")
  encoded_filename=$(jq -nr --arg value "$filename" '$value|@uri')
  repo_version=$(pulp_api GET "$repo_href" | jq -er '.latest_version_href')
  encoded_version=$(jq -nr --arg value "$repo_version" '$value|@uri')
  existing=$(pulp_api GET \
    "${API_ROOT}/${domain_name}/api/v3/content/python/packages/?filename=${encoded_filename}&repository_version=${encoded_version}" \
    | jq -er '.count')
  if (( existing > 0 )); then
    echo "      Already present: ${filename}"
    return 0
  fi

  local -a args=(-sS -k --fail-with-body -F "relative_path=${filename}" -F "repository=${repo_href}" -F "file=@${artifact}")
  if [[ -n "$PULP_CLIENT_CERT" ]]; then
    args+=(--cert "$PULP_CLIENT_CERT")
    if [[ -n "$PULP_CLIENT_KEY" ]]; then
      args+=(--key "$PULP_CLIENT_KEY")
    fi
    if [[ -n "$PULP_CA_CERT" ]]; then
      args+=(--cacert "$PULP_CA_CERT")
    fi
  elif [[ -n "$PULP_USER" ]]; then
    args+=(-u "${PULP_USER}:${PULP_PASS}")
  fi

  response=$(curl "${args[@]}" "$(pulp_url "${API_ROOT}/${domain_name}/api/v3/content/python/packages/")")
  task_href=$(echo "$response" | jq -er '.task')
  wait_for_task "$task_href"
  echo "      Uploaded: ${filename}"
}

# Seeds Maven catalog content from rows already in the app database mirror.
#   seed_maven_repo_from_db <DOMAIN_NAME> <REPO_HREF> <BASE_PATH> <TSV_ROWS>
seed_maven_repo_from_db() {
  local domain_name="$1"
  local repo_href="$2"
  local base_path="$3"
  local rows_tsv="$4"

  echo "    Seeding Maven packages for ${base_path} from database catalog..."
  clear_repository_content "$repo_href"

  local -a content_hrefs=()
  upload_maven_repo_marker "$domain_name" "$base_path"
  content_hrefs+=("$RESULT")

  local group artifact version group_path relative_path
  while IFS=$'\t' read -r group artifact version; do
    [[ -n "$group" ]] || continue
    group_path="${group//.//}"
    relative_path="${group_path}/${artifact}/${version}/${artifact}-${version}.pom"
    upload_maven_pom "$domain_name" "$relative_path" \
      "<?xml version=\"1.0\"?>
<project>
  <modelVersion>4.0.0</modelVersion>
  <groupId>${group}</groupId>
  <artifactId>${artifact}</artifactId>
  <version>${version}</version>
</project>
"
    content_hrefs+=("$RESULT")
    echo "      ...${group}:${artifact}:${version}"
  done < "$rows_tsv"

  local body
  body=$(jq -n --args '{add_content_units: $ARGS.positional}' "${content_hrefs[@]}")

  local attempt
  for attempt in 1 2; do
    pulp_create "repository modify" "${repo_href}modify/" "$body" '.task'
    echo "    Waiting for modify task (attempt ${attempt})..."
    if wait_for_task_or_warn "$RESULT"; then
      echo "    Seeded $(( ${#content_hrefs[@]} - 1 )) Maven packages (+ marker) into ${base_path}."
      return 0
    fi
    sleep .5
  done
  echo "WARN: Maven seed from database failed for ${repo_href}; packages/ may be incomplete." >&2
}

# Seeds Python catalog content from rows already in the app database mirror.
#   seed_python_repo_from_db <DOMAIN_NAME> <REPO_HREF> <BASE_PATH> <TSV_ROWS>
seed_python_repo_from_db() {
  local domain_name="$1"
  local repo_href="$2"
  local base_path="$3"
  local rows_tsv="$4"

  echo "    Seeding Python packages for ${base_path} from database catalog..."
  clear_repository_content "$repo_href"

  local name version wheel_path
  while IFS=$'\t' read -r name version; do
    [[ -n "$name" ]] || continue
    wheel_path="${PYTHON_WHEEL_DIR}/${name}/${version}.whl"
    if [[ ! -f "$wheel_path" ]]; then
      echo "ERROR: Missing wheel fixture: ${wheel_path}" >&2
      exit 1
    fi
    upload_python_wheel "$domain_name" "$repo_href" "$wheel_path"
    echo "      ...${name}==${version}"
  done < "$rows_tsv"
}

# Uploads one generated npm package. Sets RESULT to the content href.
# name and version use --form-string because curl treats @ in -F values as a file.
#   upload_npm_package <DOMAIN_NAME> <PACKAGE_NAME> <VERSION>
upload_npm_package() {
  local domain_name="$1"
  local package_name="$2"
  local version="$3"
  local work tarball response
  work="$(mktemp -d)"
  mkdir -p "${work}/package"
  jq -n --arg name "$package_name" --arg version "$version" '{name:$name, version:$version}' > "${work}/package/package.json"
  tarball="${work}/package.tgz"
  tar -C "$work" -czf "$tarball" package

  local -a args=(-sS -k --fail-with-body --form-string "name=${package_name}" --form-string "version=${version}" -F "file=@${tarball};filename=package.tgz")
  if [[ -n "$PULP_CLIENT_CERT" ]]; then
    args+=(--cert "$PULP_CLIENT_CERT")
    if [[ -n "$PULP_CLIENT_KEY" ]]; then
      args+=(--key "$PULP_CLIENT_KEY")
    fi
    if [[ -n "$PULP_CA_CERT" ]]; then
      args+=(--cacert "$PULP_CA_CERT")
    fi
  elif [[ -n "$PULP_USER" ]]; then
    args+=(-u "${PULP_USER}:${PULP_PASS}")
  fi

  response=$(curl "${args[@]}" "$(pulp_url "${API_ROOT}/${domain_name}/api/v3/content/npm/packages/upload/")") || {
    echo "ERROR: npm upload failed for ${package_name}@${version}" >&2
    echo "$response" >&2
    rm -rf "$work"
    exit 1
  }
  RESULT=$(echo "$response" | jq -er '.pulp_href')
  rm -rf "$work"
}

# Seeds npm catalog content from the package catalog file.
#   seed_npm_repo_from_db <DOMAIN_NAME> <REPO_HREF> <BASE_PATH> <TSV_ROWS>
seed_npm_repo_from_db() {
  local domain_name="$1"
  local repo_href="$2"
  local base_path="$3"
  local rows_tsv="$4"

  echo "    Seeding npm packages for ${base_path} from package catalog..."
  clear_repository_content "$repo_href"

  local -a content_hrefs=()
  local group name version package_name
  while IFS=$'\t' read -r group name version; do
    [[ -n "$name" ]] || continue
    if [[ -z "$group" || "$group" == "-" ]]; then
      package_name="$name"
    else
      package_name="${group}/${name}"
    fi
    upload_npm_package "$domain_name" "$package_name" "$version"
    content_hrefs+=("$RESULT")
    echo "      ...${package_name}@${version}"
  done < "$rows_tsv"

  if (( ${#content_hrefs[@]} == 0 )); then
    echo "    No npm packages to add for ${base_path}."
    return 0
  fi

  local body
  body=$(jq -n --args '{add_content_units: $ARGS.positional}' "${content_hrefs[@]}")
  pulp_create "repository modify" "${repo_href}modify/" "$body" '.task'
  echo "    Waiting for modify task..."
  if ! wait_for_task_or_warn "$RESULT"; then
    echo "ERROR: npm seed failed for ${repo_href}" >&2
    exit 1
  fi
  echo "    Seeded ${#content_hrefs[@]} npm packages into ${base_path}."
}

# Loads catalog package versions and uploads them into Pulp.
# Maven and Python coordinates come from the package tables. npm coordinates
# come from the catalog file, because this service does not store npm versions.
#   seed_pulp_catalog_from_database <DOMAIN_NAME>
seed_pulp_catalog_from_database() {
  local domain_name="$1"
  local catalog_tsv
  catalog_tsv="$(mktemp)"
  psql "$LIGHTWELL_SEED_PSQL" -v ON_ERROR_STOP=1 -tA -F $'\t' -c "
    SELECT
        r.base_path,
        r.ecosystem,
        p.package_group,
        p.name,
        v.version
    FROM (
        SELECT package_uuid, version FROM maven_package_versions
        UNION ALL
        SELECT package_uuid, version FROM python_package_versions
    ) v
    JOIN packages p ON p.uuid = v.package_uuid
    JOIN repositories r ON r.uuid = p.repository_uuid
    WHERE r.org_id = '-3'
        AND r.name IN (
            'lightwell/java/validated',
            'lightwell/java/remediated',
            'lightwell/java/predisclosure',
            'lightwell/python/validated',
            'lightwell/python/remediated',
            'lightwell/python/predisclosure'
        )
    ORDER BY r.base_path, p.package_group, p.name, v.version;
  " >"$catalog_tsv"
  if [[ -f "$PACKAGE_SEED_TSV" ]]; then
    awk -F '\t' '$2 == "npm" { print }' "$PACKAGE_SEED_TSV" >>"$catalog_tsv"
  fi

  local base_path content_type
  for base_path in java/validated java/remediated java/predisclosure python/validated python/remediated python/predisclosure javascript/validated javascript/remediated; do
    local repo_rows
    repo_rows="$(mktemp)"
    awk -F '\t' -v bp="$base_path" '$1 == bp { print }' "$catalog_tsv" >"$repo_rows"
    if [[ ! -s "$repo_rows" ]]; then
      rm -f "$repo_rows"
      continue
    fi
    content_type=$(head -n1 "$repo_rows" | cut -f2)
    echo ""
    echo "==> Seeding Pulp catalog (${base_path}) from package seed..."
    local dist_api_type
    case "$content_type" in
      maven) dist_api_type="maven/maven" ;;
      python) dist_api_type="python/pypi" ;;
      npm) dist_api_type="npm/npm" ;;
      *)
        echo "ERROR: Unsupported content type ${content_type} for ${base_path}" >&2
        rm -f "$repo_rows"
        exit 1
        ;;
    esac
    find_distribution_by_base_path "$domain_name" "$dist_api_type" "$base_path"
    if [[ -z "$RESULT" ]]; then
      echo "ERROR: Distribution not found for ${base_path} in domain ${domain_name}" >&2
      rm -f "$repo_rows"
      exit 1
    fi
    local distribution repo_href
    distribution=$(pulp_api GET "$RESULT")
    repo_href=$(echo "$distribution" | jq -er '.repository')
    case "$content_type" in
      maven)
        local maven_rows
        maven_rows="$(mktemp)"
        cut -f3,4,5 "$repo_rows" >"$maven_rows"
        seed_maven_repo_from_db "$domain_name" "$repo_href" "$base_path" "$maven_rows"
        rm -f "$maven_rows"
        ;;
      python)
        local python_rows
        python_rows="$(mktemp)"
        cut -f4,5 "$repo_rows" >"$python_rows"
        seed_python_repo_from_db "$domain_name" "$repo_href" "$base_path" "$python_rows"
        rm -f "$python_rows"
        ;;
      npm)
        local npm_rows
        npm_rows="$(mktemp)"
        cut -f3,4,5 "$repo_rows" >"$npm_rows"
        seed_npm_repo_from_db "$domain_name" "$repo_href" "$base_path" "$npm_rows"
        rm -f "$npm_rows"
        ;;
    esac
    rm -f "$repo_rows"
  done
  rm -f "$catalog_tsv"
}

run_lightwell_import() {
  local import_err=0
  (
    cd "${REPO_DIR}" && \
      FEATURES_LIGHTWELL_ENABLED=true \
      CLIENTS_PULP_SERVER="${PULP_URL}" \
      CLIENTS_PULP_USERNAME="${PULP_USER}" \
      CLIENTS_PULP_PASSWORD="${PULP_PASS}" \
      go run ./cmd/external-repos/main.go "$@"
  ) || import_err=$?
  if [[ "$import_err" -ne 0 ]]; then
    echo "ERROR: external-repos $* failed (exit code ${import_err})" >&2
    exit 1
  fi
}

ensure_domain() {
  local domain_name="$1"

  echo "==> Looking up domain '${domain_name}'..."

  local domain_results
  domain_results=$(pulp_api GET "${API_ROOT}/default/api/v3/domains/?name=${domain_name}")
  local domain_count
  domain_count=$(echo "$domain_results" | jq -r '.count')

  if [[ "$domain_count" == "0" ]]; then
    echo "    Domain not found, creating..."
    pulp_create "domain" \
      "${API_ROOT}/default/api/v3/domains/" \
      "{
        \"name\": \"${domain_name}\",
        \"storage_class\": \"pulpcore.app.models.storage.FileSystem\",
        \"storage_settings\": {\"location\": \"/var/lib/pulp/${domain_name}/\"},
        \"pulp_labels\": {\"contentsources\": \"true\"}
      }" \
      '.pulp_href'
    echo "    Created domain: ${RESULT}"
  else
    RESULT=$(echo "$domain_results" | jq -r '.results[0].pulp_href')
    echo "    Domain already exists: ${RESULT}"
  fi
}

find_distribution_by_base_path() {
  local domain_name="$1"
  local dist_api_type="$2"
  local base_path="$3"
  local encoded_base_path
  encoded_base_path=$(jq -nr --arg p "$base_path" '$p|@uri')

  local dist_results
  dist_results=$(pulp_api GET \
    "${API_ROOT}/${domain_name}/api/v3/distributions/${dist_api_type}/?base_path=${encoded_base_path}")
  local dist_count
  dist_count=$(echo "$dist_results" | jq -r '.count // 0')

  if [[ "$dist_count" != "0" && "$dist_count" != "null" ]]; then
    RESULT=$(echo "$dist_results" | jq -r '.results[0].pulp_href')
  else
    RESULT=""
  fi
}

ensure_pulp_repo() {
  local domain_name="$1"
  local repo_type="$2"
  local base_path="$3"
  local url="$4"

  local api_type dist_api_type
  case "$repo_type" in
    maven)  api_type="maven/maven";   dist_api_type="maven/maven" ;;
    python) api_type="python/python"; dist_api_type="python/pypi" ;;
    npm)    api_type="npm/npm";       dist_api_type="npm/npm" ;;
    *)      echo "ERROR: Unsupported repo type: ${repo_type}" >&2; exit 1 ;;
  esac

  echo "==> Looking up ${repo_type} distribution (base_path=${base_path})..."
  find_distribution_by_base_path "$domain_name" "$dist_api_type" "$base_path"
  if [[ -n "$RESULT" ]]; then
    echo "    Distribution already exists: ${RESULT}"
    local dist_json
    dist_json=$(pulp_api GET "$RESULT")
    REPO_HREF=$(echo "$dist_json" | jq -r '.repository // empty')
    if [[ -z "$REPO_HREF" || "$REPO_HREF" == "null" ]]; then
      local dist_name encoded_name repo_results
      dist_name=$(echo "$dist_json" | jq -r '.name')
      encoded_name=$(jq -nr --arg p "$dist_name" '$p|@uri')
      repo_results=$(pulp_api GET \
        "${API_ROOT}/${domain_name}/api/v3/repositories/${api_type}/?name=${encoded_name}")
      REPO_HREF=$(echo "$repo_results" | jq -r '.results[0].pulp_href // empty')
    fi
    if [[ -z "$REPO_HREF" || "$REPO_HREF" == "null" ]]; then
      echo "ERROR: Could not resolve repository href for distribution ${base_path}" >&2
      echo "$dist_json" | jq . >&2
      exit 1
    fi
    echo "    Repository: ${REPO_HREF}"
    return 0
  fi

  local name_slug
  name_slug=$(echo "$base_path" | tr '/' '-')

  echo "==> Creating ${repo_type} remote -> ${url}..."
  pulp_create "remote" \
    "${API_ROOT}/${domain_name}/api/v3/remotes/${api_type}/" \
    "{\"name\": \"${name_slug}-remote-${SUFFIX}\", \"url\": \"${url}\"}" \
    '.pulp_href'
  local remote_href="$RESULT"
  echo "    Remote: ${remote_href}"

  local repo_body
  repo_body=$(jq -n --arg name "${name_slug}-repo-${SUFFIX}" --arg remote "$remote_href" \
    '{name: $name, remote: $remote}')
  if [[ "$repo_type" == "maven" && "$MAVEN_VERSIONED" != "true" ]]; then
    repo_body=$(echo "$repo_body" | jq '. + {versioned: false}')
    echo "==> Creating unversioned ${repo_type} repository..."
  else
    echo "==> Creating ${repo_type} repository..."
  fi
  pulp_create "repository" \
    "${API_ROOT}/${domain_name}/api/v3/repositories/${api_type}/" \
    "$repo_body" \
    '.pulp_href'
  local repo_href="$RESULT"
  echo "    Repository: ${repo_href}"

  echo "==> Creating ${repo_type} distribution (base_path=${base_path})..."
  pulp_create "distribution" \
    "${API_ROOT}/${domain_name}/api/v3/distributions/${dist_api_type}/" \
    "{
      \"name\": \"${base_path}\",
      \"base_path\": \"${base_path}\",
      \"repository\": \"${repo_href}\",
      \"remote\": \"${remote_href}\"
    }" \
    '.task'
  local task_href="$RESULT"

  echo "==> Waiting for distribution task to complete..."
  wait_for_task "$task_href"
  echo "    Distribution created successfully."
  REPO_HREF="$repo_href"
}

create_repos_from_json() {
  local domain_name="$1"
  local json_file="$2"

  local repo_count
  repo_count=$(jq length "${json_file}")
  echo "    Found ${repo_count} repo(s) in $(basename "${json_file}")."

  local idx
  for ((idx = 0; idx < repo_count; idx++)); do
    local entry_name entry_type entry_base_path
    entry_name=$(jq -r ".[$idx].name" "${json_file}")
    entry_type=$(jq -r ".[$idx].type" "${json_file}")
    entry_base_path=$(jq -r ".[$idx].base_path" "${json_file}")

    echo ""
    echo "--- [$((idx + 1))/${repo_count}] ${entry_name} (${entry_type}) ---"

    case "$entry_type" in
      maven)
        ensure_pulp_repo "$domain_name" maven "$entry_base_path" "$REMOTE_URL"
        if [[ "$entry_base_path" != "java/validated" && "$entry_base_path" != "java/remediated" && "$entry_base_path" != "java/predisclosure" ]]; then
          seed_maven_packages "$domain_name" "$REPO_HREF" "$entry_base_path"
        fi
        ;;
      python)
        ensure_pulp_repo "$domain_name" python "$entry_base_path" "$PYTHON_REMOTE_URL"
        ;;
      npm)
        ensure_pulp_repo "$domain_name" npm "$entry_base_path" "$NPM_REMOTE_URL"
        ;;
      *)
        echo "ERROR: Unsupported type '${entry_type}' for ${entry_name}" >&2
        exit 1
        ;;
    esac
  done
}

ensure_domain "$DOMAIN"

echo ""
echo "==> Creating lightwell repos under domain '${DOMAIN}'..."
create_repos_from_json "$DOMAIN" "$LIGHTWELL_JSON"

echo ""
ensure_domain "$DEMO_DOMAIN"

echo ""
echo "==> Creating demo repos under domain '${DEMO_DOMAIN}'..."
create_repos_from_json "$DEMO_DOMAIN" "$LIGHTWELL_DEMO_JSON"

echo ""
echo "==> Importing repositories into the application..."
run_lightwell_import import

echo ""
echo "==> Seeding the package mirror..."
"${REPO_DIR}/scripts/seed_lightwell_dev.sh"

echo ""
echo "==> Seeding Pulp catalog from the package seed (domain ${DOMAIN})..."
seed_pulp_catalog_from_database "$DOMAIN"

echo ""
echo "==> Importing lightwell packages into the mirror..."
run_lightwell_import import-lightwell-packages --force

echo ""
echo "Done. Repositories created in Pulp, imported, and seeded with packages."
echo ""
echo "  Pulp:         ${PULP_URL}"
echo "  Auth mode:    $(if [[ -n "$PULP_CLIENT_CERT" ]]; then echo "cert"; else echo "basic"; fi)"
echo "  Domain:       ${DOMAIN} ($(jq length "${LIGHTWELL_JSON}") repos)"
echo "  Demo domain:  ${DEMO_DOMAIN} ($(jq length "${LIGHTWELL_DEMO_JSON}") repos)"
