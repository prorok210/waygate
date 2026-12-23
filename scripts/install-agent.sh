#!/bin/sh
set -eu
umask 077

# Waygate Node Agent (waygate-agent) POSIX installer.
#
# Usage:
#   curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | \
#     sudo WAYGATE_JOIN_TOKEN='<token>' sh -s -- \
#       --server 'tls://tunnel.example.com:9443' \
#       --ca-sha256 '<64-hex>'

DEFAULT_RELEASE_REPO="https://github.com/prorok210/waygate/releases"
DEFAULT_CONFIG_DIR="/etc/waygate-agent"
DEFAULT_DATA_DIR="/var/lib/waygate-agent"
INSTALL_BIN="/usr/local/bin/waygate-agent"
INSTALL_BIN_DIR="/usr/local/bin"
SYSTEMD_DIR="/etc/systemd/system"
SYSTEMD_UNIT="/etc/systemd/system/waygate-agent.service"
AGENT_USER="waygate-agent"
AGENT_GROUP="waygate-agent"

WORKDIR=""
TMP_BIN=""
TMP_UNIT=""

cleanup() {
  if [ -n "$TMP_BIN" ]; then
    rm -f "$TMP_BIN"
  fi
  if [ -n "$TMP_UNIT" ]; then
    rm -f "$TMP_UNIT"
  fi
  if [ -n "$WORKDIR" ]; then
    rm -rf "$WORKDIR"
  fi
}

trap cleanup EXIT INT TERM

fail() {
  printf 'install-agent: error: %s\n' "$1" >&2
  exit 1
}

usage() {
  cat <<'EOF'
Waygate Node Agent installer

Usage:
  curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | \
    sudo WAYGATE_JOIN_TOKEN='<token>' sh -s -- \
      --server 'tls://tunnel.example.com:9443' \
      --ca-sha256 '<64-hex>'

Environment:
  WAYGATE_JOIN_TOKEN          Required. Single-use enrollment token (single line).
  WAYGATE_INSTALL_ALLOW_HTTP  Set to 1 to allow non-loopback http:// release base URLs.

Options:
  --server <url>              Required. Control-plane reverse-tunnel URL.
  --ca-sha256 <64-hex>        Required. 64-character hex SHA-256 CA fingerprint.
  --name <node-name>          Optional. Node name passed to waygate-agent join.
  --version <vX.Y.Z>          Optional. Pin release version (default: latest).
  --release-base-url <url>    Optional. Override release download base URL.
  --config-dir <path>         Optional. Config directory (default: /etc/waygate-agent).
  --data-dir <path>           Optional. Data directory (default: /var/lib/waygate-agent).
  --no-start                  Optional. Skip enabling/starting waygate-agent via systemd.
  -h, --help                  Show this help and exit.
EOF
}

is_single_line() {
  nl='
'
  cr="$(printf '\r')"
  case "$1" in
    *"$nl"*|*"$cr"*) return 1 ;;
  esac
  return 0
}

has_whitespace() {
  tab="$(printf '\t')"
  nl='
'
  cr="$(printf '\r')"
  case "$1" in
    *" "*|*"$tab"*|*"$nl"*|*"$cr"*) return 1 ;;
  esac
  return 0
}

validate_abs_dir() {
  label="$1"
  val="$2"
  [ -n "$val" ] || fail "$label must not be empty"
  has_whitespace "$val" || fail "$label must not contain whitespace or newlines"
  case "$val" in
    /*) ;;
    *) fail "$label must be an absolute path: $val" ;;
  esac
  while [ "$val" != "/" ]; do
    case "$val" in
      */) val="${val%/}" ;;
      *) break ;;
    esac
  done
  [ "$val" != "/" ] || fail "$label must not be /"
  case "$val" in
    */../*|*/..) fail "$label must not contain '..' path segments: $val" ;;
  esac
  printf '%s' "$val"
}

