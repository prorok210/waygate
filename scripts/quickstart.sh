#!/usr/bin/env bash
# Turnkey Docker Compose bootstrap for Waygate (waygated + PostgreSQL 17).
# Creates 0700 state/secret directories, generates random 0600 credentials and
# master.key (32 raw bytes), handles Linux container UID 65532 ownership
# automatically, starts the stack, waits for /api/v1/health, and prints next steps.
set -euo pipefail
umask 077

BUILD_LOCAL=1
INIT_ADMIN=0
KEY_MISMATCH=0
TMP_FILES=()

cleanup() {
  local f
  for f in "${TMP_FILES[@]:-}"; do
    if [ -n "$f" ] && [ -e "$f" ]; then
      rm -f "$f"
    fi
  done
}
trap cleanup EXIT

usage() {
  cat <<'EOF'
Usage: scripts/quickstart.sh [--build | --pull] [--init-admin]

Options:
  --build       Build waygated from this repository checkout (default).
  --pull        Pull WAYGATE_IMAGE instead of building locally (requires a schema-compatible release).
  --init-admin  Interactively create the first admin account after Waygate becomes healthy.
  -h, --help    Show this help message.
EOF
}

fail() {
  printf 'quickstart: error: %s\n' "$1" >&2
  exit 1
}

refuse_symlink() {
  local path="$1"
  if [ -L "$path" ]; then
    fail "refusing symlink path: ${path}"
  fi
}

require_regular_if_exists() {
  local path="$1"
  refuse_symlink "$path"
  if [ -e "$path" ] && [ ! -f "$path" ]; then
    fail "expected regular file at ${path}, found non-regular file"
  fi
}

tighten_owned_file_mode() {
  local path="$1"
  if [ -f "$path" ] && [ -O "$path" ]; then
    chmod 0600 "$path"
  fi
}

ensure_private_dir() {
  local dir="$1"
  refuse_symlink "$dir"
  if [ -e "$dir" ] && [ ! -d "$dir" ]; then
    fail "expected directory at ${dir}, found non-directory"
  fi
  mkdir -p -m 0700 "$dir"
  refuse_symlink "$dir"
  chmod 0700 "$dir"
}

read_env_value() {
  local file="$1"
  local key="$2"
  local default_val="$3"
  local val=""
  if [ -f "$file" ]; then
    val="$(awk -F= -v k="$key" '$1 == k {sub(/^[^=]*=/, ""); print; exit}' "$file" | tr -d '\r')"
    # Strip matching single or double quotes if present.
    case "$val" in
      \"*\") val="${val#\"}"; val="${val%\"}" ;;
      \'*\') val="${val#\'}"; val="${val%\'}" ;;
    esac
  fi
  if [ -z "$val" ]; then
    printf '%s' "$default_val"
  else
    printf '%s' "$val"
  fi
}

validate_pg_ident() {
  local label="$1"
  local val="$2"
  if ! printf '%s' "$val" | grep -Eq '^[A-Za-z0-9_][A-Za-z0-9_.-]*$'; then
    fail "${label} contains unsupported characters for DSN construction: ${val}"
  fi
}

url_encode() {
  local LC_ALL=C
  local input="$1"
  local len="${#input}"
  local i ch code
  for ((i = 0; i < len; i++)); do
    ch="${input:i:1}"
    case "$ch" in
      [a-zA-Z0-9.~_-])
        printf '%s' "$ch"
        ;;
      *)
        code="$(printf '%d' "'$ch")" && printf '%%%02X' "$((code & 255))"
        ;;
    esac
  done
}

generate_hex_password() {
  local dst="$1"
  local tmp
  tmp="$(mktemp "$(dirname "$dst")/.tmp.XXXXXX")"
  TMP_FILES+=("$tmp")
  chmod 0600 "$tmp"
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 24 | tr -d '\r\n' >"$tmp"
  else
    od -An -tx1 -N24 /dev/urandom | tr -d ' \r\n' >"$tmp"
  fi
  if [ "$(wc -c <"$tmp" | tr -d '[:space:]')" -ne 48 ]; then
    fail "failed to generate 24-byte hex password"
  fi
  mv "$tmp" "$dst"
  chmod 0600 "$dst"
}

