import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { ApiError, WaygateApiClient } from "../api/client";
import type {
  ChainDTO,
  ChainProbeResultDTO,
  CoreSettingsDTO,
  GatewayDTO,
  MetricsTimeseriesDTO,
  NodeDTO,
  NodeDetailDTO,
  NodeHostInfoDTO,
  NodeRotateIPResponse,
  NodeSummaryMetric
} from "../api/types";
import { ToastProvider } from "../components/ToastProvider";
import { ToastContext, type ToastApi } from "../components/toastContext";
import { I18nProvider, translate, type TranslateFn } from "../i18n";
import { ChainsPage } from "./ChainsPage";
import {
  computeChainsKpiSummary,
  countChainsByStatus,
  filterCatalogGateways,
  filterCatalogNodes,
  filterChainsList,
  formatChainsSubHash,
  parseChainsSubHash
} from "./chainsHelpers";
import { NodeDetailModal } from "./NodeDetailModal";
import { NodeHostInfoSection } from "./NodeDetailSections";
import { NodesPage } from "./NodesPage";
import {
  countNodesByStatus,
  filterNodesList,
  resolveNodeHealthState
} from "./nodesAuditHelpers";
import { useNodeDetailData } from "./useNodeDetailData";
import {
  DEFAULT_CORE_SPECS_FALLBACK,
  buildNodeDetailChartSeries,
  calcMemoryUsagePct,
  checkCoreSwitchCompatibility,
  filterProvidersByCategory,
  formatHostInfoError,
  formatNodeCoreBadge,
  formatRotateIPToast,
  formatRotationStep,
  formatUptime,
  handleClickableRowKeyDown,
  resolveCertBadge,
  resolveFailClosedStatus,
  resolveNodeSyncStatus
} from "./nodeDetailHelpers";

const stubApi = new WaygateApiClient({
  fetchImpl: () => Promise.resolve(new Response("{}", { status: 200 }))
});

const SAMPLE_NODE: NodeDTO = {
  id: 1,
  name: "edge-eu-1",
  agent_addr: "10.250.0.2:9223",
  public_ipv4: "198.51.100.10",
  public_ipv6: "2001:db8::10",
  public_domain: "edge.example.com",
  publish_ipv6: true,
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
  transit_transport: "vision",
  ip_provider_id: 5,
  ip_provider_meta: { server_id: "123456", location: "fsn1-dc14" },
  dns_provider_id: 8,
  dns_provider_meta: { zone_id: "zone-1", record_name: "edge.example.com" },
  enabled: true,
  last_seen_at: "2026-05-01T12:00:00Z",
  last_xray_version: "25.3.6",
  last_config_hash: "a1b2c3d4e5f600112233",
  last_error: "",
  created_at: "2026-04-01T00:00:00Z",
  updated_at: "2026-05-01T12:00:00Z"
};

const SAMPLE_HOSTINFO: NodeHostInfoDTO = {
  node_id: 1,
  timestamp: 1700000000,
  hostname: "edge-eu-1.example.com",
  os: "linux",
  distro: "Ubuntu 24.04.2 LTS",
  kernel: "6.8.0-45-generic",
  arch: "x86_64",
  uptime_sec: 93720,
  cpu: { model: "AMD EPYC 7763", cores: 4 },
  memory: {
    ram_total_bytes: 4 * 1024 * 1024 * 1024,
    ram_used_bytes: 1536 * 1024 * 1024,
    ram_avail_bytes: 2560 * 1024 * 1024,
    swap_total_bytes: 1024 * 1024 * 1024,
    swap_used_bytes: 128 * 1024 * 1024,
    swap_avail_bytes: 896 * 1024 * 1024
  },
  disks: [
    {
      mountpoint: "/",
      device: "/dev/sda1",
      fs_type: "ext4",
      total_bytes: 40 * 1024 * 1024 * 1024,
      used_bytes: 14 * 1024 * 1024 * 1024,
      avail_bytes: 26 * 1024 * 1024 * 1024,
      used_pct: 35
    }
  ],
  interfaces: [
    {
      name: "eth0",
      ipv4: ["198.51.100.10/32"],
      ipv6: ["2001:db8::10/64"],
      mtu: 1500,
      state: "up"
    },
    {
      name: "wg0",
      ipv4: ["10.250.0.2/24"],
      ipv6: [],
      mtu: 1420,
      state: "up"
    }
  ],
  tcp_congestion: "bbr",
  connections: {
    tcp: 42,
    udp: 9,
    tcp_time_wait: 4,
    total: 51
  }
};

