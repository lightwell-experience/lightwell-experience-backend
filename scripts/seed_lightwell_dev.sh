#!/usr/bin/env bash
# Load the local Lightwell package catalog into Postgres.
# The Java and Python repositories must already exist. scripts/create_lightwell_repo.sh
# imports them and then calls this script.
# Re-running refreshes the package rows. Vulnerability and advisory seeds stay
# in content-sources; this file loads the package coordinates those seeds produce.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
conn="${LIGHTWELL_SEED_PSQL:-sslmode=disable dbname=lightwell user=lightwell host=localhost port=5433 password=lightwell}"

if ! command -v psql >/dev/null 2>&1; then
    echo "ERROR: psql is required" >&2
    exit 1
fi

cd "$root"
psql "$conn" -v ON_ERROR_STOP=1 -f db/seeds/lightwell_packages.sql