generate_master_key() {
  local dst="$1"
  local tmp
  tmp="$(mktemp "$(dirname "$dst")/.tmp.XXXXXX")"
  TMP_FILES+=("$tmp")
  chmod 0600 "$tmp"
  if command -v openssl >/dev/null 2>&1; then
    openssl rand 32 >"$tmp"
  else
    dd if=/dev/urandom bs=32 count=1 status=none >"$tmp"
  fi
  if [ "$(wc -c <"$tmp" | tr -d '[:space:]')" -ne 32 ]; then
    fail "failed to generate 32-byte master.key"
  fi
  mv "$tmp" "$dst"
  chmod 0600 "$dst"
}

write_database_url() {
  local pass_file="$1"
  local user="$2"
  local db="$3"
  local dst="$4"
  local tmp
  local pw
  local encoded_pw
  tmp="$(mktemp "$(dirname "$dst")/.tmp.XXXXXX")"
  TMP_FILES+=("$tmp")
  chmod 0600 "$tmp"
  pw="$(tr -d '\r\n' <"$pass_file")"
  if [ -z "$pw" ]; then
    fail "postgres password file is empty: ${pass_file}"
  fi
  encoded_pw="$(url_encode "$pw")"
  unset pw
  printf 'postgres://%s:%s@postgres:5432/%s?sslmode=disable' "$user" "$encoded_pw" "$db" >"$tmp"
  unset encoded_pw
  mv "$tmp" "$dst"
  chmod 0600 "$dst"
}

port_for_bind() {
  local bind="$1"
  case "$bind" in
    \[*\]:*) printf '%s' "${bind##*]:}" ;;
    *:*) printf '%s' "${bind##*:}" ;;
    *) printf '%s' "$bind" ;;
  esac
}

health_url_for_bind() {
  local bind="$1"
  local host port
  case "$bind" in
    \[*\]:*)
      host="${bind%%]:*}"
      host="${host#[}"
      port="${bind##*]:}"
      if [ "$host" = "::" ]; then
        host="::1"
      fi
      printf 'http://[%s]:%s/api/v1/health' "$host" "$port"
      ;;
    *:*)
      host="${bind%:*}"
      port="${bind##*:}"
      if [ -z "$host" ] || [ "$host" = "0.0.0.0" ]; then
        host="127.0.0.1"
      fi
      printf 'http://%s:%s/api/v1/health' "$host" "$port"
      ;;
    *)
      printf 'http://127.0.0.1:%s/api/v1/health' "$bind"
      ;;
  esac
}

wait_for_health() {
  local url="$1"
  local attempt=1
  local max_attempts=60
  while [ "$attempt" -le "$max_attempts" ]; do
    if command -v curl >/dev/null 2>&1; then
      if curl -fsS --max-time 2 "$url" >/dev/null 2>&1; then
        return 0
      fi
    elif command -v wget >/dev/null 2>&1; then
      if wget -q -T 2 -O /dev/null "$url" >/dev/null 2>&1; then
        return 0
      fi
    else
      printf 'quickstart: note: neither curl nor wget is installed; skipping health wait.\n'
      return 0
    fi
    sleep 1
    attempt=$((attempt + 1))
  done
  return 1
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --build)
      BUILD_LOCAL=1
      shift
      ;;
    --pull)
      BUILD_LOCAL=0
      shift
      ;;
    --init-admin)
      INIT_ADMIN=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      fail "unknown argument: $1 (try --help)"
      ;;
  esac
done

