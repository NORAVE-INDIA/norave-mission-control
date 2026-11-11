#!/usr/bin/env bash
# Encrypted Postgres backup of the NORAVE database to Cloudflare R2.
#
#   backup.sh nightly   the whole database, without the raw rows of analytics.events
#   backup.sh weekly    the whole database, everything
#
# Both kinds restore into a complete working database (schemas, public views,
# functions, version tables). The dump is streamed straight into age, so an
# unencrypted dump never touches the disk. The dump and the manifest's row
# counts come from one database snapshot, so they always agree. The manifest
# (kind, time, tool versions, sha256 and size of the encrypted file, exact row
# count per table) is stored beside the dump.
#
# Needs: pg_dump and psql 18, age, jq, python3, aws cli (unless BACKUP_OUTPUT_DIR).
# Environment (values are never printed or put on a command line):
#   BACKUP_DATABASE_URL            backup_reader, direct connection
#   AGE_RECIPIENT                  age public key (age1...)
#   BACKUP_PREFIX                  dev now, production later
#   R2_ACCOUNT_ID, R2_BACKUP_ACCESS_KEY_ID, R2_BACKUP_SECRET_ACCESS_KEY
#   R2_BACKUP_BUCKET               default norave-backups
#   BACKUP_OUTPUT_DIR              optional: write the files to this folder
#                                  instead of uploading (no R2 variables needed)
#   PG_BIN                         folder of the PostgreSQL 18 tools (default: PATH)

set -euo pipefail

KIND=${1:-}
case "$KIND" in
  nightly | weekly) ;;
  *) echo "Usage: backup.sh nightly|weekly" >&2; exit 2 ;;
esac

need() {
  local v
  for v in "$@"; do
    if [ -z "${!v:-}" ]; then echo "Missing required variable: $v" >&2; exit 1; fi
  done
}
need BACKUP_DATABASE_URL AGE_RECIPIENT BACKUP_PREFIX
if [ -z "${BACKUP_OUTPUT_DIR:-}" ]; then
  need R2_ACCOUNT_ID R2_BACKUP_ACCESS_KEY_ID R2_BACKUP_SECRET_ACCESS_KEY
  command -v aws >/dev/null 2>&1 || { echo "Missing tool: aws" >&2; exit 1; }
fi
R2_BACKUP_BUCKET=${R2_BACKUP_BUCKET:-norave-backups}

for tool in age jq python3; do
  command -v "$tool" >/dev/null 2>&1 || { echo "Missing tool: $tool" >&2; exit 1; }
done
if command -v sha256sum >/dev/null 2>&1; then
  sha256() { sha256sum "$1" | cut -d' ' -f1; }
else
  sha256() { shasum -a 256 "$1" | cut -d' ' -f1; }
fi

PG_DUMP=pg_dump
PSQL=psql
if [ -n "${PG_BIN:-}" ]; then PG_DUMP="$PG_BIN/pg_dump"; PSQL="$PG_BIN/psql"; fi
PG_DUMP_VERSION=$("$PG_DUMP" --version | sed -E 's/^[^0-9]*([0-9]+(\.[0-9]+)*).*/\1/')
if [ "${PG_DUMP_VERSION%%.*}" -lt 18 ]; then
  echo "pg_dump 18 or newer is required (found $PG_DUMP_VERSION). Set PG_BIN." >&2
  exit 1
fi

# Hand the connection to libpq through PG* environment variables, so the
# password never appears in a process list.
pg_env() {
  eval "$(PGURL="$1" python3 - <<'PY'
import os, shlex, urllib.parse as u
p = u.urlsplit(os.environ["PGURL"])
q = dict(u.parse_qsl(p.query))
env = {
    "PGHOST": p.hostname or "",
    "PGPORT": str(p.port or 5432),
    "PGUSER": u.unquote(p.username or ""),
    "PGPASSWORD": u.unquote(p.password or ""),
    "PGDATABASE": p.path.lstrip("/"),
    "PGSSLMODE": q.get("sslmode", "require"),
}
if "channel_binding" in q:
    env["PGCHANNELBINDING"] = q["channel_binding"]
for k, v in env.items():
    print(f"export {k}={shlex.quote(v)}")
PY
)"
}
pg_env "$BACKUP_DATABASE_URL"
unset BACKUP_DATABASE_URL

WORK=$(mktemp -d)
PSQL_PID=''
cleanup() {
  exec 3>&- 2>/dev/null || true
  if [ -n "$PSQL_PID" ]; then kill "$PSQL_PID" 2>/dev/null || true; fi
  rm -rf "$WORK"
}
trap cleanup EXIT

EXCLUDE_TABLE=''
DUMP_ARGS=(-Fc --no-owner --no-privileges)
if [ "$KIND" = nightly ]; then
  EXCLUDE_TABLE='analytics.events'
  DUMP_ARGS+=(--exclude-table-data="$EXCLUDE_TABLE")
fi

STAMP=$(date -u +%Y%m%dT%H%M%SZ)
DAY_PATH=$(date -u +%Y/%m/%d)
BASE="norave-$KIND-$STAMP.dump.age"
KEY_DIR="$BACKUP_PREFIX/$KIND/$DAY_PATH"
DUMP_FILE="$WORK/$BASE"
MANIFEST_FILE="$WORK/$BASE.manifest.json"

