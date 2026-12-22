# External Provider Plugins (`providers_dir` / JSON-over-stdio v1)

> **Deprecation Notice:** Built-in cloud VM providers (`hetzner`, `sprintbox`, `webdock`), automated IP rotation, and the external JSON-over-stdio plugin SDK (`providers_dir`) are frozen and scheduled for removal in an upcoming release, replaced by host-native IP auto-detection from `waygate-agent`. Cloudflare DNS sync and Managed Subscription Mirrors remain supported.

## Context & Architectural Decision (ADR)

`waygated` ships built-in adapters for `cloudflare`, `hetzner`, `sprintbox`, and `webdock` (with internal fallback for unbound/legacy manual IP rotations). Operators using other VPS hosters or DNS providers need a way to integrate custom IP allocation and DNS record management without forking `waygated` or sacrificing static binary builds (`CGO_ENABLED=0`).

### Decision

`waygated` loads external provider executables from an optional `providers_dir` (`WAYGATE_PROVIDERS_DIR`) and communicates with them over a versioned **JSON-over-stdio protocol (`protocol_version: 1`)**.

Alternatives considered and rejected:
- **Go `plugin` (`.so`)**: requires `CGO_ENABLED=1`, exact Go toolchain/dependency parity, and runs untrusted third-party code in-process.
- **Embedded scripting/WASM runtime**: adds runtime dependencies to `waygated` and limits ecosystem tooling.
- **Daemonized gRPC/HTTP plugins**: complicates systemd unit lifecycle and secret isolation.

Standalone executables with one-shot JSON-over-stdio invocations keep `waygated` static (`CGO_ENABLED=0`), isolate crashes/timeouts at the OS process-group boundary, and allow plugins to be written in Go or any other language.

---

## Discovery & Security Invariants

When `providers_dir` is configured (`""` disables plugin loading; a non-existent directory loads zero plugins unless an ancestor is unsafe):

1. **Symlink-Free Directory & Entries**:
   - Every ancestor component of `providers_dir` and `providers_dir` itself is walked and checked via `os.Lstat` (refusing symlinks; only macOS OS root symlinks `/var`, `/tmp`, `/etc` are exempted on `darwin`).
   - Every entry inside `providers_dir` is inspected via `os.Lstat`. Any symlink entry or non-regular special file (FIFO, socket, device) fails discovery closed.
   - Subdirectories and non-executable regular files (such as `.md` or `.txt` files) are ignored.
2. **File & Directory Permissions**:
   - `providers_dir` must not be world-writable (`mode & 0002 == 0`).
   - Executable plugins must be regular files with at least one execute bit (`mode & 0111 != 0`) and must not be world-writable (`mode & 0002 == 0`).
3. **No Shell Execution & Minimal Environment**:
   - Plugins are executed directly via `exec.CommandContext` (never via `sh -c`).
   - `cmd.Env` is stripped to `["PATH=/usr/local/bin:/usr/bin:/bin"]`.
4. **Stdin-Only Secrets & Scrubbing**:
   - Provider configuration (including tokens/secrets) is passed strictly in the JSON request body on `stdin`, never in `argv` or environment variables.
   - Values of fields marked `secret: true` (or `type: "password"`) are scrubbed (`[REDACTED]`) from all error messages and logs.
5. **Process-Group Isolation & Bounded I/O**:
   - On Unix, each plugin runs in its own process group (`Setpgid: true`). On context cancellation or timeout (`<= 5s` for `manifest`, bounded operation timeout for runtime actions), `waygated` kills the entire process group (`SIGKILL` to `-pid`) so orphan child processes cannot linger.
   - `stdout` is bounded to `1 MiB` and `stderr` to `64 KiB`.
6. **Fail-Closed Validation & Kind Uniqueness**:
   - `protocol_version` must equal `1`.
   - `kind` must match `^[a-z][a-z0-9_-]{1,31}$` and must not collide with built-in kinds (`manual`, `hetzner`, `sprintbox`, `webdock`, `cloudflare`) or another loaded plugin.
   - `category` must be `"vm"` or `"dns"`.
   - `fields` (account-level configuration) and optional `node_fields` (per-node `ip_provider_meta` / `dns_provider_meta` fields) are each capped at `32` descriptors with unique keys per section, optional `advanced: true` UI flag, and `type` in `("text", "password", "select")`.
   - `node_fields` MUST NOT declare `secret: true` or `type: "password"` — plugins violating this fail discovery closed.
   - `capabilities` must match `category`:
     - `category: "vm"` plugins must set `can_allocate_ip` or `requires_manual_ip`, and must not set `can_manage_dns`. Optional VM flags: `can_rotate_ip`, `can_reboot_server`, `can_discover_servers`.
     - `rotation_flow` (optional for `category: "vm"` when `can_rotate_ip: true`) is capped at `16` non-empty steps (`<= 128` runes each, no control characters). `category: "dns"` plugins must not set `can_rotate_ip`, `can_reboot_server`, `can_discover_servers`, or `rotation_flow`.
   - All IP addresses returned by `allocate_ip`, `rotate_ip`, `list_servers`, and `get_server`, and DNS changes returned by `update_records`, are validated by `waygated` (`ValidatePublicIPFamily`, `ValidateFQDN`) before persistence.

