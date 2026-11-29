import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { ApiError, WaygateApiClient } from "../api/client";
import type {
  IPCheckDTO,
  IPRotationDTO,
  IPRotationState,
  NodeDTO,
  ProviderDTO
} from "../api/types";
import { I18nProvider, translate } from "../i18n";
import { IpProvidersPage } from "./IpProvidersPage";
import {
  BUILTIN_PROVIDER_CATALOG,
  buildProviderCreatePayload,
  buildRotationPlanPayload,
  executeRotationAction,
  fetchIpProvidersBundle,
  fetchLatestIpChecksForNodes,
  fetchProviderCatalogSafe,
  resolveCredentialChipLabel,
  resolveProviderFieldLabel,
  resolveProviderMeta
} from "./ipProvidersHelpers";

const BASE_NODE: NodeDTO = {
  id: 1,
  name: "node-1",
  agent_addr: "10.250.0.2:9223",
  public_ipv4: "198.51.100.10",
  public_ipv6: "2001:db8::10",
  public_domain: "",
  publish_ipv6: true,
  wg_ip: "10.250.0.2",
  reality_mode: "self_steal",
  reality_sni: "node.example.com",
  reality_dest: "",
  cover_tls_port: 9443,
  exit_sni_mux: false,
  behind_sni_mux: false,
  direct_port: 8443,
  transit_port: 8444,
  reality_public_key: "pub-key",
  reality_short_id: "01020304",
  host_label_base: "EU",
  client_transport: "xhttp",
  transit_transport: "xhttp",
  ip_provider_id: null,
  ip_provider_meta: {},
  dns_provider_id: null,
  dns_provider_meta: {},
  enabled: true,
  last_xray_version: "1.8.24",
  last_config_hash: "abc123def456",
  last_seen_at: "2026-05-01T12:00:00Z",
  last_error: "",
  created_at: "2026-05-01T00:00:00Z",
  updated_at: "2026-05-01T12:00:00Z"
};

function makeRotation(state: IPRotationState, id = 11): IPRotationDTO {
  return {
    id,
    node_id: 1,
    node_name: "node-1",
    provider_id: 2,
    old_ipv4: "198.51.100.10",
    new_ipv4: "203.0.113.20",
    old_ipv6: "",
    new_ipv6: "",
    plan: { dns_provider_id: 3 },
    rollback: null,
    state,
    error: state === "failed" ? "DNS update timed out" : "",
    created_at: "2026-05-01T10:00:00Z",
    updated_at: "2026-05-01T10:05:00Z"
  };
}

const VM_PROVIDER: ProviderDTO = {
  id: 2,
  name: "hetzner-main",
  category: "vm",
  kind: "hetzner",
  configured_keys: ["api_token", "server_id", "custom_key"],
  created_at: "2026-05-01T00:00:00Z",
  updated_at: "2026-05-01T00:00:00Z"
};

const DNS_PROVIDER: ProviderDTO = {
  id: 3,
  name: "cf-dns",
  category: "dns",
  kind: "cloudflare",
  configured_keys: [],
  created_at: "2026-05-01T00:00:00Z",
  updated_at: "2026-05-01T00:00:00Z"
};

const SAMPLE_CHECKS: IPCheckDTO[] = [
  {
    id: 101,
    node_id: 1,
    node_name: "node-1",
    family: "ipv4",
    ip: "198.51.100.10",
    port: 443,
    ok: true,
    rtt_ms: 14,
    detail: "tcp ok",
    checked_at: "2026-05-01T12:00:00Z"
  }
];

function toPathname(input: RequestInfo | URL): string {
  const raw =
    typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
  return new URL(raw, "http://localhost").pathname;
}

