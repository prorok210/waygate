import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { WaygateApiClient } from "../api/client";
import type {
  AlertEventDTO,
  AlertRuleDTO,
  AuditLogDTO,
  IPCheckDTO,
  IPRotationDTO,
  IPRotationState,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  NodeDTO,
  ProviderDTO,
  SessionInfoDTO,
  SlotDTO,
  SubscriptionDTO,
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
import { LoginScreen, SecuritySettingsModal } from "../components/AuthViews";
import { SafeQrImage } from "../components/SafeQrImage";
import {
  ALERT_METRIC_LABELS,
  isRuleMuted,
  METRIC_OPTIONS,
  refreshDashboardWithSeries,
  resolveRefreshedTimeseries
} from "./dashboardHelpers";
import { DashboardPage } from "./DashboardPage";
import {
  buildLatestByNodeFamily,
  buildRotationPlanPayload,
  canCutoverRotation,
  canGateRotation,
  canRollbackRotation,
  canVerifyRotation,
  fetchIpChecksHistory,
  fetchLatestIpChecksForNodes,
  IP_CHECKS_HISTORY_LIMIT,
  IP_CHECKS_LATEST_GLOBAL_LIMIT,
  parseFilterNodeId,
  PROVIDER_FIELDS
} from "./ipProvidersHelpers";
import { IpProvidersPage } from "./IpProvidersPage";
import {
  applyRealityKeypairToForm,
  buildNodePayload,
  createNodeModalController,
  downloadAndSaveBackup,
  emptyNodeForm,
  generateAndApplyRealityKeypair,
  nodeToFormState,
  sendTelegramTestNotification,
  triggerBlobDownload,
  type NodeFormState
} from "./nodesAuditHelpers";
import { NodesAuditPage } from "./NodesAuditPage";
import { UpstreamsPage } from "./UpstreamsPage";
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
    client_transport: "xhttp",
    target_exit_node_id: null,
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
    client_transport: "xhttp",
    target_exit_node_id: null,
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

    const totpStepHtml = renderToStaticMarkup(
      <LoginScreen
        api={stubApi}
        theme="dark"
        onToggleTheme={() => undefined}
        onAuthenticated={() => undefined}
        initialChallengeToken="challenge-fixture"
      />
    );
    expect(totpStepHtml).toContain('placeholder="123456 или XXXX-XXXX-XXXX-XXXX"');
    expect(totpStepHtml).not.toContain('placeholder="123456 или XXXX-XXXX"');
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

  it("renders SafeQrImage safely during TOTP setup when qr_svg is provided, blocks unsafe SVG, and stays backwards-compatible when absent", () => {
    const validQrSvg =
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 29 29"><rect width="100%" height="100%" fill="#ffffff"/><path fill="#000000" d="M2 2h5v5h-5z"/></svg>';

    const withQrHtml = renderToStaticMarkup(
      <SecuritySettingsModal
        open={true}
        admin={{ id: 1, username: "operator", totp_enabled: false }}
        api={stubApi}
        onClose={() => undefined}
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
    expect(withQrHtml).toContain(
      "otpauth://totp/waygate:operator?secret=AAAA2222BBBB3333&amp;issuer=waygate"
    );
    expect(withQrHtml).toContain('alt="TOTP QR"');
    expect(withQrHtml).toContain("data:image/svg+xml;charset=utf-8,");

    const maliciousQrHtml = renderToStaticMarkup(
      <SecuritySettingsModal
        open={true}
        admin={{ id: 1, username: "operator", totp_enabled: false }}
        api={stubApi}
        onClose={() => undefined}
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
    expect(maliciousQrHtml).toContain("отклонён проверкой безопасности");
    expect(maliciousQrHtml).toContain("AAAA2222BBBB3333");

    const withoutQrHtml = renderToStaticMarkup(
      <SecuritySettingsModal
        open={true}
        admin={{ id: 1, username: "operator", totp_enabled: false }}
        api={stubApi}
        onClose={() => undefined}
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
    expect(withoutQrHtml).not.toContain("отклонён проверкой безопасности");
  });

  it("renders password change form (with conditional 2FA input) and active sessions management", async () => {
    const sampleSessions: SessionInfoDTO[] = [
      {
        id: 1,
        current: true,
        user_agent: "Mozilla/5.0 WaygateOperator/1.0",
        created_at: "2026-05-01T08:00:00Z",
        last_seen_at: "2026-05-01T12:00:00Z",
        expires_at: "2026-05-08T08:00:00Z"
      },
      {
        id: 2,
        current: false,
        user_agent: "Mozilla/5.0 SecondaryLaptop/2.0",
        created_at: "2026-05-01T07:00:00Z",
        last_seen_at: "2026-05-01T09:15:00Z",
        expires_at: "2026-05-08T07:00:00Z"
      }
    ];

    const noTotpHtml = renderToStaticMarkup(
      <SecuritySettingsModal
        open={true}
        admin={{ id: 1, username: "operator", totp_enabled: false }}
        api={stubApi}
        onClose={() => undefined}
        onAdminUpdated={() => undefined}
        initialSessions={sampleSessions}
      />
    );
    expect(noTotpHtml).toContain("Смена пароля");
    expect(noTotpHtml).toContain('id="wg-pwd-current"');
    expect(noTotpHtml).toContain('id="wg-pwd-new"');
    expect(noTotpHtml).toContain('id="wg-pwd-confirm"');
    expect(noTotpHtml).not.toContain('id="wg-pwd-totp"');
    expect(noTotpHtml).toContain("Активные сессии");
    expect(noTotpHtml).toContain("Mozilla/5.0 WaygateOperator/1.0");
    expect(noTotpHtml).toContain("Mozilla/5.0 SecondaryLaptop/2.0");
    expect(noTotpHtml).toContain("Текущая");
    expect(noTotpHtml).toContain("Завершить остальные сессии");
    // Exactly one per-row "Завершить" button (only for non-current session id=2)
    expect(noTotpHtml.match(/>Завершить<\/button>/g)).toHaveLength(1);

    const withTotpHtml = renderToStaticMarkup(
      <SecuritySettingsModal
        open={true}
        admin={{ id: 1, username: "operator", totp_enabled: true }}
        api={stubApi}
        onClose={() => undefined}
        onAdminUpdated={() => undefined}
        initialSessions={[sampleSessions[0]]}
      />
    );
    expect(withTotpHtml).toContain('id="wg-pwd-totp"');
    const pwdTotpInput = withTotpHtml.match(/<input[^>]*id="wg-pwd-totp"[^>]*>/);
    expect(pwdTotpInput).not.toBeNull();
    expect(pwdTotpInput?.[0]).toContain("required");
    // No non-current sessions -> no per-row "Завершить" button
    expect(withTotpHtml.match(/>Завершить<\/button>/g)).toBeNull();

    // Client-side password mismatch validation rejects before making any API request
    const mismatch = buildChangePasswordPayload({
      currentPassword: "old-example-password",
      newPassword: "new-example-password",
      confirmPassword: "different-password",
      totpEnabled: false,
      totpCode: ""
    });
    expect(mismatch.payload).toBeNull();
    expect(mismatch.error).toContain("не совпадают");

    const calls: Array<{ method: string; url: string; body: unknown }> = [];
    let currentSessions = [...sampleSessions];
    const mockApi = new WaygateApiClient({
      fetchImpl: (input, init) => {
        const url = requestInputToUrl(input);
        const method = (init?.method ?? "GET").toUpperCase();
        const body: unknown =
          typeof init?.body === "string" ? (JSON.parse(init.body) as unknown) : undefined;
        calls.push({ method, url, body });

        if (url === "/api/v1/auth/change-password" && method === "POST") {
          return Promise.resolve(
            new Response(
              JSON.stringify({ ok: true, csrf_token: "csrf-after-password-change" }),
              { status: 200, headers: { "content-type": "application/json" } }
            )
          );
        }
        if (url === "/api/v1/auth/sessions/2" && method === "DELETE") {
          currentSessions = currentSessions.filter((s) => s.id !== 2);
          return Promise.resolve(
            new Response(JSON.stringify({ ok: true }), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        if (url === "/api/v1/auth/sessions/revoke-others" && method === "POST") {
          const removed = currentSessions.filter((s) => !s.current).length;
          currentSessions = currentSessions.filter((s) => s.current);
          return Promise.resolve(
            new Response(JSON.stringify({ revoked: removed }), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        if (url === "/api/v1/auth/sessions" && method === "GET") {
          return Promise.resolve(
            new Response(JSON.stringify({ items: currentSessions }), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        return Promise.resolve(new Response("{}", { status: 404 }));
      }
    });
    mockApi.setCsrfToken("csrf-initial");

    // Mismatched passwords must not call backend
    const mismatchResult = await submitChangePassword(mockApi, {
      currentPassword: "old-example-password",
      newPassword: "new-example-password",
      confirmPassword: "wrong-confirm-password",
      totpEnabled: true,
      totpCode: "123456"
    });
    expect(mismatchResult.ok).toBe(false);
    expect(calls).toHaveLength(0);

    // Blank / whitespace-only TOTP code must be blocked client-side when 2FA is enabled
    for (const blankCode of ["", "   \t  "]) {
      const missingTotp = buildChangePasswordPayload({
        currentPassword: "old-example-password",
        newPassword: "new-example-password",
        confirmPassword: "new-example-password",
        totpEnabled: true,
        totpCode: blankCode
      });
      expect(missingTotp.payload).toBeNull();
      expect(missingTotp.error).toContain("2FA");

      const blockedResult = await submitChangePassword(mockApi, {
        currentPassword: "old-example-password",
        newPassword: "new-example-password",
        confirmPassword: "new-example-password",
        totpEnabled: true,
        totpCode: blankCode
      });
      expect(blockedResult.ok).toBe(false);
      expect(blockedResult.error).toContain("2FA");
    }
    expect(calls).toHaveLength(0);

    // When 2FA is disabled, empty TOTP code remains valid and omits totp_code
    const noTotpPayload = buildChangePasswordPayload({
      currentPassword: "old-example-password",
      newPassword: "new-example-password",
      confirmPassword: "new-example-password",
      totpEnabled: false,
      totpCode: ""
    });
    expect(noTotpPayload.error).toBeNull();
    expect(noTotpPayload.payload).toEqual({
      current_password: "old-example-password",
      new_password: "new-example-password"
    });

    // Valid password change with 2FA submits payload and rotates CSRF token
    const okResult = await submitChangePassword(mockApi, {
      currentPassword: "old-example-password",
      newPassword: "new-example-password",
      confirmPassword: "new-example-password",
      totpEnabled: true,
      totpCode: " 654321 "
    });
    expect(okResult).toEqual({ ok: true, error: null });
    expect(mockApi.getCsrfToken()).toBe("csrf-after-password-change");
    expect(calls[0]).toEqual({
      method: "POST",
      url: "/api/v1/auth/change-password",
      body: {
        current_password: "old-example-password",
        new_password: "new-example-password",
        totp_code: "654321"
      }
    });

    // Revoking a single non-current session refreshes the list
    const afterSingleRevoke = await revokeSessionAndRefresh(mockApi, 2);
    expect(afterSingleRevoke).toHaveLength(1);
    expect(afterSingleRevoke[0].current).toBe(true);

    // Re-add two secondary sessions and test revoke-others + refresh
    currentSessions = [
      sampleSessions[0],
      sampleSessions[1],
      { ...sampleSessions[1], id: 3, user_agent: "Tablet/1.0" }
    ];
    const afterRevokeOthers = await revokeOtherSessionsAndRefresh(mockApi);
    expect(afterRevokeOthers.revoked).toBe(2);
    expect(afterRevokeOthers.sessions).toHaveLength(1);
    expect(afterRevokeOthers.sessions[0].id).toBe(1);
  });

  it("refreshes active sessions after TOTP enable/disable succeed and skips refresh on error", async () => {
    let sessionsOnServer: SessionInfoDTO[] = [
      {
        id: 1,
        current: true,
        user_agent: "Mozilla/5.0 Primary/1.0",
        created_at: "2026-05-01T08:00:00Z",
        last_seen_at: "2026-05-01T12:00:00Z",
        expires_at: "2026-05-08T08:00:00Z"
      },
      {
        id: 2,
        current: false,
        user_agent: "Mozilla/5.0 StaleDevice/1.0",
        created_at: "2026-05-01T07:00:00Z",
        last_seen_at: "2026-05-01T09:00:00Z",
        expires_at: "2026-05-08T07:00:00Z"
      }
    ];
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
          // Backend revokes other sessions and rotates current session ID on enable
          sessionsOnServer = [{ ...sessionsOnServer[0], id: 10, current: true }];
          return Promise.resolve(
            new Response(
              JSON.stringify({
                totp_enabled: true,
                recovery_codes: ["AAAA-BBBB-CCCC-DDDD"],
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
          // Backend rotates session ID again on disable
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

    // Enable TOTP refreshes sessions so revoked/rotated entries stay accurate
    const enableRes = await enableTotpAndRefreshSessions(totpApi, " 123456 ", loadSessionsSpy);
    await Promise.all(refreshPromises);
    expect(enableRes.totp_enabled).toBe(true);
    expect(totpApi.getCsrfToken()).toBe("csrf-after-totp-enable");
    expect(loadSessionsSpy).toHaveBeenCalledTimes(1);
    expect(displayedSessions).toHaveLength(1);
    expect(displayedSessions[0].id).toBe(10);

    // Disable TOTP also refreshes sessions
    const disableRes = await disableTotpAndRefreshSessions(
      totpApi,
      "example-password",
      " 654321 ",
      loadSessionsSpy
    );
    await Promise.all(refreshPromises);
    expect(disableRes.totp_enabled).toBe(false);
    expect(totpApi.getCsrfToken()).toBe("csrf-after-totp-disable");
    expect(loadSessionsSpy).toHaveBeenCalledTimes(2);
    expect(displayedSessions).toHaveLength(1);
    expect(displayedSessions[0].id).toBe(20);

    // Failed enable/disable must NOT invoke loadSessions
    failNextTotp = true;
    await expect(
      enableTotpAndRefreshSessions(totpApi, "000000", loadSessionsSpy)
    ).rejects.toThrow("bad totp");
    await expect(
      disableTotpAndRefreshSessions(totpApi, "example-password", "000000", loadSessionsSpy)
    ).rejects.toThrow("bad totp");
    expect(loadSessionsSpy).toHaveBeenCalledTimes(2);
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
      active_users: 19,
      total_subscriptions: 25,
      active_subscriptions: 19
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

  it("treats expired muted_until as unmuted and active future muted_until as muted", () => {
    const fixedNow = Date.parse("2026-06-01T12:00:00Z");
    expect(isRuleMuted({ muted_until: null }, fixedNow)).toBe(false);
    expect(isRuleMuted({ muted_until: "" }, fixedNow)).toBe(false);
    expect(isRuleMuted({ muted_until: "not-a-timestamp" }, fixedNow)).toBe(false);
    expect(isRuleMuted({ muted_until: "2026-06-01T11:59:59Z" }, fixedNow)).toBe(false);
    expect(isRuleMuted({ muted_until: "2026-06-01T12:00:00Z" }, fixedNow)).toBe(false);
    expect(isRuleMuted({ muted_until: "2026-06-01T12:00:01Z" }, fixedNow)).toBe(true);

    const expiredRule: AlertRuleDTO = {
      id: 11,
      name: "Expired Mute Rule",
      metric: "cpu_pct",
      operator: ">=",
      threshold: 90,
      duration_sec: 60,
      severity: "warning",
      enabled: true,
      muted_until: "2020-01-01T00:00:00Z"
    };
    const expiredHtml = renderToStaticMarkup(
      <DashboardPage
        api={stubApi}
        initialSummary={{
          nodes: [],
          active_alerts_count: 0,
          total_users: 0,
          active_users: 0,
          total_subscriptions: 0,
          active_subscriptions: 0
        }}
        initialRules={[expiredRule]}
        initialEvents={[]}
      />
    );
    expect(expiredHtml).toContain("Expired Mute Rule");
    expect(expiredHtml).toContain("Mute 1ч");
    expect(expiredHtml).not.toContain("Unmute");
    expect(expiredHtml).not.toContain("mute до 2020-01-01");

    const activeMuteRule: AlertRuleDTO = {
      ...expiredRule,
      id: 12,
      name: "Active Mute Rule",
      muted_until: "2099-01-01T00:00:00Z"
    };
    const activeMuteHtml = renderToStaticMarkup(
      <DashboardPage
        api={stubApi}
        initialSummary={{
          nodes: [],
          active_alerts_count: 0,
          total_users: 0,
          active_users: 0,
          total_subscriptions: 0,
          active_subscriptions: 0
        }}
        initialRules={[activeMuteRule]}
        initialEvents={[]}
      />
    );
    expect(activeMuteHtml).toContain("Active Mute Rule");
    expect(activeMuteHtml).toContain("Unmute");
    expect(activeMuteHtml).toContain("mute до 2099-01-01 00:00:00 UTC");
    expect(activeMuteHtml).not.toContain("Mute 1ч");
  });

  it("refreshes both dashboard data and active node timeseries on Refresh", async () => {
    const requestedUrls: string[] = [];
    const mockApi = new WaygateApiClient({
      fetchImpl: (input) => {
        const url = requestInputToUrl(input);
        requestedUrls.push(url);
        if (url === "/api/v1/metrics/summary") {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                nodes: [
                  {
                    node_id: 2,
                    name: "exit-1",
                    role: "exit",
                    enabled: true,
                    xray_up: true,
                    active_users: 5,
                    cpu_pct: 15,
                    mem_used_bytes: 256,
                    mem_total_bytes: 1024,
                    net_rx_bps: 100,
                    net_tx_bps: 200,
                    disk_used_pct: 20,
                    load1: 0.2,
                    last_seen_at: "2026-06-01T12:00:00Z",
                    last_xray_version: "25.3.6",
                    last_error: ""
                  }
                ],
                active_alerts_count: 0,
                total_users: 5,
                active_users: 5,
                total_subscriptions: 5,
                active_subscriptions: 5
              }),
              { status: 200, headers: { "content-type": "application/json" } }
            )
          );
        }
        if (url === "/api/v1/alerts/rules") {
          return Promise.resolve(
            new Response(JSON.stringify({ items: [] }), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        if (url.startsWith("/api/v1/alerts/events")) {
          return Promise.resolve(
            new Response(JSON.stringify({ items: [] }), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        if (url.startsWith("/api/v1/metrics/timeseries")) {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                node_id: 2,
                range: "24h",
                points: [
                  {
                    ts: 1714560000,
                    cpu_pct: 15,
                    mem_used_bytes: 256,
                    mem_total_bytes: 1024,
                    net_rx_bps: 100,
                    net_tx_bps: 200,
                    disk_used_pct: 20,
                    load1: 0.2,
                    xray_up_ratio: 1,
                    active_users: 5
                  }
                ]
              }),
              { status: 200, headers: { "content-type": "application/json" } }
            )
          );
        }
        return Promise.resolve(new Response("{}", { status: 404 }));
      }
    });

    const refreshed = await refreshDashboardWithSeries(mockApi, {
      eventStateFilter: "firing",
      selectedNodeId: 2,
      range: "24h"
    });

    expect(requestedUrls).toContain("/api/v1/metrics/summary");
    expect(requestedUrls).toContain("/api/v1/alerts/rules");
    expect(requestedUrls).toContain("/api/v1/alerts/events?state=firing&limit=50");
    expect(requestedUrls).toContain("/api/v1/metrics/timeseries?node_id=2&range=24h");
    expect(refreshed.nextNodeId).toBe(2);
    expect(refreshed.timeseries?.node_id).toBe(2);
    expect(refreshed.timeseries?.range).toBe("24h");
    expect(refreshed.timeseries?.points).toHaveLength(1);
    expect(refreshed.timeseriesError).toBeNull();

    // When a previously selected node no longer exists, Refresh falls back to first available node.
    requestedUrls.length = 0;
    const fallbackRefreshed = await refreshDashboardWithSeries(mockApi, {
      eventStateFilter: "all",
      selectedNodeId: 999,
      range: "24h"
    });
    expect(fallbackRefreshed.nextNodeId).toBe(2);
    expect(requestedUrls).toContain("/api/v1/metrics/timeseries?node_id=2&range=24h");
  });

  it("clears stale timeseries when selected node disappears and fallback series fetch fails", async () => {
    const staleDeletedNodeSeries: MetricsTimeseriesDTO = {
      node_id: 1,
      range: "1h",
      points: [
        {
          ts: 1714560000,
          cpu_pct: 91.5,
          mem_used_bytes: 900,
          mem_total_bytes: 1024,
          net_rx_bps: 500,
          net_tx_bps: 700,
          disk_used_pct: 64,
          load1: 1.8,
          xray_up_ratio: 1,
          active_users: 9
        }
      ]
    };

    const failingFallbackApi = new WaygateApiClient({
      fetchImpl: (input) => {
        const url = requestInputToUrl(input);
        if (url === "/api/v1/metrics/summary") {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                nodes: [
                  {
                    node_id: 2,
                    name: "exit-1",
                    role: "exit",
                    enabled: true,
                    xray_up: true,
                    active_users: 3,
                    cpu_pct: 12,
                    mem_used_bytes: 128,
                    mem_total_bytes: 1024,
                    net_rx_bps: 50,
                    net_tx_bps: 60,
                    disk_used_pct: 15,
                    load1: 0.1,
                    last_seen_at: "2026-06-01T12:00:00Z",
                    last_xray_version: "25.3.6",
                    last_error: ""
                  }
                ],
                active_alerts_count: 0,
                total_users: 3,
                active_users: 3,
                total_subscriptions: 3,
                active_subscriptions: 3
              }),
              { status: 200, headers: { "content-type": "application/json" } }
            )
          );
        }
        if (url === "/api/v1/alerts/rules" || url.startsWith("/api/v1/alerts/events")) {
          return Promise.resolve(
            new Response(JSON.stringify({ items: [] }), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        if (url.startsWith("/api/v1/metrics/timeseries")) {
          return Promise.resolve(
            new Response(
              JSON.stringify({ code: "internal_error", error: "timeseries unavailable" }),
              { status: 500, headers: { "content-type": "application/json" } }
            )
          );
        }
        return Promise.resolve(new Response("{}", { status: 404 }));
      }
    });

    const refreshed = await refreshDashboardWithSeries(failingFallbackApi, {
      eventStateFilter: "all",
      selectedNodeId: 1,
      range: "1h"
    });
    expect(refreshed.nextNodeId).toBe(2);
    expect(refreshed.timeseries).toBeNull();
    expect(refreshed.timeseriesError).toContain("timeseries unavailable");

    // Deleted node's stale chart MUST be cleared instead of remaining under fallback node 2.
    expect(resolveRefreshedTimeseries(staleDeletedNodeSeries, 1, refreshed)).toBeNull();

    // Empty cluster (nextNodeId === null) MUST also clear timeseries.
    expect(
      resolveRefreshedTimeseries(staleDeletedNodeSeries, 1, {
        nextNodeId: null,
        timeseries: null
      })
    ).toBeNull();

    // Transient fetch failure for the SAME node preserves its existing chart.
    expect(
      resolveRefreshedTimeseries(staleDeletedNodeSeries, 1, {
        nextNodeId: 1,
        timeseries: null
      })
    ).toBe(staleDeletedNodeSeries);

    // Successful fallback fetch replaces stale chart with the fallback node's series.
    const fallbackSeries: MetricsTimeseriesDTO = {
      node_id: 2,
      range: "1h",
      points: []
    };
    expect(
      resolveRefreshedTimeseries(staleDeletedNodeSeries, 1, {
        nextNodeId: 2,
        timeseries: fallbackSeries
      })
    ).toBe(fallbackSeries);
  });

  it("exposes cert_expiry_days in alert metric selector and label map", () => {
    expect(ALERT_METRIC_LABELS.cert_expiry_days).toBe("Срок mTLS-сертификата (дни)");
    expect(METRIC_OPTIONS).toContainEqual({
      value: "cert_expiry_days",
      label: "Срок mTLS-сертификата (дни)"
    });

    const certRule: AlertRuleDTO = {
      id: 41,
      name: "mTLS Cert Expiring",
      metric: "cert_expiry_days",
      operator: "<",
      threshold: 14,
      duration_sec: 0,
      severity: "critical",
      enabled: true,
      muted_until: null
    };

    const html = renderToStaticMarkup(
      <DashboardPage
        api={stubApi}
        initialSummary={{
          nodes: [],
          active_alerts_count: 0,
          total_users: 0,
          active_users: 0,
          total_subscriptions: 0,
          active_subscriptions: 0
        }}
        initialRules={[certRule]}
        initialEvents={[]}
        initialRuleModalOpen={true}
      />
    );

    expect(html).toContain("cert_expiry_days &lt; 14");
    expect(html).toContain("Срок mTLS-сертификата (дни)");
    expect(html).toContain(
      '<option value="cert_expiry_days">Срок mTLS-сертификата (дни)</option>'
    );
  });
});

describe("UsersPage and SafeQrImage", () => {
  it("renders users table, quick actions, and XSS-safe subscription QR modal", () => {
    const user: SubscriptionDTO = {
      id: 1,
      user_id: 1,
      username: "alice",
      user_display_name: "Alice",
      user_status: "active",
      name: "default",
      xray_email: "alice/default",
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
        html: "https://sub.example.com/s/sub-tok-example-1?format=html",
        json: "https://sub.example.com/s/sub-tok-example-1?format=json"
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

  it('allows arbitrary fractional GiB traffic limits via step="any" in user modal', () => {
    const fractionalUser: SubscriptionDTO = {
      id: 7,
      user_id: 7,
      username: "bob",
      user_display_name: "Bob",
      user_status: "active",
      name: "default",
      xray_email: "bob/default",
      vless_uuid: "22222222-3333-4444-8555-666666666666",
      sub_token: "sub-tok-example-7",
      sub_url: "https://sub.example.com/s/sub-tok-example-7",
      status: "active",
      traffic_limit_bytes: Math.round(10.25 * 1024 * 1024 * 1024),
      traffic_used_bytes: 0,
      traffic_reset_strategy: "month",
      last_reset_at: null,
      expire_at: null,
      assigned_slot: 0,
      allow_direct: true,
      note: "",
      created_at: "2026-04-01T00:00:00Z",
      updated_at: "2026-05-01T00:00:00Z"
    };

    const editHtml = renderToStaticMarkup(
      <UsersPage
        api={stubApi}
        initialUsers={[fractionalUser]}
        initialEditingUser={fractionalUser}
      />
    );
    expect(editHtml).toContain('id="wg-user-limit"');
    expect(editHtml).toContain('step="any"');
    expect(editHtml).not.toContain('step="0.5"');
    expect(editHtml).toContain('value="10.25"');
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

    const html = renderToStaticMarkup(<UpstreamsPage api={stubApi} initialSlots={slots} />);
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
      <NodesAuditPage api={stubApi} initialNodes={SAMPLE_NODES} initialAudit={audit} />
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
    expect(html).toContain('placeholder="target_id"');
  });

  it("defaults cover_tls_port to 9443 on new nodes and sends empty strings on PATCH when clearing optional fields", () => {
    const fresh = emptyNodeForm();
    expect(fresh.cover_tls_port).toBe("9443");

    const createModalHtml = renderToStaticMarkup(
      <NodesAuditPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialAudit={[]}
        initialModalOpen={true}
      />
    );
    expect(createModalHtml).toContain('id="wg-node-cover"');
    expect(createModalHtml).toContain('value="9443"');

    // On POST (id === null), empty optional strings remain omitted (undefined)
    const createPayload = buildNodePayload(
      {
        ...fresh,
        name: "relay-new",
        reality_sni: "new.example.com"
      },
      {}
    );
    expect(createPayload.cover_tls_port).toBe(9443);
    expect(createPayload.public_ipv4).toBeUndefined();
    expect(createPayload.public_ipv6).toBeUndefined();
    expect(createPayload.reality_dest).toBeUndefined();
    expect(createPayload.reality_short_id).toBeUndefined();
    expect(createPayload.host_label_base).toBeUndefined();

    // On PATCH (id !== null), clearing optional fields MUST send "" (not undefined)
    const clearedEditForm = {
      ...nodeToFormState(SAMPLE_NODES[1]),
      public_ipv4: "   ",
      public_ipv6: "",
      reality_dest: "",
      reality_short_id: " ",
      host_label_base: "",
      reality_private_key: ""
    };
    const patchPayload = buildNodePayload(clearedEditForm, {});
    expect(patchPayload.public_ipv4).toBe("");
    expect(patchPayload.public_ipv6).toBe("");
    expect(patchPayload.reality_dest).toBe("");
    expect(patchPayload.reality_short_id).toBe("");
    expect(patchPayload.host_label_base).toBe("");
    // Write-only private key stays omitted when blank so existing key is preserved
    expect(patchPayload.reality_private_key).toBeUndefined();

    // Verify JSON serialization retains cleared fields for PATCH
    const serialized = JSON.parse(JSON.stringify(patchPayload)) as Record<string, unknown>;
    expect(serialized).toMatchObject({
      public_ipv4: "",
      public_ipv6: "",
      reality_dest: "",
      reality_short_id: "",
      host_label_base: ""
    });
    expect("reality_private_key" in serialized).toBe(false);

    // Switching external -> self_steal on PATCH also clears reality_dest to ""
    const switchedModePayload = buildNodePayload(
      {
        ...nodeToFormState(SAMPLE_NODES[1]),
        reality_mode: "self_steal"
      },
      {}
    );
    expect(switchedModePayload.reality_dest).toBe("");
  });

  it("renders client_transport badges, relay target exit name, operational toolbar, keygen button, and role-scoped target exit selector", () => {
    const waveCNodes: NodeDTO[] = [
      {
        ...SAMPLE_NODES[0],
        client_transport: "vision",
        target_exit_node_id: 2
      },
      {
        ...SAMPLE_NODES[1],
        client_transport: "xhttp",
        target_exit_node_id: null
      }
    ];

    const tableHtml = renderToStaticMarkup(
      <NodesAuditPage api={stubApi} initialNodes={waveCNodes} initialAudit={[]} />
    );
    expect(tableHtml).toContain("Тест Telegram");
    expect(tableHtml).toContain("Скачать бэкап БД");
    expect(tableHtml).toContain("vision");
    expect(tableHtml).toContain("xhttp");
    expect(tableHtml).toContain("exit: exit-1");

    // Relay create/edit modal shows keygen button, client_transport select, and target_exit_node_id select with only exit nodes
    const relayEditHtml = renderToStaticMarkup(
      <NodesAuditPage
        api={stubApi}
        initialNodes={waveCNodes}
        initialAudit={[]}
        initialEditingNode={waveCNodes[0]}
      />
    );
    expect(relayEditHtml).toContain("Сгенерировать ключи");
    expect(relayEditHtml).toContain('id="wg-node-transport"');
    expect(relayEditHtml).toContain("XHTTP (по умолчанию)");
    expect(relayEditHtml).toContain("Vision TCP / sing-box 1.12+");
    expect(relayEditHtml).toContain('id="wg-node-target-exit"');
    expect(relayEditHtml).toContain("Авто (основной Exit)");

    const exitSelectMatch = relayEditHtml.match(
      /<select id="wg-node-target-exit"[\s\S]*?<\/select>/
    );
    expect(exitSelectMatch).not.toBeNull();
    expect(exitSelectMatch?.[0]).toContain('value="2"');
    expect(exitSelectMatch?.[0]).toContain("exit-1");
    expect(exitSelectMatch?.[0]).not.toContain("relay-1");

    // Exit node modal hides target_exit_node_id selector
    const exitEditHtml = renderToStaticMarkup(
      <NodesAuditPage
        api={stubApi}
        initialNodes={waveCNodes}
        initialAudit={[]}
        initialEditingNode={waveCNodes[1]}
      />
    );
    expect(exitEditHtml).toContain("Сгенерировать ключи");
    expect(exitEditHtml).toContain('id="wg-node-transport"');
    expect(exitEditHtml).not.toContain('id="wg-node-target-exit"');
  });

  it("populates REALITY keypair via keygen, builds client_transport & target_exit_node_id payloads, and executes Telegram test and backup download", async () => {
    const mockApi = new WaygateApiClient({
      fetchImpl: (input, init) => {
        const url = requestInputToUrl(input);
        const method = (init?.method ?? "GET").toUpperCase();
        if (url === "/api/v1/nodes/reality-keygen" && method === "POST") {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                private_key: "fixture-generated-priv",
                public_key: "fixture-generated-pub",
                short_id: "deadbeef01020304"
              }),
              { status: 200, headers: { "content-type": "application/json" } }
            )
          );
        }
        if (url === "/api/v1/notify/test" && method === "POST") {
          return Promise.resolve(
            new Response(JSON.stringify({ ok: true, sent_to: 3 }), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        if (url === "/api/v1/system/backup" && method === "POST") {
          return Promise.resolve(
            new Response(new Uint8Array([1, 2, 3, 4]), {
              status: 200,
              headers: {
                "content-type": "application/octet-stream",
                "content-disposition": 'attachment; filename="waygate-backup.db"'
              }
            })
          );
        }
        return Promise.resolve(new Response("{}", { status: 404 }));
      }
    });
    mockApi.setCsrfToken("csrf-ops");

    // Keygen populates private_key, public_key, short_id without clobbering other fields
    const baseForm = {
      ...emptyNodeForm(),
      name: "relay-vision",
      reality_sni: "relay.example.com",
      client_transport: "vision" as const,
      target_exit_node_id: "2"
    };
    const populatedForm = await generateAndApplyRealityKeypair(mockApi, baseForm);
    expect(populatedForm.name).toBe("relay-vision");
    expect(populatedForm.reality_private_key).toBe("fixture-generated-priv");
    expect(populatedForm.reality_public_key).toBe("fixture-generated-pub");
    expect(populatedForm.reality_short_id).toBe("deadbeef01020304");

    // Pure helper preserves existing values too
    const manualApplied = applyRealityKeypairToForm(baseForm, {
      private_key: "k-priv",
      public_key: "k-pub",
      short_id: "11223344"
    });
    expect(manualApplied.reality_short_id).toBe("11223344");

    // Relay with explicit exit node id
    const relayPayload = buildNodePayload(populatedForm, {});
    expect(relayPayload.client_transport).toBe("vision");
    expect(relayPayload.target_exit_node_id).toBe(2);
    expect(relayPayload.reality_private_key).toBe("fixture-generated-priv");

    // Relay with Auto ("") sends target_exit_node_id: null
    const autoRelayPayload = buildNodePayload(
      { ...populatedForm, target_exit_node_id: "" },
      {}
    );
    expect(autoRelayPayload.target_exit_node_id).toBeNull();

    // Creating an exit node omits target_exit_node_id
    const exitCreatePayload = buildNodePayload(
      { ...emptyNodeForm(), name: "exit-new", role: "exit", reality_sni: "exit.example.com" },
      {}
    );
    expect(exitCreatePayload.target_exit_node_id).toBeUndefined();
    expect("target_exit_node_id" in JSON.parse(JSON.stringify(exitCreatePayload))).toBe(false);

    // Changing an existing relay with target_exit_node_id -> exit on PATCH sends target_exit_node_id: null
    const relayWithExit: NodeDTO = {
      ...SAMPLE_NODES[0],
      client_transport: "vision",
      target_exit_node_id: 2
    };
    const relayFormFromDto = nodeToFormState(relayWithExit);
    expect(relayFormFromDto.client_transport).toBe("vision");
    expect(relayFormFromDto.target_exit_node_id).toBe("2");

    const roleChangedPayload = buildNodePayload(
      { ...relayFormFromDto, role: "exit", target_exit_node_id: "" },
      {},
      relayWithExit
    );
    expect(roleChangedPayload.target_exit_node_id).toBeNull();

    // Editing an existing exit node without prior target_exit omits target_exit_node_id
    const exitEditPayload = buildNodePayload(
      nodeToFormState(SAMPLE_NODES[1]),
      {},
      SAMPLE_NODES[1]
    );
    expect(exitEditPayload.target_exit_node_id).toBeUndefined();

    // Telegram test notification helper
    const notifyMsg = await sendTelegramTestNotification(mockApi);
    expect(notifyMsg).toBe("Тестовое уведомление отправлено (чатов: 3)");

    // Backup download helper invokes safe downloader callback with blob + filename
    const downloaded: Array<{ size: number; filename: string }> = [];
    const savedFilename = await downloadAndSaveBackup(mockApi, (blob, filename) => {
      downloaded.push({ size: blob.size, filename });
    });
    expect(savedFilename).toBe("waygate-backup.db");
    expect(downloaded).toEqual([{ size: 4, filename: "waygate-backup.db" }]);

    // triggerBlobDownload creates object URL, clicks temporary <a download>, removes it, and revokes URL
    const createObjectURL = vi.fn(() => "blob:waygate-test-backup");
    const revokeObjectURL = vi.fn();
    const click = vi.fn();
    const removeChild = vi.fn();
    const fakeAnchor: Record<string, unknown> = {
      href: "",
      download: "",
      rel: "",
      style: { display: "" },
      click,
      parentNode: { removeChild }
    };
    const appendChild = vi.fn();
    const prevDoc = globalThis.document;
    const prevCreateDesc = Object.getOwnPropertyDescriptor(URL, "createObjectURL");
    const prevRevokeDesc = Object.getOwnPropertyDescriptor(URL, "revokeObjectURL");
    try {
      URL.createObjectURL = createObjectURL;
      URL.revokeObjectURL = revokeObjectURL;
      Object.defineProperty(globalThis, "document", {
        value: {
          createElement: vi.fn(() => fakeAnchor),
          body: { appendChild }
        },
        configurable: true,
        writable: true
      });
      triggerBlobDownload(new Blob(["test"]), "waygate-backup.db");
      expect(createObjectURL).toHaveBeenCalledTimes(1);
      expect(fakeAnchor.href).toBe("blob:waygate-test-backup");
      expect(fakeAnchor.download).toBe("waygate-backup.db");
      expect(appendChild).toHaveBeenCalledWith(fakeAnchor);
      expect(click).toHaveBeenCalledTimes(1);
      expect(removeChild).toHaveBeenCalledWith(fakeAnchor);
      expect(revokeObjectURL).toHaveBeenCalledWith("blob:waygate-test-backup");
    } finally {
      if (prevCreateDesc) {
        Object.defineProperty(URL, "createObjectURL", prevCreateDesc);
      }
      if (prevRevokeDesc) {
        Object.defineProperty(URL, "revokeObjectURL", prevRevokeDesc);
      }
      Object.defineProperty(globalThis, "document", {
        value: prevDoc,
        configurable: true,
        writable: true
      });
    }
  });

  it("sets autoComplete=new-password on #wg-node-privkey, clears plaintext key on cancel, and ignores stale in-flight keygen races", async () => {
    // 1. #wg-node-privkey renders password input with autocomplete="new-password"
    const modalHtml = renderToStaticMarkup(
      <NodesAuditPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialAudit={[]}
        initialModalOpen={true}
      />
    );
    const privKeyInput = modalHtml.match(/<input[^>]*id="wg-node-privkey"[^>]*>/);
    expect(privKeyInput).not.toBeNull();
    expect(privKeyInput?.[0]).toContain('type="password"');
    expect(privKeyInput?.[0]).toMatch(/autocomplete="new-password"/i);

    // 2. Controller state hygiene & async keygen race protection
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
    let modalNotice: string | null = null;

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
      setModalNotice: (next) => {
        modalNotice = next;
      }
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

    controller.closeNodeModal();
    expect(modalOpen).toBe(false);
    expect(editingOriginalNode).toBeNull();
    expect(nodeForm).toEqual(emptyNodeForm());
    expect(nodeForm.reality_private_key).toBe("");
    expect(modalNotice).toBeNull();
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
    expect(modalNotice).toBeNull();
    expect(modalError).toBeNull();

    // Scenario C: Stale keygen finishing/failing while a newer modal session's keygen is in-flight
    // MUST NOT clear keygenBusy or overwrite modalError of the active session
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
    expect(modalNotice).toContain("Ключи REALITY сгенерированы");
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
      category: "dns",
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
    expect(plannedHtml).not.toContain('data-rotation-action="rollback"');
    expect(plannedHtml).not.toContain("Откатить (Rollback)");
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
    expect(gatedHtml).not.toContain('data-rotation-action="rollback"');
    expect(gatedHtml).not.toContain("Откатить (Rollback)");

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

  it("matches backend RotationManager button visibility matrix across all 8 states", () => {
    const expectedMatrix: Record<
      IPRotationState,
      {
        gate: boolean;
        cutover: boolean;
        resumeCutover?: boolean;
        verify: boolean;
        rollback: boolean;
        resumeRollback?: boolean;
      }
    > = {
      planned: { gate: true, cutover: false, verify: false, rollback: false },
      gated: {
        gate: false,
        cutover: true,
        resumeCutover: false,
        verify: false,
        rollback: false
      },
      cutting_over: {
        gate: false,
        cutover: true,
        resumeCutover: true,
        verify: false,
        rollback: true,
        resumeRollback: false
      },
      verifying: {
        gate: false,
        cutover: false,
        verify: true,
        rollback: true,
        resumeRollback: false
      },
      completed: { gate: false, cutover: false, verify: false, rollback: false },
      rolling_back: {
        gate: false,
        cutover: false,
        verify: false,
        rollback: true,
        resumeRollback: true
      },
      rolled_back: { gate: false, cutover: false, verify: false, rollback: false },
      failed: {
        gate: false,
        cutover: false,
        verify: false,
        rollback: true,
        resumeRollback: false
      }
    };

    const allStates = Object.keys(expectedMatrix) as IPRotationState[];
    expect(allStates).toHaveLength(8);

    for (const state of allStates) {
      const exp = expectedMatrix[state];
      expect(canGateRotation(state), `canGate(${state})`).toBe(exp.gate);
      expect(canCutoverRotation(state), `canCutover(${state})`).toBe(exp.cutover);
      expect(canVerifyRotation(state), `canVerify(${state})`).toBe(exp.verify);
      expect(canRollbackRotation(state), `canRollback(${state})`).toBe(exp.rollback);

      const html = renderToStaticMarkup(
        <IpProvidersPage
          api={stubApi}
          initialNodes={SAMPLE_NODES}
          initialChecks={checks}
          initialProviders={providers}
          initialRotations={[{ ...baseRotation, state }]}
        />
      );

      expect(html.includes('data-rotation-action="gate"'), `${state} gate`).toBe(exp.gate);
      expect(html.includes('data-rotation-action="cutover"'), `${state} cutover`).toBe(
        exp.cutover
      );
      expect(html.includes('data-rotation-action="verify"'), `${state} verify`).toBe(
        exp.verify
      );
      expect(html.includes('data-rotation-action="rollback"'), `${state} rollback`).toBe(
        exp.rollback
      );

      if (exp.cutover) {
        if (exp.resumeCutover) {
          expect(html).toContain("Возобновить Cutover");
        } else {
          expect(html).not.toContain("Возобновить Cutover");
        }
      }
      if (exp.rollback) {
        if (exp.resumeRollback) {
          expect(html).toContain("Возобновить откат (Rollback)");
        } else {
          expect(html).toContain("Откатить (Rollback)");
        }
      }
    }
  });

  it("renders Cloudflare DNS selector, cloud allocate checkboxes for hetzner/sprintbox, and Hetzner home_location field", () => {
    const mixedProviders: ProviderDTO[] = [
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
        configured_keys: ["api_token", "ip_type", "home_location"],
        created_at: "2026-04-01T00:00:00Z",
        updated_at: "2026-04-01T00:00:00Z"
      },
      {
        id: 3,
        name: "sprintbox-ru",
        kind: "sprintbox",
        category: "vm",
        configured_keys: ["api_token", "server_id"],
        created_at: "2026-04-01T00:00:00Z",
        updated_at: "2026-04-01T00:00:00Z"
      },
      {
        id: 4,
        name: "manual-ops",
        kind: "manual",
        category: "vm",
        configured_keys: ["label"],
        created_at: "2026-04-01T00:00:00Z",
        updated_at: "2026-04-01T00:00:00Z"
      }
    ];

    // Manual selection: no allocate checkboxes, DNS select shows only cloudflare, IP select excludes cloudflare
    const manualHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={mixedProviders}
        initialRotations={[]}
        initialPlanProviderId={4}
      />
    );
    expect(manualHtml).not.toContain('id="wg-rot-alloc-v4"');
    expect(manualHtml).not.toContain('id="wg-rot-alloc-v6"');

    const ipSelectMatch = manualHtml.match(/<select id="wg-rot-prov"[\s\S]*?<\/select>/);
    expect(ipSelectMatch).not.toBeNull();
    expect(ipSelectMatch?.[0]).toContain("hetzner-eu (hetzner)");
    expect(ipSelectMatch?.[0]).toContain("sprintbox-ru (sprintbox)");
    expect(ipSelectMatch?.[0]).toContain("manual-ops (manual)");
    expect(ipSelectMatch?.[0]).not.toContain("cf-dns (cloudflare)");

    const dnsSelectMatch = manualHtml.match(/<select id="wg-rot-dns-prov"[\s\S]*?<\/select>/);
    expect(dnsSelectMatch).not.toBeNull();
    expect(dnsSelectMatch?.[0]).toContain("cf-dns (cloudflare)");
    expect(dnsSelectMatch?.[0]).not.toContain("hetzner-eu");
    expect(dnsSelectMatch?.[0]).not.toContain("sprintbox-ru");
    expect(dnsSelectMatch?.[0]).not.toContain("manual-ops");

    // Hetzner selection: allocate_ipv4 and allocate_ipv6 checkboxes rendered
    const hetznerHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={mixedProviders}
        initialRotations={[]}
        initialPlanProviderId={2}
        initialPlanDnsProviderId={1}
      />
    );
    expect(hetznerHtml).toContain('id="wg-rot-alloc-v4"');
    expect(hetznerHtml).toContain('id="wg-rot-alloc-v6"');
    expect(hetznerHtml).toContain("allocate_ipv4");
    expect(hetznerHtml).toContain("allocate_ipv6");

    // Sprintbox selection: allocate_ipv4 and allocate_ipv6 checkboxes rendered
    const sprintboxHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={mixedProviders}
        initialRotations={[]}
        initialPlanProviderId={3}
      />
    );
    expect(sprintboxHtml).toContain('id="wg-rot-alloc-v4"');
    expect(sprintboxHtml).toContain('id="wg-rot-alloc-v6"');

    // Payload builder unit tests for cloud allocation + Cloudflare DNS vs manual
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

    expect(
      buildRotationPlanPayload({
        nodeId: 1,
        providerId: "4",
        providerKind: "manual",
        dnsProviderId: "",
        newIpv4: "203.0.113.99",
        newIpv6: "",
        allocateIpv4: true,
        allocateIpv6: true,
        domain: ""
      })
    ).toEqual({
      node_id: 1,
      provider_id: 4,
      dns_provider_id: null,
      new_ipv4: "203.0.113.99",
      new_ipv6: undefined,
      allocate_ipv4: undefined,
      allocate_ipv6: undefined,
      domain: undefined
    });

    // Hetzner PROVIDER_FIELDS includes home_location and renders in provider modal
    expect(PROVIDER_FIELDS.hetzner.some((f) => f.key === "home_location")).toBe(true);
    const hetznerModalHtml = renderToStaticMarkup(
      <IpProvidersPage
        api={stubApi}
        initialNodes={SAMPLE_NODES}
        initialChecks={checks}
        initialProviders={mixedProviders}
        initialRotations={[]}
        initialProviderModalOpen={true}
        initialProviderKind="hetzner"
      />
    );
    expect(hetznerModalHtml).toContain('id="wg-prov-key-home_location"');
    expect(hetznerModalHtml).toContain("Home Location");
  });

  it("forwards node_id to listIpChecks and fetches latest per-node status reliably beyond row 50", async () => {
    expect(parseFilterNodeId("all")).toBeUndefined();
    expect(parseFilterNodeId("")).toBeUndefined();
    expect(parseFilterNodeId("0")).toBeUndefined();
    expect(parseFilterNodeId("abc")).toBeUndefined();
    expect(parseFilterNodeId("2")).toBe(2);

    const requestedUrls: string[] = [];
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
    const node2V6Check: IPCheckDTO = {
      id: 701,
      node_id: 2,
      node_name: "exit-1",
      ip: "2001:db8::20",
      family: "ipv6",
      port: 443,
      ok: true,
      rtt_ms: 25,
      detail: "tls ok",
      checked_at: "2026-06-01T10:00:01Z"
    };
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

    const mockApi = new WaygateApiClient({
      fetchImpl: (input) => {
        const url = requestInputToUrl(input);
        requestedUrls.push(url);
        if (url === `/api/v1/ip/checks?node_id=2&limit=${IP_CHECKS_HISTORY_LIMIT}`) {
          return Promise.resolve(
            new Response(JSON.stringify({ items: [node2V6Check, node2Check] }), {
              status: 200,
              headers: { "content-type": "application/json" }
            })
          );
        }
        if (url === `/api/v1/ip/checks?limit=${IP_CHECKS_HISTORY_LIMIT}`) {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                items: saturatedNode1Checks.slice(0, IP_CHECKS_HISTORY_LIMIT)
              }),
              { status: 200, headers: { "content-type": "application/json" } }
            )
          );
        }
        if (url === `/api/v1/ip/checks?limit=${IP_CHECKS_LATEST_GLOBAL_LIMIT}`) {
          return Promise.resolve(
            new Response(JSON.stringify({ items: saturatedNode1Checks }), {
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

    // Filtering by node_id forwards node_id & limit=100 to GET /api/v1/ip/checks.
    const node2History = await fetchIpChecksHistory(mockApi, 2);
    expect(requestedUrls[0]).toBe("/api/v1/ip/checks?node_id=2&limit=100");
    expect(node2History).toHaveLength(2);

    // Unfiltered history queries global limit=100 without node_id.
    const allHistory = await fetchIpChecksHistory(mockApi, undefined);
    expect(requestedUrls[1]).toBe("/api/v1/ip/checks?limit=100");
    expect(allHistory).toHaveLength(100);

    // Even when node 1 saturates all 500 global rows, node 2's latest IPv4 & IPv6 checks are recovered!
    requestedUrls.length = 0;
    const latest = await fetchLatestIpChecksForNodes(mockApi, SAMPLE_NODES, allHistory, true);
    expect(requestedUrls).toContain(
      `/api/v1/ip/checks?limit=${IP_CHECKS_LATEST_GLOBAL_LIMIT}`
    );
    expect(requestedUrls).toContain(
      `/api/v1/ip/checks?node_id=2&limit=${IP_CHECKS_HISTORY_LIMIT}`
    );

    const latestMap = buildLatestByNodeFamily(latest);
    expect(latestMap.get("1:ipv4")?.ip).toBe("198.51.100.10");
    expect(latestMap.get("1:ipv6")?.ip).toBe("2001:db8::10");
    expect(latestMap.get("2:ipv4")?.ip).toBe("203.0.113.20");
    expect(latestMap.get("2:ipv6")?.ip).toBe("2001:db8::20");
  });
});