validate_release_url() {
  url="$1"
  [ -n "$url" ] || fail "--release-base-url must not be empty"
  has_whitespace "$url" || fail "--release-base-url must not contain whitespace or newlines"
  case "$url" in
    https://*)
      return 0
      ;;
    http://*)
      authority="${url#http://}"
      authority="${authority%%/*}"
      authority="${authority%%\?*}"
      authority="${authority%%#*}"
      case "$authority" in
        *@*|*\\*)
          if [ "${WAYGATE_INSTALL_ALLOW_HTTP:-0}" = "1" ]; then
            return 0
          fi
          fail "refusing insecure http:// release URL with userinfo or backslash: $url"
          ;;
      esac
      if printf '%s\n' "$authority" | grep -Eq '^(127\.0\.0\.1|localhost|\[::1\])(:[0-9]+)?$'; then
        return 0
      fi
      if [ "${WAYGATE_INSTALL_ALLOW_HTTP:-0}" = "1" ]; then
        return 0
      fi
      fail "refusing insecure http:// release URL (use https://, loopback, or WAYGATE_INSTALL_ALLOW_HTTP=1): $url"
      ;;
    *)
      fail "unsupported release base URL scheme (expected https://): $url"
      ;;
  esac
}

validate_version() {
  ver="$1"
  case "$ver" in
    */*|*..*) fail "invalid --version: $ver" ;;
  esac
  if ! printf '%s\n' "$ver" | grep -Eq '^v[0-9A-Za-z._+-]+$'; then
    fail "invalid --version (expected vX.Y.Z): $ver"
  fi
}

validate_ca_sha256() {
  fp="$1"
  if ! printf '%s\n' "$fp" | grep -Eq '^[0-9a-fA-F]{64}$'; then
    fail "invalid --ca-sha256 (expected 64 hex characters)"
  fi
}

curl_fetch() {
  src_url="$1"
  dest_file="$2"
  case "$src_url" in
    https://*)
      curl -fsSL --proto '=https' --tlsv1.2 -o "$dest_file" "$src_url"
      ;;
    *)
      curl -fsSL --proto '=http,https' -o "$dest_file" "$src_url"
      ;;
  esac
}

verify_sha256_file() {
  dir="$1"
  sumfile="$2"
  if command -v sha256sum >/dev/null 2>&1; then
    (cd "$dir" && sha256sum -c "$sumfile")
  elif command -v shasum >/dev/null 2>&1; then
    (cd "$dir" && shasum -a 256 -c "$sumfile")
  else
    fail "neither sha256sum nor shasum found"
  fi
}

resolve_artifact_line() {
  sums_file="$1"
  arch="$2"

  tar_matches="$(grep -E "^[0-9a-f]{64}  waygate-agent_[^/[:space:]]+_linux_${arch}\.tar\.gz$" "$sums_file" || true)"
  if [ -n "$tar_matches" ]; then
    tar_count="$(printf '%s\n' "$tar_matches" | wc -l | tr -d '[:space:]')"
    if [ "$tar_count" -ne 1 ]; then
      fail "expected exactly 1 tarball entry for linux_${arch} in SHA256SUMS, found $tar_count"
    fi
    case "$tar_matches" in
      *..*) fail "refusing unsafe artifact filename in SHA256SUMS" ;;
    esac
    printf '%s\n' "$tar_matches"
    return 0
  fi

  bin_matches="$(grep -E "^[0-9a-f]{64}  waygate-agent-linux-${arch}$" "$sums_file" || true)"
  if [ -n "$bin_matches" ]; then
    bin_count="$(printf '%s\n' "$bin_matches" | wc -l | tr -d '[:space:]')"
    if [ "$bin_count" -ne 1 ]; then
      fail "expected exactly 1 binary entry for linux-${arch} in SHA256SUMS, found $bin_count"
    fi
    printf '%s\n' "$bin_matches"
    return 0
  fi

  fail "no matching waygate-agent artifact for linux/${arch} found in SHA256SUMS"
}

ensure_dir() {
  d="$1"
  owner="$2"
  mode="$3"
  if [ -L "$d" ]; then
    fail "refusing symlink directory: $d"
  fi
  if [ -e "$d" ] && [ ! -d "$d" ]; then
    fail "path exists and is not a directory: $d"
  fi
  if [ ! -d "$d" ]; then
    # shellcheck disable=SC2174 # umask 077 restricts intermediate dirs; parents are ensured first.
    mkdir -p -m "$mode" "$d"
  fi
  if [ ! -L "$d" ]; then
    chown "$owner" "$d"
    chmod "$mode" "$d"
  else
    fail "refusing symlink directory: $d"
  fi
}

ensure_agent_user() {
  data_dir="$1"
  if [ -x /usr/sbin/nologin ]; then
    NOLOGIN="/usr/sbin/nologin"
  elif command -v nologin >/dev/null 2>&1; then
    NOLOGIN="$(command -v nologin)"
  elif [ -x /sbin/nologin ]; then
    NOLOGIN="/sbin/nologin"
  else
    NOLOGIN="/usr/sbin/nologin"
  fi

  if ! getent group "$AGENT_GROUP" >/dev/null 2>&1; then
    if command -v groupadd >/dev/null 2>&1; then
      groupadd --system "$AGENT_GROUP"
    elif command -v addgroup >/dev/null 2>&1; then
      addgroup --system "$AGENT_GROUP"
    else
      fail "neither groupadd nor addgroup found"
    fi
  fi

  if ! getent passwd "$AGENT_USER" >/dev/null 2>&1; then
    if command -v useradd >/dev/null 2>&1; then
      useradd --system --gid "$AGENT_GROUP" --home-dir "$data_dir" --no-create-home --shell "$NOLOGIN" "$AGENT_USER"
    elif command -v adduser >/dev/null 2>&1; then
      adduser --system --ingroup "$AGENT_GROUP" --home "$data_dir" --no-create-home --shell "$NOLOGIN" "$AGENT_USER"
    else
      fail "neither useradd nor adduser found"
    fi
  fi
}

install_binary() {
  bin_src="$1"
  if [ -L "$bin_src" ] || [ ! -f "$bin_src" ]; then
    fail "downloaded waygate-agent artifact is not a regular file"
  fi
  if [ -L "$INSTALL_BIN_DIR" ]; then
    fail "refusing symlink directory: $INSTALL_BIN_DIR"
  fi
  if [ -e "$INSTALL_BIN_DIR" ] && [ ! -d "$INSTALL_BIN_DIR" ]; then
    fail "path exists and is not a directory: $INSTALL_BIN_DIR"
  fi
  if [ ! -d "$INSTALL_BIN_DIR" ]; then
    mkdir -p "$INSTALL_BIN_DIR"
    chmod 0755 "$INSTALL_BIN_DIR"
  fi
  if [ -L "$INSTALL_BIN_DIR" ]; then
    fail "refusing symlink directory: $INSTALL_BIN_DIR"
  fi
  if [ -L "$INSTALL_BIN" ]; then
    fail "refusing symlink target: $INSTALL_BIN"
  fi

  TMP_BIN="$(mktemp "${INSTALL_BIN_DIR}/.waygate-agent.tmp.XXXXXX")"
  if [ -L "$TMP_BIN" ]; then
    fail "refusing symlink temp file: $TMP_BIN"
  fi
  cp "$bin_src" "$TMP_BIN"
  chown root:root "$TMP_BIN"
  chmod 0755 "$TMP_BIN"
  mv -f "$TMP_BIN" "$INSTALL_BIN"
  TMP_BIN=""
}

write_systemd_unit() {
  config_dir="$1"
  data_dir="$2"
  if [ -L "$SYSTEMD_DIR" ]; then
    fail "refusing symlink directory: $SYSTEMD_DIR"
  fi
  if [ -e "$SYSTEMD_DIR" ] && [ ! -d "$SYSTEMD_DIR" ]; then
    fail "path exists and is not a directory: $SYSTEMD_DIR"
  fi
  if [ ! -d "$SYSTEMD_DIR" ]; then
    mkdir -p "$SYSTEMD_DIR"
    chmod 0755 "$SYSTEMD_DIR"
  fi
  if [ -L "$SYSTEMD_DIR" ]; then
    fail "refusing symlink directory: $SYSTEMD_DIR"
  fi
  if [ -L "$SYSTEMD_UNIT" ]; then
    fail "refusing symlink target: $SYSTEMD_UNIT"
  fi

  TMP_UNIT="$(mktemp "${SYSTEMD_DIR}/.waygate-agent.service.tmp.XXXXXX")"
  if [ -L "$TMP_UNIT" ]; then
    fail "refusing symlink temp file: $TMP_UNIT"
  fi
  cat >"$TMP_UNIT" <<EOF
[Unit]
Description=Waygate Node Agent (waygate-agent)
Documentation=https://github.com/prorok210/waygate
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=waygate-agent
Group=waygate-agent
ExecStart=/usr/local/bin/waygate-agent serve --config ${config_dir}/agent.json --keep-core-on-exit
ExecReload=/bin/kill -HUP \$MAINPID
KillMode=process
Restart=on-failure
RestartSec=5s
TimeoutStopSec=20s
LimitNOFILE=65536

# Process and filesystem hardening
UMask=0077
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
SystemCallArchitectures=native
# Allows waygate-agent and its supervised proxy cores / mirrors to bind privileged ports (e.g. :443).
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
AmbientCapabilities=CAP_NET_BIND_SERVICE
# Covers waygate-agent, the active supervised proxy core, and concurrent probe subprocesses.
MemoryHigh=768M
MemoryMax=1G
ReadWritePaths=${data_dir}
ReadOnlyPaths=${config_dir}

[Install]
WantedBy=multi-user.target
EOF
  chown root:root "$TMP_UNIT"
  chmod 0644 "$TMP_UNIT"
  mv -f "$TMP_UNIT" "$SYSTEMD_UNIT"
  TMP_UNIT=""
}

run_non_root_join() {
  server_url="$1"
  ca_sha256="$2"
  config_dir="$3"
  data_dir="$4"
  node_name="$5"

  join_token="$WAYGATE_JOIN_TOKEN"
  unset WAYGATE_JOIN_TOKEN

  set -- "$INSTALL_BIN" join \
    --server "$server_url" \
    --token-stdin \
    --ca-sha256 "$ca_sha256" \
    --config-dir "$config_dir" \
    --data-dir "$data_dir" \
    --pki-dir "${data_dir}/pki"
  if [ -n "$node_name" ]; then
    set -- "$@" --name "$node_name"
  fi

  join_rc=0
  if command -v runuser >/dev/null 2>&1; then
    printf '%s\n' "$join_token" | runuser -u "$AGENT_USER" -- "$@" || join_rc=$?
  elif command -v su >/dev/null 2>&1; then
    # shellcheck disable=SC2016 # Intentionally expanded by the target /bin/sh, not the caller.
    printf '%s\n' "$join_token" | su -s /bin/sh "$AGENT_USER" -c 'if [ "${1:-}" = "--" ]; then shift; fi; exec "$@"' sh -- "$@" || join_rc=$?
  else
    join_token=""
    fail "neither runuser nor su found to run join as $AGENT_USER"
  fi
  join_token=""

  if [ "$join_rc" -ne 0 ]; then
    fail "waygate-agent join failed (exit $join_rc)"
  fi
}

main() {
  server_url=""
  ca_sha256=""
  node_name=""
  version=""
  release_base_url=""
  config_dir="$DEFAULT_CONFIG_DIR"
  data_dir="$DEFAULT_DATA_DIR"
  no_start=0

  while [ "$#" -gt 0 ]; do
    case "$1" in
      -h|--help)
        usage
        exit 0
        ;;
      --token|--token=*)
        fail "--token is not allowed; pass the token via WAYGATE_JOIN_TOKEN environment variable"
        ;;
      --server)
        [ "$#" -ge 2 ] || fail "missing value for --server"
        server_url="$2"
        shift 2
        ;;
      --server=*)
        server_url="${1#--server=}"
        shift
        ;;
      --ca-sha256)
        [ "$#" -ge 2 ] || fail "missing value for --ca-sha256"
        ca_sha256="$2"
        shift 2
        ;;
      --ca-sha256=*)
        ca_sha256="${1#--ca-sha256=}"
        shift
        ;;
      --name)
        [ "$#" -ge 2 ] || fail "missing value for --name"
        node_name="$2"
        shift 2
        ;;
      --name=*)
        node_name="${1#--name=}"
        shift
        ;;
      --version)
        [ "$#" -ge 2 ] || fail "missing value for --version"
        version="$2"
        shift 2
        ;;
      --version=*)
        version="${1#--version=}"
        shift
        ;;
      --release-base-url)
        [ "$#" -ge 2 ] || fail "missing value for --release-base-url"
        release_base_url="$2"
        shift 2
        ;;
      --release-base-url=*)
        release_base_url="${1#--release-base-url=}"
        shift
        ;;
      --config-dir)
        [ "$#" -ge 2 ] || fail "missing value for --config-dir"
        config_dir="$2"
        shift 2
        ;;
      --config-dir=*)
        config_dir="${1#--config-dir=}"
        shift
        ;;
      --data-dir)
        [ "$#" -ge 2 ] || fail "missing value for --data-dir"
        data_dir="$2"
        shift 2
        ;;
      --data-dir=*)
        data_dir="${1#--data-dir=}"
        shift
        ;;
      --no-start)
        no_start=1
        shift
        ;;
      *)
        fail "unknown option: $1"
        ;;
    esac
  done

  [ "$(id -u)" -eq 0 ] || fail "must be run as root (e.g. via sudo)"

  os_name="$(uname -s)"
  [ "$os_name" = "Linux" ] || fail "unsupported operating system: $os_name (Linux required)"

  raw_arch="$(uname -m)"
  case "$raw_arch" in
    x86_64|amd64) arch="amd64" ;;
    aarch64|arm64) arch="arm64" ;;
    *) fail "unsupported architecture: $raw_arch (amd64 or arm64 required)" ;;
  esac

  [ -n "${WAYGATE_JOIN_TOKEN:-}" ] || fail "WAYGATE_JOIN_TOKEN environment variable is required"
  is_single_line "$WAYGATE_JOIN_TOKEN" || fail "WAYGATE_JOIN_TOKEN must be a single line"

  [ -n "$server_url" ] || fail "--server is required"
  is_single_line "$server_url" || fail "--server must be a single line"
  [ -n "$ca_sha256" ] || fail "--ca-sha256 is required"
  validate_ca_sha256 "$ca_sha256"
  if [ -n "$node_name" ]; then
    is_single_line "$node_name" || fail "--name must be a single line"
  fi

  config_dir="$(validate_abs_dir "--config-dir" "$config_dir")"
  data_dir="$(validate_abs_dir "--data-dir" "$data_dir")"

  if [ -n "$version" ]; then
    validate_version "$version"
  fi

  if [ -z "$release_base_url" ]; then
    if [ -n "$version" ]; then
      release_base_url="${DEFAULT_RELEASE_REPO}/download/${version}"
    else
      release_base_url="${DEFAULT_RELEASE_REPO}/latest/download"
    fi
  fi
  release_base_url="${release_base_url%/}"
  validate_release_url "$release_base_url"

  command -v curl >/dev/null 2>&1 || fail "curl is required"
  command -v mktemp >/dev/null 2>&1 || fail "mktemp is required"
  if ! command -v sha256sum >/dev/null 2>&1 && ! command -v shasum >/dev/null 2>&1; then
    fail "sha256sum or shasum is required"
  fi

  WORKDIR="$(mktemp -d)"

  sums_path="${WORKDIR}/SHA256SUMS"
  printf 'install-agent: downloading SHA256SUMS from %s\n' "$release_base_url"
  curl_fetch "${release_base_url}/SHA256SUMS" "$sums_path"

  checksum_line="$(resolve_artifact_line "$sums_path" "$arch")"
  artifact_file="${checksum_line#*  }"
  case "$artifact_file" in
    */*|*..*|*" "*|"") fail "invalid artifact filename in SHA256SUMS: $artifact_file" ;;
  esac

  printf '%s\n' "$checksum_line" > "${WORKDIR}/artifact.sha256"

  artifact_path="${WORKDIR}/${artifact_file}"
  printf 'install-agent: downloading %s\n' "$artifact_file"
  curl_fetch "${release_base_url}/${artifact_file}" "$artifact_path"
  verify_sha256_file "$WORKDIR" "artifact.sha256"

  case "$artifact_file" in
    *.tar.gz)
      command -v tar >/dev/null 2>&1 || fail "tar is required to extract $artifact_file"
      extract_dir="${WORKDIR}/extract"
      mkdir -m 0700 "$extract_dir"
      tar -xzf "$artifact_path" -C "$extract_dir"
      bin_src="${extract_dir}/waygate-agent"
      ;;
    *)
      bin_src="$artifact_path"
      ;;
  esac

  install_binary "$bin_src"

  ensure_agent_user "$data_dir"
  ensure_dir "$config_dir" "${AGENT_USER}:${AGENT_GROUP}" 0700
  ensure_dir "$data_dir" "${AGENT_USER}:${AGENT_GROUP}" 0700
  ensure_dir "${data_dir}/pki" "${AGENT_USER}:${AGENT_GROUP}" 0700
  ensure_dir "${data_dir}/cores" "${AGENT_USER}:${AGENT_GROUP}" 0700
  ensure_dir "${data_dir}/runtime" "${AGENT_USER}:${AGENT_GROUP}" 0700
  ensure_dir "${data_dir}/runtime/xray" "${AGENT_USER}:${AGENT_GROUP}" 0700
  ensure_dir "${data_dir}/runtime/singbox" "${AGENT_USER}:${AGENT_GROUP}" 0700
  ensure_dir "${data_dir}/runtime/haproxy" "${AGENT_USER}:${AGENT_GROUP}" 0700
  ensure_dir "${data_dir}/logs" "${AGENT_USER}:${AGENT_GROUP}" 0700
  ensure_dir "${data_dir}/tls-certs" "${AGENT_USER}:${AGENT_GROUP}" 0700
  ensure_dir "${data_dir}/mirrors" "${AGENT_USER}:${AGENT_GROUP}" 0700

  write_systemd_unit "$config_dir" "$data_dir"

  printf 'install-agent: enrolling node as %s\n' "$AGENT_USER"
  run_non_root_join "$server_url" "$ca_sha256" "$config_dir" "$data_dir" "$node_name"

  if [ "$no_start" -eq 1 ]; then
    printf 'install-agent: installed and enrolled (--no-start set; skipping systemd start).\n'
    exit 0
  fi

  if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload
    systemctl enable --now waygate-agent
    printf 'install-agent: waygate-agent installed, enrolled, and started.\n'
  else
    printf 'install-agent: systemd is not active; start the agent manually with:\n'
    printf '  %s serve --config %s/agent.json --keep-core-on-exit\n' "$INSTALL_BIN" "$config_dir"
  fi
}

main "$@"
