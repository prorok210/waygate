import { describe, expect, it, vi } from "vitest";
import {
  ApiError,
  EVENTS_STREAM_PATH,
  extractSafeDownloadFilename,
  readCookie,
  WaygateApiClient
} from "./client";
import type { NodeRestartResponse, NodeSyncResponse } from "./types";

interface CapturedCall {
  url: string;
  method: string;
  credentials?: RequestCredentials;
  headers: Record<string, string>;
  body: unknown;
}

function requestInputToUrl(input: RequestInfo | URL): string {
  if (typeof input === "string") {
    return input;
  }
  if (input instanceof URL) {
    return input.toString();
  }
  return input.url;
}

function createMockFetch(
  handler: (call: CapturedCall) => {
    status: number;
    body?: unknown;
    headers?: Record<string, string>;
  }
) {
  const calls: CapturedCall[] = [];
  const fetchImpl: typeof fetch = (input, init) => {
    const url = requestInputToUrl(input);
    const method = (init?.method ?? "GET").toUpperCase();
    const headers = (init?.headers ?? {}) as Record<string, string>;
    const rawBody: unknown =
      typeof init?.body === "string" ? (JSON.parse(init.body) as unknown) : undefined;
    const captured: CapturedCall = {
      url,
      method,
      credentials: init?.credentials,
      headers,
      body: rawBody
    };
    calls.push(captured);
    const res = handler(captured);
    const jsonText = res.body !== undefined ? JSON.stringify(res.body) : "";
    return Promise.resolve(
      new Response(res.status === 204 ? null : jsonText, {
        status: res.status,
        headers: { "content-type": "application/json", ...(res.headers ?? {}) }
      })
    );
  };
  return { fetchImpl, calls };
}

describe("readCookie", () => {
  it("extracts named cookie values cleanly", () => {
    expect(readCookie("waygate_csrf", "other=1; waygate_csrf=csrf-val-123; a=b")).toBe(
      "csrf-val-123"
    );
    expect(readCookie("missing", "waygate_csrf=abc")).toBeNull();
  });
});