describe("IpProvidersPage & ipProvidersHelpers (#110, #113)", () => {
  it("refreshes node public IPs via loadAll() after cutover, rollback, gate, and verify", async () => {
    const calls: string[] = [];
    const cutoverResult = makeRotation("verifying", 21);
    const rollbackResult = makeRotation("rolled_back", 21);
    const gateResult = makeRotation("gated", 21);
    const verifyResult = makeRotation("completed", 21);

    const api = new WaygateApiClient({
      fetchImpl: (url) => {
        const path = toPathname(url);
        calls.push(path);
        if (path.endsWith("/cutover")) {
          return Promise.resolve(Response.json(cutoverResult, { status: 200 }));
        }
        if (path.endsWith("/rollback")) {
          return Promise.resolve(Response.json(rollbackResult, { status: 200 }));
        }
        if (path.endsWith("/gate")) {
          return Promise.resolve(Response.json(gateResult, { status: 200 }));
        }
        if (path.endsWith("/verify")) {
          return Promise.resolve(Response.json(verifyResult, { status: 200 }));
        }
        return Promise.resolve(Response.json({}, { status: 200 }));
      }
    });

    let rotations = [makeRotation("gated", 21)];
    let activeId: number | null = null;
    let notice: string | null = null;
    let currentNodes = [{ ...BASE_NODE }];

    const loadAll = vi.fn(async () => {
      currentNodes = [{ ...BASE_NODE, public_ipv4: "203.0.113.20" }];
      await Promise.resolve();
    });

    const t = (key: Parameters<typeof translate>[1], vars?: Parameters<typeof translate>[2]) =>
      translate("en", key, vars);

    const callbacks = {
      setRotations: (updater: (prev: IPRotationDTO[]) => IPRotationDTO[]) => {
        rotations = updater(rotations);
      },
      setActiveRotationId: (id: number | null) => {
        activeId = id;
      },
      setNotice: (msg: string | null) => {
        notice = msg;
      },
      loadAll,
      t
    };

    await executeRotationAction(api, rotations[0], "cutover", callbacks);
    expect(calls).toContain("/api/v1/ip/rotations/21/cutover");
    expect(loadAll).toHaveBeenCalledTimes(1);
    expect(currentNodes[0].public_ipv4).toBe("203.0.113.20");
    expect(rotations[0].state).toBe("verifying");
    expect(activeId).toBe(21);
    expect(notice).toContain("Verifying");

    const rollbackLoad = vi.fn(async () => {
      currentNodes = [{ ...BASE_NODE, public_ipv4: "198.51.100.10" }];
      await Promise.resolve();
    });
    await executeRotationAction(api, rotations[0], "rollback", {
      ...callbacks,
      loadAll: rollbackLoad
    });
    expect(calls).toContain("/api/v1/ip/rotations/21/rollback");
    expect(rollbackLoad).toHaveBeenCalledTimes(1);
    expect(currentNodes[0].public_ipv4).toBe("198.51.100.10");
    expect(rotations[0].state).toBe("rolled_back");

    await executeRotationAction(api, rotations[0], "gate", callbacks);
    expect(calls).toContain("/api/v1/ip/rotations/21/gate");
    expect(loadAll).toHaveBeenCalledTimes(2);

    await executeRotationAction(api, rotations[0], "verify", callbacks);
    expect(calls).toContain("/api/v1/ip/rotations/21/verify");
    expect(loadAll).toHaveBeenCalledTimes(3);
  });

  it("does not invoke loadAll() when a rotation API call fails", async () => {
    const failingApi = new WaygateApiClient({
      fetchImpl: () =>
        Promise.resolve(
          Response.json({ code: "bad_gateway", error: "cutover failed" }, { status: 502 })
        )
    });
    const loadAll = vi.fn(async () => Promise.resolve());
    const setNotice = vi.fn();

    await expect(
      executeRotationAction(failingApi, makeRotation("gated", 9), "cutover", {
        setRotations: vi.fn(),
        setActiveRotationId: vi.fn(),
        setNotice,
        loadAll,
        t: (k, v) => translate("en", k, v)
      })
    ).rejects.toThrow("cutover failed");
    expect(loadAll).not.toHaveBeenCalled();
    expect(setNotice).not.toHaveBeenCalled();
  });

  it("renders IpProvidersPage across rotation states, providers tabs, modal, and health section", () => {
    const stubApi = new WaygateApiClient({
      fetchImpl: () => Promise.resolve(new Response("{}", { status: 200 }))
    });

    const states: IPRotationState[] = [
      "planned",
      "gated",
      "cutting_over",
      "verifying",
      "completed",
      "rolling_back",
      "rolled_back",
      "failed"
    ];
    for (const rotState of states) {
      const html = renderToStaticMarkup(
        <I18nProvider initialLang="en">
          <IpProvidersPage
            api={stubApi}
            initialSection="rotation"
            initialNodes={[BASE_NODE]}
            initialChecks={SAMPLE_CHECKS}
            initialProviders={[VM_PROVIDER, DNS_PROVIDER]}
            initialRotations={[makeRotation(rotState)]}
            initialPlanProviderId={2}
            initialPlanDnsProviderId={3}
          />
        </I18nProvider>
      );
      expect(html).toContain("node-1");
      expect(html).toContain("198.51.100.10");
      expect(html).toContain("203.0.113.20");
      expect(html).toContain("wg-ops-stepper");
      expect(html).toContain("wg-ops-ip-compare");
      expect(html).toContain("Configured Providers");
      expect(html).toContain("wg-ops-pill-purple");
      expect(html).toContain("wg-ops-pill-info");
    }

    const providersHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <IpProvidersPage
          api={stubApi}
          initialSection="providers"
          initialProviderTab="dns"
          initialProviderModalOpen={true}
          initialProviderKind="cloudflare"
          initialNodes={[BASE_NODE]}
          initialChecks={SAMPLE_CHECKS}
          initialProviders={[VM_PROVIDER, DNS_PROVIDER]}
          initialRotations={[]}
        />
      </I18nProvider>
    );
    expect(providersHtml).toContain("cf-dns");
    expect(providersHtml).toContain("Cloudflare DNS");
    expect(providersHtml).toContain('role="dialog"');

    const healthHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <IpProvidersPage
          api={stubApi}
          initialSection="health"
          initialNodes={[BASE_NODE]}
          initialChecks={[
            ...SAMPLE_CHECKS,
            {
              id: 102,
              node_id: 1,
              node_name: "node-1",
              family: "ipv6",
              ip: "2001:db8::10",
              port: 443,
              ok: false,
              rtt_ms: 0,
              detail: "tls handshake 2001:db8::10:443: context deadline exceeded",
              checked_at: "2026-05-01T12:00:01Z"
            }
          ]}
          initialProviders={[VM_PROVIDER]}
          initialRotations={[]}
        />
      </I18nProvider>
    );
    expect(healthHtml).toContain("14 ms");
    expect(healthHtml).toContain("wg-ops-pill-text");
    expect(healthHtml).toContain("wg-ops-ip-family-addr");
    expect(healthHtml).toContain(
      'title="tls handshake 2001:db8::10:443: context deadline exceeded"'
    );
    expect(healthHtml).toContain("198.51.100.10");
  });

  it("covers provider catalog fallbacks, latest IP check backfill, and metadata resolution helpers", async () => {
    const t = (key: Parameters<typeof translate>[1], vars?: Parameters<typeof translate>[2]) =>
      translate("en", key, vars);

    const err401Api = new WaygateApiClient({
      fetchImpl: () =>
        Promise.resolve(
          Response.json({ code: "unauthorized", error: "expired" }, { status: 401 })
        )
    });
    await expect(fetchProviderCatalogSafe(err401Api)).rejects.toBeInstanceOf(ApiError);

    const err500Api = new WaygateApiClient({
      fetchImpl: () => Promise.resolve(new Response("boom", { status: 500 }))
    });
    expect(await fetchProviderCatalogSafe(err500Api)).toEqual(BUILTIN_PROVIDER_CATALOG);

    // Unfiltered < 100 checks short-circuits without extra listIpChecks call
    let checkCalls = 0;
    const shortCircuitApi = new WaygateApiClient({
      fetchImpl: () => {
        checkCalls += 1;
        return Promise.resolve(Response.json({ items: SAMPLE_CHECKS }, { status: 200 }));
      }
    });
    const shortRes = await fetchLatestIpChecksForNodes(
      shortCircuitApi,
      [{ ...BASE_NODE, id: 2, public_ipv4: "203.0.113.5", public_ipv6: "" }],
      SAMPLE_CHECKS,
      true
    );
    expect(checkCalls).toBe(0);
    expect(shortRes).toHaveLength(1);

    // Filtered or >= 100 triggers global backfill
    const backfillApi = new WaygateApiClient({
      fetchImpl: (url) => {
        const raw =
          typeof url === "string" ? url : url instanceof URL ? url.toString() : url.url;
        const u = new URL(raw, "http://localhost");
        if (u.pathname === "/api/v1/nodes") {
          return Promise.resolve(Response.json({ items: [BASE_NODE] }, { status: 200 }));
        }
        if (u.pathname === "/api/v1/ip/checks") {
          return Promise.resolve(Response.json({ items: SAMPLE_CHECKS }, { status: 200 }));
        }
        if (u.pathname === "/api/v1/providers") {
          const cat = u.searchParams.get("category");
          return Promise.resolve(
            Response.json(
              { items: cat === "dns" ? [DNS_PROVIDER] : [VM_PROVIDER] },
              { status: 200 }
            )
          );
        }
        if (u.pathname === "/api/v1/ip/rotations") {
          return Promise.resolve(
            Response.json({ items: [makeRotation("planned")] }, { status: 200 })
          );
        }
        if (u.pathname === "/api/v1/providers/catalog") {
          return Promise.resolve(
            Response.json({ items: BUILTIN_PROVIDER_CATALOG }, { status: 200 })
          );
        }
        return Promise.resolve(Response.json({}, { status: 200 }));
      }
    });
    const bundle = await fetchIpProvidersBundle(backfillApi, 1);
    expect(bundle.nodes).toHaveLength(1);
    expect(bundle.vmProviders).toHaveLength(1);
    expect(bundle.dnsProviders).toHaveLength(1);

    expect(resolveProviderMeta("custom_plugin", [], t).displayName).toBe("custom_plugin");
    expect(resolveProviderFieldLabel({ key: "custom_field", label: "Custom Label" }, t)).toBe(
      "Custom Label"
    );
    expect(resolveCredentialChipLabel("custom_key", t)).toContain("custom_key");
    expect(
      buildProviderCreatePayload("  hetz ", "hetzner", { api_token: " tok ", empty: "   " })
    ).toEqual({
      name: "hetz",
      kind: "hetzner",
      config: { api_token: "tok" }
    });
    expect(
      buildRotationPlanPayload({
        nodeId: 1,
        providerId: "2",
        providerKind: "hetzner",
        dnsProviderId: "",
        newIpv4: "203.0.113.99",
        newIpv6: "",
        allocateIpv4: true,
        allocateIpv6: false,
        domain: " "
      })
    ).toEqual({
      node_id: 1,
      provider_id: 2,
      dns_provider_id: null,
      new_ipv4: undefined,
      new_ipv6: undefined,
      allocate_ipv4: true,
      allocate_ipv6: false,
      domain: undefined
    });
  });
});