const SAMPLE_DETAIL_CAPABLE: NodeDetailDTO = {
  node: SAMPLE_NODE,
  ip_provider: {
    id: 5,
    name: "hetzner-eu",
    kind: "hetzner",
    category: "vm",
    configured_keys: ["api_token"],
    capabilities: {
      can_allocate_ip: true,
      can_manage_dns: false,
      requires_manual_ip: false,
      can_rotate_ip: true,
      can_reboot_server: true,
      rotation_flow: [
        "poweroff",
        "unassign_primary_ip",
        "delete_primary_ip",
        "create_primary_ip",
        "assign_primary_ip",
        "poweron"
      ]
    },
    meta: { server_id: "123456", location: "fsn1-dc14" }
  },
  dns_provider: {
    id: 8,
    name: "cf-dns",
    kind: "cloudflare",
    category: "dns",
    configured_keys: ["api_token"],
    capabilities: {
      can_allocate_ip: false,
      can_manage_dns: true,
      requires_manual_ip: false,
      can_rotate_ip: false,
      can_reboot_server: false
    },
    meta: { zone_id: "zone-1", record_name: "edge.example.com" }
  },
  xray_status: {
    xray_up: true,
    last_seen_at: "2026-05-01T12:00:00Z",
    last_xray_version: "25.3.6",
    last_config_hash: "a1b2c3d4e5f600112233",
    last_error: "",
    active_users: 7
  },
  mtls_cert: {
    status: "valid",
    subject_cn: "node-1.waygate.internal",
    serial: "1A2B3C4D",
    not_before: "2026-01-01T00:00:00Z",
    not_after: "2027-01-01T00:00:00Z",
    days_left: 245
  },
  chains: [
    {
      id: 10,
      name: "eu-chain",
      label: "EU Multi-Hop",
      entry_port: 10443,
      egress_mode: "direct",
      gateway_id: null,
      enabled: true,
      hops: [
        {
          id: 1,
          hop_order: 0,
          kind: "node",
          node_id: 1,
          node_name: "edge-eu-1",
          gateway_id: null,
          gateway_name: "",
          transit_family: "wg0",
          transit_uuid: "11111111-2222-4333-8444-555555555555"
        },
        {
          id: 2,
          hop_order: 1,
          kind: "gateway",
          node_id: null,
          node_name: "",
          gateway_id: 7,
          gateway_name: "nl-socks-gw",
          transit_family: "auto",
          transit_uuid: ""
        }
      ],
      created_at: "2026-04-01T00:00:00Z",
      updated_at: "2026-05-01T12:00:00Z"
    }
  ],
  latest_metrics: null,
  latest_ip_checks: []
};

const SAMPLE_TIMESERIES: MetricsTimeseriesDTO = {
  node_id: 1,
  range: "1h",
  points: [
    {
      ts: 1700000000,
      cpu_pct: 22.5,
      mem_used_bytes: 1500,
      mem_total_bytes: 4000,
      net_rx_bps: 102400,
      net_tx_bps: 204800,
      disk_used_pct: 35,
      load1: 0.4,
      xray_up_ratio: 1,
      active_users: 7
    },
    {
      ts: 1700000060,
      cpu_pct: 31.0,
      mem_used_bytes: 1600,
      mem_total_bytes: 4000,
      net_rx_bps: 153600,
      net_tx_bps: 256000,
      disk_used_pct: 35,
      load1: 0.5,
      xray_up_ratio: 1,
      active_users: 7
    }
  ]
};

