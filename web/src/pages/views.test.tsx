import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { WaygateApiClient } from "../api/client";
import type {
  AlertEventDTO,
  AlertRuleDTO,
  AuditLogDTO,
  IPCheckDTO,
  IPRotationDTO,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  NodeDTO,
  ProviderDTO,
  SlotDTO,
  UserDTO,
  UserSubscriptionDTO
} from "../api/types";
import { LoginScreen, SecuritySettingsModal } from "../components/AuthViews";
import { SafeQrImage } from "../components/SafeQrImage";
import { DashboardPage } from "./DashboardPage";
import { IpProvidersPage } from "./IpProvidersPage";
import { NodesAuditPage } from "./NodesAuditPage";
import { UpstreamsPage } from "./UpstreamsPage";
import { UsersPage } from "./UsersPage";

const stubApi = new WaygateApiClient({
  fetchImpl: async () => new Response("{}", { status: 200 })
});

const SAMPLE_NODES: NodeDTO[] = [
  {
    id: 1,
    name: "relay-1",
    role: "relay",
    agent_addr: "10.250.0.2:9223",
    public_ipv4: "198.51.100.10",
    public_ipv6: "2001:db8::10",
    reality_mode: "self_steal",
    reality_sni: "relay.example.com",
    reality_dest: "",
    cover_tls_port: 8445,
    exit_sni_mux: false,
    direct_port: 443,
    transit_port: 8444,
    relay_slot_ports: { "1": 8446 },
    reality_public_key: "pub-key-fixture-1",
    reality_short_id: "01020304",
    host_label_base: "Relay",
    enabled: true,
    last_seen_at: "2026-05-01T12:00:00Z",
    last_xray_version: "25.3.6",
    last_config_hash: "a1b2c3d4e5f600112233",
    last_error: "",
    created_at: "2026-04-01T00:00:00Z",
    updated_at: "2026-05-01T12:00:00Z"
  },
  {
    id: 2,
    name: "exit-1",
    role: "exit",
    agent_addr: "10.250.0.1:9223",
    public_ipv4: "203.0.113.20",
    public_ipv6: "2001:db8::20",
    reality_mode: "external",
    reality_sni: "exit.example.com",
    reality_dest: "example.com:443",
    cover_tls_port: 8445,
    exit_sni_mux: true,
    direct_port: 8443,
    transit_port: 8444,
    relay_slot_ports: {},
    reality_public_key: "pub-key-fixture-2",
    reality_short_id: "aabbccdd",
    host_label_base: "Exit",
    enabled: true,
    last_seen_at: "2026-05-01T12:00:00Z",
    last_xray_version: "25.3.6",
    last_config_hash: "f6e5d4c3b2a199887766",
    last_error: "",
    created_at: "2026-04-01T00:00:00Z",
    updated_at: "2026-05-01T12:00:00Z"
  }
];

describe("Auth views (Login & Security 2FA modal)", () => {
  it("renders LoginScreen with theme toggle and control plane security notes", () => {
    const html = renderToStaticMarkup(
      <LoginScreen
        api={stubApi}
        theme="dark"
        onToggleTheme={() => undefined}
        onAuthenticated={() => undefined}
      />
    );
    expect(html).toContain("waygate");
    expect(html).toContain("Логин администратора");
    expect(html).toContain("Светлая тема");
    expect(html).toContain("X-Waygate-CSRF");
  });

  it("renders SecuritySettingsModal for both disabled and enabled 2FA states", () => {
    const disabledHtml = renderToStaticMarkup(
      <SecuritySettingsModal
        open={true}
        admin={{ id: 1, username: "operator", totp_enabled: false }}
        api={stubApi}
        onClose={() => undefined}
        onAdminUpdated={() => undefined}
      />
    );
    expect(disabledHtml).toContain("2FA отключена");
    expect(disabledHtml).toContain("Настроить TOTP 2FA");

    const enabledHtml = renderToStaticMarkup(
      <SecuritySettingsModal
        open={true}
        admin={{ id: 1, username: "operator", totp_enabled: true }}
        api={stubApi}
        onClose={() => undefined}
        onAdminUpdated={() => undefined}
      />
    );
    expect(enabledHtml).toContain("2FA включена");
    expect(enabledHtml).toContain("Отключить 2FA");
  });
});

