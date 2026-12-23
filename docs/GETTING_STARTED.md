# Getting Started with Waygate

This guide explains Waygate's mental model, helps you pick a proxy core, shows common routing topologies, and walks through your first 15 minutes after logging in.

For installation, reverse proxies, and TLS setup, see [`docs/DEPLOYMENT.md`](DEPLOYMENT.md).

---

## How It Fits Together

Waygate splits management from proxy traffic:

```text
Operator (Web UI) ──► waygated (Control Plane + PostgreSQL)
                           ▲
                           │ outbound TLS 1.3 mTLS (:9443 or wss://)
                      waygate-agent (per server, no inbound mgmt port)
                           │ supervises Xray / sing-box / HAProxy
VPN Clients ───────────────┴──► Internet or External Gateway
```

For the full topology diagram and internals, see [`docs/ARCHITECTURE.md`](ARCHITECTURE.md).

---

## Core Concepts Glossary

- **Control Plane (`waygated`):** The management server backed by PostgreSQL (Active-Standby when multiple replicas share a database). It serves the Web UI and Admin API, stores topology and users, issues mTLS certificates, collects telemetry, and serves read-only client subscriptions. User proxy traffic never passes through it.
- **Node Agent (`waygate-agent`):** A lightweight daemon installed on each VPN/proxy server with no database. It connects outbound to `waygated` over TLS 1.3 mTLS (so nodes expose zero inbound management ports), reports host metrics, runs route probes, manages certificates, and supervises at most one active proxy core on the host.
- **Proxy Core:** The actual data-plane binary supervised by `waygate-agent`: `xray`, `singbox`, `haproxy`, or `none` (agent-only mode for monitoring, probing, or hosting subscription mirrors).
- **Chain:** An ordered path of 1 to 16 hops from a client entry node to an egress target (`direct`, an external gateway, or `blackhole`). Hop `0` is always a managed node where end users connect.
- **Hop Failover & Latency Pools:** Consecutive middle or exit node hops sharing a pool group automatically act as a resilient target group — either `failover` (prefer the primary hop, fall back when degraded) or `urltest` (continuously pick the lowest-latency healthy hop).
- **Routing Profile:** A reusable rule set attached to managed nodes by priority. Xray and sing-box profiles apply L7 rules (domain, IP, port, protocol, network, and sing-box `rule_set` tags -> `gateway`, `block`, or `direct`). HAProxy profiles apply L4 rules (SNI or source CIDR -> `reject`, `rate_limit`, or `backend`).
- **External Gateway:** A standalone outbound proxy (`vless`, `vmess`, `trojan`, `shadowsocks`, `socks`, `http`, or `wireguard`) that Waygate does not manage with an agent. You can attach it as a middle hop or as a chain's egress.
- **Access Group:** A reusable bundle of chains plus default traffic limit and reset schedule. Assigning subscriptions to an access group lets you grant or adjust chain access for many subscriptions at once.
- **HWID Device Binding:** Optional per-subscription device tracking using a client's `X-HWID` header. Waygate stores only a SHA-256 hash and short display prefix (never raw IDs), and lets you choose `off` (track only), `warn` (emit a warning header over `max_devices`), or `enforce` (reject new unbound devices above `max_devices`).
- **Client Inbound vs Transit Inbound:** A *client inbound* accepts connections from end-user VPN apps on hop `0` (for example, VLESS on `:443`). A *transit inbound* accepts inter-hop traffic arriving from an upstream Waygate node and authenticates that hop with a per-hop transit UUID.
- **Staged Apply / Pending Changes:** Editing nodes, inbounds, routing profiles, or chains saves your changes in PostgreSQL without restarting running proxy cores. Affected nodes appear under pending changes until you trigger **Apply**, which compiles the topology and pushes updates in waves from exit nodes back toward entry nodes.
- **Managed Subscription Mirror:** An HTTPS subscription endpoint hosted directly on a reverse-tunnel node. Clients hit the mirror, and the agent forwards read-only requests over mTLS back to `waygated` with a bounded stale-if-error cache in case the tunnel briefly drops.