command -v docker >/dev/null 2>&1 || fail "docker is not installed or not in PATH"
docker info >/dev/null 2>&1 || fail "Docker daemon is not reachable"
docker compose version >/dev/null 2>&1 || fail "Docker Compose plugin (docker compose) is required"

ROOT_DIR="$(cd -P "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
DEPLOY_DIR="${ROOT_DIR}/deploy/docker"
COMPOSE_FILE="${DEPLOY_DIR}/docker-compose.yml"
ENV_EXAMPLE="${DEPLOY_DIR}/.env.example"
ENV_FILE="${DEPLOY_DIR}/.env"
SECRETS_DIR="${DEPLOY_DIR}/secrets"
DATA_DIR="${DEPLOY_DIR}/data"
PASS_FILE="${SECRETS_DIR}/postgres.password"
DB_URL_FILE="${SECRETS_DIR}/database.url"
MASTER_KEY_FILE="${DATA_DIR}/master.key"

refuse_symlink "$DEPLOY_DIR"
refuse_symlink "$COMPOSE_FILE"
refuse_symlink "$ENV_EXAMPLE"
require_regular_if_exists "$ENV_FILE"

[ -f "$COMPOSE_FILE" ] || fail "missing ${COMPOSE_FILE}"
[ -f "$ENV_EXAMPLE" ] || fail "missing ${ENV_EXAMPLE}"

ensure_private_dir "$SECRETS_DIR"
ensure_private_dir "$DATA_DIR"

if [ ! -e "$ENV_FILE" ]; then
  env_tmp="$(mktemp "${DEPLOY_DIR}/.env.tmp.XXXXXX")"
  TMP_FILES+=("$env_tmp")
  cp "$ENV_EXAMPLE" "$env_tmp"
  chmod 0600 "$env_tmp"
  mv "$env_tmp" "$ENV_FILE"
  printf 'quickstart: created %s from .env.example\n' "$ENV_FILE"
fi
tighten_owned_file_mode "$ENV_FILE"

PG_USER="$(read_env_value "$ENV_FILE" "POSTGRES_USER" "waygate")"
PG_DB="$(read_env_value "$ENV_FILE" "POSTGRES_DB" "waygate")"
ADMIN_BIND="$(read_env_value "$ENV_FILE" "WAYGATE_ADMIN_BIND" "127.0.0.1:8090")"
EFFECTIVE_IMAGE="${WAYGATE_IMAGE:-$(read_env_value "$ENV_FILE" "WAYGATE_IMAGE" "waygate/waygated:local")}"
validate_pg_ident "POSTGRES_USER" "$PG_USER"
validate_pg_ident "POSTGRES_DB" "$PG_DB"

if [ "$BUILD_LOCAL" -eq 0 ] && [ "$EFFECTIVE_IMAGE" = "waygate/waygated:local" ]; then
  fail "--pull requires WAYGATE_IMAGE to reference a published release whose config schema matches deploy/docker/waygated.docker.json"
fi

require_regular_if_exists "$PASS_FILE"
require_regular_if_exists "$DB_URL_FILE"
require_regular_if_exists "$MASTER_KEY_FILE"

if [ ! -e "$PASS_FILE" ]; then
  generate_hex_password "$PASS_FILE"
  printf 'quickstart: generated %s (0600)\n' "$PASS_FILE"
else
  tighten_owned_file_mode "$PASS_FILE"
fi

if [ ! -e "$DB_URL_FILE" ]; then
  [ -r "$PASS_FILE" ] || fail "cannot read ${PASS_FILE} to create ${DB_URL_FILE}"
  write_database_url "$PASS_FILE" "$PG_USER" "$PG_DB" "$DB_URL_FILE"
  printf 'quickstart: generated %s (0600)\n' "$DB_URL_FILE"
else
  tighten_owned_file_mode "$DB_URL_FILE"
fi

if [ ! -e "$MASTER_KEY_FILE" ]; then
  generate_master_key "$MASTER_KEY_FILE"
  printf 'quickstart: generated %s (32 bytes, 0600)\n' "$MASTER_KEY_FILE"