describe("DashboardPage (Metrics, Charts, Alerts)", () => {
  it("renders cluster KPIs, node cards, 4 SVG charts, and alert rules/events", () => {
    const summary: MetricsSummaryDTO = {
      nodes: [
        {
          node_id: 1,
          name: "relay-1",
          role: "relay",
          enabled: true,
          xray_up: true,
          active_users: 14,
          cpu_pct: 22.5,
          mem_used_bytes: 512 * 1024 * 1024,
          mem_total_bytes: 2048 * 1024 * 1024,
          net_rx_bps: 4 * 1024 * 1024,
          net_tx_bps: 3 * 1024 * 1024,
          disk_used_pct: 38.2,
          load1: 0.42,
          last_seen_at: "2026-05-01T12:00:00Z",
          last_xray_version: "25.3.6",
          last_error: ""
        },
        {
          node_id: 2,
          name: "exit-1",
          role: "exit",
          enabled: true,
          xray_up: false,
          active_users: 0,
          cpu_pct: 88.1,
          mem_used_bytes: 1800 * 1024 * 1024,
          mem_total_bytes: 2048 * 1024 * 1024,
          net_rx_bps: 1024,
          net_tx_bps: 2048,
          disk_used_pct: 71.0,
          load1: 2.15,
          last_seen_at: "2026-05-01T11:58:00Z",
          last_xray_version: "25.3.6",
          last_error: "agent timeout"
        }
      ],
      active_alerts_count: 1,
      total_users: 25,
      active_users: 19
    };

    const timeseries: MetricsTimeseriesDTO = {
      node_id: 1,
      range: "6h",
      points: [
        {
          ts: 1714560000,
          cpu_pct: 18,
          mem_used_bytes: 400 * 1024 * 1024,
          mem_total_bytes: 2048 * 1024 * 1024,
          net_rx_bps: 1_500_000,
          net_tx_bps: 1_200_000,
          disk_used_pct: 37.5,
          load1: 0.35,
          xray_up_ratio: 1,
          active_users: 12
        },
        {
          ts: 1714563600,
          cpu_pct: 25,
          mem_used_bytes: 512 * 1024 * 1024,
          mem_total_bytes: 2048 * 1024 * 1024,
          net_rx_bps: 4_000_000,
          net_tx_bps: 3_000_000,
          disk_used_pct: 38.2,
          load1: 0.42,
          xray_up_ratio: 1,
          active_users: 14
        }
      ]
    };

    const rules: AlertRuleDTO[] = [
      {
        id: 1,
        name: "High CPU",
        metric: "cpu_pct",
        operator: ">=",
        threshold: 85,
        duration_sec: 120,
        severity: "critical",
        enabled: true,
        muted_until: null
      }
    ];
    const events: AlertEventDTO[] = [
      {
        id: 10,
        rule_id: 1,
        rule_name: "High CPU",
        node_id: 2,
        node_name: "exit-1",
        state: "firing",
        severity: "critical",
        value: 88.1,
        message: "CPU above 85%",
        fired_at: "2026-05-01T11:59:00Z",
        resolved_at: null
      }
    ];

    const html = renderToStaticMarkup(
      <DashboardPage
        api={stubApi}
        initialSummary={summary}
        initialTimeseries={timeseries}
        initialRules={rules}
        initialEvents={events}
      />
    );

    expect(html).toContain("relay-1");
    expect(html).toContain("exit-1");
    expect(html).toContain("Xray UP");
    expect(html).toContain("Xray DOWN");
    expect(html).toContain("agent timeout");
    expect(html).toContain("CPU %");
    expect(html).toContain("RAM %");
    expect(html).toContain("Сеть Rx / Tx");
    expect(html).toContain("Диск %");
    expect(html).toContain("<polyline");
    expect(html).toContain("High CPU");
    expect(html).toContain("firing · critical");
    expect(html).toContain("Mute 1ч");
  });
});

