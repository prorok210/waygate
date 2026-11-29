import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, it, vi } from "vitest";
import { WaygateApiClient } from "../api/client";
import type { NodeDTO } from "../api/types";
import { ToastContext, type ToastApi } from "../components/toastContext";
import { I18nProvider } from "../i18n";
import { NodesPage } from "../pages/NodesPage";
import { UsersPage } from "../pages/UsersPage";
import { useSyncWarningToast } from "./useSyncWarningToast";

const SAMPLE_NODE: NodeDTO = {
  id: 1,
  name: "edge-eu-1",
  agent_addr: "10.250.0.2:9223",
  public_ipv4: "198.51.100.10",
  public_ipv6: "2001:db8::10",
  public_domain: "edge.example.com",
  publish_ipv6: false,
  wg_ip: "10.250.0.2",
  reality_mode: "self_steal",
  reality_sni: "edge.example.com",
  reality_dest: "",
  cover_tls_port: 8445,
  exit_sni_mux: false,
  behind_sni_mux: false,
  direct_port: 443,
  transit_port: 8444,
  reality_public_key: "pub-key-fixture",
  reality_short_id: "01020304",
  host_label_base: "EU Edge",
  client_transport: "xhttp",
  transit_transport: "xhttp",
  ip_provider_id: null,
  ip_provider_meta: {},
  dns_provider_id: null,
  dns_provider_meta: {},
  enabled: true,
  last_seen_at: "2026-05-01T12:00:00Z",
  last_xray_version: "25.3.6",
  last_config_hash: "a1b2c3d4e5f600112233",
  last_error: "",
  created_at: "2026-04-01T00:00:00Z",
  updated_at: "2026-05-01T12:00:00Z"
};

function createDomHarness() {
  const createStubNode = (tag: string) => ({
    nodeType: 1,
    tagName: tag.toUpperCase(),
    nodeName: tag.toUpperCase(),
    namespaceURI: "http://www.w3.org/1999/xhtml",
    style: {} as Record<string, string>,
    firstChild: null,
    childNodes: [] as unknown[],
    setAttribute: () => undefined,
    removeAttribute: () => undefined,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    appendChild: () => undefined,
    insertBefore: () => undefined,
    removeChild: () => undefined
  });

  const docStub = {
    nodeType: 9,
    documentElement: { lang: "en" },
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    createElement: createStubNode,
    createElementNS: (_ns: string, tag: string) => createStubNode(tag),
    createTextNode: (data: string) => ({
      nodeType: 3,
      nodeValue: data
    }),
    createComment: (data: string) => ({
      nodeType: 8,
      nodeValue: data
    })
  };

  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  vi.stubGlobal("window", {
    HTMLIFrameElement: class {},
    localStorage: { getItem: () => null, setItem: () => undefined },
    addEventListener: () => undefined,
    removeEventListener: () => undefined
  });
  vi.stubGlobal("document", docStub);

  return {
    ...createStubNode("div"),
    ownerDocument: docStub
  } as unknown as HTMLElement;
}

function createMockToast() {
  const warning = vi.fn<ToastApi["warning"]>((_msg, opts) => opts?.id ?? "warn");
  const api: ToastApi = {
    show: vi.fn<ToastApi["show"]>((_v, _m, opts) => opts?.id ?? "show"),
    success: vi.fn<ToastApi["success"]>((_m, opts) => opts?.id ?? "ok"),
    info: vi.fn<ToastApi["info"]>((_m, opts) => opts?.id ?? "info"),
    warning,
    error: vi.fn<ToastApi["error"]>((_m, opts) => opts?.id ?? "err"),
    dismiss: vi.fn<ToastApi["dismiss"]>(),
    clear: vi.fn<ToastApi["clear"]>()
  };
  return { api, warning };
}

function createSyncWarningApi(): WaygateApiClient {
  return new WaygateApiClient({
    fetchImpl: (input, init) => {
      const url =
        typeof input === "string"
          ? input
          : input instanceof URL
            ? input.toString()
            : input.url;
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.endsWith("/api/v1/nodes/1") && method === "PATCH") {
        return Promise.resolve(
          new Response(JSON.stringify(SAMPLE_NODE), {
            status: 200,
            headers: {
              "Content-Type": "application/json",
              "X-Waygate-Sync-Warning": "node config sync failed"
            }
          })
        );
      }
      if (url.endsWith("/api/v1/users") && method === "POST") {
        return Promise.resolve(
          new Response(
            JSON.stringify({ id: 9, username: "alice", status: "active", subscriptions: [] }),
            {
              status: 201,
              headers: {
                "Content-Type": "application/json",
                "X-Waygate-Sync-Warning": "live user sync failed"
              }
            }
          )
        );
      }
      return Promise.resolve(
        new Response(JSON.stringify({ items: [] }), {
          status: 200,
          headers: { "Content-Type": "application/json" }
        })
      );
    }
  });
}

