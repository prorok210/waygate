# Xray TLS/CDN Security Modes & XHTTP Split (`downloadSettings`) Design

**Date:** 2026-12-14  
**Issue:** #260  
**Status:** Approved — Phase 1 (Backend & OpenAPI) in progress; Phase 2 (Web UI) deferred until `refactor/node-detail-ui` merges into `main`  
**Branch:** `feat/260-xray-tls-cdn-xhttp-split`

## 1. Context & Goals

Waygate currently hardcodes `security: "reality"` on all managed Xray client inbounds (`internal/xray/generator.go`) and hardcodes `Security: sub.SecurityReality` when projecting chain endpoints into subscriptions (`internal/sync/sub_provider.go`). Meanwhile, `internal/sub` already supports `SecurityTLS`, `SecurityNone`, `ALPN`, `HTTPHost`, and `XHTTPExtra.DownloadSettings` across subscription renderers (`vless`, `clash`, `singbox`, `xray`).

To support deployment behind L7 reverse proxies / CDNs (Cloudflare, nginx, Caddy) and asymmetric XHTTP Split (`downloadSettings`) flows without breaking backward compatibility or sacrificing live gRPC user sync and traffic accounting, this design adds:

1. **`security_mode` on Xray nodes (`"reality" | "tls" | "none"`):**
   - `"reality"` (default): preserves existing `self_steal` / `external` REALITY behavior verbatim.
   - `"tls"`: native TLS 1.3 client inbound using operator-provisioned certificate/key file paths on the host + optional `tls_sni`, `tls_alpn`, and `tls_reject_unknown_sni`.
   - `"none"`: plaintext client inbound bound **strictly to loopback** (`127.0.0.1` or `::1`) for local TLS termination behind a reverse proxy / CDN, publishing external `TLS` parameters in client subscriptions.
2. **CDN & HTTP Host publication overrides:** optional `cdn_host`, `cdn_port`, and `xhttp_host` so clients dial a CDN edge IP/hostname while keeping the origin `SNI` and HTTP `Host`.
3. **Structured XHTTP Split (`xhttp_download` -> `downloadSettings`):** hybrid configuration supporting both explicit allowlisted CDN/edge endpoints and managed cluster `node_id` references (automatically staying in sync across IP rotations), with strict fail-closed validation rejecting loopback, RFC 1918, ULA, CGNAT, link-local, multicast, and invalid ports.
4. **Live subscription preview in `POST /api/v1/nodes/{id}/config/preview`:** returns rendered `vless`, `clash`, `singbox`, and `xray` client previews alongside `config.json` from unsaved candidate node configs (falling back to a synthetic 1-hop chain when the node has no active chains yet).

## 2. Delivery Phases

- **Phase 1 (implemented first):** Full Go backend (`internal/core`, `internal/xray`, `internal/sub`, `internal/sync`, `internal/server`), OpenAPI 3.0.3 (`docs/openapi.yaml`, `docs/API_CONTRACT.md`), regenerated TypeScript API schema (`web/src/api/schema.generated.ts`), and comprehensive Go unit/integration/contract tests. Zero PostgreSQL schema migrations required.
- **Phase 2 (deferred until `refactor/node-detail-ui` merges):** Web UI form sections (`XraySecuritySection`, `XraySplitDownloadSection`, updated `XrayTransportSection`, and tabbed `RenderedConfigPreview` for `config.json` + subscription formats), EN/RU translations, MSW mocks, Storybook stories, `verify:ui`, Playwright E2E tests, and local preview stand for visual review.

## 3. Data Model (`XrayCoreConfig` in `core_config_json`)

All new settings live in `XrayCoreConfig` (`internal/core/xray_driver.go`) and are mirrored in `rawXrayCoreHints` (`internal/xray/core_hints.go`). Missing fields preserve existing defaults (`security_mode: "reality"`).

### 3.1 Top-Level Fields Added to `XrayCoreConfig`

