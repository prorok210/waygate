import { describe, expect, it, vi } from "vitest";
import { ApiError, readCookie, WaygateApiClient } from "./client";

interface CapturedCall {
  url: string;
  method: string;
  credentials?: RequestCredentials;
  headers: Record<string, string>;
  body: unknown;
}

function createMockFetch(
  handler: (call: CapturedCall) => { status: number; body?: unknown }
) {
  const calls: CapturedCall[] = [];
  const fetchImpl: typeof fetch = async (input, init) => {
    const url = typeof input === "string" ? input : input.toString();
    const method = (init?.method ?? "GET").toUpperCase();
    const headers = (init?.headers ?? {}) as Record<string, string>;
    const rawBody = typeof init?.body === "string" ? JSON.parse(init.body) : undefined;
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
    return new Response(res.status === 204 ? null : jsonText, {
      status: res.status,
      headers: { "content-type": "application/json" }
    });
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
    await client.createUser({ username: "alice", assigned_slot: 0 });
    expect(calls[3].headers["X-Waygate-CSRF"]).toBe("csrf-session-token");

    await client.updateUser(10, { reset_traffic: true });
    expect(calls[4].headers["X-Waygate-CSRF"]).toBe("csrf-session-token");
    expect(calls[4].body).toEqual({ reset_traffic: true });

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

  it("sends strict contract payloads for TOTP, slots/upstreams, nodes, audit, and IP rotations", async () => {
    const { fetchImpl, calls } = createMockFetch(() => ({
      status: 200,
      body: { ok: true, items: [] }
    }));

    const client = new WaygateApiClient({ fetchImpl });
    client.setCsrfToken("csrf-strict");

    await client.totpEnable("654321");
    await client.totpDisable("current-passphrase", "654321");
    await client.getMetricsTimeseries(2, "24h");
    await client.createUpstream(1, { name: "Exit-NL", raw_config: "vless://example.com" });
    await client.probeUpstream(1, 5);
    await client.applySlot(1, { mode: "upstream", upstream_id: 5, run_probe: true });
    await client.rollbackSlot(1);
    await client.syncNode(3);
    await client.restartNode(3);
    await client.listAudit({ actor: "admin", target_kind: "node", limit: 25 });
    await client.runIpChecks(3);
    await client.planIpRotation({
      node_id: 3,
      provider_id: 2,
      new_ipv4: "203.0.113.44",
      domain: "relay.example.com"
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
    expect(calls[3]).toMatchObject({
      method: "POST",
      url: "/api/v1/slots/1/upstreams",
      body: { name: "Exit-NL", raw_config: "vless://example.com" }
    });
    expect(calls[4].url).toBe("/api/v1/slots/1/upstreams/5/probe");
    expect(calls[5]).toMatchObject({
      method: "POST",
      url: "/api/v1/slots/1/apply",
      body: { mode: "upstream", upstream_id: 5, run_probe: true }
    });
    expect(calls[6].url).toBe("/api/v1/slots/1/rollback");
    expect(calls[7].url).toBe("/api/v1/nodes/3/sync");
    expect(calls[8].url).toBe("/api/v1/nodes/3/restart");
    expect(calls[9].url).toBe("/api/v1/audit?actor=admin&target_kind=node&limit=25");
    expect(calls[10]).toMatchObject({
      method: "POST",
      url: "/api/v1/ip/checks/run",
      body: { node_id: 3 }
    });
    expect(calls[11]).toMatchObject({
      method: "POST",
      url: "/api/v1/ip/rotations/plan",
      body: {
        node_id: 3,
        provider_id: 2,
        new_ipv4: "203.0.113.44",
        domain: "relay.example.com"
      }
    });
    expect(calls[12].url).toBe("/api/v1/ip/rotations/7/gate");
    expect(calls[13].url).toBe("/api/v1/ip/rotations/7/cutover");
    expect(calls[14].url).toBe("/api/v1/ip/rotations/7/verify");
    expect(calls[15].url).toBe("/api/v1/ip/rotations/7/rollback");

    // Non-JSON error handling
    const errClient = new WaygateApiClient({
      fetchImpl: async () => new Response("gateway unavailable", { status: 503 })
    });
    await expect(errClient.health()).rejects.toBeInstanceOf(ApiError);
  });
});