---

## Which Proxy Core Should I Pick?

Each managed node runs one active core at a time. You can mix different cores across nodes inside the same multi-hop chain (for example, an HAProxy or Xray entry feeding a sing-box exit).

| Core | Best For | Key Protocols & Features | Reload & Telemetry |
| --- | --- | --- | --- |
| **Xray** (`xray`) | General-purpose entry, relay, and exit nodes | VLESS (`xhttp`, `vision`, `ws`, `grpc`, `httpupgrade`) with REALITY or TLS/ACME; full multi-inbound support | Restarts on config change; live user sync and per-user traffic stats |
| **sing-box** (`singbox`) | UDP-first or modern multi-protocol nodes (`1.12+`) | Hysteria2, TUIC, AnyTLS, and VLESS; interoperable with Xray hops | `SIGHUP` reload (recreates listeners and drops active sessions); traffic and online-IP stats when built with local APIs |
| **HAProxy** (`haproxy`) | Lightweight L4 TCP/SNI relay edges | TCP/SNI passthrough relays and SNI-based mirror sharing on `:443` | Graceful `SIGUSR2` reload; host metrics only (no per-user stats) |
| **None** (`none`) | Dedicated mirror hosts, probe nodes, or newly enrolled servers | Host telemetry, route probes, and HTTPS subscription mirrors without running a proxy | No proxy process |

Pick **Xray** if you want the simplest default for VLESS + REALITY or TLS chains. Pick **sing-box** when you need Hysteria2, TUIC, or AnyTLS. Pick **HAProxy** for thin L4 relay boxes forwarding encrypted TCP streams to downstream Xray or sing-box nodes.

---

## Common Multi-Hop Recipes

### 1. Single-Hop Direct Node

```text
Clients ──► [edge-01 (xray or sing-box)] ──► Destination
```

- **When to use:** Fastest setup with minimal latency when a single server already has the egress IP and reachability you want.
- **Setup:** One managed node, one client inbound, one 1-hop chain with `direct` egress.

### 2. Two-Hop Relay (Entry + Exit)

```text
Clients ──► [entry-01 (xray)] ──(IPv4 / IPv6 / wg0)──► [exit-01 (xray or sing-box)] ──► Destination
```

- **When to use:** Clients connect to a nearby entry node while traffic exits from a separate region or server.
- **Setup:** Two managed nodes; `exit-01` defines a transit inbound; `entry-01` defines a client inbound. Chain hops are `[entry-01, exit-01]` with `direct` egress. Choose `ipv4`, `ipv6`, `ipv6_prefer`, `ipv4_prefer` (automatic failover), or `wg0` (private WireGuard/overlay IP) for the hop link.

### 3. L4 Relay + External Gateway Egress

```text
Clients ──► [relay-01 (haproxy)] ──► [node-02 (xray)] ──► [external gateway] ──► Destination
```

- **When to use:** Keep TLS termination off the outer edge box, or route egress through a third-party SOCKS, HTTP, VLESS, Trojan, Shadowsocks, VMess, or WireGuard endpoint.
- **Setup:** Add the external endpoint under **Gateways** and probe it first. Build a chain `[relay-01, node-02, gateway]` (or set the chain egress to the gateway).

---

## Your First 15 Minutes