describe("UsersPage and SafeQrImage", () => {
  it("renders users table, quick actions, and XSS-safe subscription QR modal", () => {
    const user: UserDTO = {
      id: 1,
      username: "alice",
      vless_uuid: "11111111-2222-4333-8444-555555555555",
      sub_token: "sub-tok-example-1",
      sub_url: "https://sub.example.com/s/sub-tok-example-1",
      status: "active",
      traffic_limit_bytes: 100 * 1024 * 1024 * 1024,
      traffic_used_bytes: 25 * 1024 * 1024 * 1024,
      traffic_reset_strategy: "month",
      last_reset_at: null,
      expire_at: "2026-08-01T00:00:00Z",
      assigned_slot: 1,
      allow_direct: true,
      note: "mobile phone",
      created_at: "2026-04-01T00:00:00Z",
      updated_at: "2026-05-01T00:00:00Z"
    };

    const sub: UserSubscriptionDTO = {
      sub_url: "https://sub.example.com/s/sub-tok-example-1",
      formats: {
        vless: "https://sub.example.com/s/sub-tok-example-1?format=vless",
        singbox: "https://sub.example.com/s/sub-tok-example-1?format=singbox",
        clash: "https://sub.example.com/s/sub-tok-example-1?format=clash",
        html: "https://sub.example.com/s/sub-tok-example-1?format=html"
      },
      qr_svg:
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 29 29"><rect width="100%" height="100%" fill="#ffffff"/><path fill="#000000" d="M4 4h7v1h-7z"/></svg>'
    };

    const html = renderToStaticMarkup(
      <UsersPage
        api={stubApi}
        initialUsers={[user]}
        initialSubscription={{ user, data: sub }}
      />
    );

    expect(html).toContain("alice");
    expect(html).toContain("Slot 1");
    expect(html).toContain("Direct OK");
    expect(html).toContain("+30д");
    expect(html).toContain("Подписка: alice");
    expect(html).toContain("data:image/svg+xml;charset=utf-8,");
    expect(html).toContain("vless");
    expect(html).toContain("singbox");
    expect(html).toContain("clash");
    expect(html).toContain("html");
  });

  it("blocks untrusted script-bearing SVG in SafeQrImage", () => {
    const blocked = renderToStaticMarkup(
      <SafeQrImage qrSvg='<svg><script>alert("xss")</script></svg>' />
    );
    expect(blocked).not.toContain("<script");
    expect(blocked).not.toContain("data:image/svg+xml");
    expect(blocked).toContain("отклонён проверкой безопасности");
  });
});

describe("UpstreamsPage", () => {
  it("renders slots, probe telemetry, apply/rollback/mode buttons, and history", () => {
    const slots: SlotDTO[] = [
      {
        slot: 0,
        mode: "direct",
        active_upstream_id: null,
        transit_uuid: "00000000-0000-4000-8000-000000000000",
        label: "Direct",
        updated_at: "2026-05-01T10:00:00Z",
        upstreams: [],
        history: []
      },
      {
        slot: 1,
        mode: "upstream",
        active_upstream_id: 42,
        transit_uuid: "11111111-1111-4111-8111-111111111111",
        label: "EU Partner",
        updated_at: "2026-05-01T11:00:00Z",
        upstreams: [
          {
            id: 42,
            slot: 1,
            name: "NL VLESS",
            protocol: "vless",
            summary: {
              protocol: "vless",
              host: "upstream.example.com",
              port: 443,
              transport: "tcp",
              security: "reality"
            },
            last_probe_ok: true,
            last_probe_rtt_ms: 41,
            last_probe_egress_ip: "192.0.2.99",
            last_probe_at: "2026-05-01T10:55:00Z",
            last_probe_error: "",
            created_at: "2026-05-01T09:00:00Z"
          }
        ],
        history: [
          {
            id: 7,
            slot: 1,
            upstream_id: 42,
            mode: "upstream",
            applied_by: "admin",
            applied_at: "2026-05-01T11:00:00Z"
          }
        ]
      }
    ];

    const html = renderToStaticMarkup(
      <UpstreamsPage api={stubApi} initialSlots={slots} />
    );
    expect(html).toContain("Slot 0 (Direct)");
    expect(html).toContain("Slot 1");
    expect(html).toContain("NL VLESS");
    expect(html).toContain("upstream.example.com:443");
    expect(html).toContain("192.0.2.99");
    expect(html).toContain("41 ms");
    expect(html).toContain("Проверить (Probe)");
    expect(html).toContain("Применить");
    expect(html).toContain("Откатить");
    expect(html).toContain("Blackhole");
  });
});