else
  tighten_owned_file_mode "$MASTER_KEY_FILE"
  if [ -r "$MASTER_KEY_FILE" ]; then
    key_len="$(wc -c <"$MASTER_KEY_FILE" | tr -d '[:space:]')"
    [ "$key_len" -eq 32 ] || fail "${MASTER_KEY_FILE} must be exactly 32 raw bytes (got ${key_len})"
  fi
fi

PG_IMAGE="$(awk '/image: postgres:17-alpine/{print $2; exit}' "$COMPOSE_FILE")"
[ -n "$PG_IMAGE" ] || fail "could not determine postgres image from ${COMPOSE_FILE}"

cd "$DEPLOY_DIR"

if [ "$BUILD_LOCAL" -eq 1 ]; then
  printf 'quickstart: pulling PostgreSQL and building waygated locally (%s)...\n' "$EFFECTIVE_IMAGE"
  docker compose pull postgres
  docker compose build waygated
else
  printf 'quickstart: pulling PostgreSQL and waygated (%s)...\n' "$EFFECTIVE_IMAGE"
  docker compose pull
fi

# Ensure non-root distroless container user (65532:65532) can read database.url on Linux.
if [ "$(uname -s)" = "Linux" ]; then
  if [ "$(id -u)" -eq 0 ]; then
    chown 65532:65532 "$DB_URL_FILE"
    chmod 0600 "$DB_URL_FILE"
  else
    docker run --rm --user 0:0 \
      -v "${SECRETS_DIR}:/secrets" \
      "$PG_IMAGE" \
      sh -eu -c 'test -f /secrets/database.url && test ! -L /secrets/database.url && chown 65532:65532 /secrets/database.url && chmod 0600 /secrets/database.url'
  fi
fi

# Resolve the Compose state volume name and seed master.key idempotently.
PROJECT_NAME="$(docker compose config 2>/dev/null | awk '/^name:/{print $2; exit}' || true)"
if [ -z "$PROJECT_NAME" ]; then
  PROJECT_NAME="$(basename "$DEPLOY_DIR" | tr '[:upper:]' '[:lower:]')"
fi
STATE_VOL="${PROJECT_NAME}_waygate_state"
docker volume create \
  --label "com.docker.compose.project=${PROJECT_NAME}" \
  --label "com.docker.compose.volume=waygate_state" \
  "$STATE_VOL" >/dev/null

if ! VOL_STATUS="$(docker run --rm --user 0:0 \
  -v "${STATE_VOL}:/state" \
  -v "${DATA_DIR}:/hostdata:ro" \
  "$PG_IMAGE" \
  sh -eu -c '
    test ! -L /state/master.key
    if [ -e /state/master.key ]; then
      test -f /state/master.key
    fi
    test -f /hostdata/master.key
    test ! -L /hostdata/master.key
    host_key_len="$(wc -c </hostdata/master.key | tr -d "[:space:]")"
    if [ "$host_key_len" -ne 32 ]; then
      echo "quickstart: error: master.key must be exactly 32 raw bytes (got ${host_key_len})" >&2
      exit 42
    fi
    chown 65532:65532 /state
    chmod 0700 /state
    if [ ! -e /state/master.key ]; then
      cp /hostdata/master.key /state/.master.key.tmp
      chown 65532:65532 /state/.master.key.tmp
      chmod 0600 /state/.master.key.tmp
      mv /state/.master.key.tmp /state/master.key
    elif ! cmp -s /hostdata/master.key /state/master.key; then
      echo "key_mismatch"
    fi
    if [ -f /state/pki/ca.crt ] && [ -f /state/pki/ca.key ]; then
      echo "pki_present"
    else
      echo "pki_missing"
    fi
  ')"; then
  fail "failed to validate or seed master.key in volume ${STATE_VOL}"
fi