function GlobalSyncHost({ api, children }: { api: WaygateApiClient; children?: ReactNode }) {
  useSyncWarningToast(api);
  return <>{children}</>;
}

describe("useSyncWarningToast global and page wiring", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("surfaces X-Waygate-Sync-Warning as a warning toast in standalone NodesPage and UsersPage", async () => {
    const container = createDomHarness();
    const root = createRoot(container);
    const api = createSyncWarningApi();
    const { api: mockToast, warning } = createMockToast();

    await act(async () => {
      root.render(
        <I18nProvider initialLang="en">
          <ToastContext.Provider value={mockToast}>
            <NodesPage api={api} initialNodes={[SAMPLE_NODE]} initialProviders={[]} />
          </ToastContext.Provider>
        </I18nProvider>
      );
      await Promise.resolve();
    });

    await api.updateNode(1, { client_transport: "vision" });
    expect(warning).toHaveBeenCalledTimes(1);
    expect(warning).toHaveBeenLastCalledWith(
      "Live node sync warning: node config sync failed",
      {
        id: "sync-warning"
      }
    );

    await act(async () => {
      root.render(
        <I18nProvider initialLang="en">
          <ToastContext.Provider value={mockToast}>
            <UsersPage
              api={api}
              initialUsers={[]}
              initialSubscriptions={[]}
              initialChains={[]}
            />
          </ToastContext.Provider>
        </I18nProvider>
      );
      await Promise.resolve();
    });

    await api.createUser({ username: "alice" });
    expect(warning).toHaveBeenCalledTimes(2);
    expect(warning).toHaveBeenLastCalledWith("Live node sync warning: live user sync failed", {
      id: "sync-warning"
    });

    act(() => {
      root.unmount();
    });

    await api.updateNode(1, { client_transport: "xhttp" });
    expect(warning).toHaveBeenCalledTimes(2);
  });

  it("preserves global sync warning toast across UsersPage/NodesPage tab switches without duplicate toasts", async () => {
    const container = createDomHarness();
    const root = createRoot(container);
    const api = createSyncWarningApi();
    const { api: mockToast, warning } = createMockToast();

    // 1. Mount UsersPage inside global host (mirrors AppShell -> UsersPage)
    await act(async () => {
      root.render(
        <I18nProvider initialLang="en">
          <ToastContext.Provider value={mockToast}>
            <GlobalSyncHost api={api}>
              <UsersPage
                api={api}
                initialUsers={[]}
                initialSubscriptions={[]}
                initialChains={[]}
              />
            </GlobalSyncHost>
          </ToastContext.Provider>
        </I18nProvider>
      );
      await Promise.resolve();
    });

    await api.createUser({ username: "alice" });
    expect(warning).toHaveBeenCalledTimes(1);
    expect(warning).toHaveBeenLastCalledWith("Live node sync warning: live user sync failed", {
      id: "sync-warning"
    });

    // 2. Unmount UsersPage (switch to another page without its own hook): global handler stays active
    await act(async () => {
      root.render(
        <I18nProvider initialLang="en">
          <ToastContext.Provider value={mockToast}>
            <GlobalSyncHost api={api} />
          </ToastContext.Provider>
        </I18nProvider>
      );
      await Promise.resolve();
    });

    await api.updateNode(1, { client_transport: "vision" });
    expect(warning).toHaveBeenCalledTimes(2);
    expect(warning).toHaveBeenLastCalledWith(
      "Live node sync warning: node config sync failed",
      {
        id: "sync-warning"
      }
    );

    // 3. Mount NodesPage inside global host: single toast, no duplicates
    await act(async () => {
      root.render(
        <I18nProvider initialLang="en">
          <ToastContext.Provider value={mockToast}>
            <GlobalSyncHost api={api}>
              <NodesPage api={api} initialNodes={[SAMPLE_NODE]} initialProviders={[]} />
            </GlobalSyncHost>
          </ToastContext.Provider>
        </I18nProvider>
      );
      await Promise.resolve();
    });

    await api.updateNode(1, { direct_port: 8443 });
    expect(warning).toHaveBeenCalledTimes(3);
    expect(warning).toHaveBeenLastCalledWith(
      "Live node sync warning: node config sync failed",
      {
        id: "sync-warning"
      }
    );

    act(() => {
      root.unmount();
    });
  });
});