Before starting, make sure `waygated` is running and `WAYGATE_AGENT_TUNNEL_PUBLIC_URL` and `WAYGATE_SUB_BASE_URL` point to addresses your nodes and clients can reach (see [Default Listen Addresses & Ports](DEPLOYMENT.md#default-listen-addresses--ports) and [Reverse Proxy & Listener Isolation](DEPLOYMENT.md#5-reverse-proxy--listener-isolation)).

### 1. Enroll Your First Node

1. Sign in to the web console and open **Nodes -> Add Node**.
2. Enter a node name (for example `edge-eu-01`) and generate a single-use join token (15-minute default TTL).
3. Copy the generated `install-agent.sh` command and run it on your target Linux VPS (`amd64` or `arm64`).
4. Wait a few seconds until the node appears online in **Nodes**. The agent automatically detects the host's public IPv4/IPv6 addresses.

> **Tip:** To avoid exposing an inbound port for the agent itself, leave the default reverse mode enabled. Only TCP port `9443` (or your `wss://` HTTPS proxy — see [Node Agent](DEPLOYMENT.md#3-node-agent-waygate-agent) and [Reverse Proxy](DEPLOYMENT.md#5-reverse-proxy--listener-isolation)) needs to be reachable *on `waygated`*, not on the node.

### 2. Install and Activate a Proxy Core

1. Open the node in **Nodes** and go to its **Core** tab (quick setup presets pre-fill common Xray, sing-box, and HAProxy defaults).
2. Select a core driver (`xray`, `singbox`, or `haproxy`). For `xray` or `singbox`, click install to download a verified binary onto the node.
   - If the node cannot reach GitHub directly, use the **Via Control Plane** delivery option.
3. Configure at least one client inbound (for example VLESS + REALITY or TLS on port `443`). For a 2-hop chain, also add a transit inbound on the exit node.

### 3. Build a 1-Hop or 2-Hop Chain

1. Go to **Chains -> Create Chain** (use the quick presets or the readable pan-and-zoom Chain Canvas).
2. Pick your entry node as **Hop 0** and select its client inbound.
3. For a **1-hop chain**, leave egress set to **direct** and click **Save Draft** (or **Apply Now** to push immediately).
4. For a **2-hop chain**, add your exit node as **Hop 1**, pick its transit family (`ipv4`, `ipv6`, `ipv4_prefer`, `ipv6_prefer`, or `wg0`) and transit inbound, then save with **direct** egress (or choose an external gateway).

### 4. Apply Pending Changes

Nothing restarts while you edit. When your node and chain are saved:

1. Open the pending changes banner (or **Nodes** pending indicator) and review the affected nodes.
2. Click **Apply**. Waygate compiles the topology, pushes configs from exit nodes to entry nodes, runs dry-run validation (`xray run -test`, `sing-box check`, or `haproxy -c -f`), and rolls back automatically if a node rejects the config.
3. For multi-hop chains, run the chain probe from the chain detail page to confirm end-to-end reachability.

### 5. Create a User and Share a Subscription

1. Open **Users** and create a user.
2. Open **Subscriptions** (or create a subscription from the user detail view), assign it to your chain or an **Access Group**, and set optional quota, expiry, or HWID device limits.
3. Copy the subscription link or open its HTML portal URL (`?lang=en|ru` supported) for one-click import across 8 clients (with an OS-aware primary button, **All apps** drawer, inline QR code, live device-limit counter, and copyable fallback mirrors).
4. *(Optional)* Add one or more **Managed Subscription Mirrors** under **Subscriptions** so clients can fetch profiles through your reverse-tunnel nodes with automatic HTTPS and stale-cache fallback.

The console's onboarding checklist tracks your progress from live cluster state. Settings are organized under **General**, **Client Experience**, **Infrastructure**, **Integrations**, and **Access & System** (legacy `?tab=` links redirect automatically).

---

## Where to Go Next

- [`docs/DEPLOYMENT.md`](DEPLOYMENT.md) — reverse proxy examples (Nginx, Caddy), environment variables, upgrades, backups, and troubleshooting FAQ.
- [`docs/ARCHITECTURE.md`](ARCHITECTURE.md) — topology diagram, core supervision, wave apply pipeline, and PostgreSQL table layout.
- [`docs/API.md`](API.md) — RBAC matrix, step-up verification, rate limits, `curl` examples, and `/agent/v1/*` contract.
- [`docs/SECURITY_MODEL.md`](SECURITY_MODEL.md) — threat boundaries, mTLS pinning, encryption at rest, and SSRF guards.