case "$VOL_STATUS" in
  *key_mismatch*)
    KEY_MISMATCH=1
    printf 'quickstart: warning: %s differs from active master.key in volume %s; keeping existing volume key.\n' "$MASTER_KEY_FILE" "$STATE_VOL" >&2
    ;;
esac

case "$VOL_STATUS" in
  *pki_missing*)
    printf 'quickstart: initializing internal CA and mTLS client certificate...\n'
    docker compose run --rm waygated pki init
    ;;
  *)
    printf 'quickstart: internal PKI already initialized; skipping pki init.\n'
    ;;
esac

printf 'quickstart: starting Waygate stack...\n'
docker compose up -d

HEALTH_URL="$(health_url_for_bind "$ADMIN_BIND")"
printf 'quickstart: waiting for %s...\n' "$HEALTH_URL"
if wait_for_health "$HEALTH_URL"; then
  printf 'quickstart: Waygate is healthy at %s\n' "$HEALTH_URL"
else
  fail "timed out waiting for ${HEALTH_URL}; inspect logs with 'cd deploy/docker && docker compose logs'"
fi

ADMIN_PORT="$(port_for_bind "$ADMIN_BIND")"
if [ "$INIT_ADMIN" -eq 1 ]; then
  if [ ! -t 0 ] || [ ! -t 1 ]; then
    fail "--init-admin requires an interactive TTY; run 'cd deploy/docker && docker compose run --rm -it waygated admin init --username admin' manually"
  fi
  read -r -p 'quickstart: admin username [admin]: ' ADMIN_USER
  ADMIN_USER="${ADMIN_USER:-admin}"
  if ! printf '%s' "$ADMIN_USER" | grep -Eq '^[A-Za-z0-9_][A-Za-z0-9._@-]*$'; then
    fail "admin username contains unsupported characters"
  fi
  printf 'quickstart: launching interactive admin init for user "%s"...\n' "$ADMIN_USER"
  docker compose run --rm -it waygated admin init --username "$ADMIN_USER"
fi

if [ "$KEY_MISMATCH" -eq 1 ]; then
  KEY_STEP="$(cat <<KEYEOF
  4. WARNING: Do NOT back up ${MASTER_KEY_FILE} — it does not match the active
     /var/lib/waygate/master.key inside volume ${STATE_VOL}. Export the active key instead:
       (umask 077 && rm -f deploy/docker/data/active-master.key && docker run --rm -v ${STATE_VOL}:/state:ro ${PG_IMAGE} cat /state/master.key > deploy/docker/data/active-master.key)
     Back up deploy/docker/data/active-master.key offline and reconcile ${MASTER_KEY_FILE}.
KEYEOF
)"
else
  KEY_STEP="  4. Back up ${MASTER_KEY_FILE} offline — encrypted database fields require it."
fi

if [ "$INIT_ADMIN" -eq 1 ]; then
  ADMIN_STEP="  1. Admin account initialized (run 'cd deploy/docker && docker compose run --rm -it waygated admin init --username <user>' to add more)."
else
  ADMIN_STEP="$(cat <<ADMINEOF
  1. Create your first admin account (interactive password prompt):
       cd deploy/docker && docker compose run --rm -it waygated admin init --username admin
ADMINEOF
)"
fi

cat <<EOF

Next steps:
${ADMIN_STEP}

  2. Open the web console:
       ${HEALTH_URL%/api/v1/health}
     (On a remote VPS, forward it via: ssh -L ${ADMIN_PORT}:127.0.0.1:${ADMIN_PORT} user@panel.example.com)

  3. Set real public domains in deploy/docker/.env for:
       WAYGATE_AGENT_TUNNEL_PUBLIC_URL
       WAYGATE_SUB_BASE_URL
     Then re-run: cd deploy/docker && docker compose up -d

${KEY_STEP}

  Walkthrough: docs/GETTING_STARTED.md
  Reverse proxy & TLS setup: docs/DEPLOYMENT.md
EOF