| JSON field | Type | Default | Constraints / Notes |
| --- | --- | --- | --- |
| `security_mode` | `string` | `"reality"` | Allowed: `"reality"`, `"tls"`, `"none"`. |
| `tls_cert_file` | `string` | `""` | Required when `security_mode == "tls"`. Must be an absolute path (`/...`), length `<= 512`, no `..` path traversal segments, no control chars or quotes. |
| `tls_key_file` | `string` | `""` | Required when `security_mode == "tls"`. Same path validation as `tls_cert_file`. |
| `tls_sni` | `string` | `""` | Optional domain validated via `xray.ValidateSNI`. Used for client TLS SNI (and HAProxy downstream SNI when `security_mode == "tls"`). Falls back to `node.public_domain`, then `cdn_host` (when domain). |
| `tls_alpn` | `[]string` | `nil` | Optional deduplicated allowlist of `"h2"`, `"http/1.1"`, `"h3"`. Emitted on both server `tlsSettings.alpn` (in `"tls"` mode) and client subscriptions. |
| `tls_reject_unknown_sni` | `*bool` | `nil` | Optional flag mapped to `tlsSettings.rejectUnknownSni` in `"tls"` mode. |
| `none_listen_addr` | `string` | `"127.0.0.1"` | Allowed strictly: `"127.0.0.1"` or `"::1"`. Any non-loopback value fails closed. |
| `cdn_host` | `string` | `""` | Optional public CDN edge domain or public IPv4/IPv6 published as client dial address while preserving `SNI`/`Host`. Rejects loopback, RFC 1918, ULA, CGNAT, link-local, multicast, unspecified. |
| `cdn_port` | `int` | `0` | Optional external port (`1..65535`) published in subscriptions. In `"none"` mode defaults to `443` when omitted; in `"tls"` / `"reality"` defaults to the chain entry port. |
| `xhttp_host` | `string` | `""` | Optional HTTP `Host` header for XHTTP (`xhttpSettings.host` on server and client). Validated as safe hostname (no whitespace/control/path chars). |
| `xhttp_download` | `*XrayXHTTPDownloadConfig` | `nil` | Optional structured XHTTP Split (`downloadSettings`) configuration. |

### 3.2 `XrayXHTTPDownloadConfig` Schema

```json
{
  "enabled": true,
  "target_mode": "explicit",
  "node_id": 0,
  "address": "dl-cdn.example.com",
  "port": 443,
  "security": "tls",
  "sni": "dl.example.com",
  "alpn": ["h2"],
  "fingerprint": "firefox",
  "reality_public_key": "",
  "reality_short_id": "",
  "reality_spider_x": "",
  "xhttp_host": "dl.example.com",
  "xhttp_path": "/xhttp",
  "xhttp_mode": "auto"
}
```

Validation rules when `xhttp_download != nil && xhttp_download.enabled`:

- Permitted **only** when effective `client_transport == "xhttp"` (fail-closed rejection on `vision`, `ws`, `grpc`, `httpupgrade`).
- `target_mode`: `"explicit"` (default when omitted) or `"node"`.
- Common optional fields:
  - `port`: `0` (inherit/default `443`) or `1..65535`.
  - `alpn`: allowlist of `"h2"`, `"http/1.1"`, `"h3"`.
  - `fingerprint`: validated via `xray.NormalizeFingerprint` (defaults to parent node fingerprint).
  - `xhttp_host`: safe hostname when non-empty.
  - `xhttp_path`: starts with `/`, safe URL path chars, no control chars/whitespace (defaults to parent node `xhttp_path`).
  - `xhttp_mode`: `""` or one of `"auto"`, `"packet-up"`, `"stream-up"`, `"stream-one"` (defaults to `"auto"`).
