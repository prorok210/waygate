#!/usr/bin/env bash
# Turnkey Docker Compose bootstrap for Waygate (waygated + PostgreSQL 17).
# Creates 0700 state/secret directories, generates random 0600 credentials and
# master.key (32 raw bytes), handles Linux container UID 65532 ownership
# automatically, starts the stack, waits for /api/v1/health, and prints next steps.
set -euo pipefail
umask 077

BUILD_LOCAL=0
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
Usage: scripts/quickstart.sh [--build]

Options:
  --build   Build waygated from this repository checkout instead of pulling GHCR.
  -h, --help  Show this help message.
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
  if ! printf '%s' "$val" | grep -Eq '^[A-Za-z0-9_.-]+$'; then
    fail "${label} contains unsupported characters for DSN construction: ${val}"
  fi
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
  tmp="$(mktemp "$(dirname "$dst")/.tmp.XXXXXX")"
  TMP_FILES+=("$tmp")
  chmod 0600 "$tmp"
  pw="$(tr -d '\r\n' <"$pass_file")"
  if [ -z "$pw" ]; then
    fail "postgres password file is empty: ${pass_file}"
  fi
  printf 'postgres://%s:%s@postgres:5432/%s?sslmode=disable' "$user" "$pw" "$db" >"$tmp"
  unset pw
  mv "$tmp" "$dst"
  chmod 0600 "$dst"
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
refuse_symlink "$ENV_FILE"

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

PG_USER="$(read_env_value "$ENV_FILE" "POSTGRES_USER" "waygate")"
PG_DB="$(read_env_value "$ENV_FILE" "POSTGRES_DB" "waygate")"
ADMIN_BIND="$(read_env_value "$ENV_FILE" "WAYGATE_ADMIN_BIND" "127.0.0.1:8090")"
validate_pg_ident "POSTGRES_USER" "$PG_USER"
validate_pg_ident "POSTGRES_DB" "$PG_DB"

refuse_symlink "$PASS_FILE"
refuse_symlink "$DB_URL_FILE"
refuse_symlink "$MASTER_KEY_FILE"

if [ ! -e "$PASS_FILE" ]; then
  generate_hex_password "$PASS_FILE"
  printf 'quickstart: generated %s (0600)\n' "$PASS_FILE"
fi

if [ ! -e "$DB_URL_FILE" ]; then
  [ -r "$PASS_FILE" ] || fail "cannot read ${PASS_FILE} to create ${DB_URL_FILE}"
  write_database_url "$PASS_FILE" "$PG_USER" "$PG_DB" "$DB_URL_FILE"
  printf 'quickstart: generated %s (0600)\n' "$DB_URL_FILE"
fi

if [ ! -e "$MASTER_KEY_FILE" ]; then
  generate_master_key "$MASTER_KEY_FILE"
  printf 'quickstart: generated %s (32 bytes, 0600)\n' "$MASTER_KEY_FILE"
elif [ -r "$MASTER_KEY_FILE" ]; then
  key_len="$(wc -c <"$MASTER_KEY_FILE" | tr -d '[:space:]')"
  [ "$key_len" -eq 32 ] || fail "${MASTER_KEY_FILE} must be exactly 32 raw bytes (got ${key_len})"
fi

PG_IMAGE="$(awk '/image: postgres:17-alpine/{print $2; exit}' "$COMPOSE_FILE")"
[ -n "$PG_IMAGE" ] || fail "could not determine postgres image from ${COMPOSE_FILE}"

cd "$DEPLOY_DIR"

if [ "$BUILD_LOCAL" -eq 1 ]; then
  printf 'quickstart: pulling PostgreSQL and building waygated locally...\n'
  docker compose pull postgres
  docker compose build waygated
else
  printf 'quickstart: pulling container images...\n'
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
      sh -eu -c 'test ! -L /secrets/database.url && chown 65532:65532 /secrets/database.url && chmod 0600 /secrets/database.url'
  fi
fi

# Resolve the Compose state volume name and seed master.key idempotently.
PROJECT_NAME="$(docker compose config 2>/dev/null | awk '/^name:/{print $2; exit}' || true)"
if [ -z "$PROJECT_NAME" ]; then
  PROJECT_NAME="$(basename "$DEPLOY_DIR" | tr '[:upper:]' '[:lower:]')"
fi
STATE_VOL="${PROJECT_NAME}_waygate_state"
docker volume create "$STATE_VOL" >/dev/null

VOL_STATUS="$(docker run --rm --user 0:0 \
  -v "${STATE_VOL}:/state" \
  -v "${DATA_DIR}:/hostdata:ro" \
  "$PG_IMAGE" \
  sh -eu -c '
    test ! -L /state/master.key
    test ! -L /hostdata/master.key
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
  ')"

case "$VOL_STATUS" in
  *key_mismatch*)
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

cat <<EOF

Next steps:
  1. Create your first admin account (interactive password prompt):
       cd deploy/docker && docker compose run --rm -it waygated admin init --username admin

  2. Open the web console:
       ${HEALTH_URL%/api/v1/health}
     (On a remote VPS, forward it via: ssh -L 8090:127.0.0.1:8090 user@panel.example.com)

  3. Set real public domains in deploy/docker/.env for:
       WAYGATE_AGENT_TUNNEL_PUBLIC_URL
       WAYGATE_SUB_BASE_URL
     Then re-run: cd deploy/docker && docker compose up -d

  4. Back up ${MASTER_KEY_FILE} offline — encrypted database fields require it.

  Walkthrough: docs/GETTING_STARTED.md
  Reverse proxy & TLS setup: docs/DEPLOYMENT.md
EOF
