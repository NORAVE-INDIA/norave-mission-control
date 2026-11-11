#!/usr/bin/env bash
# Test restore of an encrypted NORAVE backup into a scratch database.
#
#   restore.sh <local .dump.age file | s3 key> [--keep]
#
# The restore goes into a new database named norave_restore_<UTC stamp>, never
# into the real one. Row counts are compared with the manifest, a plain table is
# printed, and the scratch database is dropped unless --keep is given.
#
# Needs: pg_restore, psql 18, age, jq, python3, aws cli (for an s3 key).
# Environment (values are never printed or put on a command line):
#   AGE_IDENTITY_FILE      private age key file
#   RESTORE_OWNER_URL      owner role, direct URL of the dev branch (can create databases)
#   PRODUCTION_ENDPOINTS   optional comma list of Neon endpoints (ep-...) or hosts that
#                          must never be restored into; matched without case and
#                          with or without -pooler
#   PG_BIN                 folder of the PostgreSQL 18 tools (default: PATH)
#   For an s3 key: R2_ACCOUNT_ID, R2_BACKUP_ACCESS_KEY_ID, R2_BACKUP_SECRET_ACCESS_KEY,
#   R2_BACKUP_BUCKET (default norave-backups)
#
# Full disaster restore (the real database is lost), by hand, in this order:
#   1. Create the Neon project and run infra/neon-bootstrap.sql, which makes the
#      roles, schemas and extensions again.
#   2. Restore the latest dump (nightly or weekly, both are complete) with
#      pg_restore WITHOUT --no-owner and --no-privileges, so ownership and
#      grants come back, as the owner role into the empty database.
#   3. Run "go run ./cmd/migrate status" in both repos. Every migration must
#      show as applied. Then point the apps at the new database.
# Practise this script on every new weekly backup before you need it.

set -euo pipefail

SRC=${1:-}
KEEP=0
[ "${2:-}" = "--keep" ] && KEEP=1
if [ -z "$SRC" ] || { [ -n "${2:-}" ] && [ "${2:-}" != "--keep" ]; }; then
  echo "Usage: restore.sh <local .dump.age | s3 key> [--keep]" >&2
  exit 2
fi

need() {
  local v
  for v in "$@"; do
    if [ -z "${!v:-}" ]; then echo "Missing required variable: $v" >&2; exit 1; fi
  done
}
need AGE_IDENTITY_FILE RESTORE_OWNER_URL
[ -f "$AGE_IDENTITY_FILE" ] || { echo "AGE_IDENTITY_FILE does not point to a file" >&2; exit 1; }
for tool in age jq python3; do
  command -v "$tool" >/dev/null 2>&1 || { echo "Missing tool: $tool" >&2; exit 1; }
done

PSQL=psql
PG_RESTORE=pg_restore
if [ -n "${PG_BIN:-}" ]; then PSQL="$PG_BIN/psql"; PG_RESTORE="$PG_BIN/pg_restore"; fi
PGV=$("$PG_RESTORE" --version | sed -E 's/^[^0-9]*([0-9]+).*/\1/')
if [ "$PGV" -lt 18 ]; then echo "PostgreSQL 18 tools are required. Set PG_BIN." >&2; exit 1; fi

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
pg_env "$RESTORE_OWNER_URL"
unset RESTORE_OWNER_URL
OWNER_DB=$PGDATABASE

# The endpoint is the host's first label without -pooler, in lower case.
endpoint_of() {
  local h
  h=$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')
  h=${h%%.*}
  printf '%s' "${h%-pooler}"
}
HOST_EP=$(endpoint_of "$PGHOST")
case "$(printf '%s' "$PGHOST" | tr '[:upper:]' '[:lower:]')" in
  *-pooler.*) echo "Use the direct URL (no -pooler) for RESTORE_OWNER_URL" >&2; exit 1 ;;