- **`target_mode == "explicit"`:**
  - `node_id` must be `0`.
  - `address` is required and must be a valid public domain or public unicast IP (fail-closed rejection of loopback, RFC 1918, ULA, CGNAT `100.64.0.0/10`, link-local, multicast, unspecified `0.0.0.0`/`::`, and `localhost`/`.local`/`.internal`).
  - `security`: `"tls"` (default) or `"reality"` (never `"none"` for internet-facing client download endpoints).
  - For `security == "tls"`: `sni` defaults to `address` when `address` is a domain (if `address` is an IP literal, `sni` must be explicitly provided via `sni` or `xhttp_host`).
  - For `security == "reality"`: `sni`, `reality_public_key`, `reality_short_id`, `reality_spider_x` inherit from the terminating node when omitted (or must be explicitly provided if the terminating node is not in `"reality"` mode).
- **`target_mode == "node"`:**
  - `node_id` must be `> 0`.
  - `address` must be empty (address is dynamically resolved from the target managed node's `cdn_host`, `public_domain`, `public_ipv4`, or `public_ipv6` so IP rotations update `downloadSettings` automatically).
  - At subscription resolution time, the target node must exist, be enabled, and resolve to a valid public address (passing the same public-address guard).
  - Security/SNI/ALPN/REALITY parameters resolve from the target node's effective configuration (or the terminating node's REALITY keys when the target node is an L4 HAProxy front-end), with explicit override fields taking precedence when set.

## 4. Xray Inbound Generation & Security Invariants (`internal/xray`, `internal/core`)

### 4.1 Client Inbound Stream Settings (`internal/xray/generator.go`)

- **`security_mode == "reality"`:** unchanged (`streamSettings.security = "reality"`, `realitySettings`).
- **`security_mode == "tls"`:**
  - `streamSettings.security = "tls"`, `realitySettings = nil`.
  - `streamSettings.tlsSettings = { minVersion: "1.3", alpn?: [...], rejectUnknownSni?: true, certificates: [{ certificateFile, keyFile }] }`.
  - `xhttpSettings.host` is populated when `xhttp_host != ""`.
  - `client_transport == "vision"` is allowed with `"tls"` (Xray supports `xtls-rprx-vision` over TLS 1.3).
- **`security_mode == "none"`:**
  - `streamSettings.security = "none"`, `realitySettings = nil`, `tlsSettings = nil`.
  - **Fail-closed loopback bind:** `resolveGroupListenerSpecs` emits a **single** loopback listener (`listen: "127.0.0.1"` or `"::1"` from `none_listen_addr`) on `entry_port` when `> 0`, otherwise `direct_port` (defaulting to `DefaultDirectPort = 8443` so Xray does not collide with a local nginx/Caddy TLS terminator on `:443`). Public IPv4/IPv6 binds are never generated in `"none"` mode.
  - **`vision` forbidden with `"none"`:** `client_transport == "vision"` is rejected fail-closed when `security_mode == "none"`.
  - **HAProxy L4 passthrough forbidden before `"none"`:** `internal/core/graph.go` and `internal/xray/chains.go` reject chains where `terminatingIdx > 0` (preceded by HAProxy L4 passthrough) and the terminating Xray node has `security_mode == "none"`.
  - **HAProxy L4 passthrough before `"tls"`:** permitted; `effectiveNodeSNI` in `internal/core/graph.go` resolves `tls_sni` (falling back to `public_domain`) as `DownstreamSNI`.

### 4.2 Conditional REALITY Validation (`internal/xray/chains.go`)

`prepareRealityAndTransitPorts` requires REALITY keys/dest/SNI and checks `cover_tls_port` collisions only when:
- `(len(b.clientGroups) > 0 && b.vn.securityMode == SecurityModeReality) || needV4Transit || needV6Transit`.

Standalone or entry nodes running `security_mode: "tls"` or `"none"` without incoming IPv4/IPv6 inter-node transit therefore work cleanly without REALITY keys or `cover_tls_port`. Nodes that also terminate inter-node IPv4/IPv6 transit continue using REALITY on `transit_port`.

### 4.3 Wire Validation & Secret Redaction (`internal/core/xray_driver.go`)

