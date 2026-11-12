#!/usr/bin/env bash
# Adds SESSION_SECRET and TOTP_ENCRYPTION_KEY to backend/.env when they are
# missing or empty. Never overwrites an existing value (a new TOTP key would
# make every enrolled 2FA secret unreadable) and never prints a value.
# Copies .env to .env.bak first. Works with macOS bash 3.2.
# Run from backend/: bash scripts/dev-secrets.sh
set -euo pipefail

cd "$(dirname "$0")/.."
ENV_FILE=".env"

if [ ! -f "$ENV_FILE" ]; then
  echo "No $ENV_FILE found. Copy .env.example to .env first." >&2
  exit 1
fi
command -v openssl >/dev/null 2>&1 || { echo "openssl is required." >&2; exit 1; }

# value_of KEY prints the current value ("" when missing or empty) without echoing it to the terminal's caller logs.
value_of() {
  local line
  line=$(grep -E "^$1=" "$ENV_FILE" | tail -n 1 || true)
  line=${line#*=}
  # Drop a trailing comment and surrounding spaces or quotes.
  line=${line%%#*}
  line=$(printf '%s' "$line" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//' -e 's/^"//' -e 's/"$//')
  printf '%s' "$line"
}

# set_value KEY VALUE replaces the KEY= line or appends one.
set_value() {
  local key=$1 val=$2 tmp
  tmp=$(mktemp)
  if grep -qE "^$key=" "$ENV_FILE"; then
    awk -v k="$key" -v v="$val" 'BEGIN{FS=OFS="="} $1==k && !done {print k "=" v; done=1; next} {print}' "$ENV_FILE" >"$tmp"
  else
    cat "$ENV_FILE" >"$tmp"
    printf '%s=%s\n' "$key" "$val" >>"$tmp"
  fi
  cat "$tmp" >"$ENV_FILE"
  rm -f "$tmp"
}

changed=0
backup_done=0
ensure() { # KEY, generator command
  local key=$1 gen=$2
  if [ -n "$(value_of "$key")" ]; then
    echo "$key already set, left as it is."
    return
  fi
  if [ "$backup_done" = 0 ]; then
    cp "$ENV_FILE" "$ENV_FILE.bak"
    chmod 600 "$ENV_FILE.bak"
    backup_done=1
  fi
  set_value "$key" "$($gen)"
  echo "$key created."
  changed=1
}

gen_session() { openssl rand -base64 48 | tr -d '\n='; }
gen_totp() { openssl rand -base64 32 | tr -d '\n'; }

ensure SESSION_SECRET gen_session
ensure TOTP_ENCRYPTION_KEY gen_totp

if [ "$changed" = 0 ]; then
  echo "Nothing to do."
else
  echo "Done. A copy of the old file is in $ENV_FILE.bak."
fi