describe("WaygateApiClient", () => {
  it("captures CSRF token from login/totp and sends X-Waygate-CSRF on unsafe methods only", async () => {
    const { fetchImpl, calls } = createMockFetch((call) => {
      if (call.url === "/api/v1/auth/login") {
        return {
          status: 200,
          body: {
            authenticated: false,
            totp_required: true,
            challenge_token: "challenge-token-001"
          }
        };
      }
      if (call.url === "/api/v1/auth/totp") {
        return {
          status: 200,
          body: {
            authenticated: true,
            totp_required: false,
            admin: { id: 1, username: "admin", totp_enabled: true },
            csrf_token: "csrf-session-token"
          }
        };
      }
      if (call.url === "/api/v1/users" && call.method === "GET") {
        return { status: 200, body: { items: [] } };
      }
      if (call.url === "/api/v1/users" && call.method === "POST") {
        return { status: 201, body: { id: 10, username: "alice" } };
      }
      if (call.url === "/api/v1/users/10" && call.method === "PATCH") {
        return { status: 200, body: { id: 10, username: "alice" } };
      }
      if (call.url === "/api/v1/users/10" && call.method === "DELETE") {
        return { status: 200, body: { ok: true } };
      }
      if (call.url === "/api/v1/auth/logout") {
        return { status: 200, body: { ok: true } };
      }
      return { status: 404, body: { code: "not_found", error: "unknown route" } };
    });

    const client = new WaygateApiClient({ fetchImpl });

    const loginRes = await client.login("admin", "example-passphrase");
    expect(loginRes.totp_required).toBe(true);
    expect(calls[0].credentials).toBe("same-origin");

    const totpRes = await client.verifyTotp("challenge-token-001", "123456");
    expect(totpRes.authenticated).toBe(true);
    expect(client.getCsrfToken()).toBe("csrf-session-token");

    // GET must NOT send X-Waygate-CSRF
    await client.listUsers();
    expect(calls[2].headers["X-Waygate-CSRF"]).toBeUndefined();

    // POST, PATCH, DELETE MUST send X-Waygate-CSRF
    await client.createUser({
      username: "alice",
      initial_subscription: { name: "default" }
    });
    expect(calls[3].headers["X-Waygate-CSRF"]).toBe("csrf-session-token");

    await client.updateUser(10, { status: "disabled" });
    expect(calls[4].headers["X-Waygate-CSRF"]).toBe("csrf-session-token");
    expect(calls[4].body).toEqual({ status: "disabled" });

    await client.deleteUser(10);
    expect(calls[5].headers["X-Waygate-CSRF"]).toBe("csrf-session-token");

    await client.logout();
    expect(calls[6].headers["X-Waygate-CSRF"]).toBe("csrf-session-token");
    expect(client.getCsrfToken()).toBeNull();
  });

  it("handles 401 by clearing CSRF token, parsing error envelope, and invoking unauthorized callback", async () => {
    const onUnauthorized = vi.fn();
    const { fetchImpl } = createMockFetch(() => ({
      status: 401,
      body: { code: "unauthorized", error: "session expired" }
    }));

    const client = new WaygateApiClient({ fetchImpl, onUnauthorized });
    client.setCsrfToken("active-token");

    await expect(client.getMetricsSummary()).rejects.toMatchObject({
      name: "ApiError",
      status: 401,
      code: "unauthorized",
      message: "session expired"
    });
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
    expect(client.getCsrfToken()).toBeNull();
  });

  it("sends strict contract payloads for TOTP, nodes, audit, and IP rotations", async () => {
    const { fetchImpl, calls } = createMockFetch(() => ({
      status: 200,
      body: { ok: true, items: [] }
    }));

    const client = new WaygateApiClient({ fetchImpl });
    client.setCsrfToken("csrf-strict");

    await client.totpEnable("654321");
    await client.totpDisable("current-passphrase", "654321");
    await client.getMetricsTimeseries(2, "24h");
    await client.syncNode(3);
    await client.restartNode(3);
    await client.listAudit({ actor: "admin", target_kind: "node", limit: 25 });
    await client.runIpChecks(3);
    await client.planIpRotation({
      node_id: 3,
      provider_id: 2,
      new_ipv4: "203.0.113.44",
      domain: "node.example.com"
    });
    await client.gateIpRotation(7);
    await client.cutoverIpRotation(7);
    await client.verifyIpRotation(7);
    await client.rollbackIpRotation(7);

    expect(calls[0]).toMatchObject({
      method: "POST",
      url: "/api/v1/auth/totp/enable",
      body: { code: "654321" }
    });
    expect(calls[1]).toMatchObject({
      method: "POST",
      url: "/api/v1/auth/totp/disable",
      body: { password: "current-passphrase", code: "654321" }
    });
    expect(calls[2].url).toBe("/api/v1/metrics/timeseries?node_id=2&range=24h");
    expect(calls[3].url).toBe("/api/v1/nodes/3/sync");
    expect(calls[4].url).toBe("/api/v1/nodes/3/restart");
    expect(calls[5].url).toBe("/api/v1/audit?actor=admin&target_kind=node&limit=25");
    expect(calls[6]).toMatchObject({
      method: "POST",
      url: "/api/v1/ip/checks/run",
      body: { node_id: 3 }
    });
    expect(calls[7]).toMatchObject({
      method: "POST",
      url: "/api/v1/ip/rotations/plan",
      body: {
        node_id: 3,
        provider_id: 2,
        new_ipv4: "203.0.113.44",
        domain: "node.example.com"
      }
    });
    expect(calls[8].url).toBe("/api/v1/ip/rotations/7/gate");
    expect(calls[9].url).toBe("/api/v1/ip/rotations/7/cutover");
    expect(calls[10].url).toBe("/api/v1/ip/rotations/7/verify");
    expect(calls[11].url).toBe("/api/v1/ip/rotations/7/rollback");

    // Non-JSON error handling
    const errClient = new WaygateApiClient({
      fetchImpl: () => Promise.resolve(new Response("gateway unavailable", { status: 503 }))
    });
    await expect(errClient.health()).rejects.toBeInstanceOf(ApiError);
  });

  it("sends Content-Type: application/json on all JSON POST/PATCH requests and forwards target_id, label, rotation flags, and strict node sync/restart DTOs", async () => {
    const { fetchImpl, calls } = createMockFetch((call) => {
      if (call.url === "/api/v1/auth/totp/enable") {
        return {
          status: 200,
          body: {
            totp_enabled: true,
            recovery_codes: ["ABCD-EFGH"],
            csrf_token: "csrf-rotated-after-enable"
          }
        };
      }
      if (call.url === "/api/v1/auth/totp/disable") {
        return {
          status: 200,
          body: {
            totp_enabled: false,
            csrf_token: "csrf-rotated-after-disable"
          }
        };
      }
      if (call.url === "/api/v1/nodes/3/sync") {
        return {
          status: 200,
          body: { ok: true, node_id: 3, config_hash: "sha256-deadbeef" }
        };
      }
      if (call.url === "/api/v1/nodes/3/restart") {
        return {
          status: 200,
          body: { ok: true, node_id: 3, xray_version: "25.3.6" }
        };
      }
      return { status: 200, body: { ok: true, items: [] } };
    });

    const client = new WaygateApiClient({ fetchImpl });
    client.setCsrfToken("csrf-audit");

    await client.login("admin", "example-passphrase");
    await client.verifyTotp("chal-1", "123456");
    await client.totpSetup();
    await client.totpEnable("654321");
    expect(client.getCsrfToken()).toBe("csrf-rotated-after-enable");
    await client.totpDisable("example-passphrase", "654321");
    expect(client.getCsrfToken()).toBe("csrf-rotated-after-disable");
    await client.updateNode(3, {
      public_ipv4: "",
      public_ipv6: "",
      reality_dest: "",
      reality_short_id: "",
      host_label_base: ""
    });
    const syncRes: NodeSyncResponse = await client.syncNode(3);
    const restartRes: NodeRestartResponse = await client.restartNode(3);
    await client.listAudit({
      actor: "admin",
      action: "node.update",
      target_kind: "node",
      target_id: "3",
      limit: 20,
      offset: 10
    });
    await client.planIpRotation({
      node_id: 3,
      provider_id: 2,
      dns_provider_id: 9,
      allocate_ipv4: true,
      allocate_ipv6: false,
      domain: "node.example.com"
    });
    await client.deleteNode(3);
    await client.logout();

    // Every POST and PATCH request must explicitly set Content-Type: application/json
    const jsonMutationCalls = calls.filter(
      (c) => c.method === "POST" || c.method === "PUT" || c.method === "PATCH"
    );
    expect(jsonMutationCalls.length).toBeGreaterThanOrEqual(10);
    for (const c of jsonMutationCalls) {
      expect(c.headers["Content-Type"], `${c.method} ${c.url}`).toBe("application/json");
    }

    // GET and DELETE without body must not attach Content-Type
    const auditCall = calls.find((c) => c.url.startsWith("/api/v1/audit"));
    expect(auditCall).toBeDefined();
    expect(auditCall?.url).toBe(
      "/api/v1/audit?actor=admin&action=node.update&target_kind=node&target_id=3&limit=20&offset=10"
    );
    expect(auditCall?.headers["Content-Type"]).toBeUndefined();

    const deleteCall = calls.find((c) => c.method === "DELETE");
    expect(deleteCall).toBeDefined();
    expect(deleteCall?.headers["Content-Type"]).toBeUndefined();

    // PATCH node empty strings preserved verbatim (not omitted)
    const patchNodeCall = calls.find(
      (c) => c.method === "PATCH" && c.url === "/api/v1/nodes/3"
    );
    expect(patchNodeCall?.body).toEqual({
      public_ipv4: "",
      public_ipv6: "",
      reality_dest: "",
      reality_short_id: "",
      host_label_base: ""
    });

    // Strict NodeSyncResponse and NodeRestartResponse matching internal/server/dto.go
    expect(syncRes).toEqual({ ok: true, node_id: 3, config_hash: "sha256-deadbeef" });
    expect(restartRes).toEqual({ ok: true, node_id: 3, xray_version: "25.3.6" });

    // IPRotationPlanInput extended fields
    const planCall = calls.find((c) => c.url === "/api/v1/ip/rotations/plan");
    expect(planCall?.body).toEqual({
      node_id: 3,
      provider_id: 2,
      dns_provider_id: 9,
      allocate_ipv4: true,
      allocate_ipv6: false,
      domain: "node.example.com"
    });
  });

  it("extracts and sanitizes backup download filenames safely from Content-Disposition", () => {
    expect(extractSafeDownloadFilename('attachment; filename="waygate-backup.db"')).toBe(
      "waygate-backup.db"
    );
    expect(
      extractSafeDownloadFilename('attachment; filename="waygate-backup-2026-05-01.db"')
    ).toBe("waygate-backup-2026-05-01.db");
    expect(extractSafeDownloadFilename("attachment; filename=snapshot_01.sqlite")).toBe(
      "snapshot_01.sqlite"
    );
    expect(
      extractSafeDownloadFilename("attachment; filename*=UTF-8''waygate%20backup-2026.db")
    ).toBe("waygate backup-2026.db");
    expect(extractSafeDownloadFilename(null)).toBe("waygate-backup.db");
    expect(extractSafeDownloadFilename('attachment; filename=""')).toBe("waygate-backup.db");
    expect(extractSafeDownloadFilename('attachment; filename="../../etc/passwd"')).toBe(
      "waygate-backup.db"
    );
    expect(extractSafeDownloadFilename('attachment; filename="..\\windows\\system.ini"')).toBe(
      "waygate-backup.db"
    );
    expect(
      extractSafeDownloadFilename("attachment; filename*=UTF-8''..%2F..%2Fsecret.db")
    ).toBe("waygate-backup.db");
    expect(extractSafeDownloadFilename('attachment; filename=".hidden.db"')).toBe(
      "waygate-backup.db"
    );
    expect(extractSafeDownloadFilename('attachment; filename="evil\r\nheader.db"')).toBe(
      "waygate-backup.db"
    );
  });

  it("supports Wave C endpoints: reality-keygen, sessions, change-password CSRF rotation, notify test, and node transport/exit fields", async () => {
    const { fetchImpl, calls } = createMockFetch((call) => {
      if (call.url === "/api/v1/nodes/reality-keygen" && call.method === "POST") {
        return {
          status: 200,
          body: {
            private_key: "fixture-priv-key-val",
            public_key: "fixture-pub-key-val",
            short_id: "0102030405060708"
          }
        };
      }
      if (call.url === "/api/v1/auth/sessions" && call.method === "GET") {
        return {
          status: 200,
          body: {
            items: [
              {
                id: 11,
                current: true,
                user_agent: "WaygateTestBrowser/1.0",
                created_at: "2026-05-01T10:00:00Z",
                last_seen_at: "2026-05-01T12:00:00Z",
                expires_at: "2026-05-08T10:00:00Z"
              },
              {
                id: 12,
                current: false,
                user_agent: "OtherBrowser/2.0",
                created_at: "2026-05-01T09:00:00Z",
                last_seen_at: "2026-05-01T09:30:00Z",
                expires_at: "2026-05-08T09:00:00Z"
              }
            ]
          }
        };
      }
      if (call.url === "/api/v1/auth/sessions/12" && call.method === "DELETE") {
        return { status: 200, body: { ok: true } };
      }
      if (call.url === "/api/v1/auth/sessions/revoke-others" && call.method === "POST") {
        return { status: 200, body: { revoked: 2 } };
      }
      if (call.url === "/api/v1/auth/change-password" && call.method === "POST") {
        const body = call.body as { totp_code?: string };
        return {
          status: 200,
          body: body.totp_code
            ? { ok: true, csrf_token: "csrf-rotated-from-body" }
            : { ok: true }
        };
      }
      if (call.url === "/api/v1/notify/test" && call.method === "POST") {
        return { status: 200, body: { ok: true, sent_to: 2 } };
      }
      if (call.url === "/api/v1/nodes" && call.method === "POST") {
        return { status: 201, body: { id: 9, name: "node-vision" } };
      }
      return { status: 404, body: { code: "not_found", error: "unknown route" } };
    });

    const client = new WaygateApiClient({ fetchImpl });
    client.setCsrfToken("csrf-initial");

    const keypair = await client.generateRealityKeypair();
    expect(keypair).toEqual({
      private_key: "fixture-priv-key-val",
      public_key: "fixture-pub-key-val",
      short_id: "0102030405060708"
    });
    expect(calls[0]).toMatchObject({
      method: "POST",
      url: "/api/v1/nodes/reality-keygen",
      credentials: "same-origin"
    });
    expect(calls[0].headers["X-Waygate-CSRF"]).toBe("csrf-initial");
    expect(calls[0].headers["Content-Type"]).toBe("application/json");

    const sessions = await client.listSessions();
    expect(sessions.items).toHaveLength(2);
    expect(calls[1].method).toBe("GET");
    expect(calls[1].headers["X-Waygate-CSRF"]).toBeUndefined();
    expect(calls[1].headers["Content-Type"]).toBeUndefined();

    const revokeOne = await client.revokeSession(12);
    expect(revokeOne).toEqual({ ok: true });
    expect(calls[2]).toMatchObject({
      method: "DELETE",
      url: "/api/v1/auth/sessions/12"
    });
    expect(calls[2].headers["X-Waygate-CSRF"]).toBe("csrf-initial");

    const revokeOthers = await client.revokeOtherSessions();
    expect(revokeOthers).toEqual({ revoked: 2 });
    expect(calls[3]).toMatchObject({
      method: "POST",
      url: "/api/v1/auth/sessions/revoke-others",
      body: {}
    });
    expect(calls[3].headers["X-Waygate-CSRF"]).toBe("csrf-initial");

    // Password change with explicit csrf_token in JSON body
    const pwdRes1 = await client.changePassword({
      current_password: "old-example-password",
      new_password: "new-example-password",
      totp_code: "123456"
    });
    expect(pwdRes1).toEqual({ ok: true, csrf_token: "csrf-rotated-from-body" });
    expect(client.getCsrfToken()).toBe("csrf-rotated-from-body");
    expect(calls[4]).toMatchObject({
      method: "POST",
      url: "/api/v1/auth/change-password",
      body: {
        current_password: "old-example-password",
        new_password: "new-example-password",
        totp_code: "123456"
      }
    });
    expect(calls[4].headers["Content-Type"]).toBe("application/json");

    // Password change without csrf_token in JSON body falls back to waygate_csrf cookie
    const prevDocument = globalThis.document;
    try {
      Object.defineProperty(globalThis, "document", {
        value: { cookie: "waygate_csrf=csrf-rotated-from-cookie" },
        configurable: true,
        writable: true
      });
      await client.changePassword({
        current_password: "new-example-password",
        new_password: "newer-example-password"
      });
      expect(client.getCsrfToken()).toBe("csrf-rotated-from-cookie");
    } finally {
      Object.defineProperty(globalThis, "document", {
        value: prevDocument,
        configurable: true,
        writable: true
      });
    }

    // Subsequent unsafe call uses the rotated CSRF token
    const notifyRes = await client.sendTestNotification();
    expect(notifyRes).toEqual({ ok: true, sent_to: 2 });
    expect(calls[6].headers["X-Waygate-CSRF"]).toBe("csrf-rotated-from-cookie");

    // Node create forwards client_transport and transit_transport
    await client.createNode({
      name: "node-vision",
      agent_addr: "10.250.0.3:9223",
      reality_mode: "self_steal",
      reality_sni: "node.example.com",
      client_transport: "vision",
      transit_transport: "vision"
    });
    expect(calls[7].body).toMatchObject({
      name: "node-vision",
      client_transport: "vision",
      transit_transport: "vision"
    });

    // Notify test 503 when Telegram disabled
    const disabledNotifyClient = new WaygateApiClient({
      fetchImpl: () =>
        Promise.resolve(
          new Response(
            JSON.stringify({
              code: "telegram_disabled",
              error: "telegram notifications are disabled"
            }),
            { status: 503, headers: { "content-type": "application/json" } }
          )
        )
    });
    await expect(disabledNotifyClient.sendTestNotification()).rejects.toMatchObject({
      name: "ApiError",
      status: 503,
      code: "telegram_disabled",
      message: "telegram notifications are disabled"
    });
  });

  it("downloads binary DB backup with CSRF, sanitizes filename, and handles 401/error envelopes", async () => {
    const requests: Array<{
      url: string;
      method?: string;
      credentials?: RequestCredentials;
      headers: Record<string, string>;
    }> = [];
    const sampleBytes = new Uint8Array([0x53, 0x51, 0x4c, 0x69, 0x74, 0x65]);

    const okClient = new WaygateApiClient({
      fetchImpl: (input, init) => {
        requests.push({
          url: requestInputToUrl(input),
          method: init?.method,
          credentials: init?.credentials,
          headers: (init?.headers ?? {}) as Record<string, string>
        });
        return Promise.resolve(
          new Response(sampleBytes, {
            status: 200,
            headers: {
              "content-type": "application/octet-stream",
              "content-disposition": 'attachment; filename="waygate-backup-2026.db"'
            }
          })
        );
      }
    });
    okClient.setCsrfToken("csrf-backup-token");

    const { blob, filename } = await okClient.downloadSystemBackup();
    expect(requests).toHaveLength(1);
    expect(requests[0]).toMatchObject({
      url: "/api/v1/system/backup",
      method: "POST",
      credentials: "same-origin"
    });
    expect(requests[0].headers["X-Waygate-CSRF"]).toBe("csrf-backup-token");
    expect(filename).toBe("waygate-backup-2026.db");
    expect(new Uint8Array(await blob.arrayBuffer())).toEqual(sampleBytes);

    // Malicious Content-Disposition falls back to waygate-backup.db
    const traversalClient = new WaygateApiClient({
      fetchImpl: () =>
        Promise.resolve(
          new Response(sampleBytes, {
            status: 200,
            headers: {
              "content-type": "application/octet-stream",
              "content-disposition": 'attachment; filename="../../etc/passwd"'
            }
          })
        )
    });
    const sanitizedResult = await traversalClient.downloadSystemBackup();
    expect(sanitizedResult.filename).toBe("waygate-backup.db");

    // 401 parses JSON ErrorEnvelope, clears CSRF token, and invokes onUnauthorized
    const onUnauthorized = vi.fn();
    const unauthClient = new WaygateApiClient({
      onUnauthorized,
      fetchImpl: () =>
        Promise.resolve(
          new Response(JSON.stringify({ code: "unauthorized", error: "session expired" }), {
            status: 401,
            headers: { "content-type": "application/json" }
          })
        )
    });
    unauthClient.setCsrfToken("stale-csrf");

    await expect(unauthClient.downloadSystemBackup()).rejects.toMatchObject({
      name: "ApiError",
      status: 401,
      code: "unauthorized",
      message: "session expired"
    });
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
    expect(unauthClient.getCsrfToken()).toBeNull();
  });

  it("supports gateways, chains, query filters (nodes/rotations), single-item getters, and X-Waygate-Sync-Warning", async () => {
    const { fetchImpl, calls } = createMockFetch((call) => {
      if (call.url === "/api/v1/gateways" && call.method === "GET") {
        return { status: 200, body: { items: [{ id: 1, name: "gw-1" }] } };
      }
      if (call.url === "/api/v1/gateways" && call.method === "POST") {
        return { status: 201, body: { id: 2, name: "gw-2" } };
      }
      if (call.url === "/api/v1/gateways/2" && call.method === "GET") {
        return { status: 200, body: { id: 2, name: "gw-2" } };
      }
      if (call.url === "/api/v1/gateways/2" && call.method === "PATCH") {
        return { status: 200, body: { id: 2, name: "gw-2-updated" } };
      }
      if (call.url === "/api/v1/gateways/2/probe" && call.method === "POST") {
        return {
          status: 200,
          body: { ok: true, rtt_ms: 42, egress_ip: "203.0.113.5", error: "" }
        };
      }
      if (call.url === "/api/v1/gateways/2" && call.method === "DELETE") {
        return { status: 200, body: { ok: true } };
      }
      if (call.url === "/api/v1/chains" && call.method === "GET") {
        return { status: 200, body: { items: [{ id: 10, name: "chain-1" }] } };
      }
      if (call.url === "/api/v1/chains" && call.method === "POST") {
        return { status: 201, body: { id: 11, name: "chain-2" } };
      }
      if (call.url === "/api/v1/chains/11" && call.method === "GET") {
        return { status: 200, body: { id: 11, name: "chain-2" } };
      }
      if (call.url === "/api/v1/chains/11" && call.method === "PATCH") {
        return { status: 200, body: { id: 11, name: "chain-2-updated" } };
      }
      if (call.url === "/api/v1/chains/11/probe" && call.method === "POST") {
        return {
          status: 200,
          body: { chain_id: 11, ok: true, error: "", hops: [] }
        };
      }
      if (call.url === "/api/v1/chains/11" && call.method === "DELETE") {
        return { status: 200, body: { ok: true } };
      }
      if (call.url === "/api/v1/users" && call.method === "POST") {
        return {
          status: 201,
          body: { id: 5, username: "alice", subscriptions: [] },
          headers: { "X-Waygate-Sync-Warning": "live user sync failed" }
        };
      }
      if (call.url === "/api/v1/users/5" && call.method === "PATCH") {
        return {
          status: 200,
          body: { id: 5, username: "alice", status: "disabled", subscriptions: [] },
          headers: { "X-Waygate-Sync-Warning": "live user sync failed" }
        };
      }
      if (call.url === "/api/v1/users/5" && call.method === "DELETE") {
        return {
          status: 200,
          body: { ok: true },
          headers: { "X-Waygate-Sync-Warning": "live user sync failed" }
        };
      }
      if (call.url === "/api/v1/subscriptions" && call.method === "POST") {
        return {
          status: 201,
          body: { id: 7, name: "default" },
          headers: { "X-Waygate-Sync-Warning": "live user sync failed" }
        };
      }
      if (call.url === "/api/v1/subscriptions/7" && call.method === "PATCH") {
        return {
          status: 200,
          body: { id: 7, name: "mobile" },
          headers: { "X-Waygate-Sync-Warning": "live user sync failed" }
        };
      }
      if (call.url === "/api/v1/subscriptions/7" && call.method === "DELETE") {
        return {
          status: 200,
          body: { ok: true },
          headers: { "X-Waygate-Sync-Warning": "live user sync failed" }
        };
      }
      return { status: 200, body: { ok: true, items: [] } };
    });

    const warnings: string[] = [];
    const client = new WaygateApiClient({
      fetchImpl,
      onSyncWarning: (w) => warnings.push(`ctor:${w}`)
    });
    client.setCsrfToken("csrf-gw-chain");

    // Gateways CRUD + probe
    expect((await client.listGateways()).items).toHaveLength(1);
    await client.createGateway({ name: "gw-2", raw_config: "socks5://198.51.100.1:1080" });
    await client.getGateway(2);
    await client.updateGateway(2, { name: "gw-2-updated" });
    await client.probeGateway(2);
    await client.probeGateway(2, { node_id: 3, probe_url: "https://example.com" });
    await client.deleteGateway(2);

    // Chains CRUD + probe
    expect((await client.listChains()).items).toHaveLength(1);
    await client.createChain({
      name: "chain-2",
      egress_mode: "direct",
      hops: [{ node_id: 1, transit_family: "ipv4" }]
    });
    await client.getChain(11);
    await client.updateChain(11, {
      label: "EU Chain",
      egress_mode: "blackhole",
      gateway_id: null
    });
    await client.probeChain(11);
    await client.probeChain(11, { probe_url: "https://example.com" });
    await client.deleteChain(11);

    // Query filters & single-item getters
    await client.listNodes({ enabled: false });
    await client.getNode(3);
    await client.listIpRotations({ node_id: 3, limit: 25 });

    // Verify gateway/chain/filter calls
    const gwProbeDefault = calls.find(
      (c) => c.url === "/api/v1/gateways/2/probe" && Object.keys(c.body as object).length === 0
    );
    expect(gwProbeDefault).toBeDefined();
    expect(gwProbeDefault?.body).toEqual({});

    const gwProbeExplicit = calls.find(
      (c) =>
        c.url === "/api/v1/gateways/2/probe" && (c.body as { node_id?: number }).node_id === 3
    );
    expect(gwProbeExplicit?.body).toEqual({ node_id: 3, probe_url: "https://example.com" });

    const chainProbeDefault = calls.find(
      (c) => c.url === "/api/v1/chains/11/probe" && Object.keys(c.body as object).length === 0
    );
    expect(chainProbeDefault).toBeDefined();
    expect(chainProbeDefault?.body).toEqual({});

    const chainPatch = calls.find(
      (c) => c.url === "/api/v1/chains/11" && c.method === "PATCH"
    );
    expect(chainPatch?.body).toEqual({
      label: "EU Chain",
      egress_mode: "blackhole",
      gateway_id: null
    });

    expect(calls.some((c) => c.url === "/api/v1/nodes?enabled=false")).toBe(true);
    expect(calls.some((c) => c.url === "/api/v1/nodes/3")).toBe(true);
    expect(calls.some((c) => c.url === "/api/v1/ip/rotations?node_id=3&limit=25")).toBe(true);

    // X-Waygate-Sync-Warning via constructor handler + per-call handler + pure DTO preservation
    const perCallWarnings: string[] = [];
    const createdUser = await client.createUser(
      { username: "alice" },
      { onSyncWarning: (w) => perCallWarnings.push(w) }
    );
    expect(createdUser).toEqual({ id: 5, username: "alice", subscriptions: [] });
    expect("syncWarning" in createdUser).toBe(false);
    expect(perCallWarnings).toEqual(["live user sync failed"]);
    expect(warnings).toEqual(["ctor:live user sync failed"]);

    // setSyncWarningHandler overrides constructor handler and *WithMeta surfaces warning cleanly
    const setterWarnings: string[] = [];
    client.setSyncWarningHandler((w) => setterWarnings.push(w));

    const userPatchMeta = await client.updateUserWithMeta(5, { status: "disabled" });
    expect(userPatchMeta).toEqual({
      data: { id: 5, username: "alice", status: "disabled", subscriptions: [] },
      syncWarning: "live user sync failed"
    });
    const userDelMeta = await client.deleteUserWithMeta(5);
    expect(userDelMeta).toEqual({
      data: { ok: true },
      syncWarning: "live user sync failed"
    });
    const subCreateMeta = await client.createSubscriptionWithMeta({ user_id: 5 });
    expect(subCreateMeta).toEqual({
      data: { id: 7, name: "default" },
      syncWarning: "live user sync failed"
    });
    const subPatchMeta = await client.updateSubscriptionWithMeta(7, { name: "mobile" });
    expect(subPatchMeta).toEqual({
      data: { id: 7, name: "mobile" },
      syncWarning: "live user sync failed"
    });
    const subDelMeta = await client.deleteSubscriptionWithMeta(7);
    expect(subDelMeta).toEqual({
      data: { ok: true },
      syncWarning: "live user sync failed"
    });
    expect(setterWarnings).toHaveLength(5);
  });

  it("supports node detail card endpoints (hostinfo, detail, rotate-ip, reboot) and PATCH provider null/{} clearing", async () => {
    const { fetchImpl, calls } = createMockFetch((call) => {
      if (call.url === "/api/v1/nodes/3/hostinfo" && call.method === "GET") {
        return {
          status: 200,
          body: {
            node_id: 3,
            timestamp: 1700000000,
            hostname: "edge-3.example.com",
            os: "linux",
            distro: "Ubuntu 24.04",
            kernel: "6.8.0-generic",
            arch: "x86_64",
            uptime_sec: 7200,
            cpu: { model: "AMD EPYC", cores: 4 },
            memory: {
              ram_total_bytes: 4294967296,
              ram_used_bytes: 1073741824,
              ram_avail_bytes: 3221225472,
              swap_total_bytes: 0,
              swap_avail_bytes: 0,
              swap_used_bytes: 0
            },
            disks: [],
            interfaces: [],
            tcp_congestion: "bbr",
            connections: { tcp: 12, udp: 3, total: 15 }
          }
        };
      }
      if (call.url === "/api/v1/nodes/3/detail" && call.method === "GET") {
        return { status: 200, body: { node: { id: 3, name: "edge-3" } } };
      }
      if (call.url === "/api/v1/nodes/3/rotate-ip" && call.method === "POST") {
        return {
          status: 200,
          body: {
            ok: true,
            node_id: 3,
            family: "ipv6",
            old_ip: "2001:db8::10",
            new_ip: "2001:db8::99",
            steps_completed: ["poweroff", "poweron"],
            dns_updated: true,
            dns_domain: "edge-3.example.com",
            reconciled: true,
            node: { id: 3, name: "edge-3" }
          }
        };
      }
      if (call.url === "/api/v1/nodes/3/reboot" && call.method === "POST") {
        return {
          status: 200,
          body: {
            ok: true,
            node_id: 3,
            server_id: "123456",
            action_id: "99",
            status: "running",
            rebooted: true
          }
        };
      }
      if (call.url === "/api/v1/nodes/3" && call.method === "PATCH") {
        return { status: 200, body: { id: 3, name: "edge-3" } };
      }
      return { status: 404, body: { code: "not_found", error: "unknown route" } };
    });

    const client = new WaygateApiClient({ fetchImpl });
    client.setCsrfToken("csrf-node-ops");

    const hostinfo = await client.getNodeHostInfo(3);
    expect(hostinfo.hostname).toBe("edge-3.example.com");
    expect(hostinfo.tcp_congestion).toBe("bbr");

    const detail = await client.getNodeDetail(3);
    expect(detail.node.id).toBe(3);

    await client.rotateNodeIP(3);
    const rotateV6 = await client.rotateNodeIP(3, { family: "ipv6" });
    expect(rotateV6.new_ip).toBe("2001:db8::99");
    expect(rotateV6.dns_updated).toBe(true);

    const rebootRes = await client.rebootNode(3);
    expect(rebootRes.rebooted).toBe(true);
    expect(rebootRes.server_id).toBe("123456");

    await client.updateNode(3, {
      ip_provider_id: null,
      ip_provider_meta: {},
      dns_provider_id: null,
      dns_provider_meta: {}
    });

    expect(calls[0]).toMatchObject({ method: "GET", url: "/api/v1/nodes/3/hostinfo" });
    expect(calls[0].headers["X-Waygate-CSRF"]).toBeUndefined();
    expect(calls[1]).toMatchObject({ method: "GET", url: "/api/v1/nodes/3/detail" });
    expect(calls[2]).toMatchObject({
      method: "POST",
      url: "/api/v1/nodes/3/rotate-ip",
      body: {}
    });
    expect(calls[2].headers["X-Waygate-CSRF"]).toBe("csrf-node-ops");
    expect(calls[2].headers["Content-Type"]).toBe("application/json");
    expect(calls[3]).toMatchObject({
      method: "POST",
      url: "/api/v1/nodes/3/rotate-ip",
      body: { family: "ipv6" }
    });
    expect(calls[4]).toMatchObject({
      method: "POST",
      url: "/api/v1/nodes/3/reboot",
      body: {}
    });
    expect(calls[4].headers["X-Waygate-CSRF"]).toBe("csrf-node-ops");
    expect(calls[5]).toMatchObject({
      method: "PATCH",
      url: "/api/v1/nodes/3",
      body: {
        ip_provider_id: null,
        ip_provider_meta: {},
        dns_provider_id: null,
        dns_provider_meta: {}
      }
    });
  });

  it("handles alert events filtering, alert mutes CRUD, and security webhook status", async () => {
    const { fetchImpl, calls } = createMockFetch((call) => {
      if (
        call.url === "/api/v1/alerts/events?state=firing&source=webhook&limit=25" &&
        call.method === "GET"
      ) {
        return {
          status: 200,
          body: {
            items: [
              {
                id: 11,
                rule_id: null,
                rule_name: "ssh_login",
                node_id: 1,
                node_name: "edge-1",
                source: "webhook",
                state: "firing",
                severity: "warning",
                value: 1,
                message: "SSH login from 198.51.100.42",
                meta: { username: "ops", remote_ip: "198.51.100.42" },
                fired_at: "2026-01-01T00:10:00Z",
                resolved_at: null
              }
            ]
          }
        };
      }
      if (call.url === "/api/v1/alerts/mutes" && call.method === "GET") {
        return {
          status: 200,
          body: {
            items: [
              {
                id: 9,
                rule_id: 2,
                rule_name: "CPU > 90%",
                node_id: 1,
                node_name: "edge-1",
                mode: "duration",
                muted_until: "2026-01-01T01:10:00Z",
                reason: "maintenance",
                created_by: "admin",
                created_at: "2026-01-01T00:10:00Z"
              }
            ]
          }
        };
      }
      if (call.url === "/api/v1/alerts/mutes" && call.method === "POST") {
        return {
          status: 201,
          body: {
            id: 9,
            rule_id: 2,
            rule_name: "CPU > 90%",
            node_id: 1,
            node_name: "edge-1",
            mode: "duration",
            muted_until: "2026-01-01T01:10:00Z",
            reason: "maintenance",
            created_by: "admin",
            created_at: "2026-01-01T00:10:00Z"
          }
        };
      }
      if (call.url === "/api/v1/alerts/mutes/9" && call.method === "DELETE") {
        return { status: 200, body: { ok: true } };
      }
      if (call.url === "/api/v1/alerts/webhook/security/status" && call.method === "GET") {
        return {
          status: 200,
          body: {
            enabled: true,
            endpoint_path: "/api/v1/alerts/webhook/security",
            auth_header: "Authorization: Bearer <token> or X-Waygate-Webhook-Token",
            rate_limit_per_min: 30,
            max_body_bytes: 16384
          }
        };
      }
      return { status: 404, body: { code: "not_found", error: "unknown route" } };
    });

    const client = new WaygateApiClient({ fetchImpl });
    client.setCsrfToken("csrf-alerts");

    const events = await client.listAlertEvents({
      state: "firing",
      source: "webhook",
      limit: 25
    });
    expect(events.items).toHaveLength(1);
    expect(events.items[0].source).toBe("webhook");

    const mutes = await client.listAlertMutes();
    expect(mutes.items).toHaveLength(1);
    expect(mutes.items[0].mode).toBe("duration");

    const createdMute = await client.createAlertMute({
      rule_id: 2,
      node_id: 1,
      preset: "1h",
      reason: "maintenance"
    });
    expect(createdMute.id).toBe(9);

    const deletedMute = await client.deleteAlertMute(9);
    expect(deletedMute.ok).toBe(true);

    const webhookStatus = await client.getSecurityWebhookStatus();
    expect(webhookStatus.enabled).toBe(true);
    expect(webhookStatus.endpoint_path).toBe("/api/v1/alerts/webhook/security");

    expect(calls[0]).toMatchObject({
      method: "GET",
      url: "/api/v1/alerts/events?state=firing&source=webhook&limit=25"
    });
    expect(calls[1]).toMatchObject({ method: "GET", url: "/api/v1/alerts/mutes" });
    expect(calls[2]).toMatchObject({
      method: "POST",
      url: "/api/v1/alerts/mutes",
      body: { rule_id: 2, node_id: 1, preset: "1h", reason: "maintenance" }
    });
    expect(calls[2].headers["X-Waygate-CSRF"]).toBe("csrf-alerts");
    expect(calls[2].headers["Content-Type"]).toBe("application/json");
    expect(calls[3]).toMatchObject({ method: "DELETE", url: "/api/v1/alerts/mutes/9" });
    expect(calls[3].headers["X-Waygate-CSRF"]).toBe("csrf-alerts");
    expect(calls[4]).toMatchObject({
      method: "GET",
      url: "/api/v1/alerts/webhook/security/status"
    });
    expect(calls[4].headers["X-Waygate-CSRF"]).toBeUndefined();
  });

  it("exposes EVENTS_STREAM_PATH and builds SSE stream URLs with or without baseUrl", () => {
    expect(EVENTS_STREAM_PATH).toBe("/api/v1/events/stream");
    const defaultClient = new WaygateApiClient();
    expect(defaultClient.getEventStreamUrl()).toBe("/api/v1/events/stream");

    const prefixedClient = new WaygateApiClient({ baseUrl: "https://panel.example.com/" });
    expect(prefixedClient.getEventStreamUrl()).toBe(
      "https://panel.example.com/api/v1/events/stream"
    );
  });

  it("stacks registerSyncWarningHandler safely across unmounts and forwards updateNode sync warnings", async () => {
    const { fetchImpl } = createMockFetch((call) => {
      if (call.url === "/api/v1/nodes/3" && call.method === "PATCH") {
        return {
          status: 200,
          body: { id: 3, name: "edge-1" },
          headers: { "X-Waygate-Sync-Warning": "node config sync failed" }
        };
      }
      return { status: 404, body: { error: "not found" } };
    });

    const fallbackWarnings: string[] = [];
    const globalWarnings: string[] = [];
    const pageWarnings: string[] = [];
    const perCallWarnings: string[] = [];

    const client = new WaygateApiClient({ fetchImpl });
    client.setSyncWarningHandler((w) => fallbackWarnings.push(w));

    const unregisterGlobal = client.registerSyncWarningHandler((w) => globalWarnings.push(w));
    const unregisterPage = client.registerSyncWarningHandler((w) => pageWarnings.push(w));

    // Top-most registered handler receives warning once alongside per-call callback
    await client.updateNode(
      3,
      { client_transport: "vision" },
      { onSyncWarning: (w) => perCallWarnings.push(w) }
    );
    expect(perCallWarnings).toEqual(["node config sync failed"]);
    expect(pageWarnings).toEqual(["node config sync failed"]);
    expect(globalWarnings).toEqual([]);
    expect(fallbackWarnings).toEqual([]);

    // Unmounting page restores global handler without wiping it out
    unregisterPage();
    await client.updateNode(3, { client_transport: "xhttp" });
    expect(globalWarnings).toEqual(["node config sync failed"]);
    expect(pageWarnings).toHaveLength(1);
    expect(fallbackWarnings).toEqual([]);

    // Out-of-order unregister removes only the targeted handler
    const nextPageWarnings: string[] = [];
    const unregisterNextPage = client.registerSyncWarningHandler((w) =>
      nextPageWarnings.push(w)
    );
    unregisterGlobal();
    await client.updateNode(3, { direct_port: 8443 });
    expect(nextPageWarnings).toEqual(["node config sync failed"]);
    expect(globalWarnings).toHaveLength(1);

    // Unregistering all stacked handlers falls back to setSyncWarningHandler
    unregisterNextPage();
    await client.updateNode(3, { direct_port: 443 });
    expect(fallbackWarnings).toEqual(["node config sync failed"]);
  });

  it("calls multi-core endpoints (/cores, /nodes/{id}/config*, /settings)", async () => {
    const { fetchImpl, calls } = createMockFetch((call) => {
      if (call.url === "/api/v1/cores" && call.method === "GET") {
        return {
          status: 200,
          body: { items: [{ type: "xray", display_name: "Xray (VLESS)" }] }
        };
      }
      if (call.url === "/api/v1/nodes/5/config?reveal_secrets=true" && call.method === "GET") {
        return {
          status: 200,
          body: {
            node_id: 5,
            core_type: "xray",
            config_mode: "managed",
            secrets_masked: false
          }
        };
      }
      if (call.url === "/api/v1/nodes/5/config" && call.method === "PUT") {
        return {
          status: 200,
          body: { core_type: "xray", config_mode: "template", applied: true }
        };
      }
      if (call.url === "/api/v1/nodes/5/config/preview" && call.method === "POST") {
        return {
          status: 200,
          body: { node_id: 5, core_type: "xray", config_mode: "managed", secrets_masked: true }
        };
      }
      if (call.url === "/api/v1/nodes/5/config/validate" && call.method === "POST") {
        return {
          status: 200,
          body: { valid: true, core_type: "xray", config_mode: "managed", agent_checked: true }
        };
      }
      if (call.url === "/api/v1/nodes/5/config/reset" && call.method === "POST") {
        return {
          status: 200,
          body: { core_type: "xray", config_mode: "managed", applied: true }
        };
      }
      if (call.url === "/api/v1/settings" && call.method === "GET") {
        return {
          status: 200,
          body: {
            default_fingerprint: "firefox",
            xhttp_path: "/xhttp",
            xhttp_mode: "stream-one",
            x_padding_bytes: "100-1000",
            clash_template: "",
            singbox_template: "",
            xray_json_template: ""
          }
        };
      }
      if (call.url === "/api/v1/settings" && call.method === "PUT") {
        return { status: 200, body: { default_fingerprint: "chrome" } };
      }
      return { status: 404, body: { error: "not found" } };
    });

    const client = new WaygateApiClient({ fetchImpl });
    client.setCsrfToken("csrf-core");
    const cores = await client.listCores();
    expect(cores.items).toHaveLength(1);

    const snap = await client.getNodeConfig(5, { reveal_secrets: true });
    expect(snap.secrets_masked).toBe(false);

    const preview = await client.previewNodeConfig(5, { config_mode: "managed" });
    expect(preview.node_id).toBe(5);

    const validation = await client.validateNodeConfig(5, { dry_run_agent: true });
    expect(validation.agent_checked).toBe(true);

    const updated = await client.updateNodeConfig(5, { config_mode: "template", apply: true });
    expect(updated.applied).toBe(true);

    const reset = await client.resetNodeConfig(5, { apply: true });
    expect(reset.config_mode).toBe("managed");

    const settings = await client.getCoreSettings();
    expect(settings.default_fingerprint).toBe("firefox");

    const updatedSettings = await client.updateCoreSettings({ default_fingerprint: "chrome" });
    expect(updatedSettings.default_fingerprint).toBe("chrome");
    expect(calls.length).toBe(8);
  });
});
