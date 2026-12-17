#!/usr/bin/env bash
#
# Creates the Lightwell and demo Pulp domains and the allowlist distributions.
# It stops before any package, advisory, or vulnerability seed. The catalog
# import is a separate step: make repos-import, or make lightwell-repos which
# runs this script and then the import.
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
echo "Done. Domains and distributions are ready."
echo "Import them with: make repos-import"
echo ""
echo "  Pulp:         ${PULP_URL}"
echo "  Auth mode:    $(if [[ -n "$PULP_CLIENT_CERT" ]]; then echo "cert"; else echo "basic"; fi)"
echo "  Domain:       ${DOMAIN} ($(jq length "${LIGHTWELL_JSON}") repos)"
echo "  Demo domain:  ${DEMO_DOMAIN} ($(jq length "${LIGHTWELL_DEMO_JSON}") repos)"
