import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { WaygateApiClient } from "../api/client";
import type {
  AlertEventDTO,
  AlertMuteDTO,
  AlertRuleDTO,
  AuditLogDTO,
  ChainDTO,
  ChainProbeResultDTO,
  GatewayDTO,
  IPCheckDTO,
  IPRotationDTO,
  IPRotationState,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  NodeDTO,
  ProviderDTO,
  ProviderDescriptorDTO,
  SecurityWebhookStatusDTO,
  SessionInfoDTO,
  SubscriptionDTO,
  UserDTO,
  UserSubscriptionDTO
} from "../api/types";
import {
  buildChangePasswordPayload,
  disableTotpAndRefreshSessions,
  enableTotpAndRefreshSessions,
  revokeOtherSessionsAndRefresh,
  revokeSessionAndRefresh,
  submitChangePassword
} from "../components/authHelpers";
import { LoginScreen, SecuritySettingsPanel } from "../components/AuthViews";
import { DropdownMenu } from "../components/DropdownMenu";
import { SafeQrImage } from "../components/SafeQrImage";
import { I18nProvider, translate, type TranslateFn } from "../i18n";
import { en } from "../i18n/en";
import { ru } from "../i18n/ru";
import {
  ALERT_METRIC_LABELS,
  buildAlertRulePayload,
  buildCreateAlertMutePayload,
  buildSecurityWebhookCurlSnippet,
  emptyMuteForm,
  emptyRuleForm,
  findMatchingMutesForEvent,
  isAlertEventMuted,
  isRuleMuted,
  METRIC_OPTIONS,
  ruleToFormState
} from "./alertsHelpers";
import { AlertsPage } from "./AlertsPage";
import { AlertMuteModal, AlertRuleModal } from "./AlertsSections";
import {
  aggregateClusterTimeseries,
  computeClusterLoadSummary,
  fetchClusterTimeseries,
  refreshMonitoringWithSeries,
  resolveRefreshedTimeseries
} from "./dashboardHelpers";
import {
  buildChainCreatePayload,
  buildChainPatchPayload,
  chainToFormState,
  createGatewayHopItem,
  createNodeHopItem,
  emptyChainForm,
  isDropInvalidForIndex,
  isWg0ForbiddenAt,
  MAX_CHAIN_HOPS,
  missingSenderIpv6NodeName,
  missingTransitIpField,
  tryAddPaletteBlock,
  tryMoveHop,
  tryRemoveHop,
  tryUpdateHop,
  validateChainForm
} from "./chainsHelpers";
import { ChainsPage } from "./ChainsPage";
import { ChainFormModal } from "./ChainsSections";
import { DashboardPage } from "./DashboardPage";
import {
  buildGatewayCreatePayload,
  buildGatewayPatchPayload,
  emptyGatewayForm,
  gatewayToFormState
} from "./gatewaysHelpers";
import { GatewaysPage } from "./GatewaysPage";
import { GatewayFormModal } from "./GatewaysSections";
import {
  BUILTIN_PROVIDER_CATALOG,
  buildLatestByNodeFamily,
  buildProviderCreatePayload,
  buildRotationPlanPayload,
  canCutoverRotation,
  canGateRotation,
  canRollbackRotation,
  canVerifyRotation,
  fetchIpChecksHistory,
  fetchIpProvidersBundle,
  fetchLatestIpChecksForNodes,
  IP_CHECKS_HISTORY_LIMIT,
  IP_CHECKS_LATEST_GLOBAL_LIMIT,
  isCloudIpAllocator,
  parseFilterNodeId,
  PROVIDER_FIELDS
} from "./ipProvidersHelpers";
import { IpProvidersPage } from "./IpProvidersPage";
import { ProviderModal } from "./IpProvidersSections";
import { MonitoringPage } from "./MonitoringPage";
import {
  applyRealityKeypairToForm,
  buildNodePayload,
  createNodeModalController,
  downloadAndSaveBackup,
  emptyNodeForm,
  generateAndApplyRealityKeypair,
  nodeToFormState,
  parseOptionalNodePort,
  sendTelegramTestNotification,
  triggerBlobDownload,
  type NodeFormState
} from "./nodesAuditHelpers";
import { NodesPage } from "./NodesPage";
import {
  buildCreateUserPayload,
  buildPatchUserPayload,
  buildSubscriptionCreatePayload,
  buildSubscriptionPatchPayload,
  emptySubscriptionForm,
  emptyUserAccountForm,
  filterUsersAndSubscriptions,
  subscriptionToFormState,
  userAccountToFormState
} from "./usersHelpers";
import {
  SubscriptionFormModal,
  SubscriptionLinksModal,
  UserAccountModal
} from "./UsersModals";
import { UsersPage } from "./UsersPage";

function requestInputToUrl(input: RequestInfo | URL): string {
  if (typeof input === "string") {
    return input;
  }
  if (input instanceof URL) {
    return input.toString();
  }
  return input.url;
}

const stubApi = new WaygateApiClient({
  fetchImpl: () => Promise.resolve(new Response("{}", { status: 200 }))
});

const SAMPLE_NODES: NodeDTO[] = [
  {
    id: 1,
    name: "relay-1",
    agent_addr: "10.250.0.2:9223",
    public_ipv4: "198.51.100.10",
    public_ipv6: "2001:db8::10",
    public_domain: "relay.example.com",
    publish_ipv6: false,
    wg_ip: "",
    reality_mode: "self_steal",
    reality_sni: "relay.example.com",
    reality_dest: "",
    cover_tls_port: 8445,
    exit_sni_mux: false,
    behind_sni_mux: false,
    direct_port: 443,
    transit_port: 8444,
    reality_public_key: "pub-key-fixture-1",
    reality_short_id: "01020304",
    host_label_base: "Relay",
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
  },
  {
    id: 2,
    name: "exit-1",
    agent_addr: "10.250.0.1:9223",
    public_ipv4: "203.0.113.20",
    public_ipv6: "2001:db8::20",
    public_domain: "",
    publish_ipv6: false,
    wg_ip: "",
    reality_mode: "external",
    reality_sni: "exit.example.com",
    reality_dest: "example.com:443",
    cover_tls_port: 8445,
    exit_sni_mux: true,
    behind_sni_mux: true,
    direct_port: 8443,
    transit_port: 8444,
    reality_public_key: "pub-key-fixture-2",
    reality_short_id: "aabbccdd",
    host_label_base: "Exit",
    client_transport: "xhttp",
    transit_transport: "vision",
    ip_provider_id: null,
    ip_provider_meta: {},
    dns_provider_id: null,
    dns_provider_meta: {},
    enabled: true,
    last_seen_at: "2026-05-01T12:00:00Z",
    last_xray_version: "25.3.6",
    last_config_hash: "f6e5d4c3b2a199887766",
    last_error: "",
    created_at: "2026-04-01T00:00:00Z",
    updated_at: "2026-05-01T12:00:00Z"
  }
];

const SAMPLE_USERS: UserDTO[] = [
  {
    id: 1,
    username: "alice",
    display_name: "Alice Johnson",
    telegram_id: "123456789",
    status: "active",
    note: "VIP member",
    subscriptions_count: 2,
    active_subscriptions_count: 1,
    total_traffic_used_bytes: 5 * 1024 * 1024 * 1024,
    total_traffic_limit_bytes: 50 * 1024 * 1024 * 1024,
    created_at: "2026-04-01T00:00:00Z",
    updated_at: "2026-05-01T00:00:00Z"
  }
];

const SAMPLE_SUBSCRIPTIONS: SubscriptionDTO[] = [
  {
    id: 7,
    user_id: 1,
    username: "alice",
    user_display_name: "Alice Johnson",
    user_status: "active",
    name: "iphone",
    xray_email: "alice-iphone@example.com",
    vless_uuid: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee",
    sub_token: "token-7",
    sub_url: "https://sub.example.com/edge-sub/token-7",
    status: "active",
    traffic_limit_bytes: 50 * 1024 * 1024 * 1024,
    traffic_used_bytes: 5 * 1024 * 1024 * 1024,
    traffic_reset_strategy: "month",
    last_reset_at: null,
    expire_at: "2026-06-01T00:00:00Z",
    chain_ids: [],
    chains: [],
    note: "Primary phone",
    created_at: "2026-04-01T00:00:00Z",
    updated_at: "2026-05-01T00:00:00Z"
  }
];