---

## Protocol v1 Specification

Every invocation sends a single JSON object on `stdin` and expects a single JSON object on `stdout` before exiting with code `0`.

### Request Envelope

```json
{
  "protocol_version": 1,
  "action": "manifest | validate | test | allocate_ip | assign_ip | release_ip | reboot_server | rotate_ip | list_servers | get_server | update_records | upsert_txt_record | delete_txt_record",
  "config": {
    "api_token": "example-token"
  },
  "payload": {}
}
```

### Response Envelope

Success:

```json
{
  "ok": true,
  "result": {}
}
```

Failure:

```json
{
  "ok": false,
  "error": "human-readable error without echoing secrets"
}
```

### Action Contracts

#### 1. `manifest` (startup discovery, timeout <= 5s)

Request `config` and `payload` are empty. Response `result`:

```json
{
  "protocol_version": 1,
  "kind": "example-vm",
  "category": "vm",
  "display_name": "Example Cloud VM",
  "description": "Allocates and attaches public IPs via Example Cloud.",
  "capabilities": {
    "can_allocate_ip": true,
    "can_manage_dns": false,
    "requires_manual_ip": false,
    "can_rotate_ip": true,
    "can_reboot_server": true,
    "can_discover_servers": true,
    "rotation_flow": ["allocate_ip", "assign_ip", "release_ip"]
  },
  "fields": [
    {
      "key": "api_token",
      "label": "API Token",
      "type": "password",
      "secret": true,
      "required": true,
      "placeholder": "example-api-token"
    },
    {
      "key": "region",
      "label": "Region",
      "type": "select",
      "secret": false,
      "required": false,
      "options": ["eu-central", "us-east"]
    },
    {
      "key": "endpoint",
      "label": "Endpoint",
      "type": "text",
      "secret": false,
      "required": false,
      "advanced": true,
      "placeholder": "https://api.example.com"
    }
  ],
  "node_fields": [
    {
      "key": "server_id",
      "label": "Server ID",
      "type": "text",
      "secret": false,
      "required": true,
      "placeholder": "ex-srv-1"
    }
  ]
}
```

#### 2. `validate`

Request includes `config` (operator-supplied key/value pairs). Response on success:

```json
{
  "ok": true,
  "result": {
    "valid": true
  }
}
```

#### 3. `allocate_ip` (`category: "vm"` with `can_allocate_ip: true`)

Request `payload`:

```json
{
  "family": "ipv4",
  "name": "exit-1-rot",
  "server_id": "srv-100",
  "datacenter": "eu-central",
  "ip_type": "primary"
}
```

Response `result` (RFC 5737 / RFC 3849 example IP):

```json
{
  "id": "ip-200",
  "ip": "203.0.113.200",
  "family": "ipv4",
  "ip_type": "primary",
  "assigned": false,
  "server_id": "srv-100"
}
```

#### 4. `assign_ip` (`category: "vm"` with `can_allocate_ip: true`)

Request `payload`:

```json
{
  "ip_id": "ip-200",
  "ip": "203.0.113.200",
  "ip_type": "primary",
  "server_id": "srv-100"
}
```

Response: `{ "ok": true, "result": { "assigned": true } }`.

#### 5. `release_ip` (`category: "vm"` with `can_allocate_ip: true`)

Request `payload`:

```json
{
  "ip_id": "ip-200"
}
```

Response: `{ "ok": true, "result": { "released": true } }`.

#### 6. `update_records` (`category: "dns"` with `can_manage_dns: true`)

Request `payload`:

```json
{
  "zone_id": "zone-example-001",
  "records": [
    {
      "type": "A",
      "name": "edge.example.com",
      "content": "203.0.113.200",
      "ttl": 120
    }
  ]
}
```

Response `result` (includes prior state for fail-closed rollback):

```json
{
  "changes": [
    {
      "zone_id": "zone-example-001",
      "record_id": "rec-1",
      "type": "A",
      "name": "edge.example.com",
      "created": false,
      "deleted": false,
      "previous_content": "198.51.100.10",
      "previous_ttl": 120,
      "previous_proxied": false,
      "new_content": "203.0.113.200",
      "new_ttl": 120,
      "new_proxied": false
    }
  ]
}
```

On partial failure, a DNS plugin may return `"ok": false, "error": "..."` along with `"result": { "changes": [...] }` containing any mutations already applied so `RotationManager` can roll them back cleanly.

#### 7. `reboot_server` (optional, `category: "vm"` with `can_reboot_server: true`)

`can_reboot_server`, `can_rotate_ip`, `can_discover_servers`, and `rotation_flow` are **optional** in `protocol_version: 1` manifests for strict backward compatibility — existing v1 manifests that omit them default to `false` (`[]` for `rotation_flow`).

Request `payload`:

```json
{
  "server_id": "srv-100"
}
```

Response `result`:

```json
{
  "server_id": "srv-100",
  "action_id": "act-reboot-1",
  "status": "success",
  "rebooted": true
}
```

#### 8. `rotate_ip` (optional, `category: "vm"` with `can_rotate_ip: true`)

Used for provider-driven, server-bound IP replacement when the plugin advertises `can_rotate_ip: true` (optionally describing its ordered steps via `rotation_flow` in `manifest`).

Request `payload`:

```json
{
  "family": "ipv4",
  "server_id": "srv-100",
  "primary_ip_id": "ip-100"
}
```

Response `result` (RFC 5737 / RFC 3849 example IPs only):

```json
{
  "old_ip_id": "ip-100",
  "old_ip": "198.51.100.10",
  "new_ip_id": "ip-200",
  "new_ip": "203.0.113.200",
  "family": "ipv4",
  "server_id": "srv-100",
  "steps_completed": ["allocate_ip", "assign_ip", "release_ip"]
}
```

#### 9. `test` (optional connectivity & credential check)

Verifies live API reachability and credential validity without mutating cloud or DNS state. If a legacy protocol v1 plugin replies with `"ok": false` and `"error": "unsupported action ..."`, `waygated` automatically falls back to invoking `"validate"`.

Request includes `config`; `payload` is empty. Response `result`:

```json
{
  "ok": true,
  "detail": "Example VM plugin connection verified",
  "account_hint": "eu-central"
}
```

#### 10. `list_servers` (optional, `category: "vm"` with `can_discover_servers: true`)

Returns the list of cloud VMs available under the configured provider credentials. When `can_discover_servers` is `false`, Waygate fails closed (`ErrUnsupported`) without spawning the plugin executable.

Request `payload`: `{}` (or `null`).

Response `result` (RFC 5737 / RFC 3849 example IPs only):

```json
{
  "servers": [
    {
      "id": "ex-srv-1",
      "name": "example-eu-edge-1",
      "status": "running",
      "datacenter": "eu-central-dc1",
      "location": "eu-central",
      "server_type": "ex-vcpu-2",
      "public_ipv4": "198.51.100.10",
      "public_ipv6": "2001:db8::10",
      "primary_ipv4_id": "ex-ipv4-100",
      "primary_ipv6_id": "ex-ipv6-100"
    }
  ]
}
```

All non-empty `public_ipv4` / `public_ipv6` values are normalized (IPv6 `/64` CIDRs convert to `::1`) and fail-closed validated as public Internet addresses (private, loopback, and link-local ranges are rejected).

#### 11. `get_server` (optional, `category: "vm"` with `can_discover_servers: true`)

Fetches live VM metadata and current public IPs for a single `server_id`.

Request `payload`:

```json
{
  "server_id": "ex-srv-1"
}
```

Response `result`:

```json
{
  "server": {
    "id": "ex-srv-1",
    "name": "example-eu-edge-1",
    "status": "running",
    "datacenter": "eu-central-dc1",
    "location": "eu-central",
    "server_type": "ex-vcpu-2",
    "public_ipv4": "198.51.100.10",
    "public_ipv6": "2001:db8::10",
    "primary_ipv4_id": "ex-ipv4-100",
    "primary_ipv6_id": "ex-ipv6-100"
  }
}
```

Return `"ok": false` with a `"not_found"` / `"not found"` error message (or `"result": {"server": null}`) if the server no longer exists.

#### 12. `upsert_txt_record` & `delete_txt_record` (optional, `category: "dns"` with `can_manage_txt: true`)

`can_manage_txt` is **optional** in `protocol_version: 1` DNS plugin manifests (`false` when omitted for full backward compatibility). DNS plugins declaring `"can_manage_txt": true` enable automated ACME DNS-01 certificate issuance for subscription mirrors.

`upsert_txt_record` request `payload`:

```json
{
  "zone_id": "zone-example-001",
  "name": "_acme-challenge.sub.example.com",
  "content": "acme-dns01-validation-digest",
  "ttl": 120
}
```

Response `result`:

```json
{
  "zone_id": "zone-example-001",
  "record_id": "rec-txt-1",
  "name": "_acme-challenge.sub.example.com",
  "content": "acme-dns01-validation-digest",
  "ttl": 120,
  "created": true
}
```

`delete_txt_record` request `payload` (`content` may be empty to delete all TXT records matching `name`):

```json
{
  "zone_id": "zone-example-001",
  "name": "_acme-challenge.sub.example.com",
  "content": "acme-dns01-validation-digest"
}
```

Response: `{ "ok": true, "result": {} }`.
- **Zone discovery limitation:** `list_zones` is not part of `protocol_version: 1`. `POST /api/v1/providers/zones` works only with the built-in Cloudflare DNS provider; external DNS plugins receive operator-supplied `zone_id` values directly.

---

## Reference Implementation

See [`cmd/waygate-provider-example/main.go`](../cmd/waygate-provider-example/main.go) for a standalone, zero-dependency Go reference plugin supporting VM (`example-vm`) and basic DNS (`example-dns`; does not implement optional `upsert_txt_record` / `delete_txt_record`) modes.