esac
if [ -n "${PRODUCTION_ENDPOINTS:-}" ]; then
  IFS=',' read -r -a PROD <<<"$PRODUCTION_ENDPOINTS"
  for p in "${PROD[@]}"; do
    p=${p// /}
    if [ -n "$p" ] && [ "$(endpoint_of "$p")" = "$HOST_EP" ]; then
      echo "Refusing: RESTORE_OWNER_URL points at a production endpoint" >&2
      exit 1
    fi
  done
fi

WORK=$(mktemp -d)
SCRATCH=''
cleanup() {
  rm -rf "$WORK"
  if [ -n "$SCRATCH" ] && [ "$KEEP" -eq 0 ]; then
    PGDATABASE=$OWNER_DB "$PSQL" -X -q -v ON_ERROR_STOP=1 -c "DROP DATABASE IF EXISTS \"$SCRATCH\" WITH (FORCE)" >/dev/null 2>&1 || \
      echo "Could not drop scratch database $SCRATCH, drop it by hand" >&2
  fi
}
trap cleanup EXIT

if [ -f "$SRC" ]; then
  DUMP=$SRC
  MANIFEST="$SRC.manifest.json"
  [ -f "$MANIFEST" ] || { echo "Manifest not found beside the dump: $MANIFEST" >&2; exit 1; }
else
  need R2_ACCOUNT_ID R2_BACKUP_ACCESS_KEY_ID R2_BACKUP_SECRET_ACCESS_KEY
  command -v aws >/dev/null 2>&1 || { echo "Missing tool: aws" >&2; exit 1; }
  export AWS_ACCESS_KEY_ID=$R2_BACKUP_ACCESS_KEY_ID
  export AWS_SECRET_ACCESS_KEY=$R2_BACKUP_SECRET_ACCESS_KEY
  export AWS_DEFAULT_REGION=auto
  export AWS_REQUEST_CHECKSUM_CALCULATION=when_required
  export AWS_RESPONSE_CHECKSUM_VALIDATION=when_required
  ENDPOINT="https://$R2_ACCOUNT_ID.r2.cloudflarestorage.com"
  BUCKET=${R2_BACKUP_BUCKET:-norave-backups}
  DUMP="$WORK/$(basename "$SRC")"
  MANIFEST="$DUMP.manifest.json"
  echo "Downloading the dump and its manifest"
  aws s3 cp --only-show-errors --endpoint-url "$ENDPOINT" "s3://$BUCKET/$SRC" "$DUMP"
  aws s3 cp --only-show-errors --endpoint-url "$ENDPOINT" "s3://$BUCKET/$SRC.manifest.json" "$MANIFEST"
fi

KIND=$(jq -r '.kind' "$MANIFEST")
EXCLUDE=$(jq -r '.excluded_table_data // ""' "$MANIFEST")

NAME="norave_restore_$(date -u +%Y%m%dT%H%M%SZ)"
PGDATABASE=$OWNER_DB "$PSQL" -X -q -v ON_ERROR_STOP=1 -c "CREATE DATABASE \"$NAME\""
SCRATCH=$NAME

# Everything below talks to the scratch database. Both dump kinds hold the
# whole database, extensions included.
export PGDATABASE=$SCRATCH

echo "Restoring into $SCRATCH ($KIND dump)"
age -d -i "$AGE_IDENTITY_FILE" < "$DUMP" | "$PG_RESTORE" --no-owner --no-privileges --exit-on-error -d "$SCRATCH"

SCHEMAS=$(jq -r '[.tables | keys[] | split(".")[0]] | unique | join(",")' "$MANIFEST")
RESTORED=$("$PSQL" -X -A -t -v ON_ERROR_STOP=1 -v schemas="$SCHEMAS" -v exclude="$EXCLUDE" <<'SQL'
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
    AND n.nspname = ANY (string_to_array(:'schemas', ','))
    AND n.nspname || '.' || c.relname <> :'exclude'
) t
SQL
)

printf '\n%-44s %12s %12s\n' table expected restored
FAIL=0
while IFS= read -r t; do
  exp=$(jq -r --arg t "$t" '.tables[$t]' "$MANIFEST")
  got=$(jq -r --arg t "$t" '.[$t] // "missing"' <<<"$RESTORED")
  mark=''
  if [ "$exp" != "$got" ]; then mark='  MISMATCH'; FAIL=1; fi
  printf '%-44s %12s %12s%s\n' "$t" "$exp" "$got" "$mark"
done < <(jq -r '.tables | keys[]' "$MANIFEST")

if [ "$KEEP" -eq 1 ]; then echo "Kept scratch database: $SCRATCH"; fi
if [ "$FAIL" -ne 0 ]; then echo "Restore check FAILED: row counts differ from the manifest" >&2; exit 1; fi
echo "Restore check passed: every table matches the manifest"