- **`ValidateWireConfig` (and template validation):** for any VLESS inbound whose tag is not `transit-wg` and whose `streamSettings.security` is `"none"` or empty, `listen` MUST be `"127.0.0.1"` or `"::1"`. Public or wildcard (`0.0.0.0`, `::`, `""`) plaintext VLESS inbounds are rejected fail-closed.
- **`RedactXrayConfig`:** continues redacting `privateKey`/`password`/client UUIDs and additionally masks inline PEM key arrays/strings under `tlsSettings.certificates[*].key` (while preserving non-secret file paths such as `keyFile` and `certificateFile`).

## 5. Subscription Resolution & Previews (`internal/xray`, `internal/sync`, `internal/sub`)

### 5.1 `xray.SubscriptionEndpoint` Extensions

Add to `xray.SubscriptionEndpoint`:
- `Security string` (`"reality" | "tls" | "none"`)
- `ALPN []string`
- `HTTPHost string`
- `XHTTPExtra *SubscriptionXHTTPExtra` (containing `DownloadSettings map[string]any`)

Resolution rules in `internal/xray/subscription.go`:
- **`security_mode == "reality"`:** `Security = "reality"`, existing REALITY fields preserved. When `cdn_host` is unset, host emission follows existing `public_domain` / `public_ipv4` / `public_ipv6` rules; when `xhttp_host` is set on `xhttp`, `HTTPHost = xhttp_host`.
- **`security_mode == "tls"`:**
  - `Security = "tls"`, `PublicKey = ""`, `ShortID = ""`, `SpiderX = ""`.
  - `SNI = firstNonEmpty(tls_sni, entry.PublicDomain, domainOnly(cdn_host))`.
  - `ALPN = tls_alpn`.
  - `HTTPHost`: transport-specific host (`xhttp_host` / `ws_host` / `httpupgrade_host`) with fallback to `SNI` when `cdn_host` differs from `SNI`.
  - Dial host: if `cdn_host != ""`, emit a single endpoint dialing `cdn_host` on `firstPositive(cdn_port, port)`; otherwise emit using existing `public_domain` / `public_ipv4` / `public_ipv6` logic on `firstPositive(cdn_port, port)`.
- **`security_mode == "none"`:**
  - External clients terminate TLS at the reverse proxy / CDN, so published `Security = "tls"`, `PublicKey = ""`, `ShortID = ""`, `SpiderX = ""`.
  - Dial host: `firstNonEmpty(cdn_host, entry.PublicDomain)`. Fail-closed: if both are empty (and there is no external hostname to dial), skip publishing the endpoint rather than leaking loopback addresses.
  - Dial port: `firstPositive(cdn_port, DefaultPublicPort)` (`443`).
  - `SNI = firstNonEmpty(tls_sni, entry.PublicDomain, domainOnly(cdn_host))`, `ALPN = tls_alpn`, `HTTPHost` as above.
- **XHTTP Split (`xhttp_download.enabled`):**
  - Resolves into a canonical Xray `downloadSettings` JSON object:
    ```json
    {
      "address": "dl-cdn.example.com",
      "port": 443,
      "network": "xhttp",
      "security": "tls",
      "tlsSettings": { "serverName": "dl.example.com", "fingerprint": "firefox", "alpn": ["h2"] },
      "xhttpSettings": { "host": "dl.example.com", "path": "/xhttp", "mode": "auto" }
    }
    ```
    (or `realitySettings` with `serverName`, `fingerprint`, `publicKey`, `shortId`, `spiderX` when `security == "reality"`).
  - Fail-closed: if resolution fails (e.g. target `node_id` missing/disabled or resolves to a private/loopback/CGNAT address), `BuildSubscriptionEndpointsFromChains` skips the invalid endpoint rather than emitting an unsafe or broken `downloadSettings`.
  - Additionally, `ClusterSyncer` / `XrayDriver.Render` / `ValidateNodeConfig` validates `xhttp_download` against the current cluster node set so operators receive immediate `400 bad_request` feedback on misconfiguration before saving.