describe("NodeDetailModal & helpers", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const enT: TranslateFn = (k, vars) => translate("en", k, vars);
  const ruT: TranslateFn = (k, vars) => translate("ru", k, vars);

  it("formats uptime, memory pct, hostinfo offline errors, cert badges, rotation steps, and rotate toasts", () => {
    expect(formatUptime(93720, enT)).toBe("1d 2h");
    expect(formatUptime(3900, enT)).toBe("1h 5m");
    expect(formatUptime(300, ruT)).toBe("5 м");
    expect(calcMemoryUsagePct(1024, 4096)).toBe(25);
    expect(calcMemoryUsagePct(100, 0)).toBe(0);

    const offlineErr = new ApiError(502, "node_hostinfo_failed", "agent connection refused");
    expect(formatHostInfoError(offlineErr, enT)).toEqual({
      offline: true,
      message: "Node agent is offline or unreachable: agent connection refused"
    });
    const genericErr = new Error("unexpected timeout");
    expect(formatHostInfoError(genericErr, enT)).toEqual({
      offline: false,
      message: "Failed to query host telemetry: unexpected timeout"
    });

    expect(resolveCertBadge({ status: "valid" }, enT)).toEqual({
      cls: "wg-badge-ok",
      label: "Valid"
    });
    expect(resolveCertBadge({ status: "expiring_soon" }, enT)).toEqual({
      cls: "wg-badge-warn",
      label: "Expiring Soon"
    });
    expect(resolveCertBadge({ status: "expired" }, enT)).toEqual({
      cls: "wg-badge-danger",
      label: "Expired"
    });
    expect(resolveCertBadge({ status: "unavailable" }, ruT)).toEqual({
      cls: "",
      label: "Недоступен"
    });

    expect(formatRotationStep("poweroff", enT)).toBe("Power off server");
    expect(formatRotationStep("custom_plugin_step", enT)).toBe("custom plugin step");

    const okRotateRes: NodeRotateIPResponse = {
      ok: true,
      node_id: 1,
      family: "ipv4",
      old_ip: "198.51.100.10",
      new_ip: "203.0.113.55",
      steps_completed: ["poweroff", "poweron"],
      dns_updated: true,
      dns_domain: "edge.example.com",
      reconciled: true,
      node: SAMPLE_NODE
    };
    expect(formatRotateIPToast(okRotateRes, enT)).toEqual({
      level: "success",
      message:
        "IP rotated (IPV4): 198.51.100.10 → 203.0.113.55. DNS updated: edge.example.com."
    });

    const warnRotateRes: NodeRotateIPResponse = {
      ...okRotateRes,
      dns_updated: false,
      dns_error: "zone mismatch",
      reconciled: false,
      reconcile_error: "agent offline"
    };
    expect(formatRotateIPToast(warnRotateRes, enT)).toEqual({
      level: "warning",
      message:
        "IP rotated (IPV4): 198.51.100.10 → 203.0.113.55. DNS warning: zone mismatch Reconcile warning: agent offline"
    });

    const series = buildNodeDetailChartSeries(SAMPLE_TIMESERIES.points, enT);
    expect(series.timestamps).toEqual([1700000000, 1700000060]);
    expect(series.cpuSeries[0].values).toEqual([22.5, 31.0]);
    expect(series.ramSeries[0].values).toEqual([37.5, 40]);

    expect(
      filterProvidersByCategory(
        [
          {
            id: 1,
            name: "vm-1",
            kind: "hetzner",
            category: "vm",
            configured_keys: [],
            created_at: "",
            updated_at: ""
          },
          {
            id: 2,
            name: "dns-1",
            kind: "cloudflare",
            category: "dns",
            configured_keys: [],
            created_at: "",
            updated_at: ""
          }
        ],
        "dns"
      ).map((p) => p.id)
    ).toEqual([2]);
  });

  it("activates clickable row on Enter/Space only when target === currentTarget", () => {
    const onOpen = vi.fn();
    const rowEl = {};
    const childBtn = {};
    const preventDefault = vi.fn();

    expect(
      handleClickableRowKeyDown(
        { key: "Enter", target: childBtn, currentTarget: rowEl, preventDefault },
        onOpen
      )
    ).toBe(false);
    expect(onOpen).not.toHaveBeenCalled();

    expect(
      handleClickableRowKeyDown(
        { key: "Enter", target: rowEl, currentTarget: rowEl, preventDefault },
        onOpen
      )
    ).toBe(true);
    expect(preventDefault).toHaveBeenCalledTimes(1);
    expect(onOpen).toHaveBeenCalledTimes(1);

    expect(
      handleClickableRowKeyDown(
        { key: " ", target: rowEl, currentTarget: rowEl, preventDefault },
        onOpen
      )
    ).toBe(true);
    expect(onOpen).toHaveBeenCalledTimes(2);
  });

  it("renders full NodeDetailModal with HostInfo telemetry, charts, VPN context, and capability-gated buttons (EN + RU)", () => {
    const enHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <NodesPage
            api={stubApi}
            initialNodes={[SAMPLE_NODE]}
            initialDetailNode={SAMPLE_NODE}
            initialDetailData={SAMPLE_DETAIL_CAPABLE}
            initialHostInfo={SAMPLE_HOSTINFO}
            initialDetailTimeseries={SAMPLE_TIMESERIES}
          />
        </ToastProvider>
      </I18nProvider>
    );

    expect(enHtml).toContain("wg-modal-xl");
    expect(enHtml).toContain("Node Details: edge-eu-1");
    expect(enHtml).toContain("edge-eu-1.example.com");
    expect(enHtml).toContain("Ubuntu 24.04.2 LTS");
    expect(enHtml).toContain("6.8.0-45-generic");
    expect(enHtml).toContain("AMD EPYC 7763");
    expect(enHtml).toContain("4 cores");
    expect(enHtml).toContain("bbr");
    expect(enHtml).toContain("51 total · TCP 42 · UDP 9");
    expect(enHtml).toContain("TIME_WAIT 4");
    expect(enHtml).toContain("/dev/sda1");
    expect(enHtml).toContain("ext4");
    expect(enHtml).toContain("wg-progress-bar");
    expect(enHtml).toContain("eth0");
    expect(enHtml).toContain("198.51.100.10/32, 2001:db8::10/64");
    expect(enHtml).toContain("wg0");
    expect(enHtml).toContain("CPU Usage %");
    expect(enHtml).toContain("Memory Usage %");
    expect(enHtml).toContain("Network Rx / Tx");
    expect(enHtml).toContain("25.3.6");
    expect(enHtml).toContain("1A2B3C4D");
    expect(enHtml).toContain("Transports");
    expect(enHtml).toContain("client:");
    expect(enHtml).toContain("transit:");
    expect(enHtml).toContain("wg-badge-purple");
    expect(enHtml).toContain("vision");
    expect(enHtml).toContain("245d left");
    expect(enHtml).toContain("EU Multi-Hop");
    expect(enHtml).toContain("2 hops · edge-eu-1 → nl-socks-gw");
    expect(enHtml).toContain("hetzner-eu");
    expect(enHtml).toContain("cf-dns");
    expect(enHtml).toContain('id="wg-node-detail-rotate-ip"');
    expect(enHtml).toContain('id="wg-node-detail-reboot"');
    expect(enHtml).not.toContain("configured_keys");
    expect(enHtml).not.toContain("<select");

    const ruHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <ToastProvider>
          <NodeDetailModal
            api={stubApi}
            node={SAMPLE_NODE}
            onClose={() => undefined}
            onNodeMutated={() => Promise.resolve()}
            onEditNode={() => undefined}
            initialDetail={SAMPLE_DETAIL_CAPABLE}
            initialHostInfo={SAMPLE_HOSTINFO}
            initialTimeseries={SAMPLE_TIMESERIES}
          />
        </ToastProvider>
      </I18nProvider>
    );
    expect(ruHtml).toContain("Карточка узла: edge-eu-1");
    expect(ruHtml).toContain("Телеметрия хоста");
    expect(ruHtml).toContain("Смонтированные диски");
    expect(ruHtml).toContain("Сетевые интерфейсы");
    expect(ruHtml).toContain("клиент:");
    expect(ruHtml).toContain("транзит:");
    expect(ruHtml).toContain("Сменить IP");
    expect(ruHtml).toContain("Перезагрузить VPS");
  });

  it("renders offline HostInfo fallback, empty charts state, and hides capability buttons when unsupported", () => {
    const manualDetail: NodeDetailDTO = {
      ...SAMPLE_DETAIL_CAPABLE,
      ip_provider: {
        id: 2,
        name: "manual-ip",
        kind: "manual",
        category: "vm",
        configured_keys: [],
        capabilities: {
          can_allocate_ip: false,
          can_manage_dns: false,
          requires_manual_ip: true,
          can_rotate_ip: false,
          can_reboot_server: false
        },
        meta: {}
      },
      dns_provider: null,
      mtls_cert: { status: "expiring_soon", days_left: 5 }
    };

    const offlineHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <NodeDetailModal
          api={stubApi}
          node={SAMPLE_NODE}
          onClose={() => undefined}
          onNodeMutated={() => Promise.resolve()}
          onEditNode={() => undefined}
          initialDetail={manualDetail}
          initialHostInfo={null}
          initialHostInfoError="Node agent is offline or unreachable: dial tcp 10.250.0.2:9223: i/o timeout"
          initialTimeseries={{ node_id: 1, range: "1h", points: [] }}
        />
      </I18nProvider>
    );

    expect(offlineHtml).toContain("Node agent is offline or unreachable");
    expect(offlineHtml).toContain("No telemetry points for this interval.");
    expect(offlineHtml).toContain("Expiring Soon");
    expect(offlineHtml).toContain("No DNS provider bound to this node.");
    expect(offlineHtml).not.toContain('id="wg-node-detail-rotate-ip"');
    expect(offlineHtml).not.toContain('id="wg-node-detail-reboot"');
  });

  it("renders Rotate IP rotation_flow confirmation modal and Reboot VPS confirmation modal", () => {
    const rotateModalHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <NodeDetailModal
          api={stubApi}
          node={SAMPLE_NODE}
          onClose={() => undefined}
          onNodeMutated={() => Promise.resolve()}
          onEditNode={() => undefined}
          initialDetail={SAMPLE_DETAIL_CAPABLE}
          initialHostInfo={SAMPLE_HOSTINFO}
          initialTimeseries={SAMPLE_TIMESERIES}
          initialRotateModalOpen={true}
        />
      </I18nProvider>
    );

    expect(rotateModalHtml).toContain("Rotate Node IP: edge-eu-1");
    expect(rotateModalHtml).toContain("Power off server");
    expect(rotateModalHtml).toContain("Unassign current Primary IP");
    expect(rotateModalHtml).toContain("Delete old Primary IP");
    expect(rotateModalHtml).toContain("Allocate new Primary IP");
    expect(rotateModalHtml).toContain("Assign new Primary IP to server");
    expect(rotateModalHtml).toContain("Power on server");
    expect(rotateModalHtml).toContain(
      "Bound DNS provider will automatically update records for edge.example.com."
    );
    expect(rotateModalHtml).toContain('id="wg-rotate-ip-confirm"');

    const rebootModalHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <NodeDetailModal
          api={stubApi}
          node={SAMPLE_NODE}
          onClose={() => undefined}
          onNodeMutated={() => Promise.resolve()}
          onEditNode={() => undefined}
          initialDetail={SAMPLE_DETAIL_CAPABLE}
          initialHostInfo={SAMPLE_HOSTINFO}
          initialTimeseries={SAMPLE_TIMESERIES}
          initialRebootModalOpen={true}
        />
      </I18nProvider>
    );
    expect(rebootModalHtml).toContain("Reboot VPS?");
    expect(rebootModalHtml).toContain("server ID: 123456");
  });

  it("renders subtle inline offline status in NodeHostInfoSection and routes transient errors to toasts", async () => {
    const emptyHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <NodeHostInfoSection
          hostInfo={null}
          loading={false}
          offlineMessage={null}
          onRefresh={() => undefined}
        />
      </I18nProvider>
    );
    expect(emptyHtml).not.toContain("wg-banner-error");
    expect(emptyHtml).toContain("Live host telemetry has not been loaded yet.");

    const offlineHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <NodeHostInfoSection
          hostInfo={null}
          loading={false}
          offlineMessage="Node agent is offline or unreachable: timeout"
          onRefresh={() => undefined}
        />
      </I18nProvider>
    );
    expect(offlineHtml).toContain("wg-banner-warn");
    expect(offlineHtml).toContain('role="status"');
    expect(offlineHtml).toContain("Node agent is offline or unreachable: timeout");

    // Live hook verification: non-offline 500 errors fire toast.error / toast.warning instead of inline banners
    const failFetch = vi.fn(() =>
      Promise.resolve(
        new Response(JSON.stringify({ error: "internal failure" }), {
          status: 500,
          headers: { "Content-Type": "application/json" }
        })
      )
    );
    const failApi = new WaygateApiClient({ fetchImpl: failFetch });
    const toastSpy: ToastApi = {
      show: vi.fn(() => "t"),
      success: vi.fn(() => "t"),
      info: vi.fn(() => "t"),
      warning: vi.fn(() => "t"),
      error: vi.fn(() => "t"),
      dismiss: vi.fn(),
      clear: vi.fn()
    };

    const docStub = {
      nodeType: 9,
      documentElement: { lang: "en" },
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
      createElement: (tag: string) => ({
        nodeType: 1,
        tagName: tag.toUpperCase(),
        nodeName: tag.toUpperCase(),
        namespaceURI: "http://www.w3.org/1999/xhtml",
        firstChild: null,
        childNodes: [] as unknown[],
        addEventListener: () => undefined,
        removeEventListener: () => undefined,
        appendChild: () => undefined,
        insertBefore: () => undefined,
        removeChild: () => undefined
      })
    };
    vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
    vi.stubGlobal("window", {
      HTMLIFrameElement: class {},
      localStorage: { getItem: () => null, setItem: () => undefined }
    });
    vi.stubGlobal("document", docStub);

    const container = {
      ...docStub.createElement("div"),
      ownerDocument: docStub
    } as unknown as HTMLElement;
    const stateRef: { current: ReturnType<typeof useNodeDetailData> | null } = {
      current: null
    };
    function FailingHookProbe() {
      stateRef.current = useNodeDetailData({ api: failApi, node: SAMPLE_NODE });
      return null;
    }

    const root = createRoot(container);
    await act(async () => {
      root.render(
        <I18nProvider initialLang="en">
          <ToastContext.Provider value={toastSpy}>
            <FailingHookProbe />
          </ToastContext.Provider>
        </I18nProvider>
      );
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(stateRef.current?.hostInfoOfflineMessage).toBeNull();
    expect(toastSpy.error).toHaveBeenCalledWith(
      expect.stringContaining("internal failure"),
      expect.objectContaining({ id: "node-detail-load" })
    );
    expect(toastSpy.error).toHaveBeenCalledWith(
      expect.stringContaining("internal failure"),
      expect.objectContaining({ id: "node-detail-hostinfo" })
    );
    expect(toastSpy.warning).toHaveBeenCalledWith(
      expect.stringContaining("internal failure"),
      expect.objectContaining({ id: "node-detail-charts" })
    );

    act(() => {
      root.unmount();
    });
  });

  it("fetches detail, hostinfo, and 1h timeseries exactly once on live mount without infinite loops or range reset", async () => {
    const resolveUrl = (input: RequestInfo | URL): string =>
      typeof input === "string" ? input : input instanceof URL ? input.href : input.url;

    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = resolveUrl(input);
      if (url.endsWith("/api/v1/nodes/1/detail")) {
        return Promise.resolve(
          new Response(JSON.stringify(SAMPLE_DETAIL_CAPABLE), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      if (url.endsWith("/api/v1/nodes/1/hostinfo")) {
        return Promise.resolve(
          new Response(JSON.stringify(SAMPLE_HOSTINFO), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      if (url.includes("/api/v1/metrics/timeseries")) {
        const rangeMatch = /range=([^&]+)/.exec(url);
        const range = rangeMatch ? rangeMatch[1] : "1h";
        return Promise.resolve(
          new Response(JSON.stringify({ ...SAMPLE_TIMESERIES, range }), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      return Promise.resolve(new Response("{}", { status: 404 }));
    });
    const api = new WaygateApiClient({ fetchImpl: fetchMock });

    const docStub = {
      nodeType: 9,
      documentElement: { lang: "en" },
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
      createElement: (tag: string) => ({
        nodeType: 1,
        tagName: tag.toUpperCase(),
        nodeName: tag.toUpperCase(),
        namespaceURI: "http://www.w3.org/1999/xhtml",
        firstChild: null,
        childNodes: [] as unknown[],
        addEventListener: () => undefined,
        removeEventListener: () => undefined,
        appendChild: () => undefined,
        insertBefore: () => undefined,
        removeChild: () => undefined
      })
    };
    vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
    vi.stubGlobal("window", {
      HTMLIFrameElement: class {},
      localStorage: { getItem: () => null, setItem: () => undefined }
    });
    vi.stubGlobal("document", docStub);

    const container = {
      ...docStub.createElement("div"),
      ownerDocument: docStub
    } as unknown as HTMLElement;

    const stateRef: { current: ReturnType<typeof useNodeDetailData> | null } = {
      current: null
    };
    function HookProbe({ node }: { node: NodeDTO }) {
      stateRef.current = useNodeDetailData({ api, node });
      return null;
    }

    const root = createRoot(container);
    await act(async () => {
      root.render(
        <I18nProvider initialLang="en">
          <HookProbe node={SAMPLE_NODE} />
        </I18nProvider>
      );
      await Promise.resolve();
      await Promise.resolve();
    });

    const initialUrls = fetchMock.mock.calls.map(([u]) => resolveUrl(u));
    expect(initialUrls.filter((u) => u.endsWith("/api/v1/nodes/1/detail"))).toHaveLength(1);
    expect(initialUrls.filter((u) => u.endsWith("/api/v1/nodes/1/hostinfo"))).toHaveLength(1);
    expect(
      initialUrls.filter(
        (u) => u.includes("/api/v1/metrics/timeseries") && u.includes("range=1h")
      )
    ).toHaveLength(1);
    expect(stateRef.current?.detail?.node.id).toBe(1);
    expect(stateRef.current?.hostInfo?.hostname).toBe("edge-eu-1.example.com");
    expect(stateRef.current?.timeseries?.range).toBe("1h");
    expect(stateRef.current?.detailLoading).toBe(false);
    expect(stateRef.current?.hostInfoLoading).toBe(false);
    expect(stateRef.current?.chartsLoading).toBe(false);

    // Selecting 6h must fetch only 6h timeseries without resetting to 1h or re-fetching detail/hostinfo
    await act(async () => {
      stateRef.current?.setRange("6h");
      await stateRef.current?.fetchTimeseries(1, "6h");
      await Promise.resolve();
    });

    const afterRangeUrls = fetchMock.mock.calls.map(([u]) => resolveUrl(u));
    expect(afterRangeUrls.filter((u) => u.endsWith("/api/v1/nodes/1/detail"))).toHaveLength(1);
    expect(afterRangeUrls.filter((u) => u.endsWith("/api/v1/nodes/1/hostinfo"))).toHaveLength(
      1
    );
    expect(
      afterRangeUrls.filter(
        (u) => u.includes("/api/v1/metrics/timeseries") && u.includes("range=1h")
      )
    ).toHaveLength(1);
    expect(
      afterRangeUrls.filter(
        (u) => u.includes("/api/v1/metrics/timeseries") && u.includes("range=6h")
      )
    ).toHaveLength(1);
    expect(stateRef.current?.range).toBe("6h");
    expect(stateRef.current?.timeseries?.range).toBe("6h");

    act(() => {
      root.unmount();
    });
  });

  it("renders de-cluttered Nodes table with CPU/RAM meters, overflow menu, filters, and Right Slide-Over Inspector Drawer", () => {
    const degradedNode: NodeDTO = {
      ...SAMPLE_NODE,
      id: 2,
      name: "relay-degraded",
      last_error: "dial tcp 10.250.0.3:9223: timeout"
    };
    const disabledNode: NodeDTO = {
      ...SAMPLE_NODE,
      id: 3,
      name: "exit-disabled",
      enabled: false,
      wg_ip: ""
    };
    const metricOnline: NodeSummaryMetric = {
      node_id: 1,
      name: "edge-eu-1",
      enabled: true,
      xray_up: true,
      active_users: 7,
      cpu_pct: 28.4,
      mem_used_bytes: 1536 * 1024 * 1024,
      mem_total_bytes: 4096 * 1024 * 1024,
      net_rx_bps: 204800,
      net_tx_bps: 409600,
      disk_used_pct: 35,
      load1: 0.4,
      last_seen_at: "2026-05-01T12:00:00Z",
      last_xray_version: "25.3.6",
      last_error: ""
    };
    const metricsMap = new Map<number, NodeSummaryMetric>([[1, metricOnline]]);

    expect(resolveNodeHealthState(SAMPLE_NODE, metricOnline)).toBe("online");
    expect(resolveNodeHealthState(degradedNode, null)).toBe("degraded");
    expect(resolveNodeHealthState(disabledNode, null)).toBe("disabled");
    expect(countNodesByStatus([SAMPLE_NODE, degradedNode, disabledNode], metricsMap)).toEqual({
      all: 3,
      online: 1,
      degraded: 1,
      disabled: 1
    });
    expect(
      filterNodesList(
        [SAMPLE_NODE, degradedNode, disabledNode],
        [],
        metricsMap,
        "edge",
        "online"
      ).map((n) => n.id)
    ).toEqual([1]);

    expect(resolveFailClosedStatus(SAMPLE_NODE, SAMPLE_DETAIL_CAPABLE, "en").tone).toBe(
      "healthy"
    );
    expect(resolveFailClosedStatus(degradedNode, null, "en").tone).toBe("danger");

    const html = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <NodesPage
            api={stubApi}
            initialNodes={[SAMPLE_NODE, degradedNode, disabledNode]}
            initialMetrics={[metricOnline]}
            initialDetailNode={SAMPLE_NODE}
            initialDetailData={SAMPLE_DETAIL_CAPABLE}
            initialHostInfo={SAMPLE_HOSTINFO}
            initialDetailTimeseries={SAMPLE_TIMESERIES}
          />
        </ToastProvider>
      </I18nProvider>
    );

    expect(html).toContain('id="wg-nodes-search"');
    expect(html).toContain("Endpoint &amp; IP");
    expect(html).toContain("CPU / RAM");
    expect(html).toContain('aria-haspopup="menu"');
    expect(html).toContain("28%");
    expect(html).toContain("38%");
    expect(html).toContain("wg-drawer-backdrop");
    expect(html).toContain("wg-infra-drawer wg-drawer-panel wg-modal-xl");
    expect(html).toContain("Throughput");
    expect(html).toContain("Network &amp; REALITY Config");
    expect(html).toContain("Fail-closed valid");
  });

  it("renders clean Chains catalog with KPIs, latency-graded arrows, legend, and dedicated full-page Route Builder", () => {
    const sampleGw: GatewayDTO = {
      id: 7,
      name: "nl-socks-gw",
      protocol: "socks",
      summary: { host: "198.51.100.77", port: 1080 },
      last_probe_ok: true,
      last_probe_rtt_ms: 42,
      last_probe_egress_ip: "198.51.100.77",
      last_probe_at: "2026-05-01T12:00:00Z",
      last_probe_error: "",
      created_at: "2026-04-01T00:00:00Z",
      updated_at: "2026-05-01T12:00:00Z"
    };
    const secondNode: NodeDTO = {
      ...SAMPLE_NODE,
      id: 2,
      name: "exit-nl-2",
      public_ipv4: "203.0.113.20",
      wg_ip: ""
    };
    const sampleChain: ChainDTO = {
      id: 10,
      name: "eu-to-nl",
      label: "EU -> NL",
      entry_port: 10443,
      egress_mode: "gateway",
      gateway_id: 7,
      enabled: true,
      hops: [
        {
          id: 1,
          hop_order: 0,
          kind: "node",
          node_id: 1,
          node_name: "edge-eu-1",
          gateway_id: null,
          gateway_name: "",
          transit_family: "ipv4",
          transit_uuid: ""
        },
        {
          id: 2,
          hop_order: 1,
          kind: "node",
          node_id: 2,
          node_name: "exit-nl-2",
          gateway_id: null,
          gateway_name: "",
          transit_family: "ipv4",
          transit_uuid: "11111111-2222-4333-8444-555555555555"
        }
      ],
      created_at: "2026-04-01T00:00:00Z",
      updated_at: "2026-05-01T12:00:00Z"
    };

    const slowProbe: ChainProbeResultDTO = {
      chain_id: 10,
      ok: true,
      hops: [
        {
          hop_order: 1,
          from_kind: "node",
          to_kind: "node",
          from_node_id: 1,
          from_gateway_id: null,
          from_node_name: "edge-eu-1",
          from_gateway_name: null,
          to_node_id: 2,
          to_gateway_id: null,
          to_node_name: "exit-nl-2",
          to_gateway_name: null,
          transit_family: "ipv4",
          target: "203.0.113.20:8444",
          ok: true,
          rtt_ms: 165
        }
      ],
      gateway_probe: {
        ok: true,
        rtt_ms: 35,
        egress_ip: "198.51.100.77",
        error: ""
      }
    };

    // Sub-hash and catalog/list helper verification
    expect(parseChainsSubHash("#chains/new")).toEqual({ mode: "create" });
    expect(parseChainsSubHash("#chains/42/edit")).toEqual({ mode: "edit", chainId: 42 });
    expect(parseChainsSubHash("#chains")).toEqual({ mode: "list" });
    expect(formatChainsSubHash({ mode: "edit", chainId: 42 })).toBe("#chains/42/edit");
    expect(formatChainsSubHash({ mode: "create" })).toBe("#chains/new");

    const kpi = computeChainsKpiSummary([sampleChain], { 10: slowProbe }, 4);
    expect(kpi.totalChains).toBe(1);
    expect(kpi.probedLinksOk).toBe(1);
    expect(kpi.probedLinksDegraded).toBe(1);
    expect(kpi.probedLinksTotal).toBe(2);
    expect(kpi.avgProbeRttMs).toBe(100);
    expect(kpi.boundSubscriptionsCount).toBe(4);
    expect(countChainsByStatus([sampleChain], { 10: slowProbe })).toEqual({
      all: 1,
      enabled: 1,
      disabled: 0,
      issues: 1
    });
    expect(
      filterChainsList([sampleChain], [sampleGw], { 10: slowProbe }, "exit-nl", "issues")
    ).toHaveLength(1);
    expect(filterCatalogNodes([SAMPLE_NODE, secondNode], "", "wg0").map((n) => n.id)).toEqual([
      1
    ]);
    expect(filterCatalogGateways([sampleGw], "socks", "online").map((g) => g.id)).toEqual([7]);

    // 1. Catalog list mode MUST NOT render Route Builder inline
    const listHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <ChainsPage
            api={stubApi}
            initialChains={[sampleChain]}
            initialNodes={[SAMPLE_NODE, secondNode]}
            initialGateways={[sampleGw]}
            initialProbeResult={slowProbe}
          />
        </ToastProvider>
      </I18nProvider>
    );
    expect(listHtml).toContain("Total Chains");
    expect(listHtml).toContain("Link Health");
    expect(listHtml).toContain("Avg Probe RTT");
    expect(listHtml).toContain('id="wg-chains-probe-all"');
    expect(listHtml).toContain("wg-route-edge is-degraded");
    expect(listHtml).toContain("wg-chain-hop-pill is-node is-degraded");
    expect(listHtml).toContain("Working link (&lt;120 ms)");
    expect(listHtml).toContain("High latency (&gt;120 ms)");
    expect(listHtml).toContain("Broken / unreachable");
    expect(listHtml).not.toContain("wg-infra-builder");
    expect(listHtml).not.toContain('id="wg-chain-catalog-search"');

    // 2. Dedicated Full-Page Route Builder mode renders full-page workspace WITHOUT Chains catalog table
    const builderHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <ChainsPage
            api={stubApi}
            initialChains={[sampleChain]}
            initialNodes={[SAMPLE_NODE, secondNode]}
            initialGateways={[sampleGw]}
            initialEditingChain={sampleChain}
            initialProbeResult={slowProbe}
          />
        </ToastProvider>
      </I18nProvider>
    );
    expect(builderHtml).toContain("wg-infra-builder");
    expect(builderHtml).toContain("Route Builder");
    expect(builderHtml).toContain("Resource Catalog");
    expect(builderHtml).toContain("Nodes (2)");
    expect(builderHtml).toContain("Gateways (1)");
    expect(builderHtml).toContain("Showing 2 of 2 · Drag or click +");
    expect(builderHtml).toContain("Hop-by-Hop Probe Diagnostics");
    expect(builderHtml).toContain("Exit IP: 198.51.100.77");
    expect(builderHtml).toContain("165 ms");
    expect(builderHtml).toContain("Save &amp; Sync");
    expect(builderHtml).not.toContain('id="wg-chains-probe-all"');
  });

  it("evaluates core badges, sync pills, and core-switch chain compatibility", () => {
    const tEn: TranslateFn = (k, v) => translate("en", k, v);
    const haproxyNode: NodeDTO = {
      ...SAMPLE_NODE,
      id: 2,
      name: "l4-edge-2",
      core_type: "haproxy",
      last_core_version: "3.0.8",
      last_config_hash: "",
      last_error: ""
    };
    expect(formatNodeCoreBadge(SAMPLE_NODE, DEFAULT_CORE_SPECS_FALLBACK)).toEqual({
      coreType: "xray",
      label: "Xray · xhttp",
      isHaproxy: false
    });
    expect(formatNodeCoreBadge(haproxyNode, DEFAULT_CORE_SPECS_FALLBACK)).toEqual({
      coreType: "haproxy",
      label: "HAProxy · L4",
      isHaproxy: true
    });
    expect(resolveNodeSyncStatus(SAMPLE_NODE, tEn)).toEqual({
      state: "synced",
      tone: "healthy",
      label: "Synced"
    });
    expect(resolveNodeSyncStatus(haproxyNode, tEn)).toEqual({
      state: "pending",
      tone: "warn",
      label: "Pending sync"
    });
    expect(resolveNodeSyncStatus({ ...SAMPLE_NODE, last_error: "sync failed" }, tEn)).toEqual({
      state: "error",
      tone: "danger",
      label: "Sync error"
    });

    const activeChain: ChainDTO = {
      id: 50,
      name: "eu-via-edge",
      label: "EU Via Edge",
      entry_port: 0,
      egress_mode: "direct",
      gateway_id: null,
      enabled: true,
      hops: [
        {
          id: 1,
          hop_order: 0,
          kind: "node",
          node_id: 1,
          node_name: "edge-eu-1",
          gateway_id: null,
          gateway_name: "",
          transit_family: "ipv4",
          transit_uuid: ""
        },
        {
          id: 2,
          hop_order: 1,
          kind: "node",
          node_id: 2,
          node_name: "l4-exit-2",
          gateway_id: null,
          gateway_name: "",
          transit_family: "ipv4",
          transit_uuid: "11111111-2222-4333-8444-555555555555"
        }
      ],
      created_at: "2026-04-01T00:00:00Z",
      updated_at: "2026-05-01T12:00:00Z"
    };
    const allNodes = [SAMPLE_NODE, { ...SAMPLE_NODE, id: 2, name: "l4-exit-2" }];

    const okSwitch = checkCoreSwitchCompatibility({
      nodeId: 1,
      currentCoreType: "xray",
      nextCoreType: "haproxy",
      chains: [activeChain],
      nodes: allNodes,
      cores: DEFAULT_CORE_SPECS_FALLBACK,
      lang: "en"
    });
    expect(okSwitch.changed).toBe(true);
    expect(okSwitch.compatible).toBe(true);
    expect(okSwitch.affectedChains).toEqual(["EU Via Edge"]);

    const badSwitch = checkCoreSwitchCompatibility({
      nodeId: 2,
      currentCoreType: "xray",
      nextCoreType: "haproxy",
      chains: [activeChain],
      nodes: allNodes,
      cores: DEFAULT_CORE_SPECS_FALLBACK,
      lang: "en"
    });
    expect(badSwitch.changed).toBe(true);
    expect(badSwitch.compatible).toBe(false);
    expect(badSwitch.conflictingChains).toHaveLength(1);
    expect(badSwitch.conflictingChains[0]?.chainName).toBe("EU Via Edge");
  });

  it("renders NodesPage Multi-Core tabs, Cores & Templates view, and 3-tab NodeDetailModal (EN & RU)", () => {
    const haproxyNode: NodeDTO = {
      ...SAMPLE_NODE,
      id: 2,
      name: "l4-edge-2",
      core_type: "haproxy",
      config_mode: "template",
      last_core_version: "3.0.8",
      last_config_hash: "feedface",
      last_error: ""
    };
    const coreSettings: CoreSettingsDTO = {
      default_fingerprint: "firefox",
      xhttp_path: "/xhttp",
      xhttp_mode: "stream-one",
      x_padding_bytes: "100-1000",
      clash_template: "proxies: []",
      singbox_template: "",
      xray_json_template: ""
    };

    const nodesTabHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <NodesPage
            api={stubApi}
            initialNodes={[SAMPLE_NODE, haproxyNode]}
            initialProviders={[]}
            initialCores={DEFAULT_CORE_SPECS_FALLBACK}
            initialCoreSettings={coreSettings}
            initialPageTab="nodes"
          />
        </ToastProvider>
      </I18nProvider>
    );
    expect(nodesTabHtml).toContain('id="wg-nodes-tab-nodes"');
    expect(nodesTabHtml).toContain('id="wg-nodes-tab-cores"');
    expect(nodesTabHtml).toContain("Xray · xhttp");
    expect(nodesTabHtml).toContain("HAProxy · L4");
    expect(nodesTabHtml).toContain("Engine / Config");
    expect(nodesTabHtml).toContain('data-testid="wg-node-sync-status-1"');

    const coresTabHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <NodesPage
            api={stubApi}
            initialNodes={[SAMPLE_NODE, haproxyNode]}
            initialProviders={[]}
            initialCores={DEFAULT_CORE_SPECS_FALLBACK}
            initialCoreSettings={coreSettings}
            initialPageTab="cores"
          />
        </ToastProvider>
      </I18nProvider>
    );
    expect(coresTabHtml).toContain('data-testid="wg-cores-templates-section"');
    expect(coresTabHtml).toContain("Cluster Core Drivers");
    expect(coresTabHtml).toContain('id="wg-cores-jump-node-2"');
    expect(coresTabHtml).toContain('id="wg-cores-goto-defaults"');
    expect(coresTabHtml).toContain('id="wg-cores-goto-templates"');
    expect(coresTabHtml).toContain("Custom template active");

    const ruSettingsDrawerHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <ToastProvider>
          <NodeDetailModal
            api={stubApi}
            node={haproxyNode}
            cores={DEFAULT_CORE_SPECS_FALLBACK}
            chains={[]}
            nodes={[SAMPLE_NODE, haproxyNode]}
            providers={[]}
            initialTab="settings"
            onClose={() => undefined}
            onNodeMutated={() => Promise.resolve()}
            onEditNode={() => undefined}
            initialDetail={null}
            initialHostInfo={null}
            initialTimeseries={null}
          />
        </ToastProvider>
      </I18nProvider>
    );
    expect(ruSettingsDrawerHtml).toContain('id="wg-node-detail-tab-overview"');
    expect(ruSettingsDrawerHtml).toContain('id="wg-node-detail-tab-settings"');
    expect(ruSettingsDrawerHtml).toContain('id="wg-node-detail-tab-core"');
    expect(ruSettingsDrawerHtml).toContain("Обзор и телеметрия");
    expect(ruSettingsDrawerHtml).toContain("Настройки ноды");
    expect(ruSettingsDrawerHtml).toContain("Настройка ядра / прокси");
    expect(ruSettingsDrawerHtml).toContain('id="wg-detail-set-core-type"');
    expect(ruSettingsDrawerHtml).toContain('data-testid="wg-node-detail-core-badge"');

    const coreConfigDrawerHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <NodeDetailModal
            api={stubApi}
            node={haproxyNode}
            cores={DEFAULT_CORE_SPECS_FALLBACK}
            chains={[]}
            nodes={[SAMPLE_NODE, haproxyNode]}
            providers={[]}
            initialTab="core-config"
            onClose={() => undefined}
            onNodeMutated={() => Promise.resolve()}
            onEditNode={() => undefined}
            initialDetail={null}
            initialHostInfo={null}
            initialTimeseries={null}
          />
        </ToastProvider>
      </I18nProvider>
    );
    expect(coreConfigDrawerHtml).toContain('aria-label="Core / Proxy Config"');
  });
});