describe("Auth views (Login & Security 2FA panel)", () => {
  it("renders focused LoginScreen with EN/RU toggle, theme toggle, TOTP step, and zero technical jargon", () => {
    const html = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <LoginScreen
          api={stubApi}
          theme="dark"
          onToggleTheme={() => undefined}
          onAuthenticated={() => undefined}
        />
      </I18nProvider>
    );
    expect(html).toContain("Waygate");
    expect(html).toContain("Username");
    expect(html).toContain("Light");
    expect(html).toContain(">EN<");
    expect(html).toContain(">RU<");
    expect(html).not.toContain("Embedded TypeScript SPA");
    expect(html).not.toContain("go:embed");
    expect(html).not.toContain("X-Waygate-CSRF");
    expect(html).not.toContain("Mutual mTLS");

    const ruTotpHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <LoginScreen
          api={stubApi}
          theme="light"
          onToggleTheme={() => undefined}
          onAuthenticated={() => undefined}
          initialChallengeToken="challenge-fixture"
        />
      </I18nProvider>
    );
    expect(ruTotpHtml).toContain('placeholder="123456 или XXXX-XXXX-XXXX-XXXX"');
    expect(ruTotpHtml).toContain("Тёмная");
  });

  it("renders SecuritySettingsPanel for both disabled and enabled 2FA states", () => {
    const disabledHtml = renderToStaticMarkup(
      <SecuritySettingsPanel
        admin={{ id: 1, username: "operator", totp_enabled: false }}
        api={stubApi}
        onAdminUpdated={() => undefined}
      />
    );
    expect(disabledHtml).toContain("2FA Disabled");
    expect(disabledHtml).toContain("Set Up TOTP 2FA");

    const enabledHtml = renderToStaticMarkup(
      <SecuritySettingsPanel
        admin={{ id: 1, username: "operator", totp_enabled: true }}
        api={stubApi}
        onAdminUpdated={() => undefined}
      />
    );
    expect(enabledHtml).toContain("2FA Enabled");
    expect(enabledHtml).toContain("Disable 2FA");
  });

  it("renders SafeQrImage safely during TOTP setup when qr_svg is provided and blocks unsafe SVG", () => {
    const validQrSvg =
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 29 29"><rect width="100%" height="100%" fill="#ffffff"/><path fill="#000000" d="M2 2h5v5h-5z"/></svg>';

    const withQrHtml = renderToStaticMarkup(
      <SecuritySettingsPanel
        admin={{ id: 1, username: "operator", totp_enabled: false }}
        api={stubApi}
        onAdminUpdated={() => undefined}
        initialSetupData={{
          secret: "AAAA2222BBBB3333",
          otpauth_uri:
            "otpauth://totp/waygate:operator?secret=AAAA2222BBBB3333&issuer=waygate",
          qr_svg: validQrSvg
        }}
      />
    );
    expect(withQrHtml).toContain("AAAA2222BBBB3333");
    expect(withQrHtml).toContain("data:image/svg+xml;charset=utf-8,");

    const maliciousQrHtml = renderToStaticMarkup(
      <SecuritySettingsPanel
        admin={{ id: 1, username: "operator", totp_enabled: false }}
        api={stubApi}
        onAdminUpdated={() => undefined}
        initialSetupData={{
          secret: "AAAA2222BBBB3333",
          otpauth_uri:
            "otpauth://totp/waygate:operator?secret=AAAA2222BBBB3333&issuer=waygate",
          qr_svg: '<svg><script>alert("xss")</script></svg>'
        }}
      />
    );
    expect(maliciousQrHtml).not.toContain("<script");
    expect(maliciousQrHtml).not.toContain("data:image/svg+xml");
    expect(maliciousQrHtml).toContain("failed safety validation");

    const withoutQrHtml = renderToStaticMarkup(
      <SecuritySettingsPanel
        admin={{ id: 1, username: "operator", totp_enabled: false }}
        api={stubApi}
        onAdminUpdated={() => undefined}
        initialSetupData={{
          secret: "AAAA2222BBBB3333",
          otpauth_uri: "otpauth://totp/waygate:operator?secret=AAAA2222BBBB3333&issuer=waygate"
        }}
      />
    );
    expect(withoutQrHtml).toContain("AAAA2222BBBB3333");
    expect(withoutQrHtml).not.toContain('alt="TOTP QR"');
    expect(withoutQrHtml).not.toContain("wg-qr-box");
    expect(withoutQrHtml).not.toContain("failed safety validation");
  });

  it("validates password change payload and refreshes active sessions", async () => {
    const sessions: SessionInfoDTO[] = [
      {
        id: 1,
        current: true,
        user_agent: "Mozilla/5.0",
        created_at: "2026-05-01T10:00:00Z",
        last_seen_at: "2026-05-01T12:00:00Z",
        expires_at: "2026-05-02T10:00:00Z"
      },
      {
        id: 2,
        current: false,
        user_agent: "curl/8.7.1",
        created_at: "2026-05-01T08:00:00Z",
        last_seen_at: "2026-05-01T09:00:00Z",
        expires_at: "2026-05-02T08:00:00Z"
      }
    ];

    const htmlWithTotp = renderToStaticMarkup(
      <SecuritySettingsPanel
        admin={{ id: 1, username: "operator", totp_enabled: true }}
        api={stubApi}
        onAdminUpdated={() => undefined}
        initialSessions={sessions}
      />
    );
    expect(htmlWithTotp).toContain("Change Password");
    expect(htmlWithTotp).toContain('id="wg-pwd-totp"');
    expect(htmlWithTotp).toContain("Active Sessions");
    expect(htmlWithTotp).toContain("curl/8.7.1");
    expect(htmlWithTotp).toContain("Revoke Other Sessions");

    expect(
      buildChangePasswordPayload({
        currentPassword: "old-password",
        newPassword: "new-password-123",
        confirmPassword: "mismatch",
        totpEnabled: false,
        totpCode: ""
      }).payload
    ).toBeNull();

    expect(
      buildChangePasswordPayload({
        currentPassword: "old-password",
        newPassword: "new-password-123",
        confirmPassword: "new-password-123",
        totpEnabled: true,
        totpCode: "123456"
      }).payload
    ).toEqual({
      current_password: "old-password",
      new_password: "new-password-123",
      totp_code: "123456"
    });

    const mockApi = new WaygateApiClient({
      fetchImpl: (input, init) => {
        const url = requestInputToUrl(input);
        const method = (init?.method ?? "GET").toUpperCase();
        if (url === "/api/v1/auth/change-password" && method === "POST") {
          return Promise.resolve(
            new Response(JSON.stringify({ ok: true, csrf_token: "rotated" }), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        if (url === "/api/v1/auth/sessions/2" && method === "DELETE") {
          return Promise.resolve(
            new Response(JSON.stringify({ ok: true }), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        if (url === "/api/v1/auth/sessions/revoke-others" && method === "POST") {
          return Promise.resolve(
            new Response(JSON.stringify({ revoked: 1 }), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        return Promise.resolve(
          new Response(JSON.stringify({ items: [sessions[0]] }), {
            status: 200,
            headers: { "content-type": "application/json" }
          })
        );
      }
    });

    expect(
      await submitChangePassword(mockApi, {
        currentPassword: "old-password",
        newPassword: "new-password-123",
        confirmPassword: "new-password-123",
        totpEnabled: true,
        totpCode: "123456"
      })
    ).toEqual({ ok: true, error: null });
    expect(await revokeSessionAndRefresh(mockApi, 2)).toHaveLength(1);
    expect(await revokeOtherSessionsAndRefresh(mockApi)).toEqual({
      revoked: 1,
      sessions: [sessions[0]]
    });

    let sessionsOnServer: SessionInfoDTO[] = [{ ...sessions[0] }, { ...sessions[1] }];
    let failNextTotp = false;
    const totpApi = new WaygateApiClient({
      fetchImpl: (input, init) => {
        const url = requestInputToUrl(input);
        const method = (init?.method ?? "GET").toUpperCase();
        if (url === "/api/v1/auth/totp/enable" && method === "POST") {
          if (failNextTotp) {
            return Promise.resolve(
              new Response(JSON.stringify({ code: "invalid_totp", error: "bad totp" }), {
                status: 400,
                headers: { "content-type": "application/json" }
              })
            );
          }
          sessionsOnServer = [{ ...sessionsOnServer[0], id: 10, current: true }];
          return Promise.resolve(
            new Response(
              JSON.stringify({
                totp_enabled: true,
                recovery_codes: ["ABCD-1234"],
                csrf_token: "csrf-after-totp-enable"
              }),
              { status: 200, headers: { "content-type": "application/json" } }
            )
          );
        }
        if (url === "/api/v1/auth/totp/disable" && method === "POST") {
          if (failNextTotp) {
            return Promise.resolve(
              new Response(JSON.stringify({ code: "invalid_totp", error: "bad totp" }), {
                status: 400,
                headers: { "content-type": "application/json" }
              })
            );
          }
          sessionsOnServer = [{ ...sessionsOnServer[0], id: 20, current: true }];
          return Promise.resolve(
            new Response(
              JSON.stringify({
                totp_enabled: false,
                csrf_token: "csrf-after-totp-disable"
              }),
              { status: 200, headers: { "content-type": "application/json" } }
            )
          );
        }
        if (url === "/api/v1/auth/sessions" && method === "GET") {
          return Promise.resolve(
            new Response(JSON.stringify({ items: sessionsOnServer }), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        return Promise.resolve(new Response("{}", { status: 404 }));
      }
    });
    totpApi.setCsrfToken("csrf-initial");

    let displayedSessions = [...sessionsOnServer];
    const refreshPromises: Array<Promise<void>> = [];
    const loadSessionsSpy = vi.fn(() => {
      const p = totpApi.listSessions().then((res) => {
        displayedSessions = res.items;
      });
      refreshPromises.push(p);
      return p;
    });

    const enableRes = await enableTotpAndRefreshSessions(totpApi, " 123456 ", loadSessionsSpy);
    await Promise.all(refreshPromises);
    expect(enableRes.totp_enabled).toBe(true);
    expect(totpApi.getCsrfToken()).toBe("csrf-after-totp-enable");
    expect(loadSessionsSpy).toHaveBeenCalledTimes(1);
    expect(displayedSessions).toHaveLength(1);
    expect(displayedSessions[0].id).toBe(10);

    const disableRes = await disableTotpAndRefreshSessions(
      totpApi,
      "pwd",
      " 654321 ",
      loadSessionsSpy
    );
    await Promise.all(refreshPromises);
    expect(disableRes.totp_enabled).toBe(false);
    expect(totpApi.getCsrfToken()).toBe("csrf-after-totp-disable");
    expect(loadSessionsSpy).toHaveBeenCalledTimes(2);
    expect(displayedSessions).toHaveLength(1);
    expect(displayedSessions[0].id).toBe(20);

    failNextTotp = true;
    await expect(
      enableTotpAndRefreshSessions(totpApi, "000000", loadSessionsSpy)
    ).rejects.toThrow("bad totp");
    await expect(
      disableTotpAndRefreshSessions(totpApi, "pwd", "000000", loadSessionsSpy)
    ).rejects.toThrow("bad totp");
    expect(loadSessionsSpy).toHaveBeenCalledTimes(2);
  });
});

describe("DashboardPage (Executive Overview) & MonitoringPage", () => {
  const summary: MetricsSummaryDTO = {
    nodes: [
      {
        node_id: 1,
        name: "relay-1",
        enabled: true,
        xray_up: true,
        active_users: 12,
        cpu_pct: 24.5,
        mem_used_bytes: 128 * 1024 * 1024,
        mem_total_bytes: 1024 * 1024 * 1024,
        net_rx_bps: 1024 * 500,
        net_tx_bps: 1024 * 900,
        disk_used_pct: 31.2,
        load1: 0.42,
        last_seen_at: "2026-05-01T12:00:00Z",
        last_xray_version: "25.3.6",
        last_error: ""
      }
    ],
    active_alerts_count: 1,
    total_users: 4,
    active_users: 3,
    total_subscriptions: 6,
    active_subscriptions: 5
  };

  const ts: MetricsTimeseriesDTO = {
    node_id: 1,
    range: "1h",
    points: [
      {
        ts: 1714560000,
        cpu_pct: 22,
        mem_used_bytes: 128 * 1024 * 1024,
        mem_total_bytes: 1024 * 1024 * 1024,
        net_rx_bps: 400000,
        net_tx_bps: 800000,
        disk_used_pct: 31,
        load1: 0.4,
        xray_up_ratio: 1,
        active_users: 12
      }
    ]
  };

  const events: AlertEventDTO[] = [
    {
      id: 1,
      rule_id: 2,
      rule_name: "CPU High",
      node_id: 1,
      node_name: "relay-1",
      source: "rule",
      state: "firing",
      severity: "warning",
      value: 92,
      message: "cpu >= 85",
      meta: {},
      fired_at: "2026-05-01T11:55:00Z",
      resolved_at: null
    }
  ];

  const audit: AuditLogDTO[] = [
    {
      id: 10,
      actor: "admin",
      action: "user.create",
      target_kind: "user",
      target_id: "1",
      meta: { username: "alice" },
      created_at: "2026-05-01T12:00:00Z"
    }
  ];

  it("renders Executive Dashboard with placeholder URL warning banner, interactive KPIs/panels, traffic chart, alerts, audit, and no Quick Actions", () => {
    const htmlWithWarn = renderToStaticMarkup(
      <DashboardPage
        api={stubApi}
        initialSummary={summary}
        initialTimeseries={ts}
        initialEvents={events}
        initialAudit={audit}
        initialGeneralSettings={{
          profile_title: "Waygate",
          profile_update_hours: 12,
          sub_base_url: "https://sub.example.com",
          sub_base_url_placeholder: true,
          sub_prefix: "edge-sub"
        }}
      />
    );
    expect(htmlWithWarn).toContain("Subscription base URL is still set to a placeholder.");
    expect(htmlWithWarn).toContain("Configure in General Settings");
    expect(htmlWithWarn).toContain("Nodes Online");
    expect(htmlWithWarn).toContain("Users &amp; Subscriptions");
    expect(htmlWithWarn).toContain("5 / 6");
    expect(htmlWithWarn).toContain("Live Bandwidth");
    expect(htmlWithWarn).toContain("Active Alerts");
    expect(htmlWithWarn).toContain("Cluster Traffic Summary");
    expect(htmlWithWarn).toContain("Recent Audit Activity");
    expect(htmlWithWarn).toContain("user.create");
    expect(htmlWithWarn).toContain("wg-kpi wg-kpi-interactive");
    expect(htmlWithWarn).toContain("wg-card-compact wg-card-interactive");
    expect(htmlWithWarn).toContain("wg-activity-item wg-activity-btn");
    expect(htmlWithWarn).toContain("Open Nodes");
    expect(htmlWithWarn).toContain("Open Monitoring");
    expect(htmlWithWarn).toContain("Open Alerts");
    expect(htmlWithWarn).not.toContain("Quick Actions");
    expect(htmlWithWarn).not.toContain("/proc");

    // Empty sub_base_url (auto-detect mode) must not trigger false placeholder warning on Dashboard.
    const htmlAutoDetect = renderToStaticMarkup(
      <DashboardPage
        api={stubApi}
        initialSummary={summary}
        initialTimeseries={ts}
        initialEvents={events}
        initialAudit={audit}
        initialGeneralSettings={{
          profile_title: "Waygate",
          profile_update_hours: 12,
          sub_base_url: "",
          sub_base_url_placeholder: true,
          sub_prefix: "edge-sub"
        }}
      />
    );
    expect(htmlAutoDetect).not.toContain(
      "Subscription base URL is still set to a placeholder."
    );
  });

  it("renders MonitoringPage as pure telemetry without alert rules/events management", async () => {
    const html = renderToStaticMarkup(
      <MonitoringPage api={stubApi} initialSummary={summary} initialTimeseries={ts} />
    );
    expect(html).toContain("Cluster System Load");
    expect(html).toContain("Performance Telemetry");
    expect(html).toContain("CPU Usage %");
    expect(html).toContain("Memory Usage %");
    expect(html).toContain("Network Rx / Tx");
    expect(html).toContain("Disk Usage %");
    expect(html).not.toContain("Alert Events");
    expect(html).not.toContain("Alert Rules");
    expect(html).not.toContain("Alert History");
    expect(html).not.toContain("<select");

    const ruDashHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <DashboardPage
          api={stubApi}
          initialSummary={summary}
          initialTimeseries={ts}
          initialEvents={events}
          initialAudit={audit}
        />
      </I18nProvider>
    );
    expect(ruDashHtml).toContain("Активен · Предупреждение");
    expect(ruDashHtml).toContain("Открыть алерты");
    expect(ruDashHtml).not.toContain(">firing<");

    const ruMonHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <MonitoringPage api={stubApi} initialSummary={summary} initialTimeseries={ts} />
      </I18nProvider>
    );
    expect(ruMonHtml).toContain("Телеметрия производительности");
    expect(ruMonHtml).not.toContain("Правила алертов");
    expect(html).not.toContain("/proc");

    const mockApi = new WaygateApiClient({
      fetchImpl: (input) => {
        const url = requestInputToUrl(input);
        if (url === "/api/v1/metrics/summary") {
          return Promise.resolve(
            new Response(JSON.stringify(summary), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        if (url.startsWith("/api/v1/metrics/timeseries")) {
          return Promise.resolve(
            new Response(JSON.stringify(ts), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        return Promise.resolve(
          new Response(JSON.stringify({ items: [] }), {
            status: 200,
            headers: { "content-type": "application/json" }
          })
        );
      }
    });
    const refreshed = await refreshMonitoringWithSeries(mockApi, {
      selectedNodeId: 1,
      range: "1h"
    });
    expect(refreshed.timeseries).toEqual(ts);
    expect(resolveRefreshedTimeseries(ts, 99, { nextNodeId: 2, timeseries: null })).toBeNull();
  });

  it("renders dedicated AlertsPage with active incidents, flexible mutes, built-in/custom rules, webhook events, and helpers", () => {
    const rules: AlertRuleDTO[] = [
      {
        id: 1,
        name: "Node unreachable",
        metric: "node_down",
        operator: ">",
        threshold: 0,
        duration_sec: 60,
        severity: "critical",
        enabled: true,
        is_builtin: true,
        builtin_key: "node_unreachable",
        muted_until: null
      },
      {
        id: 2,
        name: "CPU High",
        metric: "cpu_pct",
        operator: ">=",
        threshold: 85,
        duration_sec: 120,
        severity: "warning",
        enabled: false,
        is_builtin: false,
        builtin_key: null,
        muted_until: null
      }
    ];
    const mutes: AlertMuteDTO[] = [
      {
        id: 7,
        rule_id: 2,
        rule_name: "CPU High",
        node_id: 1,
        node_name: "relay-1",
        mode: "until_resolved",
        muted_until: null,
        reason: "planned maintenance",
        created_by: "admin",
        created_at: "2026-05-01T11:56:00Z"
      }
    ];
    const webhookEvent: AlertEventDTO = {
      id: 99,
      rule_id: null,
      rule_name: "ssh_login",
      node_id: 1,
      node_name: "relay-1",
      source: "webhook",
      state: "firing",
      severity: "warning",
      value: 1,
      message: "SSH login accepted",
      meta: { username: "ops", remote_ip: "198.51.100.42", event_type: "ssh_login" },
      fired_at: "2026-05-01T11:57:00Z",
      resolved_at: null
    };
    const webhookStatus: SecurityWebhookStatusDTO = {
      enabled: true,
      endpoint_path: "/api/v1/alerts/webhook/security",
      auth_header: "Authorization: Bearer <token> or X-Waygate-Webhook-Token",
      rate_limit_per_min: 30,
      max_body_bytes: 16384
    };

    const html = renderToStaticMarkup(
      <AlertsPage
        api={stubApi}
        initialRules={rules}
        initialActiveEvents={events}
        initialHistoryEvents={[...events, webhookEvent]}
        initialMutes={mutes}
        initialWebhookStatus={webhookStatus}
        initialRuleModalOpen={true}
      />
    );
    expect(html).toContain("Active Incidents");
    expect(html).toContain("Active Mutes");
    expect(html).toContain("Alert Rules");
    expect(html).toContain("Alert History");
    expect(html).toContain("Inbound Security Webhook");
    expect(html).toContain("Built-in");
    expect(html).toContain('role="switch"');
    expect(html).toContain('aria-checked="true"');
    expect(html).toContain('aria-checked="false"');
    expect(html).toContain("Until resolved");
    expect(html).toContain("planned maintenance");
    expect(html).toContain("Security Webhook");
    expect(html).toContain("username: ops");
    expect(html).toContain("remote_ip: 198.51.100.42");
    expect(html).toContain("Firing · Warning");
    expect(html).toContain('value="cert_expiry_days"');
    expect(html).toContain('id="wg-rule-name"');
    expect(html).toContain('maxLength="128"');
    expect(html).toContain('id="wg-rule-duration"');
    expect(html).toContain('step="1"');
    expect(html).toContain("30 req/min");
    expect(html).not.toMatch(/https?:\/\//i);

    const muteModalHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <AlertMuteModal
          open={true}
          muteForm={{
            ...emptyMuteForm({ rule_id: 2, targetLabel: "CPU High" }),
            preset: "custom"
          }}
          saving={false}
          onChange={() => undefined}
          onClose={() => undefined}
          onSubmit={() => undefined}
        />
      </I18nProvider>
    );
    expect(muteModalHtml).toContain("Mute Alerts");
    expect(muteModalHtml).toContain("Until resolved");
    expect(muteModalHtml).toContain("Duration (minutes)");
    expect(muteModalHtml).toContain('max="43200"');
    expect(muteModalHtml).toContain('maxLength="256"');

    const ruAlertsHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <AlertsPage
          api={stubApi}
          initialRules={rules}
          initialActiveEvents={events}
          initialHistoryEvents={[...events, webhookEvent]}
          initialMutes={mutes}
          initialWebhookStatus={{ ...webhookStatus, enabled: false }}
        />
      </I18nProvider>
    );
    expect(ruAlertsHtml).toContain("Активные инциденты");
    expect(ruAlertsHtml).toContain("Активные приглушения");
    expect(ruAlertsHtml).toContain("Правила алертов");
    expect(ruAlertsHtml).toContain("Встроенное");
    expect(ruAlertsHtml).toContain("До восстановления");
    expect(ruAlertsHtml).toContain("Отключён");
    expect(ruAlertsHtml).not.toContain("· warning");

    expect(ALERT_METRIC_LABELS.cert_expiry_days).toContain("Certificate");
    expect(METRIC_OPTIONS.some((opt) => opt.value === "cert_expiry_days")).toBe(true);

    const nowMs = Date.parse("2026-06-01T12:00:00Z");
    expect(isRuleMuted({ muted_until: "2026-06-01T11:59:00Z" }, nowMs)).toBe(false);
    expect(isRuleMuted({ muted_until: "2026-06-01T12:05:00Z" }, nowMs)).toBe(true);
    expect(findMatchingMutesForEvent(events[0], mutes, nowMs)).toHaveLength(1);
    expect(isAlertEventMuted(events[0], undefined, mutes, nowMs)).toBe(true);

    expect(
      buildCreateAlertMutePayload({
        ...emptyMuteForm({ rule_id: 2 }),
        preset: "until_resolved"
      })
    ).toEqual({ rule_id: 2, node_id: null, preset: "until_resolved" });
    expect(
      buildCreateAlertMutePayload({
        ...emptyMuteForm({ node_id: 1 }),
        preset: "custom",
        customMode: "duration",
        durationMinutes: "45",
        reason: "maintenance"
      })
    ).toEqual({
      rule_id: null,
      node_id: 1,
      preset: "custom",
      duration_sec: 2700,
      reason: "maintenance"
    });
    expect(
      buildCreateAlertMutePayload(
        {
          ...emptyMuteForm({ rule_id: 2 }),
          preset: "custom",
          customMode: "until",
          until: "2026-06-01T13:00"
        },
        nowMs
      )
    ).toEqual({
      rule_id: 2,
      node_id: null,
      preset: "custom",
      until: "2026-06-01T13:00:00.000Z"
    });
    expect(
      buildCreateAlertMutePayload({
        ...emptyMuteForm({ rule_id: 2 }),
        preset: "custom",
        customMode: "duration",
        durationMinutes: "0"
      })
    ).toBeNull();
    const snippet = buildSecurityWebhookCurlSnippet(webhookStatus);
    expect(snippet).toContain("/api/v1/alerts/webhook/security");
    expect(snippet).not.toMatch(/https?:\/\//i);
  });

  it("preserves rule-wide alert_mutes when editing rules and enforces rule/mute payload validation bounds", () => {
    const nowMs = Date.parse("2026-06-01T12:00:00Z");
    const unmutedRule: AlertRuleDTO = {
      id: 10,
      name: "Custom CPU",
      metric: "cpu_pct",
      operator: ">=",
      threshold: 85,
      duration_sec: 120,
      severity: "warning",
      enabled: true,
      is_builtin: false,
      builtin_key: null,
      muted_until: null
    };

    // 1. Editing a rule with rule.muted_until === null (even if muted via alert_mutes) MUST omit muted_until.
    const editedUnmutedPayload = buildAlertRulePayload(
      ruleToFormState(unmutedRule, nowMs),
      nowMs
    );
    expect(editedUnmutedPayload).not.toBeNull();
    expect(editedUnmutedPayload).toEqual({
      name: "Custom CPU",
      metric: "cpu_pct",
      operator: ">=",
      threshold: 85,
      duration_sec: 120,
      severity: "warning",
      enabled: true
    });
    expect("muted_until" in (editedUnmutedPayload as object)).toBe(false);

    // 2. Editing a rule with an active legacy muted_until emits muted_until: null ONLY when explicitly cleared.
    const legacyMutedRule: AlertRuleDTO = {
      ...unmutedRule,
      muted_until: "2026-06-01T14:00:00Z"
    };
    const legacyForm = ruleToFormState(legacyMutedRule, nowMs);
    expect(legacyForm.muted_until).toBe("2026-06-01T14:00");
    expect(buildAlertRulePayload(legacyForm, nowMs)?.muted_until).toBe(
      "2026-06-01T14:00:00.000Z"
    );

    const clearedForm = { ...legacyForm, muted_until: "" };
    const clearedPayload = buildAlertRulePayload(clearedForm, nowMs);
    expect(clearedPayload).not.toBeNull();
    expect(clearedPayload?.muted_until).toBeNull();

    // 3. Invalid rule form inputs are rejected (return null).
    expect(buildAlertRulePayload({ ...emptyRuleForm(), name: "   " }, nowMs)).toBeNull();
    expect(
      buildAlertRulePayload({ ...emptyRuleForm(), name: "a".repeat(129) }, nowMs)
    ).toBeNull();
    expect(
      buildAlertRulePayload({ ...emptyRuleForm(), name: "bad\u0007rule" }, nowMs)
    ).toBeNull();
    expect(buildAlertRulePayload({ ...emptyRuleForm(), threshold: "" }, nowMs)).toBeNull();
    expect(buildAlertRulePayload({ ...emptyRuleForm(), threshold: "NaN" }, nowMs)).toBeNull();
    expect(
      buildAlertRulePayload({ ...emptyRuleForm(), threshold: "Infinity" }, nowMs)
    ).toBeNull();
    expect(
      buildAlertRulePayload({ ...emptyRuleForm(), duration_sec: "-1" }, nowMs)
    ).toBeNull();
    expect(
      buildAlertRulePayload({ ...emptyRuleForm(), duration_sec: "1.5" }, nowMs)
    ).toBeNull();
    expect(
      buildAlertRulePayload(
        { ...emptyRuleForm(), name: "Valid", muted_until: "not-a-date" },
        nowMs
      )
    ).toBeNull();
    expect(
      buildAlertRulePayload(
        { ...emptyRuleForm(), name: "Valid", muted_until: "2026-06-01T11:00" },
        nowMs
      )
    ).toBeNull();

    // 4. Mute payload bounds: target required, <= 30d (43200m / 2592000s), reason <= 256 without control chars.
    expect(
      buildCreateAlertMutePayload({
        ...emptyMuteForm({ rule_id: null, node_id: null }),
        preset: "1h"
      })
    ).toBeNull();
    expect(
      buildCreateAlertMutePayload({
        ...emptyMuteForm({ rule_id: 2 }),
        preset: "custom",
        customMode: "duration",
        durationMinutes: "43201"
      })
    ).toBeNull();
    expect(
      buildCreateAlertMutePayload({
        ...emptyMuteForm({ rule_id: 2 }),
        preset: "custom",
        customMode: "duration",
        durationMinutes: "43200"
      })
    ).toEqual({
      rule_id: 2,
      node_id: null,
      preset: "custom",
      duration_sec: 2592000
    });
    expect(
      buildCreateAlertMutePayload(
        {
          ...emptyMuteForm({ rule_id: 2 }),
          preset: "custom",
          customMode: "until",
          until: "2026-07-02T12:00"
        },
        nowMs
      )
    ).toBeNull();
    expect(
      buildCreateAlertMutePayload(
        {
          ...emptyMuteForm({ rule_id: 2 }),
          preset: "custom",
          customMode: "until",
          until: "2026-07-01T12:00"
        },
        nowMs
      )
    ).toEqual({
      rule_id: 2,
      node_id: null,
      preset: "custom",
      until: "2026-07-01T12:00:00.000Z"
    });
    expect(
      buildCreateAlertMutePayload({
        ...emptyMuteForm({ rule_id: 2 }),
        preset: "1h",
        reason: "r".repeat(257)
      })
    ).toBeNull();
    expect(
      buildCreateAlertMutePayload({
        ...emptyMuteForm({ rule_id: 2 }),
        preset: "1h",
        reason: "bad\u0000reason"
      })
    ).toBeNull();
    expect(
      buildCreateAlertMutePayload({
        ...emptyMuteForm({ rule_id: 2 }),
        preset: "1h",
        reason: `  ${"r".repeat(256)}  `
      })
    ).toEqual({
      rule_id: 2,
      node_id: null,
      preset: "1h",
      reason: "r".repeat(256)
    });
  });

  it("computes cluster load summary and aggregates multi-node timeseries accurately across edge cases", () => {
    const emptyLoad = computeClusterLoadSummary([]);
    expect(emptyLoad.totalNodes).toBe(0);
    expect(emptyLoad.overallStatus).toBe("offline");
    expect(emptyLoad.clusterMemPct).toBe(0);

    const twoNodeSummary: MetricsSummaryDTO = {
      ...summary,
      nodes: [
        summary.nodes[0],
        {
          node_id: 2,
          name: "exit-1",
          enabled: true,
          xray_up: true,
          active_users: 8,
          cpu_pct: 78.5,
          mem_used_bytes: 512 * 1024 * 1024,
          mem_total_bytes: 1024 * 1024 * 1024,
          net_rx_bps: 1024 * 300,
          net_tx_bps: 1024 * 400,
          disk_used_pct: 64.0,
          load1: 1.55,
          last_seen_at: "2026-05-01T12:00:00Z",
          last_xray_version: "25.3.6",
          last_error: ""
        }
      ]
    };
    const load = computeClusterLoadSummary(twoNodeSummary.nodes);
    expect(load.totalNodes).toBe(2);
    expect(load.onlineNodes).toBe(2);
    expect(load.activeDevices).toBe(20);
    expect(load.avgCpuPct).toBeCloseTo(51.5, 1);
    expect(load.peakCpuPct).toBeCloseTo(78.5, 1);
    expect(load.peakCpuNodeName).toBe("exit-1");
    expect(load.clusterMemPct).toBeCloseTo(31.25, 2);
    expect(load.totalRxBps).toBe(1024 * 800);
    expect(load.totalTxBps).toBe(1024 * 1300);
    expect(load.overallStatus).toBe("elevated");

    // Aggregate timeseries across 2 nodes with slightly skewed timestamps inside the same 60s bucket
    // plus duplicate samples from node 1 to ensure no double-counting.
    const agg = aggregateClusterTimeseries(
      [
        {
          node_id: 1,
          range: "1h",
          points: [
            {
              ts: 1714560005,
              cpu_pct: 20,
              mem_used_bytes: 200,
              mem_total_bytes: 1000,
              net_rx_bps: 100,
              net_tx_bps: 300,
              disk_used_pct: 30,
              load1: 0.2,
              xray_up_ratio: 1,
              active_users: 5
            },
            {
              ts: 1714560025,
              cpu_pct: 40,
              mem_used_bytes: 400,
              mem_total_bytes: 1000,
              net_rx_bps: 200,
              net_tx_bps: 500,
              disk_used_pct: 30,
              load1: 0.3,
              xray_up_ratio: 1,
              active_users: 5
            }
          ]
        },
        {
          node_id: 2,
          range: "1h",
          points: [
            {
              ts: 1714560012,
              cpu_pct: 70,
              mem_used_bytes: 500,
              mem_total_bytes: 1000,
              net_rx_bps: 350,
              net_tx_bps: 600,
              disk_used_pct: 60,
              load1: 1.1,
              xray_up_ratio: 1,
              active_users: 8
            }
          ]
        }
      ],
      "1h"
    );
    expect(agg.points).toHaveLength(1);
    expect(agg.points[0].avg_cpu_pct).toBeCloseTo(50, 5); // avg of node1(30) and node2(70)
    expect(agg.points[0].peak_cpu_pct).toBeCloseTo(70, 5);
    expect(agg.points[0].mem_used_bytes).toBeCloseTo(800, 5); // node1(300) + node2(500)
    expect(agg.points[0].mem_total_bytes).toBeCloseTo(2000, 5);
    expect(agg.points[0].net_rx_bps).toBeCloseTo(500, 5); // node1(150) + node2(350)
    expect(agg.points[0].net_tx_bps).toBeCloseTo(1000, 5); // node1(400) + node2(600)

    const clusterHtml = renderToStaticMarkup(
      <MonitoringPage
        api={stubApi}
        initialSummary={twoNodeSummary}
        initialClusterTimeseries={agg}
      />
    );
    expect(clusterHtml).toContain("Cluster System Load");
    expect(clusterHtml).toContain("Elevated");
    expect(clusterHtml).toContain("All nodes (Cluster aggregate)");
    expect(clusterHtml).toContain("Avg CPU");
    expect(clusterHtml).toContain("Peak CPU");
    expect(clusterHtml).toContain("Total Rx");

    // Disabled node with stale metrics must NOT mark a healthy cluster as high load or inflate live traffic.
    const withDisabledNode = computeClusterLoadSummary([
      {
        ...summary.nodes[0],
        cpu_pct: 18,
        mem_used_bytes: 256 * 1024 * 1024,
        mem_total_bytes: 1024 * 1024 * 1024,
        net_rx_bps: 1000,
        net_tx_bps: 2000,
        active_users: 4
      },
      {
        ...summary.nodes[0],
        node_id: 3,
        name: "spare-disabled",
        enabled: false,
        xray_up: false,
        cpu_pct: 99,
        mem_used_bytes: 900 * 1024 * 1024,
        mem_total_bytes: 1024 * 1024 * 1024,
        net_rx_bps: 999999,
        net_tx_bps: 999999,
        active_users: 50
      }
    ]);
    expect(withDisabledNode.enabledNodes).toBe(1);
    expect(withDisabledNode.disabledNodes).toBe(1);
    expect(withDisabledNode.onlineNodes).toBe(1);
    expect(withDisabledNode.overallStatus).toBe("healthy");
    expect(withDisabledNode.totalRxBps).toBe(1000);
    expect(withDisabledNode.activeDevices).toBe(4);

    // Small overloaded RAM node must raise cluster status to "high" even when a large idle node lowers the total ratio.
    const skewedRamLoad = computeClusterLoadSummary([
      {
        ...summary.nodes[0],
        node_id: 1,
        name: "big-idle",
        cpu_pct: 10,
        mem_used_bytes: 1600 * 1024 * 1024,
        mem_total_bytes: 16000 * 1024 * 1024
      },
      {
        ...summary.nodes[0],
        node_id: 2,
        name: "small-oom",
        cpu_pct: 20,
        mem_used_bytes: 950 * 1024 * 1024,
        mem_total_bytes: 1000 * 1024 * 1024
      }
    ]);
    expect(skewedRamLoad.clusterMemPct).toBeLessThan(20);
    expect(skewedRamLoad.peakMemPct).toBeCloseTo(95, 1);
    expect(skewedRamLoad.peakMemNodeName).toBe("small-oom");
    expect(skewedRamLoad.overallStatus).toBe("high");
  });

  it("reports partial cluster timeseries failure instead of silently swallowing node errors", async () => {
    const partialApi = new WaygateApiClient({
      fetchImpl: (input) => {
        const url = requestInputToUrl(input);
        if (url.includes("node_id=2")) {
          return Promise.resolve(
            new Response(
              JSON.stringify({ code: "internal_error", message: "node 2 failed" }),
              {
                status: 500,
                headers: { "content-type": "application/json" }
              }
            )
          );
        }
        return Promise.resolve(
          new Response(JSON.stringify(ts), {
            status: 200,
            headers: { "content-type": "application/json" }
          })
        );
      }
    });
    const res = await fetchClusterTimeseries(partialApi, [1, 2], "1h");
    expect(res.data.points).toHaveLength(1);
    expect(res.failedCount).toBe(1);
    expect(res.totalCount).toBe(2);
    expect(res.error).toContain("1 of 2");
  });
});

describe("UsersPage (1:N Users & Subscriptions) and DropdownMenu", () => {
  it("renders By User view with expandable nested subscriptions, chains column, and action dropdown", () => {
    const html = renderToStaticMarkup(
      <UsersPage
        api={stubApi}
        initialUsers={SAMPLE_USERS}
        initialSubscriptions={SAMPLE_SUBSCRIPTIONS}
        initialExpandedUserIds={[1]}
      />
    );
    expect(html).toContain("By User");
    expect(html).toContain("All Subscriptions");
    expect(html).toContain("Alice Johnson");
    expect(html).toContain("1 / 2 active");
    expect(html).toContain("iphone");
    expect(html).toContain("None");
    expect(html).toContain("QR / Links");
    expect(html).toContain("Copy URL");
    expect(html).not.toContain("Slot 1");
    expect(html).not.toContain("allow_direct");
    expect(html).not.toContain("Direct Exit");

    const dropdownHtml = renderToStaticMarkup(
      <DropdownMenu
        defaultOpen={true}
        items={[
          { id: "edit", label: "Edit", onSelect: () => undefined },
          {
            id: "del",
            label: "Delete",
            danger: true,
            dividerBefore: true,
            onSelect: () => undefined
          }
        ]}
      />
    );
    expect(dropdownHtml).toContain('role="menu"');
    expect(dropdownHtml).toContain("wg-dropdown-divider");
    expect(dropdownHtml).toContain("is-danger");
  });

  it("renders All Subscriptions view, Create User modal with first subscription toggle, and 5-format QR modal", () => {
    const subData: UserSubscriptionDTO = {
      sub_url: "https://sub.example.com/edge-sub/token-7",
      formats: {
        vless: "https://sub.example.com/edge-sub/token-7?format=vless",
        singbox: "https://sub.example.com/edge-sub/token-7?format=singbox",
        clash: "https://sub.example.com/edge-sub/token-7?format=clash",
        html: "https://sub.example.com/edge-sub/token-7?format=html",
        json: "https://sub.example.com/edge-sub/token-7?format=json"
      },
      qr_svg:
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path d="M0 0h1v1z"/></svg>'
    };

    const allSubsHtml = renderToStaticMarkup(
      <UsersPage
        api={stubApi}
        initialUsers={SAMPLE_USERS}
        initialSubscriptions={SAMPLE_SUBSCRIPTIONS}
        initialViewMode="all-subscriptions"
        initialUserModalOpen={true}
        initialLinksModal={{ subscription: SAMPLE_SUBSCRIPTIONS[0], data: subData }}
      />
    );
    expect(allSubsHtml).toContain("Profile");
    expect(allSubsHtml).toContain("Profile Name");
    expect(allSubsHtml).not.toContain("Device / Profile Name");
    expect(allSubsHtml).not.toContain("Device / Subscription");
    expect(allSubsHtml).toContain("Chains");
    expect(allSubsHtml).not.toContain("Egress Route");
    expect(allSubsHtml).not.toContain("Direct Exit");
    expect(allSubsHtml).toContain("Create first subscription");
    expect(allSubsHtml).toContain("VLESS");
    expect(allSubsHtml).toContain("Sing-box");
    expect(allSubsHtml).toContain("Clash / Mihomo");
    expect(allSubsHtml).toContain("Web Page");
    expect(allSubsHtml).toContain("JSON Info");
    expect(allSubsHtml).not.toContain("Slot 1");
    expect(allSubsHtml).not.toContain("Slot 0");

    const userForm = emptyUserAccountForm();
    expect(userForm.expireAt).toBe("");
    userForm.username = "bob";
    userForm.trafficLimitGiB = "1.5";
    const createPayload = buildCreateUserPayload(userForm);
    expect(createPayload.initial_subscription?.expire_at).toBeNull();
    expect(createPayload.initial_subscription?.traffic_limit_bytes).toBe(
      Math.round(1.5 * 1024 * 1024 * 1024)
    );
    const defaultSubForm = emptySubscriptionForm(1);
    expect(defaultSubForm.expireAt).toBe("");
    expect(buildSubscriptionCreatePayload(defaultSubForm).expire_at).toBeNull();
    expect(allSubsHtml).toContain("∞ Never expires");
    expect(allSubsHtml).toContain("+7d");
    expect(allSubsHtml).toContain("+30d");
    expect(allSubsHtml).toContain("+90d");
    expect(allSubsHtml).toContain("+1y");
    expect(allSubsHtml).toContain("Custom date");

    const neverExpireEnHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <UsersPage
          api={stubApi}
          initialUsers={SAMPLE_USERS}
          initialSubscriptions={[{ ...SAMPLE_SUBSCRIPTIONS[0], expire_at: null }]}
          initialViewMode="all-subscriptions"
        />
      </I18nProvider>
    );
    expect(neverExpireEnHtml).toContain('aria-label="Never expires (∞)"');
    expect(neverExpireEnHtml).toContain(">∞<");

    const ruUsersHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <UsersPage
          api={stubApi}
          initialUsers={SAMPLE_USERS}
          initialSubscriptions={[{ ...SAMPLE_SUBSCRIPTIONS[0], expire_at: null }]}
          initialViewMode="all-subscriptions"
          initialUserModalOpen={true}
        />
      </I18nProvider>
    );
    expect(ruUsersHtml).toContain('aria-label="Бессрочная подписка (∞)"');
    expect(ruUsersHtml).toContain("∞ Бессрочно");
    expect(ruUsersHtml).toContain("+1г");
    expect(ruUsersHtml).toContain("Произвольная дата");
    expect(
      buildSubscriptionCreatePayload({
        id: null,
        userId: "1",
        userLocked: true,
        name: "macbook",
        status: "active",
        trafficLimitGiB: "10",
        trafficResetStrategy: "month",
        expireAt: "",
        chainIds: [],
        chainsTouched: false,
        note: ""
      }).user_id
    ).toBe(1);
    expect(
      buildSubscriptionPatchPayload({
        id: 7,
        userId: "1",
        userLocked: true,
        name: "iphone-pro",
        status: "active",
        trafficLimitGiB: "2",
        trafficResetStrategy: "week",
        expireAt: "",
        chainIds: [],
        chainsTouched: false,
        note: "updated"
      }).name
    ).toBe("iphone-pro");

    const badQrHtml = renderToStaticMarkup(
      <SafeQrImage qrSvg={'<svg onload="alert(1)"></svg>'} alt="bad" />
    );
    expect(badQrHtml).not.toContain("data:image/svg+xml");

    // Relative subscription URL warns the operator that Subscription Base URL is not set.
    const relativeLinksHtml = renderToStaticMarkup(
      <UsersPage
        api={stubApi}
        initialUsers={SAMPLE_USERS}
        initialSubscriptions={SAMPLE_SUBSCRIPTIONS}
        initialLinksModal={{
          subscription: SAMPLE_SUBSCRIPTIONS[0],
          data: {
            ...subData,
            sub_url: "/edge-sub/token-7"
          }
        }}
      />
    );
    expect(relativeLinksHtml).toContain("Subscription Base URL is not set");
  });
});

describe("NodesPage", () => {
  it("renders NodesPage with public_domain field, no Telegram/Backup/Audit, and handles REALITY keygen", async () => {
    const html = renderToStaticMarkup(
      <NodesPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialEditingNode={SAMPLE_NODES[0]}
      />
    );
    expect(html).toContain("Cluster Nodes");
    expect(html).toContain("relay-1");
    expect(html).toContain("relay.example.com");
    expect(html).toContain("Sub:");
    expect(html).toContain("Sub: Fallback IP");
    expect(html).toContain("Recommended");
    expect(html).toContain("rotating the server IP will not break client links");
    expect(html).toContain('id="wg-node-domain"');
    expect(html.indexOf('id="wg-node-domain"')).toBeLessThan(
      html.indexOf('id="wg-node-ipv4"')
    );
    expect(html.indexOf('id="wg-node-domain"')).toBeLessThan(
      html.indexOf('id="wg-node-wgip"')
    );
    expect(html).toContain("exit-1");
    expect(html).toContain('id="wg-node-transport"');
    expect(html).toContain('id="wg-node-transit-transport"');
    expect(html).toContain("Client Transport (Entry)");
    expect(html).toContain("Transit Transport");
    expect(html).toContain("wg0 stays on WireGuard tunnel");
    expect(html).toContain("client:");
    expect(html).toContain("transit:");
    expect(html).toContain("wg-badge-purple");
    expect(html).toContain("Sync");
    expect(html).toContain("Restart");
    expect(html).toContain('autoComplete="new-password"');
    expect(html).not.toContain("Download Backup");
    expect(html).not.toContain("Test Telegram");
    expect(html).not.toContain("Audit Log");
    expect(html).not.toContain("<select");

    const ruNodesHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <NodesPage
          api={stubApi}
          initialNodes={SAMPLE_NODES}
          initialEditingNode={SAMPLE_NODES[0]}
        />
      </I18nProvider>
    );
    expect(ruNodesHtml).toContain("Рекомендуется");
    expect(ruNodesHtml).toContain("смена или ротация IP сервера не сломает ссылки клиентов");
    expect(ruNodesHtml).toContain("Подписка: Fallback IP");
    expect(ruNodesHtml).toContain("Клиентский транспорт (вход)");
    expect(ruNodesHtml).toContain("Транзитный транспорт");
    expect(ruNodesHtml).toContain("клиент:");
    expect(ruNodesHtml).toContain("транзит:");

    const draft = nodeToFormState(SAMPLE_NODES[0]);
    expect(draft.public_domain).toBe("relay.example.com");
    expect(draft.client_transport).toBe("xhttp");
    expect(draft.transit_transport).toBe("xhttp");
    draft.public_domain = "";
    draft.reality_dest = "";
    draft.transit_transport = "vision";
    const patchPayload = buildNodePayload(draft);
    expect(patchPayload.public_domain).toBe("");
    expect(patchPayload.reality_dest).toBe("");
    expect(patchPayload.client_transport).toBe("xhttp");
    expect(patchPayload.transit_transport).toBe("vision");

    const exitDraft = nodeToFormState(SAMPLE_NODES[1]);
    expect(exitDraft.transit_transport).toBe("vision");
    exitDraft.client_transport = "vision";
    exitDraft.transit_transport = "xhttp";
    const flippedPatchPayload = buildNodePayload(exitDraft);
    expect(flippedPatchPayload.client_transport).toBe("vision");
    expect(flippedPatchPayload.transit_transport).toBe("xhttp");

    const keygenApi = new WaygateApiClient({
      fetchImpl: () =>
        Promise.resolve(
          new Response(
            JSON.stringify({
              private_key: "priv-key",
              public_key: "pub-key",
              short_id: "0011223344556677"
            }),
            { status: 200, headers: { "content-type": "application/json" } }
          )
        )
    });
    const updatedForm = await generateAndApplyRealityKeypair(keygenApi, emptyNodeForm());
    expect(updatedForm.reality_public_key).toBe("pub-key");
    expect(
      applyRealityKeypairToForm(emptyNodeForm(), {
        private_key: "p",
        public_key: "u",
        short_id: "s"
      }).reality_short_id
    ).toBe("s");

    const modalControllerState = {
      modalOpen: true,
      editingOriginalNode: null as NodeDTO | null,
      form: emptyNodeForm(),
      keygenBusy: false,
      modalError: null as string | null,
      notices: [] as string[]
    };
    const sessionRef = { current: 1 };
    const controller = createNodeModalController(keygenApi, {
      sessionRef,
      setModalOpen: (v) => {
        modalControllerState.modalOpen = v;
      },
      setEditingOriginalNode: (n) => {
        modalControllerState.editingOriginalNode = n;
      },
      setNodeForm: (u) => {
        modalControllerState.form = typeof u === "function" ? u(modalControllerState.form) : u;
      },
      setKeygenBusy: (b) => {
        modalControllerState.keygenBusy = b;
      },
      setModalError: (e) => {
        modalControllerState.modalError = e;
      },
      onNotice: (n) => {
        modalControllerState.notices.push(n);
      }
    });
    await controller.handleGenerateRealityKeys();
    expect(modalControllerState.form.reality_public_key).toBe("pub-key");
    expect(modalControllerState.notices).toHaveLength(1);

    const notifyApi = new WaygateApiClient({
      fetchImpl: () =>
        Promise.resolve(
          new Response(JSON.stringify({ ok: true, sent_to: 2 }), {
            status: 200,
            headers: { "content-type": "application/json" }
          })
        )
    });
    expect(await sendTelegramTestNotification(notifyApi)).toBe(2);

    const backupApi = new WaygateApiClient({
      fetchImpl: () =>
        Promise.resolve(
          new Response("sqlite", {
            status: 200,
            headers: { "content-disposition": 'attachment; filename="waygate-test.db"' }
          })
        )
    });
    const dlSpy = vi.fn();
    expect(await downloadAndSaveBackup(backupApi, dlSpy)).toBe("waygate-test.db");
    expect(dlSpy).toHaveBeenCalledOnce();
    triggerBlobDownload(new Blob(["ok"]), "x.db");
  });

  it("sets autoComplete=new-password on #wg-node-privkey, clears plaintext key on cancel, localizes errors, and ignores stale in-flight keygen races", async () => {
    const ruT: TranslateFn = (key, vars) => translate("ru", key, vars);
    const modalHtml = renderToStaticMarkup(
      <NodesPage api={stubApi} initialNodes={SAMPLE_NODES} initialModalOpen={true} />
    );
    const privKeyInput = modalHtml.match(/<input[^>]*id="wg-node-privkey"[^>]*>/);
    expect(privKeyInput).not.toBeNull();
    expect(privKeyInput?.[0]).toContain('type="password"');
    expect(privKeyInput?.[0]).toMatch(/autocomplete="new-password"/i);

    type DeferredResponse = {
      resolve: (res: Response) => void;
      reject: (err: unknown) => void;
    };
    const pendingRequests: DeferredResponse[] = [];
    const raceApi = new WaygateApiClient({
      fetchImpl: (input, init) => {
        const url = requestInputToUrl(input);
        const method = (init?.method ?? "GET").toUpperCase();
        if (url === "/api/v1/nodes/reality-keygen" && method === "POST") {
          return new Promise<Response>((resolve, reject) => {
            pendingRequests.push({ resolve, reject });
          });
        }
        return Promise.resolve(new Response("{}", { status: 404 }));
      }
    });
    raceApi.setCsrfToken("csrf-race");

    const sessionRef = { current: 0 };
    let modalOpen = false;
    let editingOriginalNode: NodeDTO | null = null;
    let nodeForm: NodeFormState = emptyNodeForm();
    let keygenBusy = false;
    let modalError: string | null = null;
    const notices: string[] = [];

    const controller = createNodeModalController(raceApi, {
      sessionRef,
      setModalOpen: (next) => {
        modalOpen = next;
      },
      setEditingOriginalNode: (next) => {
        editingOriginalNode = next;
      },
      setNodeForm: (updater) => {
        nodeForm = typeof updater === "function" ? updater(nodeForm) : updater;
      },
      setKeygenBusy: (next) => {
        keygenBusy = next;
      },
      setModalError: (next) => {
        modalError = next;
      },
      onNotice: (next) => {
        notices.push(next);
      },
      t: ruT
    });

    // Scenario A: Generating keys and then cancelling MUST clear reality_private_key and editingOriginalNode
    controller.openEditNode(SAMPLE_NODES[0]);
    expect(modalOpen).toBe(true);
    expect(editingOriginalNode).toEqual(SAMPLE_NODES[0]);
    const firstGen = controller.handleGenerateRealityKeys();
    expect(keygenBusy).toBe(true);
    pendingRequests[0].resolve(
      new Response(
        JSON.stringify({
          private_key: "fixture-secret-key-a",
          public_key: "fixture-pub-a",
          short_id: "aabb1122"
        }),
        { status: 200, headers: { "content-type": "application/json" } }
      )
    );
    await firstGen;
    expect(nodeForm.reality_private_key).toBe("fixture-secret-key-a");
    expect(keygenBusy).toBe(false);
    expect(notices).toHaveLength(1);
    expect(notices[0]).toContain("Ключи REALITY сгенерированы");

    controller.closeNodeModal();
    expect(modalOpen).toBe(false);
    expect(editingOriginalNode).toBeNull();
    expect(nodeForm).toEqual(emptyNodeForm());
    expect(nodeForm.reality_private_key).toBe("");
    expect(modalError).toBeNull();

    // Scenario B: In-flight keygen resolving AFTER close + reopen MUST NOT leak into the reopened modal
    controller.openEditNode(SAMPLE_NODES[0]);
    const staleGen = controller.handleGenerateRealityKeys();
    expect(keygenBusy).toBe(true);
    expect(pendingRequests).toHaveLength(2);

    controller.closeNodeModal();
    expect(keygenBusy).toBe(false);
    expect(nodeForm.reality_private_key).toBe("");

    controller.openCreateNode();
    expect(modalOpen).toBe(true);
    expect(nodeForm.reality_private_key).toBe("");
    expect(nodeForm.reality_public_key).toBe("");
    expect(nodeForm.reality_short_id).toBe("");

    pendingRequests[1].resolve(
      new Response(
        JSON.stringify({
          private_key: "fixture-stale-priv-leak",
          public_key: "fixture-stale-pub-leak",
          short_id: "deadbeef"
        }),
        { status: 200, headers: { "content-type": "application/json" } }
      )
    );
    await staleGen;
    expect(nodeForm.reality_private_key).toBe("");
    expect(nodeForm.reality_public_key).toBe("");
    expect(nodeForm.reality_short_id).toBe("");
    expect(notices).toHaveLength(1);
    expect(modalError).toBeNull();

    // Scenario C: Stale keygen finishing/failing while a newer modal session's keygen is in-flight
    const slowOldGen = controller.handleGenerateRealityKeys();
    expect(keygenBusy).toBe(true);
    expect(pendingRequests).toHaveLength(3);

    controller.openEditNode(SAMPLE_NODES[1]);
    expect(keygenBusy).toBe(false);
    const activeNewGen = controller.handleGenerateRealityKeys();
    expect(keygenBusy).toBe(true);
    expect(pendingRequests).toHaveLength(4);

    pendingRequests[2].reject(new Error("stale network failure"));
    await slowOldGen;
    expect(keygenBusy).toBe(true);
    expect(modalError).toBeNull();
    expect(nodeForm.reality_private_key).toBe("");

    pendingRequests[3].resolve(
      new Response(
        JSON.stringify({
          private_key: "fixture-fresh-priv-c",
          public_key: "fixture-fresh-pub-c",
          short_id: "cafe3344"
        }),
        { status: 200, headers: { "content-type": "application/json" } }
      )
    );
    await activeNewGen;
    expect(keygenBusy).toBe(false);
    expect(modalError).toBeNull();
    expect(nodeForm.id).toBe(SAMPLE_NODES[1].id);
    expect(nodeForm.reality_private_key).toBe("fixture-fresh-priv-c");
    expect(nodeForm.reality_public_key).toBe("fixture-fresh-pub-c");
    expect(nodeForm.reality_short_id).toBe("cafe3344");
    expect(notices).toHaveLength(2);
    expect(notices[1]).toContain("Ключи REALITY сгенерированы");
  });
});

describe("IpProvidersPage (IP Health, Rotation Wizard, Separated VM/DNS Providers)", () => {
  const checks: IPCheckDTO[] = [
    {
      id: 1,
      node_id: 1,
      node_name: "relay-1",
      ip: "198.51.100.10",
      family: "ipv4",
      port: 443,
      ok: true,
      rtt_ms: 15,
      detail: "tls ok",
      checked_at: "2026-05-01T12:00:00Z"
    }
  ];

  const providers: ProviderDTO[] = [
    {
      id: 1,
      name: "cf-dns",
      kind: "cloudflare",
      category: "dns",
      configured_keys: ["api_token", "zone_id"],
      created_at: "2026-04-01T00:00:00Z",
      updated_at: "2026-04-01T00:00:00Z"
    },
    {
      id: 2,
      name: "hetzner-eu",
      kind: "hetzner",
      category: "vm",
      configured_keys: ["api_token", "home_location"],
      created_at: "2026-04-01T00:00:00Z",
      updated_at: "2026-04-01T00:00:00Z"
    }
  ];

  const rotation: IPRotationDTO = {
    id: 42,
    node_id: 1,
    node_name: "relay-1",
    provider_id: 2,
    state: "gated",
    old_ipv4: "198.51.100.10",
    new_ipv4: "203.0.113.55",
    old_ipv6: "2001:db8::10",
    new_ipv6: "",
    plan: { steps: ["allocate", "sync"] },
    rollback: { restore_ipv4: "198.51.100.10" },
    error: "",
    created_at: "2026-05-01T12:00:00Z",
    updated_at: "2026-05-01T12:01:00Z"
  };

  it("renders IP tabs with Rotation above the fold, Check History without ip_checks jargon, and separated VM vs DNS providers", () => {
    const rotationHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={providers}
        initialRotations={[rotation]}
        initialPlanProviderId={2}
      />
    );
    expect(rotationHtml).toContain("Current Node IPs");
    expect(rotationHtml).toContain("IP Rotation Wizard");
    expect(rotationHtml).toContain("Technical details");
    expect(rotationHtml).toContain("IP Rotation");
    expect(rotationHtml).toContain("Providers");
    expect(rotationHtml).toContain("Reachability &amp; History");
    expect(rotationHtml).not.toContain("ip_checks");
    expect(rotationHtml).not.toContain("configured_keys");
    expect(rotationHtml).not.toContain("allocate_ipv4");

    const healthHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={providers}
        initialRotations={[rotation]}
        initialSection="health"
      />
    );
    expect(healthHtml).toContain("IP Reachability &amp; Health");
    expect(healthHtml).toContain("Check History");
    expect(healthHtml).not.toContain("ip_checks");

    const vmHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={providers}
        initialRotations={[rotation]}
        initialSection="providers"
        initialProviderTab="vm"
      />
    );
    expect(vmHtml).toContain("VM / Cloud Providers (1)");
    expect(vmHtml).toContain("DNS Providers (1)");
    expect(vmHtml).toContain("Add VM / Cloud Provider");
    expect(vmHtml).toContain("hetzner-eu");
    expect(vmHtml).toContain("API Token ready");
    expect(vmHtml).toContain("Home Location ready");
    expect(vmHtml).not.toContain("configured_keys");

    const dnsHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={providers}
        initialRotations={[rotation]}
        initialSection="providers"
        initialProviderTab="dns"
        initialProviderModalOpen={true}
        initialProviderKind="cloudflare"
      />
    );
    expect(dnsHtml).toContain("Add DNS Provider");
    expect(dnsHtml).toContain("cf-dns");
    expect(dnsHtml).toContain("Zone ID ready");

    const hetznerModalHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={providers}
        initialRotations={[]}
        initialSection="providers"
        initialProviderModalOpen={true}
        initialProviderKind="hetzner"
      />
    );
    expect(PROVIDER_FIELDS.hetzner.some((f) => f.key === "home_location")).toBe(true);
    expect(hetznerModalHtml).toContain('id="wg-prov-key-home_location"');
  });

  it("matches backend RotationManager state matrix and builds rotation payloads", async () => {
    const expected: Record<
      IPRotationState,
      { gate: boolean; cutover: boolean; verify: boolean; rollback: boolean }
    > = {
      planned: { gate: true, cutover: false, verify: false, rollback: false },
      gated: { gate: false, cutover: true, verify: false, rollback: false },
      cutting_over: { gate: false, cutover: true, verify: false, rollback: true },
      verifying: { gate: false, cutover: false, verify: true, rollback: true },
      completed: { gate: false, cutover: false, verify: false, rollback: false },
      rolling_back: { gate: false, cutover: false, verify: false, rollback: true },
      rolled_back: { gate: false, cutover: false, verify: false, rollback: false },
      failed: { gate: false, cutover: false, verify: false, rollback: true }
    };
    for (const [st, exp] of Object.entries(expected) as Array<
      [IPRotationState, (typeof expected)[IPRotationState]]
    >) {
      expect(canGateRotation(st)).toBe(exp.gate);
      expect(canCutoverRotation(st)).toBe(exp.cutover);
      expect(canVerifyRotation(st)).toBe(exp.verify);
      expect(canRollbackRotation(st)).toBe(exp.rollback);
    }

    expect(
      buildRotationPlanPayload({
        nodeId: 1,
        providerId: "2",
        providerKind: "hetzner",
        dnsProviderId: "1",
        newIpv4: "203.0.113.99",
        newIpv6: "2001:db8::99",
        allocateIpv4: true,
        allocateIpv6: false,
        domain: "relay.example.com"
      })
    ).toEqual({
      node_id: 1,
      provider_id: 2,
      dns_provider_id: 1,
      new_ipv4: undefined,
      new_ipv6: "2001:db8::99",
      allocate_ipv4: true,
      allocate_ipv6: false,
      domain: "relay.example.com"
    });

    expect(parseFilterNodeId("2")).toBe(2);
    expect(parseFilterNodeId("all")).toBeUndefined();

    const saturatedNode1Checks: IPCheckDTO[] = Array.from(
      { length: IP_CHECKS_LATEST_GLOBAL_LIMIT },
      (_, idx) => ({
        id: 2000 - idx,
        node_id: 1,
        node_name: "relay-1",
        ip: idx % 2 === 0 ? "198.51.100.10" : "2001:db8::10",
        family: idx % 2 === 0 ? "ipv4" : "ipv6",
        port: 443,
        ok: true,
        rtt_ms: 14,
        detail: "tls ok",
        checked_at: "2026-06-01T12:00:00Z"
      })
    );
    const node2Check: IPCheckDTO = {
      id: 700,
      node_id: 2,
      node_name: "exit-1",
      ip: "203.0.113.20",
      family: "ipv4",
      port: 443,
      ok: true,
      rtt_ms: 22,
      detail: "tls ok",
      checked_at: "2026-06-01T10:00:00Z"
    };
    const mockApi = new WaygateApiClient({
      fetchImpl: (input) => {
        const url = requestInputToUrl(input);
        if (url === `/api/v1/ip/checks?node_id=2&limit=${IP_CHECKS_HISTORY_LIMIT}`) {
          return Promise.resolve(
            new Response(JSON.stringify({ items: [node2Check] }), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        return Promise.resolve(
          new Response(JSON.stringify({ items: saturatedNode1Checks }), {
            status: 200,
            headers: { "content-type": "application/json" }
          })
        );
      }
    });
    const history = await fetchIpChecksHistory(mockApi, 2);
    expect(history).toHaveLength(1);
    const latest = await fetchLatestIpChecksForNodes(
      mockApi,
      SAMPLE_NODES,
      saturatedNode1Checks.slice(0, IP_CHECKS_HISTORY_LIMIT),
      true
    );
    const latestMap = buildLatestByNodeFamily(latest);
    expect(latestMap.get("2:ipv4")?.ip).toBe("203.0.113.20");
  });

  it("renders dynamic external VM and DNS plugins from catalog, unlocks cloud allocation, and falls back gracefully", async () => {
    const customCatalog: ProviderDescriptorDTO[] = [
      ...BUILTIN_PROVIDER_CATALOG,
      {
        kind: "example-vm",
        category: "vm",
        display_name: "Example Cloud VM Plugin",
        description: "Reference standalone JSON-over-stdio VM IP provider plugin.",
        source: "plugin",
        capabilities: {
          can_allocate_ip: true,
          can_manage_dns: false,
          requires_manual_ip: false,
          can_rotate_ip: false,
          can_reboot_server: false
        },
        fields: [
          {
            key: "api_token",
            label: "API Token",
            type: "password",
            secret: true,
            required: true,
            placeholder: "example-vm-token"
          },
          {
            key: "region",
            label: "Region",
            type: "select",
            secret: false,
            required: true,
            options: ["eu-central", "us-east"]
          },
          {
            key: "endpoint",
            label: "Endpoint",
            type: "text",
            secret: false,
            required: false,
            placeholder: "https://api.example.com"
          }
        ]
      },
      {
        kind: "example-dns",
        category: "dns",
        display_name: "Example DNS Plugin",
        description: "Reference standalone JSON-over-stdio DNS provider plugin.",
        source: "plugin",
        capabilities: {
          can_allocate_ip: false,
          can_manage_dns: true,
          requires_manual_ip: false,
          can_rotate_ip: false,
          can_reboot_server: false
        },
        fields: [
          {
            key: "api_token",
            label: "API Token",
            type: "password",
            secret: true,
            required: true,
            placeholder: "example-dns-token"
          },
          {
            key: "zone_id",
            label: "Zone ID",
            type: "text",
            secret: false,
            required: true,
            placeholder: "zone-example-001"
          }
        ]
      }
    ];

    const pluginProviders: ProviderDTO[] = [
      ...providers,
      {
        id: 3,
        name: "example-vm-1",
        kind: "example-vm",
        category: "vm",
        configured_keys: ["api_token", "region"],
        created_at: "2026-05-01T00:00:00Z",
        updated_at: "2026-05-01T00:00:00Z"
      },
      {
        id: 4,
        name: "example-dns-1",
        kind: "example-dns",
        category: "dns",
        configured_keys: ["api_token", "zone_id"],
        created_at: "2026-05-01T00:00:00Z",
        updated_at: "2026-05-01T00:00:00Z"
      }
    ];

    const vmPluginHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={pluginProviders}
        initialCatalog={customCatalog}
        initialRotations={[]}
        initialPlanProviderId={3}
        initialSection="providers"
        initialProviderTab="vm"
        initialProviderModalOpen={true}
        initialProviderKind="example-vm"
      />
    );
    expect(vmPluginHtml).toContain("Example Cloud VM Plugin");
    expect(vmPluginHtml).toContain("Plugin");
    expect(vmPluginHtml).toContain("Built-in");
    expect(vmPluginHtml).toContain('value="example-vm"');
    expect(vmPluginHtml).not.toContain('value="example-dns"');
    expect(vmPluginHtml).toContain('id="wg-prov-key-api_token"');
    expect(vmPluginHtml).toContain('type="password"');
    expect(vmPluginHtml).toContain('id="wg-prov-key-region"');
    expect(vmPluginHtml).toContain('role="option" data-value="eu-central"');
    expect(vmPluginHtml).toContain('role="option" data-value="us-east"');
    expect(vmPluginHtml).not.toContain("<select");
    expect(vmPluginHtml).toContain('id="wg-prov-key-endpoint"');
    expect(vmPluginHtml).toContain('placeholder="https://api.example.com"');
    expect(vmPluginHtml).toContain("required");
    expect(vmPluginHtml).toContain("Region ready");

    const rotationPluginHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={pluginProviders}
        initialCatalog={customCatalog}
        initialRotations={[]}
        initialPlanProviderId={3}
        initialSection="rotation"
      />
    );
    expect(rotationPluginHtml).toContain('id="wg-rot-alloc-v4"');
    expect(rotationPluginHtml).toContain('id="wg-rot-alloc-v6"');

    const dnsPluginHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={pluginProviders}
        initialCatalog={customCatalog}
        initialRotations={[]}
        initialSection="providers"
        initialProviderTab="dns"
        initialProviderModalOpen={true}
        initialProviderKind="example-dns"
      />
    );
    expect(dnsPluginHtml).toContain("Cloudflare DNS (Built-in)");
    expect(dnsPluginHtml).toContain("Example DNS Plugin (Plugin)");
    expect(dnsPluginHtml).not.toContain('value="example-vm"');
    expect(dnsPluginHtml).toContain('id="wg-prov-key-zone_id"');

    // Catalog capabilities unlock cloud IP allocation cleanly
    expect(isCloudIpAllocator("example-vm", customCatalog)).toBe(true);
    expect(isCloudIpAllocator("example-vm", BUILTIN_PROVIDER_CATALOG)).toBe(false);
    expect(
      buildRotationPlanPayload({
        nodeId: 1,
        providerId: "3",
        providerKind: "example-vm",
        catalog: customCatalog,
        dnsProviderId: "4",
        newIpv4: "",
        newIpv6: "",
        allocateIpv4: true,
        allocateIpv6: false,
        domain: "relay.example.com"
      })
    ).toEqual({
      node_id: 1,
      provider_id: 3,
      dns_provider_id: 4,
      new_ipv4: undefined,
      new_ipv6: undefined,
      allocate_ipv4: true,
      allocate_ipv6: false,
      domain: "relay.example.com"
    });

    // Dynamic provider creation payload and API submission
    const createPayload = buildProviderCreatePayload("example-vm-1", "example-vm", {
      api_token: " example-token ",
      region: "eu-central",
      endpoint: "   "
    });
    expect(createPayload).toEqual({
      name: "example-vm-1",
      kind: "example-vm",
      config: {
        api_token: "example-token",
        region: "eu-central"
      }
    });

    const recordedCalls: Array<{ url: string; method: string; body?: unknown }> = [];
    const catalogApi = new WaygateApiClient({
      fetchImpl: (input, init) => {
        const url = requestInputToUrl(input);
        const method = (init?.method ?? "GET").toUpperCase();
        const body: unknown =
          typeof init?.body === "string" ? (JSON.parse(init.body) as unknown) : undefined;
        recordedCalls.push({ url, method, body });
        if (url === "/api/v1/providers/catalog") {
          return Promise.resolve(
            new Response(JSON.stringify({ items: customCatalog }), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        if (url === "/api/v1/providers" && method === "POST") {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                id: 9,
                name: "example-vm-1",
                kind: "example-vm",
                category: "vm",
                configured_keys: ["api_token", "region"],
                created_at: "2026-05-01T00:00:00Z",
                updated_at: "2026-05-01T00:00:00Z"
              }),
              { status: 201, headers: { "content-type": "application/json" } }
            )
          );
        }
        return Promise.resolve(
          new Response(JSON.stringify({ items: [] }), {
            status: 200,
            headers: { "content-type": "application/json" }
          })
        );
      }
    });
    catalogApi.setCsrfToken("csrf-plugin-test");

    const bundle = await fetchIpProvidersBundle(catalogApi);
    expect(bundle.catalog).toEqual(customCatalog);
    const createdProv = await catalogApi.createProvider(createPayload);
    expect(createdProv.kind).toBe("example-vm");
    expect(
      recordedCalls.find((c) => c.url === "/api/v1/providers" && c.method === "POST")?.body
    ).toEqual(createPayload);

    // Graceful fallback to built-in catalog when catalog endpoint is unavailable
    const fallbackApi = new WaygateApiClient({
      fetchImpl: (input) => {
        const url = requestInputToUrl(input);
        if (url === "/api/v1/providers/catalog") {
          return Promise.resolve(
            new Response(JSON.stringify({ code: "not_found", error: "missing" }), {
              status: 404,
              headers: { "content-type": "application/json" }
            })
          );
        }
        return Promise.resolve(
          new Response(JSON.stringify({ items: [] }), {
            status: 200,
            headers: { "content-type": "application/json" }
          })
        );
      }
    });
    const fallbackBundle = await fetchIpProvidersBundle(fallbackApi);
    expect(fallbackBundle.catalog).toEqual(BUILTIN_PROVIDER_CATALOG);
  });
});

describe("M2 Sync: Universal Nodes, Gateways, Chains, Users/Subs & Inline Modal Errors", () => {
  const SAMPLE_GATEWAYS: GatewayDTO[] = [
    {
      id: 1,
      name: "nl-socks-gw",
      protocol: "socks",
      summary: {
        protocol: "socks",
        host: "198.51.100.77",
        port: 1080,
        transport: "tcp",
        security: "none"
      },
      last_probe_ok: true,
      last_probe_rtt_ms: 28,
      last_probe_egress_ip: "198.51.100.77",
      last_probe_at: "2026-05-01T12:00:00Z",
      last_probe_error: "",
      created_at: "2026-04-10T00:00:00Z",
      updated_at: "2026-05-01T12:00:00Z"
    }
  ];

  const UNIVERSAL_NODE: NodeDTO = {
    ...SAMPLE_NODES[0],
    id: 3,
    name: "edge-node-3",
    agent_addr: "10.250.0.3:9223",
    public_ipv4: "198.51.100.30",
    public_ipv6: "2001:db8::30",
    publish_ipv6: true,
    wg_ip: "10.250.0.3",
    behind_sni_mux: false,
    exit_sni_mux: false
  };

  const SAMPLE_CHAINS: ChainDTO[] = [
    {
      id: 10,
      name: "eu-nl-chain",
      label: "EU -> NL",
      entry_port: 8443,
      egress_mode: "gateway",
      gateway_id: 1,
      enabled: true,
      hops: [
        {
          id: 100,
          hop_order: 0,
          kind: "node",
          node_id: 3,
          node_name: "edge-node-3",
          gateway_id: null,
          gateway_name: "",
          transit_family: "ipv4",
          transit_uuid: ""
        },
        {
          id: 101,
          hop_order: 1,
          kind: "node",
          node_id: 2,
          node_name: "exit-1",
          gateway_id: null,
          gateway_name: "",
          transit_family: "wg0",
          transit_uuid: "22222222-3333-4444-8555-666666666666"
        }
      ],
      created_at: "2026-04-15T00:00:00Z",
      updated_at: "2026-05-01T12:00:00Z"
    }
  ];

  it("supports Universal Nodes defaults, wg_ip, publish_ipv6, behind_sni_mux, and port bounds", () => {
    const fresh = emptyNodeForm();
    expect(fresh.publish_ipv6).toBe(false);
    expect(fresh.wg_ip).toBe("");
    expect(fresh.behind_sni_mux).toBe(false);
    expect(fresh.client_transport).toBe("xhttp");
    expect(fresh.transit_transport).toBe("xhttp");

    // Port parsing preserves explicit "0" (never silently drops to undefined via || undefined)
    expect(parseOptionalNodePort("")).toBeUndefined();
    expect(parseOptionalNodePort("0")).toBe(0);
    expect(parseOptionalNodePort("abc")).toBeNaN();
    expect(parseOptionalNodePort("8443")).toBe(8443);

    const createDraft = emptyNodeForm();
    createDraft.name = "node-zero";
    createDraft.wg_ip = "10.250.0.9";
    createDraft.publish_ipv6 = true;
    createDraft.cover_tls_port = "0";
    createDraft.transit_transport = "vision";
    const createPayload = buildNodePayload(createDraft);
    expect(createPayload.wg_ip).toBe("10.250.0.9");
    expect(createPayload.publish_ipv6).toBe(true);
    expect(createPayload.behind_sni_mux).toBe(false);
    expect(createPayload.client_transport).toBe("xhttp");
    expect(createPayload.transit_transport).toBe("vision");
    expect("exit_sni_mux" in createPayload).toBe(false);
    expect(createPayload.cover_tls_port).toBe(0);

    // Render NodesPage with universal node and modal (external reality_mode requires dest; sni optional)
    const nodesHtml = renderToStaticMarkup(
      <NodesPage
        api={stubApi}
        initialNodes={[UNIVERSAL_NODE, SAMPLE_NODES[1]]}
        initialEditingNode={SAMPLE_NODES[1]}
      />
    );
    expect(nodesHtml).toContain("wg: 10.250.0.3");
    expect(nodesHtml).toContain("IPv6 published");
    expect(nodesHtml).toContain('id="wg-node-wgip"');
    expect(nodesHtml).toContain('id="wg-node-publish-ipv6"');
    expect(nodesHtml).toContain('id="wg-node-sni-mux"');
    expect(nodesHtml).toContain('id="wg-node-enabled"');
    expect(nodesHtml).not.toContain('id="wg-node-role"');
    expect(nodesHtml).not.toContain('id="wg-node-slotports"');
    expect(nodesHtml).toMatch(/id="wg-node-dest"[^>]*required=""/i);
    expect(nodesHtml).not.toMatch(/id="wg-node-sni"[^>]*required=""/i);
    expect(nodesHtml).toMatch(/id="wg-node-direct"[^>]*min="1"[^>]*max="65535"/i);

    // Node rendering on Dashboard, Monitoring, and IP Providers in RU without legacy role labels
    const metricsNodes = [
      {
        node_id: 3,
        name: "edge-node-3",
        enabled: true,
        xray_up: true,
        cpu_pct: 12,
        mem_used_bytes: 100,
        mem_total_bytes: 1000,
        disk_used_pct: 20,
        net_rx_bps: 100,
        net_tx_bps: 100,
        load1: 0.1,
        active_users: 1,
        last_seen_at: "2026-05-01T12:00:00Z",
        last_xray_version: "25.3.6",
        last_error: ""
      }
    ];
    const dashRu = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <DashboardPage
          api={stubApi}
          initialSummary={{
            nodes: metricsNodes,
            active_users: 1,
            total_users: 1,
            active_subscriptions: 1,
            total_subscriptions: 1,
            active_alerts_count: 0
          }}
          initialTimeseries={{ node_id: 3, range: "1h", points: [] }}
        />
      </I18nProvider>
    );
    expect(dashRu).toContain("edge-node-3");
    expect(dashRu).not.toContain(">Relay<");
    expect(dashRu).not.toContain(">Exit<");

    const monRu = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <MonitoringPage
          api={stubApi}
          initialSummary={{
            nodes: metricsNodes,
            active_users: 1,
            total_users: 1,
            active_alerts_count: 0,
            active_subscriptions: 1,
            total_subscriptions: 1
          }}
          initialTimeseries={{ node_id: 3, range: "1h", points: [] }}
        />
      </I18nProvider>
    );
    expect(monRu).toContain("edge-node-3");
    expect(monRu).not.toContain(">Relay<");

    const ipRu = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <IpProvidersPage
          api={stubApi}
          initialNodes={[UNIVERSAL_NODE]}
          initialChecks={[]}
          initialProviders={[]}
          initialRotations={[]}
          initialSection="health"
        />
      </I18nProvider>
    );
    expect(ipRu).toContain("edge-node-3");
    expect(ipRu).not.toContain("(Узел)");
  });

  it("renders GatewaysPage and ChainsPage with hop validation, gateway_id: null clearing, transit_uuid preservation, and probe card", () => {
    const enT: TranslateFn = (key, vars) => translate("en", key, vars);

    // Gateway payload builders
    const gwCreate = emptyGatewayForm();
    gwCreate.raw_config = "socks://198.51.100.77:1080";
    expect(buildGatewayCreatePayload(gwCreate)).toEqual({
      name: undefined,
      raw_config: "socks://198.51.100.77:1080"
    });
    const gwEdit = gatewayToFormState(SAMPLE_GATEWAYS[0]);
    expect(buildGatewayPatchPayload(gwEdit)).toEqual({ name: "nl-socks-gw" });

    const gwHtml = renderToStaticMarkup(
      <GatewaysPage
        api={stubApi}
        initialGateways={SAMPLE_GATEWAYS}
        initialNodes={[UNIVERSAL_NODE, SAMPLE_NODES[1]]}
        initialModalOpen={true}
      />
    );
    expect(gwHtml).toContain("nl-socks-gw");
    expect(gwHtml).toContain("198.51.100.77:1080");
    expect(gwHtml).toContain('id="wg-gw-probe-node"');
    expect(gwHtml).toContain('id="wg-gw-add-btn"');
    expect(gwHtml).toContain('id="wg-gw-name"');
    expect(gwHtml).toContain('id="wg-gw-raw"');
    expect(gwHtml).toContain("socks://");
    expect(gwHtml).toContain("https://");

    // Chain validation & payloads
    const invalidDup = emptyChainForm();
    invalidDup.name = "bad-chain";
    invalidDup.hops = [createNodeHopItem("3", "ipv4"), createNodeHopItem("3", "ipv4")];
    expect(validateChainForm(invalidDup, enT)).toContain("distinct node");

    const invalidGw = emptyChainForm();
    invalidGw.name = "gw-missing";
    invalidGw.egress_mode = "gateway";
    invalidGw.hops = [createNodeHopItem("3", "ipv4")];
    expect(validateChainForm(invalidGw, enT)).toContain("external gateway");

    expect(missingTransitIpField(SAMPLE_NODES[1], "wg0")).toBe("wg_ip");
    expect(missingTransitIpField(UNIVERSAL_NODE, "wg0")).toBeNull();
    expect(missingTransitIpField(UNIVERSAL_NODE, "auto")).toBeNull();

    // Preserves transit_uuid for unchanged hop node_id; sends gateway_id: null when switching away from gateway
    const editChain = chainToFormState(SAMPLE_CHAINS[0]);
    editChain.egress_mode = "direct";
    editChain.gateway_id = "";
    const patchSameHop = buildChainPatchPayload(editChain, SAMPLE_CHAINS[0]);
    expect(patchSameHop.gateway_id).toBeNull();
    expect(patchSameHop.hops?.[1]).toEqual({
      hop_order: 1,
      kind: "node",
      node_id: 2,
      transit_family: "wg0",
      transit_uuid: "22222222-3333-4444-8555-666666666666"
    });

    // Changed hop node_id drops stale transit_uuid
    editChain.hops[1] = createNodeHopItem("1", "ipv4");
    const patchChangedHop = buildChainPatchPayload(editChain, SAMPLE_CHAINS[0]);
    expect(patchChangedHop.hops?.[1]).toEqual({
      hop_order: 1,
      kind: "node",
      node_id: 1,
      transit_family: "ipv4"
    });

    const createChain = emptyChainForm();
    createChain.name = "simple-direct";
    createChain.entry_port = "8443";
    createChain.hops = [createNodeHopItem("3", "ipv4")];
    expect(buildChainCreatePayload(createChain)).toEqual({
      name: "simple-direct",
      label: undefined,
      entry_port: 8443,
      egress_mode: "direct",
      enabled: true,
      hops: [{ hop_order: 0, kind: "node", node_id: 3, transit_family: "ipv4" }]
    });

    const probeResult: ChainProbeResultDTO = {
      chain_id: 10,
      ok: true,
      hops: [
        {
          hop_order: 1,
          from_kind: "node",
          to_kind: "node",
          from_node_id: 3,
          from_gateway_id: null,
          from_node_name: "edge-node-3",
          from_gateway_name: null,
          to_node_id: 2,
          to_gateway_id: null,
          to_node_name: "exit-1",
          to_gateway_name: null,
          transit_family: "wg0",
          target: "10.250.0.1:8444",
          ok: true,
          rtt_ms: 0,
          skipped: true
        }
      ],
      gateway_probe: {
        ok: true,
        rtt_ms: 33,
        egress_ip: "198.51.100.77",
        error: ""
      }
    };

    const chainHtml = renderToStaticMarkup(
      <ChainsPage
        api={stubApi}
        initialChains={SAMPLE_CHAINS}
        initialNodes={[UNIVERSAL_NODE, SAMPLE_NODES[1]]}
        initialGateways={SAMPLE_GATEWAYS}
        initialEditingChain={SAMPLE_CHAINS[0]}
        initialProbeResult={probeResult}
      />
    );
    expect(chainHtml).toContain("eu-nl-chain");
    expect(chainHtml).toContain("EU -&gt; NL");
    expect(chainHtml).toContain("Skipped (wg0)");
    expect(chainHtml).not.toContain('id="wg-chain-probe-result"');
    expect(chainHtml).toContain("wg-route-edge is-skipped is-skipped-wg0");
    expect(chainHtml).toContain('data-chain-probe-summary="ok"');
    expect(chainHtml).toContain('id="wg-chain-name"');
    expect(chainHtml).toContain('id="wg-chain-entry-port"');
    expect(chainHtml).toContain('id="wg-chain-egress-mode"');
    expect(chainHtml).toContain('id="wg-chain-gateway"');
    expect(chainHtml).toContain('id="wg-chain-hop-0-node"');
    expect(chainHtml).toContain('id="wg-chain-hop-1-node"');
    expect(chainHtml).toContain('id="wg-chain-hop-1-family"');
    expect(chainHtml).toContain('aria-label="Transit Family #2"');
    expect(chainHtml).toContain("has no wg_ip configured");

    // IPv6 sender validation warns when preceding managed node lacks public_ipv6, but not after a gateway
    const nodeNoV6: NodeDTO = {
      ...UNIVERSAL_NODE,
      id: 11,
      name: "v4-only-node",
      public_ipv6: ""
    };
    const nodeWithV6: NodeDTO = {
      ...SAMPLE_NODES[1],
      id: 12,
      name: "dual-stack-node",
      public_ipv6: "2001:db8::12"
    };
    const v6Hops = [createNodeHopItem("11", "ipv4"), createNodeHopItem("12", "ipv6")];
    expect(missingSenderIpv6NodeName(v6Hops, 1, [nodeNoV6, nodeWithV6])).toBe("v4-only-node");
    const v6OkHops = [createNodeHopItem("12", "ipv4"), createNodeHopItem("11", "ipv6")];
    expect(missingSenderIpv6NodeName(v6OkHops, 1, [nodeNoV6, nodeWithV6])).toBeNull();
    const gwToV6Hops = [
      createNodeHopItem("11", "ipv4"),
      createGatewayHopItem("1"),
      createNodeHopItem("12", "ipv6")
    ];
    expect(missingSenderIpv6NodeName(gwToV6Hops, 2, [nodeNoV6, nodeWithV6])).toBeNull();
  });

  it("enforces 16-hop polymorphic puzzle builder guards and renders animated probe transitions", () => {
    const enT: TranslateFn = (key, vars) => translate("en", key, vars);

    // 1. Hop-0 gateway rejection when entry slot is empty or explicitly targeting index 0
    let draft = emptyChainForm();
    const emptyGwAttempt = tryAddPaletteBlock(draft, "gateway", "1");
    expect(emptyGwAttempt.ok).toBe(false);
    expect(emptyGwAttempt.errorKey).toBe("chains.errHop0Gateway");

    // 2. Clicking node fills empty entry slot 0, then appends gateway + second node
    const addEntry = tryAddPaletteBlock(draft, "node", "3");
    expect(addEntry.ok).toBe(true);
    draft = addEntry.form;
    expect(draft.hops).toHaveLength(1);
    expect(draft.hops[0].node_id).toBe("3");

    const insertGwAtZero = tryAddPaletteBlock(draft, "gateway", "1", 0);
    expect(insertGwAtZero.ok).toBe(false);
    expect(insertGwAtZero.errorKey).toBe("chains.errHop0Gateway");

    const addGw1 = tryAddPaletteBlock(draft, "gateway", "1");
    expect(addGw1.ok).toBe(true);
    draft = addGw1.form;
    expect(draft.hops[1].kind).toBe("gateway");
    expect(draft.hops[1].transit_family).toBe("auto");

    // Duplicate node, duplicate gateway, and egress gateway conflict guards
    const dupNode = tryAddPaletteBlock(draft, "node", "3");
    expect(dupNode.ok).toBe(false);
    expect(dupNode.errorKey).toBe("chains.errDuplicateHopNode");

    const dupGw = tryAddPaletteBlock(draft, "gateway", "1");
    expect(dupGw.ok).toBe(false);
    expect(dupGw.errorKey).toBe("chains.errDuplicateGateway");

    draft.egress_mode = "gateway";
    draft.gateway_id = "2";
    const egressConflict = tryAddPaletteBlock(draft, "gateway", "2");
    expect(egressConflict.ok).toBe(false);
    expect(egressConflict.errorKey).toBe("chains.errGatewayConflictsEgress");

    draft.egress_mode = "direct";
    draft.gateway_id = "";
    const addGw2 = tryAddPaletteBlock(draft, "gateway", "2");
    expect(addGw2.ok).toBe(true);
    draft = addGw2.form;

    const addNode2 = tryAddPaletteBlock(draft, "node", "2");
    expect(addNode2.ok).toBe(true);
    draft = addNode2.form;
    draft.name = "poly-chain";

    // 3. wg0 blocked immediately after gateway hop
    expect(isWg0ForbiddenAt(draft.hops, 3)).toBe(true);
    const wg0Attempt = tryUpdateHop(draft, 3, { ...draft.hops[3], transit_family: "wg0" });
    expect(wg0Attempt.ok).toBe(false);
    expect(wg0Attempt.errorKey).toBe("chains.errWg0AfterGateway");

    const manualInvalidWg0: typeof draft = {
      ...draft,
      hops: draft.hops.map((h, i) => (i === 3 ? { ...h, transit_family: "wg0" } : h))
    };
    expect(validateChainForm(manualInvalidWg0, enT)).toContain(
      "immediately follow an external gateway"
    );

    // 4. Reorder guards: cannot move gateway to 0 or move hop 0 node past gateway, cannot remove hop 0
    expect(tryMoveHop(draft, 1, 0)).toMatchObject({
      ok: false,
      errorKey: "chains.errHop0Gateway"
    });
    expect(tryMoveHop(draft, 0, 1)).toMatchObject({
      ok: false,
      errorKey: "chains.errHop0Gateway"
    });
    expect(tryRemoveHop(draft, 0)).toMatchObject({
      ok: false,
      errorKey: "chains.errHop0Gateway"
    });

    // Valid reorder: move Node(3) before Gw2 -> allows wg0 on Node(3) when preceded by Node, or auto-normalizes wg0 if moved after Gw
    const swapped = tryMoveHop(draft, 3, 1); // [Node3, Node2, Gw1, Gw2]
    expect(swapped.ok).toBe(true);
    const withWg0 = tryUpdateHop(swapped.form, 1, {
      ...swapped.form.hops[1],
      transit_family: "wg0"
    });
    expect(withWg0.ok).toBe(true);
    const movedAfterGw = tryMoveHop(withWg0.form, 1, 2); // [Node3, Gw1, Node2(wg0->ipv4), Gw2]
    expect(movedAfterGw.ok).toBe(true);
    expect(movedAfterGw.noticeKey).toBe("chains.wg0AutoNormalizedNotice");
    expect(movedAfterGw.form.hops[2].transit_family).toBe("ipv4");

    // 5. Payload builder for Node -> Gw1 -> Gw2 -> Node
    expect(validateChainForm(draft, enT)).toBeNull();
    const polyPayload = buildChainCreatePayload(draft);
    expect(polyPayload.hops).toEqual([
      { hop_order: 0, kind: "node", node_id: 3, transit_family: "ipv4" },
      { hop_order: 1, kind: "gateway", gateway_id: 1, transit_family: "auto" },
      { hop_order: 2, kind: "gateway", gateway_id: 2, transit_family: "auto" },
      { hop_order: 3, kind: "node", node_id: 2, transit_family: "ipv4" }
    ]);

    // 6. 16-hop limit enforced
    const maxForm = emptyChainForm();
    maxForm.name = "max-16";
    maxForm.hops = Array.from({ length: MAX_CHAIN_HOPS }, (_, idx) =>
      createNodeHopItem(String(idx + 1), "ipv4")
    );
    expect(validateChainForm(maxForm, enT)).toBeNull();
    expect(tryAddPaletteBlock(maxForm, "node", "99")).toMatchObject({
      ok: false,
      errorKey: "chains.errHopCount"
    });
    maxForm.hops.push(createGatewayHopItem("55"));
    expect(validateChainForm(maxForm, enT)).toContain("1 and 16 hops");

    // 7. Render Puzzle Builder with polymorphic Node -> Gateway -> Node chain
    const polyChainDto: ChainDTO = {
      id: 22,
      name: "poly-route",
      label: "Edge -> GW -> Exit",
      entry_port: 9443,
      egress_mode: "direct",
      gateway_id: null,
      enabled: true,
      hops: [
        {
          id: 201,
          hop_order: 0,
          kind: "node",
          node_id: 3,
          node_name: "edge-node-3",
          gateway_id: null,
          gateway_name: "",
          transit_family: "ipv4",
          transit_uuid: ""
        },
        {
          id: 202,
          hop_order: 1,
          kind: "gateway",
          node_id: null,
          node_name: "",
          gateway_id: 1,
          gateway_name: "nl-socks-gw",
          transit_family: "auto",
          transit_uuid: ""
        },
        {
          id: 203,
          hop_order: 2,
          kind: "node",
          node_id: 2,
          node_name: "exit-1",
          gateway_id: null,
          gateway_name: "",
          transit_family: "ipv4",
          transit_uuid: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
        }
      ],
      created_at: "2026-04-15T00:00:00Z",
      updated_at: "2026-05-01T12:00:00Z"
    };

    const puzzleHtml = renderToStaticMarkup(
      <ChainsPage
        api={stubApi}
        initialChains={[polyChainDto]}
        initialNodes={[UNIVERSAL_NODE, SAMPLE_NODES[1]]}
        initialGateways={SAMPLE_GATEWAYS}
        initialEditingChain={polyChainDto}
      />
    );
    expect(puzzleHtml).toContain('id="wg-chain-palette-node-3"');
    expect(puzzleHtml).toContain('id="wg-chain-palette-gw-1"');
    expect(puzzleHtml).toContain('id="wg-chain-hop-1-gateway"');
    expect(puzzleHtml).toContain('id="wg-chain-hop-0-handle"');
    expect(puzzleHtml).toContain('id="wg-chain-hop-0-move-left"');
    expect(puzzleHtml).toContain('id="wg-chain-hop-0-move-right"');
    expect(puzzleHtml).toContain(
      "wg0 transit is unavailable immediately after a gateway hop."
    );

    // 8. Animated Probe visualization: healthy + via_gateway_name, AND broken gateway + skipped downstream
    const polyProbeHealthy: ChainProbeResultDTO = {
      chain_id: 22,
      ok: true,
      hops: [
        {
          hop_order: 1,
          from_kind: "node",
          to_kind: "gateway",
          from_node_id: 3,
          from_gateway_id: null,
          from_node_name: "edge-node-3",
          from_gateway_name: null,
          to_node_id: null,
          to_gateway_id: 1,
          to_node_name: null,
          to_gateway_name: "nl-socks-gw",
          transit_family: "auto",
          target: "198.51.100.77:1080",
          ok: true,
          rtt_ms: 12
        },
        {
          hop_order: 2,
          from_kind: "gateway",
          to_kind: "node",
          from_node_id: null,
          from_gateway_id: 1,
          from_node_name: null,
          from_gateway_name: "nl-socks-gw",
          to_node_id: 2,
          to_gateway_id: null,
          to_node_name: "exit-1",
          to_gateway_name: null,
          via_gateway_id: 1,
          via_gateway_name: "nl-socks-gw",
          transit_family: "ipv4",
          target: "198.51.100.20:8444",
          ok: true,
          rtt_ms: 21
        }
      ]
    };

    const healthyProbeHtml = renderToStaticMarkup(
      <ChainsPage
        api={stubApi}
        initialChains={[polyChainDto]}
        initialNodes={[UNIVERSAL_NODE, SAMPLE_NODES[1]]}
        initialGateways={SAMPLE_GATEWAYS}
        initialProbeResult={polyProbeHealthy}
      />
    );
    expect(healthyProbeHtml).not.toContain('id="wg-chain-probe-result"');
    expect(healthyProbeHtml).toContain("wg-route-arrow-svg");
    expect(healthyProbeHtml).toContain("wg-route-edge is-ok");
    expect(healthyProbeHtml).toContain("OK · 12 ms");
    expect(healthyProbeHtml).toContain("OK · 21 ms");
    expect(healthyProbeHtml).toContain("via nl-socks-gw");
    expect(healthyProbeHtml).toContain("198.51.100.77:1080");
    expect(healthyProbeHtml).toContain("198.51.100.20:8444");

    const polyProbeBroken: ChainProbeResultDTO = {
      chain_id: 22,
      ok: false,
      error: "hop 1 failed",
      hops: [
        {
          hop_order: 1,
          from_kind: "node",
          to_kind: "gateway",
          from_node_id: 3,
          from_gateway_id: null,
          from_node_name: "edge-node-3",
          from_gateway_name: null,
          to_node_id: null,
          to_gateway_id: 1,
          to_node_name: null,
          to_gateway_name: "nl-socks-gw",
          transit_family: "auto",
          target: "198.51.100.77:1080",
          ok: false,
          rtt_ms: 0,
          error: "dial tcp 198.51.100.77:1080: i/o timeout"
        },
        {
          hop_order: 2,
          from_kind: "gateway",
          to_kind: "node",
          from_node_id: null,
          from_gateway_id: 1,
          from_node_name: null,
          from_gateway_name: "nl-socks-gw",
          to_node_id: 2,
          to_gateway_id: null,
          to_node_name: "exit-1",
          to_gateway_name: null,
          via_gateway_id: 1,
          via_gateway_name: "nl-socks-gw",
          transit_family: "ipv4",
          target: "198.51.100.20:8444",
          ok: false,
          skipped: true,
          rtt_ms: 0,
          error: "skipped: previous gateway hop failed"
        }
      ]
    };

    const brokenProbeHtml = renderToStaticMarkup(
      <ChainsPage
        api={stubApi}
        initialChains={[polyChainDto]}
        initialNodes={[UNIVERSAL_NODE, SAMPLE_NODES[1]]}
        initialGateways={SAMPLE_GATEWAYS}
        initialProbeResult={polyProbeBroken}
      />
    );
    expect(brokenProbeHtml).not.toContain('id="wg-chain-probe-result"');
    expect(brokenProbeHtml).toContain("wg-route-edge is-fail");
    expect(brokenProbeHtml).toContain("wg-route-edge is-skipped is-skipped-fail");
    expect(brokenProbeHtml).toContain("dial tcp 198.51.100.77:1080: i/o timeout");
    expect(brokenProbeHtml).toContain("Skipped (upstream failed)");
    expect(brokenProbeHtml).toContain("wg-route-error-caption");
  });

  it("fills empty Hop #1 on drop at index 0, flags invalid Hop #1->#2 gateway drags, and renders inline egress arrow for 1-hop gateway probe", () => {
    const dropNodeAtZero = tryAddPaletteBlock(emptyChainForm(), "node", "2", 0);
    expect(dropNodeAtZero.ok).toBe(true);
    expect(dropNodeAtZero.form.hops).toHaveLength(1);
    expect(dropNodeAtZero.form.hops[0]?.node_id).toBe("2");

    const dropGwAtZero = tryAddPaletteBlock(emptyChainForm(), "gateway", "10", 0);
    expect(dropGwAtZero.ok).toBe(false);
    expect(dropGwAtZero.errorKey).toBe("chains.errHop0Gateway");

    const hopsWithGwAt1 = [
      createNodeHopItem("1", "ipv4"),
      createGatewayHopItem("10"),
      createNodeHopItem("2", "ipv4")
    ];
    expect(isDropInvalidForIndex({ source: "track", index: 0 }, 1, hopsWithGwAt1)).toBe(true);
    expect(isDropInvalidForIndex({ source: "track", index: 0 }, 2, hopsWithGwAt1)).toBe(true);
    expect(isDropInvalidForIndex({ source: "track", index: 0 }, 0, hopsWithGwAt1)).toBe(false);
    expect(isDropInvalidForIndex({ source: "track", index: 1 }, 0, hopsWithGwAt1)).toBe(true);
    expect(
      isDropInvalidForIndex({ source: "palette", kind: "gateway", id: "10" }, 0, hopsWithGwAt1)
    ).toBe(true);

    const hopsWithNodeAt1 = [createNodeHopItem("1", "ipv4"), createNodeHopItem("2", "ipv4")];
    expect(isDropInvalidForIndex({ source: "track", index: 0 }, 1, hopsWithNodeAt1)).toBe(
      false
    );

    const oneHopGatewayChain: ChainDTO = {
      id: 55,
      name: "one-hop-gw",
      label: "Entry -> GW",
      entry_port: 8443,
      egress_mode: "gateway",
      gateway_id: 1,
      enabled: true,
      hops: [
        {
          id: 500,
          hop_order: 0,
          kind: "node",
          node_id: 1,
          node_name: "entry-node-1",
          gateway_id: null,
          gateway_name: "",
          transit_family: "ipv4",
          transit_uuid: ""
        }
      ],
      created_at: "2026-04-15T00:00:00Z",
      updated_at: "2026-05-01T12:00:00Z"
    };

    const oneHopProbeHtml = renderToStaticMarkup(
      <ChainsPage
        api={stubApi}
        initialChains={[oneHopGatewayChain]}
        initialNodes={[UNIVERSAL_NODE, SAMPLE_NODES[1]]}
        initialGateways={SAMPLE_GATEWAYS}
        initialProbeResult={{
          chain_id: 55,
          ok: true,
          hops: [],
          gateway_probe: {
            ok: true,
            rtt_ms: 19,
            egress_ip: "198.51.100.55",
            error: ""
          }
        }}
      />
    );
    expect(oneHopProbeHtml).not.toContain('id="wg-chain-probe-result"');
    expect(oneHopProbeHtml).toContain("entry-node-1");
    expect(oneHopProbeHtml).toContain('data-probe-hop="egress"');
    expect(oneHopProbeHtml).toContain("OK · 19 ms");
    expect(oneHopProbeHtml).toContain("198.51.100.55");
    expect(oneHopProbeHtml.indexOf("entry-node-1")).toBeLessThan(
      oneHopProbeHtml.indexOf("198.51.100.55")
    );

    // Failed 1-hop gateway egress probe renders the error once in the Egress cell (not duplicated in the Route footer)
    const oneHopFailError = "dial tcp 198.51.100.91:1080: connection refused";
    const oneHopFailedHtml = renderToStaticMarkup(
      <ChainsPage
        api={stubApi}
        initialChains={[oneHopGatewayChain]}
        initialNodes={[UNIVERSAL_NODE, SAMPLE_NODES[1]]}
        initialGateways={SAMPLE_GATEWAYS}
        initialProbeResult={{
          chain_id: 55,
          ok: false,
          error: oneHopFailError,
          hops: [],
          gateway_probe: {
            ok: false,
            rtt_ms: 0,
            egress_ip: "",
            error: oneHopFailError
          }
        }}
      />
    );
    expect(oneHopFailedHtml).toContain('data-probe-hop="egress"');
    expect(oneHopFailedHtml).toContain('data-probe-state="fail"');
    expect(oneHopFailedHtml).toContain('data-chain-probe-summary="fail"');
    expect(oneHopFailedHtml.match(/class="wg-route-error-caption"/g)).toHaveLength(1);
    expect(oneHopFailedHtml).toContain(`>${oneHopFailError}</div>`);
    expect(oneHopFailedHtml).not.toContain(`<span>${oneHopFailError}</span>`);

    // Top-level probe error still renders in footer when gateway_probe has no error
    const topLevelOnlyHtml = renderToStaticMarkup(
      <ChainsPage
        api={stubApi}
        initialChains={[oneHopGatewayChain]}
        initialNodes={[UNIVERSAL_NODE, SAMPLE_NODES[1]]}
        initialGateways={SAMPLE_GATEWAYS}
        initialProbeResult={{
          chain_id: 55,
          ok: false,
          error: "entry node offline",
          hops: []
        }}
      />
    );
    expect(topLevelOnlyHtml.match(/class="wg-route-error-caption"/g)).toHaveLength(1);
    expect(topLevelOnlyHtml).toContain("entry node offline");
  });

  it("syncs UsersPage chains, subStatus/subNote, optional #wg-sub-name, inline modal error banners, and omits static sync warning banner", () => {
    const subWithChains: SubscriptionDTO = {
      ...SAMPLE_SUBSCRIPTIONS[0],
      chain_ids: [10],
      chains: [
        {
          chain_id: 10,
          chain_name: "eu-nl-chain",
          chain_label: "EU -> NL",
          client_uuid: "33333333-4444-4555-8666-777777777777"
        }
      ]
    };

    const usersHtml = renderToStaticMarkup(
      <UsersPage
        api={stubApi}
        initialUsers={SAMPLE_USERS}
        initialSubscriptions={[subWithChains]}
        initialChains={SAMPLE_CHAINS}
        initialViewMode="all-subscriptions"
        initialUserModalOpen={true}
        initialEditingSub={subWithChains}
      />
    );
    expect(usersHtml).not.toContain('id="wg-users-sync-warning"');
    expect(usersHtml).toContain("EU -&gt; NL");
    expect(usersHtml).toContain('id="wg-user-init-sub-status"');
    expect(usersHtml).toContain('id="wg-user-init-sub-note"');
    expect(usersHtml).toContain('id="wg-user-init-sub-chain-10"');
    expect(usersHtml).toContain('id="wg-sub-chain-10"');
    expect(usersHtml).toMatch(/id="wg-u-username"[^>]*maxLength="64"/i);
    expect(usersHtml).toContain("transit*");
    expect(usersHtml).toContain("chain*");
    expect(usersHtml).not.toMatch(/id="wg-sub-name"[^>]*required=""/i);
    expect(usersHtml).toMatch(/id="wg-sub-name"[^>]*placeholder="default"/i);

    // Payload builders respect chainsTouched and blank sub name -> "default"
    const subFormUntouched = subscriptionToFormState(subWithChains);
    expect(subFormUntouched.chainIds).toEqual([10]);
    expect(buildSubscriptionPatchPayload(subFormUntouched).chain_ids).toBeUndefined();

    const subFormCleared = {
      ...subFormUntouched,
      name: "   ",
      chainIds: [],
      chainsTouched: true
    };
    const clearedPatch = buildSubscriptionPatchPayload(subFormCleared);
    expect(clearedPatch.name).toBe("default");
    expect(clearedPatch.chain_ids).toEqual([]);

    const userCreateWithChains = emptyUserAccountForm();
    userCreateWithChains.username = "carol";
    userCreateWithChains.subStatus = "disabled";
    userCreateWithChains.subNote = "VIP";
    userCreateWithChains.chainIds = [10];
    userCreateWithChains.chainsTouched = true;
    const createdUserPayload = buildCreateUserPayload(userCreateWithChains);
    expect(createdUserPayload.initial_subscription?.status).toBe("disabled");
    expect(createdUserPayload.initial_subscription?.note).toBe("VIP");
    expect(createdUserPayload.initial_subscription?.chain_ids).toEqual([10]);

    // Inline error banners inside all modals
    const modalErrors = [
      renderToStaticMarkup(
        <I18nProvider initialLang="en">
          <UserAccountModal
            open={true}
            form={emptyUserAccountForm()}
            chains={SAMPLE_CHAINS}
            saving={false}
            modalError="reserved username"
            onChange={() => undefined}
            onClose={() => undefined}
            onSubmit={() => undefined}
          />
        </I18nProvider>
      ),
      renderToStaticMarkup(
        <I18nProvider initialLang="en">
          <SubscriptionFormModal
            open={true}
            form={emptySubscriptionForm(1)}
            users={SAMPLE_USERS}
            chains={SAMPLE_CHAINS}
            saving={false}
            modalError="duplicate subscription"
            onChange={() => undefined}
            onClose={() => undefined}
            onSubmit={() => undefined}
          />
        </I18nProvider>
      ),
      renderToStaticMarkup(
        <I18nProvider initialLang="en">
          <ProviderModal
            open={true}
            category="vm"
            catalog={BUILTIN_PROVIDER_CATALOG}
            providerName=""
            providerKind="hetzner"
            providerConfig={{}}
            submitting={false}
            modalError="provider name taken"
            onNameChange={() => undefined}
            onKindChange={() => undefined}
            setProviderConfig={() => undefined}
            onClose={() => undefined}
            onSubmit={() => undefined}
          />
        </I18nProvider>
      ),
      renderToStaticMarkup(
        <I18nProvider initialLang="en">
          <AlertRuleModal
            open={true}
            ruleForm={{
              id: null,
              name: "",
              metric: "cpu_pct",
              operator: ">",
              threshold: "90",
              duration_sec: "60",
              severity: "warning",
              enabled: true,
              muted_until: ""
            }}
            saving={false}
            modalError="invalid alert rule"
            onChange={() => undefined}
            onClose={() => undefined}
            onSubmit={() => undefined}
          />
        </I18nProvider>
      ),
      renderToStaticMarkup(
        <I18nProvider initialLang="en">
          <GatewayFormModal
            open={true}
            form={emptyGatewayForm()}
            saving={false}
            modalError="forbidden gateway IP"
            onChange={() => undefined}
            onClose={() => undefined}
            onSubmit={() => undefined}
          />
        </I18nProvider>
      ),
      renderToStaticMarkup(
        <I18nProvider initialLang="en">
          <ChainFormModal
            open={true}
            form={emptyChainForm()}
            nodes={[UNIVERSAL_NODE]}
            gateways={SAMPLE_GATEWAYS}
            saving={false}
            modalError="duplicate chain name"
            onChange={() => undefined}
            onClose={() => undefined}
            onSubmit={() => undefined}
          />
        </I18nProvider>
      )
    ];

    for (const html of modalErrors) {
      expect(html).toContain('class="wg-banner wg-banner-error" role="alert"');
    }
    expect(modalErrors[4]).toContain("socks://");
    expect(modalErrors[4]).toContain("https://");
  });

  it("enforces maxLength=512 on UsersModals note fields and preserves explicit chains on subscription PATCH (#112)", () => {
    const userModalHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <UserAccountModal
          open={true}
          form={emptyUserAccountForm()}
          chains={[]}
          saving={false}
          onChange={() => undefined}
          onClose={() => undefined}
          onSubmit={() => undefined}
        />
      </I18nProvider>
    );
    expect(userModalHtml).toMatch(/id="wg-user-init-sub-note"[^>]*maxLength="512"/i);
    expect(userModalHtml).toMatch(/id="wg-u-note"[^>]*maxLength="512"/i);

    const subModalHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <SubscriptionFormModal
          open={true}
          form={emptySubscriptionForm(1)}
          users={[]}
          chains={[]}
          saving={false}
          onChange={() => undefined}
          onClose={() => undefined}
          onSubmit={() => undefined}
        />
      </I18nProvider>
    );
    expect(subModalHtml).toMatch(/id="wg-sub-note"[^>]*maxLength="512"/i);

    const subWithChains: SubscriptionDTO = {
      id: 77,
      user_id: 5,
      username: "alice",
      user_display_name: "Alice",
      user_status: "active",
      name: "laptop",
      xray_email: "alice-laptop@example.com",
      vless_uuid: "00000000-0000-4000-8000-000000000077",
      sub_token: "tok",
      status: "active",
      traffic_limit_bytes: 10 * 1024 * 1024 * 1024,
      traffic_used_bytes: 0,
      traffic_reset_strategy: "month",
      last_reset_at: null,
      expire_at: "2026-06-01T00:00:00Z",
      chain_ids: [10, 12],
      chains: [
        {
          chain_id: 10,
          chain_name: "eu-nl",
          chain_label: "EU -> NL",
          client_uuid: "00000000-0000-4000-8000-000000000010"
        }
      ],
      note: "original",
      sub_url: "/sub/tok",
      created_at: "2026-05-01T00:00:00Z",
      updated_at: "2026-05-01T00:00:00Z"
    };

    // Editing unrelated note leaves chain_ids undefined
    const untouchedForm = subscriptionToFormState(subWithChains);
    const noteOnlyPatch = buildSubscriptionPatchPayload({
      ...untouchedForm,
      note: "updated note"
    });
    expect(noteOnlyPatch.chain_ids).toBeUndefined();
    expect(noteOnlyPatch.note).toBe("updated note");

    // Editing chainIds sends chain_ids
    const chainsEditedPatch = buildSubscriptionPatchPayload({
      ...untouchedForm,
      chainIds: [10],
      chainsTouched: true
    });
    expect(chainsEditedPatch.chain_ids).toEqual([10]);
  });

  it("covers usersHelpers filtering, user patch payloads, UsersPage views, AuthViews, and SecuritySettingsPanel", () => {
    const users: UserDTO[] = [
      {
        id: 1,
        username: "alice",
        display_name: "Alice Smith",
        telegram_id: "111222",
        status: "active",
        note: "vip",
        subscriptions_count: 1,
        active_subscriptions_count: 1,
        total_traffic_used_bytes: 100,
        total_traffic_limit_bytes: 1000,
        created_at: "2026-05-01T00:00:00Z",
        updated_at: "2026-05-01T00:00:00Z"
      },
      {
        id: 2,
        username: "bob",
        display_name: "",
        telegram_id: "",
        status: "disabled",
        note: "",
        subscriptions_count: 0,
        active_subscriptions_count: 0,
        total_traffic_used_bytes: 0,
        total_traffic_limit_bytes: 0,
        created_at: "2026-05-01T00:00:00Z",
        updated_at: "2026-05-01T00:00:00Z"
      }
    ];
    const subs: SubscriptionDTO[] = [
      {
        id: 10,
        user_id: 1,
        username: "alice",
        user_display_name: "Alice Smith",
        user_status: "active",
        name: "phone",
        xray_email: "alice-phone@example.com",
        vless_uuid: "00000000-0000-4000-8000-000000000010",
        sub_token: "t1",
        status: "active",
        traffic_limit_bytes: 1000,
        traffic_used_bytes: 100,
        traffic_reset_strategy: "month",
        last_reset_at: null,
        expire_at: null,
        chain_ids: [],
        chains: [],
        note: "ios",
        sub_url: "https://sub.example.com/s/t1",
        created_at: "2026-05-01T00:00:00Z",
        updated_at: "2026-05-01T00:00:00Z"
      }
    ];

    const filteredByStatus = filterUsersAndSubscriptions(users, subs, "", "active");
    expect(filteredByStatus.filteredUsers.map((u) => u.username)).toEqual(["alice"]);
    expect(filteredByStatus.filteredSubscriptions).toHaveLength(1);

    const filteredBySearch = filterUsersAndSubscriptions(users, subs, "ios", "active");
    expect(filteredBySearch.filteredUsers.map((u) => u.username)).toEqual(["alice"]);

    const patchUser = buildPatchUserPayload({
      ...userAccountToFormState(users[0]),
      displayName: " Alice Updated ",
      note: " trimmed "
    });
    expect(patchUser.display_name).toBe("Alice Updated");
    expect(patchUser.note).toBe("trimmed");

    const allSubsHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <UsersPage
          api={stubApi}
          initialUsers={users}
          initialSubscriptions={subs}
          initialChains={[]}
          initialViewMode="all-subscriptions"
        />
      </I18nProvider>
    );
    expect(allSubsHtml).not.toContain("wg-users-sync-warning");
    expect(allSubsHtml).toContain("phone");

    const linksLoadingHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <SubscriptionLinksModal
          subscription={subs[0]}
          subData={null}
          loading={true}
          subTab="vless"
          onTabChange={() => undefined}
          onCopy={() => undefined}
          onClose={() => undefined}
        />
      </I18nProvider>
    );
    expect(linksLoadingHtml).toContain("Loading…");

    const linksEmptyHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <SubscriptionLinksModal
          subscription={subs[0]}
          subData={null}
          loading={false}
          subTab="vless"
          onTabChange={() => undefined}
          onCopy={() => undefined}
          onClose={() => undefined}
        />
      </I18nProvider>
    );
    expect(linksEmptyHtml).toContain("No subscription details available.");

    const loginHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <LoginScreen
          api={stubApi}
          theme="dark"
          onToggleTheme={() => undefined}
          initialMessage="Сессия истекла"
          onAuthenticated={() => undefined}
        />
      </I18nProvider>
    );
    expect(loginHtml).toContain("Сессия истекла");

    const sessions: SessionInfoDTO[] = [
      {
        id: 1,
        user_agent: "Mozilla/5.0",
        current: true,
        created_at: "2026-05-01T10:00:00Z",
        last_seen_at: "2026-05-01T12:00:00Z",
        expires_at: "2026-05-08T10:00:00Z"
      },
      {
        id: 2,
        user_agent: "curl/8.0",
        current: false,
        created_at: "2026-05-01T09:00:00Z",
        last_seen_at: "2026-05-01T11:00:00Z",
        expires_at: "2026-05-08T09:00:00Z"
      }
    ];
    const secEnabledHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <SecuritySettingsPanel
          api={stubApi}
          admin={{ id: 1, username: "admin", totp_enabled: true }}
          onAdminUpdated={() => undefined}
          initialSessions={sessions}
        />
      </I18nProvider>
    );
    expect(secEnabledHtml).toContain("Mozilla/5.0");
    expect(secEnabledHtml).toContain("curl/8.0");
    expect(secEnabledHtml).toContain("Current");
    expect(secEnabledHtml).toContain("Revoke Other Sessions");
    expect(secEnabledHtml).toContain("Disable 2FA");

    const secDisabledHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <SecuritySettingsPanel
          api={stubApi}
          admin={{ id: 1, username: "admin", totp_enabled: false }}
          onAdminUpdated={() => undefined}
          initialSessions={sessions}
        />
      </I18nProvider>
    );
    expect(secDisabledHtml).toContain("Set Up TOTP 2FA");
  });

  it("renders clickable node rows, bound provider badges, and provider selectors in NodeFormModal without native select", () => {
    const sampleProviders: ProviderDTO[] = [
      {
        id: 5,
        name: "hetzner-eu",
        kind: "hetzner",
        category: "vm",
        configured_keys: ["api_token"],
        created_at: "2026-04-01T00:00:00Z",
        updated_at: "2026-05-01T00:00:00Z"
      },
      {
        id: 8,
        name: "cf-dns",
        kind: "cloudflare",
        category: "dns",
        configured_keys: ["api_token", "zone_id"],
        created_at: "2026-04-01T00:00:00Z",
        updated_at: "2026-05-01T00:00:00Z"
      }
    ];
    const boundNode: NodeDTO = {
      ...SAMPLE_NODES[0],
      ip_provider_id: 5,
      ip_provider_meta: {
        server_id: "123456",
        location: "fsn1-dc14",
        primary_ip_id: "987654",
        ip_type: "primary",
        primary_ip_id_ipv6: "777888"
      },
      dns_provider_id: 8,
      dns_provider_meta: {
        zone_id: "zone-abc",
        record_name: "edge.example.com"
      }
    };

    const html = renderToStaticMarkup(
      <NodesPage
        api={stubApi}
        initialNodes={[boundNode]}
        initialProviders={sampleProviders}
        initialEditingNode={boundNode}
      />
    );
    expect(html).toContain('class="wg-node-row"');
    expect(html).toContain('tabindex="0"');
    expect(html).toContain('aria-label="Inspect node relay-1"');
    expect(html).toContain("IP: hetzner-eu");
    expect(html).toContain("DNS: cf-dns");
    expect(html).toContain('id="wg-node-ip-provider"');
    expect(html).toContain('id="wg-node-dns-provider"');
    expect(html).toContain('id="wg-node-ip-server-id"');
    expect(html).toContain('id="wg-node-ip-location"');
    expect(html).toContain('id="wg-node-ip-primary-id"');
    expect(html).toContain('id="wg-node-ip-type"');
    expect(html).toContain('id="wg-node-dns-zone"');
    expect(html).toContain('id="wg-node-dns-record"');
    expect(html).not.toContain("<select");
    expect(html.indexOf('id="wg-node-domain"')).toBeLessThan(
      html.indexOf('id="wg-node-ipv4"')
    );
    expect(html.indexOf('id="wg-node-domain"')).toBeLessThan(
      html.indexOf('id="wg-node-wgip"')
    );

    // Round-trip preserve + clearing sends null + {}
    const boundForm = nodeToFormState(boundNode);
    expect(boundForm.ip_provider_id).toBe("5");
    expect(boundForm.ip_meta_server_id).toBe("123456");
    expect(boundForm.ip_meta_extra).toEqual({ primary_ip_id_ipv6: "777888" });
    expect(boundForm.dns_provider_id).toBe("8");
    expect(boundForm.dns_meta_zone_id).toBe("zone-abc");

    const preservedPayload = buildNodePayload(boundForm);
    expect(preservedPayload.ip_provider_id).toBe(5);
    expect(preservedPayload.ip_provider_meta).toEqual({
      primary_ip_id_ipv6: "777888",
      server_id: "123456",
      location: "fsn1-dc14",
      primary_ip_id: "987654",
      ip_type: "primary"
    });
    expect(preservedPayload.dns_provider_id).toBe(8);
    expect(preservedPayload.dns_provider_meta).toEqual({
      zone_id: "zone-abc",
      record_name: "edge.example.com"
    });

    const clearedForm = {
      ...boundForm,
      ip_provider_id: "",
      dns_provider_id: ""
    };
    const clearedPayload = buildNodePayload(clearedForm);
    expect(clearedPayload.ip_provider_id).toBeNull();
    expect(clearedPayload.ip_provider_meta).toEqual({});
    expect(clearedPayload.dns_provider_id).toBeNull();
    expect(clearedPayload.dns_provider_meta).toEqual({});

    // Create without providers omits provider fields cleanly
    const freshCreate = emptyNodeForm();
    freshCreate.name = "node-fresh";
    const freshPayload = buildNodePayload(freshCreate);
    expect("ip_provider_id" in freshPayload).toBe(false);
    expect("ip_provider_meta" in freshPayload).toBe(false);
    expect("dns_provider_id" in freshPayload).toBe(false);
    expect("dns_provider_meta" in freshPayload).toBe(false);

    // Both location and datacenter present: preserve datacenter in ip_meta_extra
    const dualLocNode: NodeDTO = {
      ...boundNode,
      ip_provider_meta: {
        server_id: "123456",
        location: "fsn1",
        datacenter: "fsn1-dc14"
      }
    };
    const dualLocForm = nodeToFormState(dualLocNode);
    expect(dualLocForm.ip_meta_location).toBe("fsn1");
    expect(dualLocForm.ip_meta_extra).toEqual({ datacenter: "fsn1-dc14" });
    expect(buildNodePayload(dualLocForm).ip_provider_meta).toEqual({
      datacenter: "fsn1-dc14",
      server_id: "123456",
      location: "fsn1"
    });

    // Only datacenter present: treat as location fallback without duplicating
    const dcOnlyNode: NodeDTO = {
      ...boundNode,
      ip_provider_meta: {
        server_id: "123456",
        datacenter: "nbg1-dc3"
      }
    };
    const dcOnlyForm = nodeToFormState(dcOnlyNode);
    expect(dcOnlyForm.ip_meta_location).toBe("nbg1-dc3");
    expect(dcOnlyForm.ip_meta_extra).toEqual({});
    expect(buildNodePayload(dcOnlyForm).ip_provider_meta).toEqual({
      server_id: "123456",
      location: "nbg1-dc3"
    });
  });

  it("keeps EN and RU i18n dictionaries 100% symmetrical, non-empty, and free of device wording on Users", () => {
    const collectLeafKeys = (obj: Record<string, unknown>, prefix = ""): string[] => {
      const out: string[] = [];
      for (const [k, v] of Object.entries(obj)) {
        const path = prefix ? `${prefix}.${k}` : k;
        if (typeof v === "string") {
          expect(v.trim().length, `Empty i18n value for ${path}`).toBeGreaterThan(0);
          out.push(path);
        } else if (v && typeof v === "object") {
          out.push(...collectLeafKeys(v as Record<string, unknown>, path));
        }
      }
      return out.sort();
    };

    const enKeys = collectLeafKeys(en);
    const ruKeys = collectLeafKeys(ru);
    expect(ruKeys).toEqual(enKeys);

    // Users namespace has zero "device" / "устройств" framing across EN & RU
    for (const [key, val] of Object.entries(en.users)) {
      expect(val.toLowerCase(), `en.users.${key} should not contain device`).not.toContain(
        "device"
      );
    }
    for (const [key, val] of Object.entries(ru.users)) {
      expect(val.toLowerCase(), `ru.users.${key} should not contain устройств`).not.toContain(
        "устройств"
      );
    }
  });
});