describe("NodesAuditPage", () => {
  it("renders nodes table with sync/restart actions and audit log entries", () => {
    const audit: AuditLogDTO[] = [
      {
        id: 100,
        actor: "admin",
        action: "node.sync",
        target_kind: "node",
        target_id: "1",
        meta: { config_hash: "a1b2c3d4" },
        created_at: "2026-05-01T12:00:00Z"
      }
    ];

    const html = renderToStaticMarkup(
      <NodesAuditPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialAudit={audit}
      />
    );
    expect(html).toContain("relay-1");
    expect(html).toContain("exit-1");
    expect(html).toContain("10.250.0.2:9223");
    expect(html).toContain("198.51.100.10");
    expect(html).toContain("2001:db8::10");
    expect(html).toContain("self_steal");
    expect(html).toContain("external");
    expect(html).toContain("Синхронизировать");
    expect(html).toContain("Перезапустить Xray");
    expect(html).toContain("node.sync");

    const externalEditHtml = renderToStaticMarkup(
      <NodesAuditPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialAudit={audit}
        initialEditingNode={SAMPLE_NODES[1]}
      />
    );
    expect(externalEditHtml).toContain("wg-node-dest");
    expect(externalEditHtml).toContain("wg-node-label");
    expect(externalEditHtml).toContain('value="Exit"');
  });
});

describe("IpProvidersPage (IP Health, Providers, Rotation Wizard)", () => {
  const checks: IPCheckDTO[] = [
    {
      id: 1,
      node_id: 1,
      node_name: "relay-1",
      ip: "198.51.100.10",
      family: "ipv4",
      port: 443,
      ok: true,
      rtt_ms: 19,
      detail: "tls ok",
      checked_at: "2026-05-01T12:00:00Z"
    }
  ];
  const providers: ProviderDTO[] = [
    {
      id: 1,
      name: "cf-dns",
      kind: "cloudflare",
      configured_keys: ["api_token", "zone_id"],
      created_at: "2026-04-01T00:00:00Z",
      updated_at: "2026-04-01T00:00:00Z"
    }
  ];

  const baseRotation: IPRotationDTO = {
    id: 9,
    node_id: 1,
    node_name: "relay-1",
    provider_id: 1,
    state: "planned",
    old_ipv4: "198.51.100.10",
    new_ipv4: "203.0.113.55",
    old_ipv6: "2001:db8::10",
    new_ipv6: "2001:db8::55",
    plan: { steps: ["gate", "cutover", "verify"] },
    rollback: { restore_ipv4: "198.51.100.10" },
    error: "",
    created_at: "2026-05-01T12:00:00Z",
    updated_at: "2026-05-01T12:01:00Z"
  };

  it("renders IP health, providers configured_keys, and Rotation Wizard across active/failed/completed states", () => {
    const plannedHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={providers}
        initialRotations={[baseRotation]}
      />
    );
    expect(plannedHtml).toContain("Проверить сейчас");
    expect(plannedHtml).toContain("198.51.100.10");
    expect(plannedHtml).toContain("cf-dns");
    expect(plannedHtml).toContain("api_token");
    expect(plannedHtml).toContain("zone_id");
    expect(plannedHtml).toContain("Gate pre-check");
    expect(plannedHtml).toContain("Откатить (Rollback)");
    expect(plannedHtml).toContain("restore_ipv4");

    const gatedHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={providers}
        initialRotations={[{ ...baseRotation, state: "gated" }]}
      />
    );
    expect(gatedHtml).toContain("Cutover");
    expect(gatedHtml).toContain("Откатить (Rollback)");

    const verifyingHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={providers}
        initialRotations={[{ ...baseRotation, state: "verifying" }]}
      />
    );
    expect(verifyingHtml).toContain("Verify");
    expect(verifyingHtml).toContain("Откатить (Rollback)");

    const failedHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={providers}
        initialRotations={[
          { ...baseRotation, state: "failed", error: "pre-check probe failed" }
        ]}
      />
    );
    expect(failedHtml).toContain("pre-check probe failed");
    expect(failedHtml).toContain("Откатить (Rollback)");

    const completedHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={providers}
        initialRotations={[{ ...baseRotation, state: "completed" }]}
      />
    );
    expect(completedHtml).toContain("completed");
    expect(completedHtml).not.toContain("Откатить (Rollback)");
  });
});