# One read only transaction exports a snapshot. pg_dump dumps from that
# snapshot, and the row counts are read in the same transaction afterwards.
mkfifo "$WORK/psql.in"
"$PSQL" -X -A -t -q -v ON_ERROR_STOP=1 -v exclude="$EXCLUDE_TABLE" \
  <"$WORK/psql.in" >"$WORK/psql.out" 2>"$WORK/psql.err" &
PSQL_PID=$!
exec 3>"$WORK/psql.in"
printf '%s\n' "BEGIN ISOLATION LEVEL REPEATABLE READ, READ ONLY;" "SELECT pg_export_snapshot();" >&3

SNAPSHOT=''
for _ in $(seq 1 300); do
  SNAPSHOT=$(head -n 1 "$WORK/psql.out" 2>/dev/null || true)
  [ -n "$SNAPSHOT" ] && break
  if ! kill -0 "$PSQL_PID" 2>/dev/null; then break; fi
  sleep 0.1
done
if [ -z "$SNAPSHOT" ]; then
  echo "Could not open the backup snapshot:" >&2
  sed 's/^/  /' "$WORK/psql.err" >&2
  exit 1
fi

echo "Dumping ($KIND)"
"$PG_DUMP" "${DUMP_ARGS[@]}" --snapshot="$SNAPSHOT" | age -r "$AGE_RECIPIENT" -o "$DUMP_FILE"

# Exact row counts in the same snapshot. The statements are built inside SQL
# with format('%I.%I'), so no table name is ever assembled in the shell. The
# excluded table is skipped, because its rows are not in the dump.
cat >&3 <<'SQL'
SELECT coalesce(json_object_agg(t.name,
         (xpath('/row/c/text()', query_to_xml(
            format('SELECT count(*) AS c FROM %I.%I', t.nsp, t.rel), false, true, '')))[1]::text::bigint
         ORDER BY t.name), '{}'::json)
FROM (
  SELECT n.nspname AS nsp, c.relname AS rel, n.nspname || '.' || c.relname AS name
  FROM pg_catalog.pg_class c
  JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
  WHERE c.relkind IN ('r', 'p')
    AND NOT c.relispartition
    AND n.nspname NOT IN ('pg_catalog', 'information_schema')
    AND n.nspname !~ '^pg_'
    AND n.nspname || '.' || c.relname <> :'exclude'
) t;
SHOW server_version;
COMMIT;
SQL
exec 3>&-
if ! wait "$PSQL_PID"; then
  PSQL_PID=''
  echo "Counting rows failed:" >&2
  sed 's/^/  /' "$WORK/psql.err" >&2
  exit 1
fi
PSQL_PID=''
COUNTS=$(sed -n 2p "$WORK/psql.out")
SERVER_VERSION=$(sed -n 3p "$WORK/psql.out")

SIZE=$(wc -c < "$DUMP_FILE" | tr -d ' ')
SHA=$(sha256 "$DUMP_FILE")
jq -n \
  --arg kind "$KIND" \
  --arg created_at "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  --arg pg_dump_version "$PG_DUMP_VERSION" \
  --arg server_version "$SERVER_VERSION" \
  --arg file "$BASE" \
  --arg sha256 "$SHA" \
  --argjson size_bytes "$SIZE" \
  --arg excluded_data "$EXCLUDE_TABLE" \
  --argjson tables "$COUNTS" \
  '{kind: $kind, created_at: $created_at, pg_dump_version: $pg_dump_version,
    server_version: $server_version, file: $file, sha256: $sha256,
    size_bytes: $size_bytes, excluded_table_data: $excluded_data, tables: $tables}' > "$MANIFEST_FILE"

if [ -n "${BACKUP_OUTPUT_DIR:-}" ]; then
  mkdir -p "$BACKUP_OUTPUT_DIR"
  cp "$DUMP_FILE" "$MANIFEST_FILE" "$BACKUP_OUTPUT_DIR/"
  echo "Saved to $BACKUP_OUTPUT_DIR/$BASE"
else
  export AWS_ACCESS_KEY_ID=$R2_BACKUP_ACCESS_KEY_ID
  export AWS_SECRET_ACCESS_KEY=$R2_BACKUP_SECRET_ACCESS_KEY
  export AWS_DEFAULT_REGION=auto
  export AWS_REQUEST_CHECKSUM_CALCULATION=when_required
  export AWS_RESPONSE_CHECKSUM_VALIDATION=when_required
  ENDPOINT="https://$R2_ACCOUNT_ID.r2.cloudflarestorage.com"
  echo "Uploading to $KEY_DIR"
  aws s3 cp --only-show-errors --endpoint-url "$ENDPOINT" "$DUMP_FILE" "s3://$R2_BACKUP_BUCKET/$KEY_DIR/$BASE"
  aws s3 cp --only-show-errors --endpoint-url "$ENDPOINT" "$MANIFEST_FILE" "s3://$R2_BACKUP_BUCKET/$KEY_DIR/$BASE.manifest.json"
fi

echo "Backup done: $KIND, $SIZE bytes, $(jq '.tables | length' "$MANIFEST_FILE") tables"