### 5.2 `internal/sync/sub_provider.go` & `internal/sub`

- `sub_provider.go` propagates `ep.Security`, `ep.ALPN`, `ep.HTTPHost`, and `ep.XHTTPExtra` (including `DownloadSettings`) into `sub.Endpoint` instead of hardcoding `SecurityReality`.
- `internal/sub` renderers (`vless.go`, `clash.go`, `singbox.go`, `json.go`) are verified and covered by tests for `tls` + `alpn` + `host` + `downloadSettings` (noting that `sing-box` omits XHTTP-only `downloadSettings` cleanly while preserving `tls` / `alpn` / `server_name`).

### 5.3 Live Subscription Preview (`POST /api/v1/nodes/{id}/config/preview`)

Extend `NodeConfigPreview` (`internal/sync/node_config.go`, `internal/server/dto.go`, `docs/openapi.yaml`) with an optional `subscription_previews` field (`*NodeSubscriptionPreviews`):

```json
{
  "vless": "vless://00000000-0000-4000-8000-000000000001@...",
  "clash": "proxies:\n...",
  "singbox": "{\n  ...\n}\n",
  "xray": "{\n  ...\n}\n",
  "endpoints_count": 1,
  "synthetic": true
}
```

- Populated for `core_type == "xray"` when `config_mode != "raw"` (and omitted for `haproxy`/`none`/`raw`).
- Uses a deterministic non-secret sample UUID (`00000000-0000-4000-8000-000000000001`) so real user UUIDs are never exposed in node config previews.
- Uses active enabled chains terminating on this node when present (`synthetic: false`), or constructs a synthetic 1-hop direct chain for this node when no active chains terminate on it yet (`synthetic: true`).
- Note: `vless` preview contains raw newline-separated `vless://...` URI lines (human-readable in UI preview, not base64-opaque).

## 6. Verification Strategy (Phase 1)

1. **Unit tests (`internal/core`, `internal/xray`, `internal/sub`):**
   - `XrayCoreConfig` validation matrix: `security_mode` defaults & invalid values, `tls` cert/key path traversal & required fields, `none` loopback enforcement, `vision` + `none` rejection, `xhttp_download` on non-`xhttp` rejection, private/loopback/CGNAT/ULA/link-local/multicast address rejection in `cdn_host` and `xhttp_download`, `ValidateWireConfig` plaintext public bind rejection while preserving `transit-wg`, `RedactXrayConfig` inline TLS key masking.
   - `internal/xray` generator & chain compiler: `tls` inbound `tlsSettings` (minVersion 1.3, certs, alpn, rejectUnknownSni), `none` loopback listener on `127.0.0.1` / `::1` with `direct_port` fallback, standalone `tls`/`none` node without REALITY keys, hybrid node with `tls` client inbound + REALITY `transit_port`, `HAProxy -> TLS` SNI resolution, `HAProxy -> none` rejection.
   - `internal/xray/subscription.go` & `internal/sub`: end-to-end subscription rendering (`vless`, `clash`, `singbox`, `xray`) for `tls`, `none` behind CDN, `cdn_host` + `cdn_port` + `sni` + `alpn` + `xhttp_host`, and `xhttp_download` in both `explicit` and `node` modes (including IP update reflection on target node).
2. **Integration & API contract tests (`internal/sync`, `internal/server`):**
   - `PreviewNodeConfig` returning `subscription_previews` for real and synthetic chains across `reality`, `tls`, `none`, and `xhttp_download`.
   - `ValidateNodeConfig` rejecting invalid `xhttp_download.node_id` (missing, disabled, private-only target node).
   - OpenAPI contract validation (`openapi_contract_test.go`) and `multicore_api_test.go`.
3. **Full verification gates:**
   - `npm --prefix web run api:generate` & `npm --prefix web run api:check`
   - `make generate-check`, `make lint`, `make test-db-up && make test`, `make gitleaks`
   - Production dependency hygiene check (`go list -deps ./cmd/waygated ./cmd/waygate-agent`).
