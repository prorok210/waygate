import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { ApiError, WaygateApiClient } from "../api/client";
import type { AdminAccountDTO, AdminDTO, AuditLogDTO, CoreSettingsDTO } from "../api/types";
import { ToastProvider } from "../components/ToastProvider";
import { I18nProvider, translate } from "../i18n";
import { AuditLogPage } from "./AuditLogPage";
import { formatTelegramTestError } from "./nodesAuditHelpers";
import { CreateAdminModal, ResetAdminPasswordModal } from "./SettingsAdminsTab";
import { SettingsGeneralTab } from "./SettingsGeneralTab";
import { parseProfileUpdateHours, submitGeneralSettingsForm } from "./settingsHelpers";
import { SettingsPage } from "./SettingsPage";
import { SettingsSubPageTab } from "./SettingsSubPageTab";

const stubApi = new WaygateApiClient({
  fetchImpl: () => Promise.resolve(new Response("{}", { status: 200 }))
});

const CURRENT_ADMIN: AdminDTO = {
  id: 1,
  username: "admin",
  totp_enabled: true
};

const ADMINS_LIST: AdminAccountDTO[] = [
  {
    id: 1,
    username: "admin",
    totp_enabled: true,
    created_at: "2026-04-01T00:00:00Z",
    updated_at: "2026-04-01T00:00:00Z"
  },
  {
    id: 2,
    username: "ops-2",
    totp_enabled: false,
    created_at: "2026-04-10T00:00:00Z",
    updated_at: "2026-04-10T00:00:00Z"
  }
];

const AUDIT_ENTRIES: AuditLogDTO[] = [
  {
    id: 99,
    actor: "admin",
    action: "settings.general.update",
    target_kind: "settings",
    target_id: "general",
    meta: { profile_title: "Waygate" },
    created_at: "2026-05-01T12:00:00Z"
  }
];

describe("SettingsPage (all 6 tabs)", () => {
  it("renders General tab with placeholder warning and runtime info", () => {
    const html = renderToStaticMarkup(
      <SettingsPage
        api={stubApi}
        admin={CURRENT_ADMIN}
        health={{ status: "ok", version: "1.4.0", commit: "abc1234", web_embedded: true }}
        onAdminUpdated={() => undefined}
        activeSubTab="general"
        initialGeneralSettings={{
          profile_title: "Waygate Edge",
          profile_update_hours: 12,
          sub_base_url: "https://sub.example.com",
          sub_base_url_placeholder: true,
          sub_prefix: "edge-sub"
        }}
      />
    );
    expect(html).toContain("General Settings");
    expect(html).toContain('role="tablist"');
    expect(html).toContain('aria-orientation="vertical"');
    expect(html).toContain('role="tab"');
    expect(html).toContain('aria-label="Backup"');
    expect(html).toContain('role="tabpanel"');
    expect(html).toContain("SQLite WAL");
    expect(html).toContain("Subscription Listener");
    expect(html).toContain("Admin Security");
    expect(html).toContain("Waygate Edge");
    expect(html).toContain('max="720"');
    expect(html).toContain("placeholder");
    expect(html).toContain("Use current URL");
    expect(html).toContain("1.4.0");
    expect(html).toContain("abc1234");
    expect(html).not.toContain('id="wg-gen-url" class="wg-input wg-mono" required');

    // Empty sub_base_url shows calm auto-detect info instead of placeholder warning.
    const autoDetectHtml = renderToStaticMarkup(
      <SettingsPage
        api={stubApi}
        admin={CURRENT_ADMIN}
        health={null}
        onAdminUpdated={() => undefined}
        activeSubTab="general"
        initialGeneralSettings={{
          profile_title: "Waygate Edge",
          profile_update_hours: 12,
          sub_base_url: "",
          sub_base_url_placeholder: true,
          sub_prefix: "edge-sub"
        }}
      />
    );
    expect(autoDetectHtml).toContain("Auto-detect mode is active");
    expect(autoDetectHtml).not.toContain("Subscription base URL is currently a placeholder");
  });

  it("renders Telegram tab with configured token badge, collapsed advanced URL for default API, and open advanced section for custom URL", () => {
    const defaultApiHtml = renderToStaticMarkup(
      <SettingsPage
        api={stubApi}
        admin={CURRENT_ADMIN}
        health={null}
        onAdminUpdated={() => undefined}
        activeSubTab="telegram"
        initialTelegramSettings={{
          enabled: true,
          bot_token_configured: true,
          allowed_chat_ids: [123456789],
          api_base_url: "https://api.telegram.org"
        }}
      />
    );
    expect(defaultApiHtml).toContain("Telegram Notifications &amp; Bot");
    expect(defaultApiHtml).toContain("Configured");
    expect(defaultApiHtml).toContain("Clear stored bot token");
    expect(defaultApiHtml).toContain("123456789");
    expect(defaultApiHtml).toContain("Advanced settings");
    expect(defaultApiHtml).toContain('<details class="wg-details">');
    expect(defaultApiHtml).toContain("Send Test Message");

    const customApiHtml = renderToStaticMarkup(
      <SettingsPage
        api={stubApi}
        admin={CURRENT_ADMIN}
        health={null}
        onAdminUpdated={() => undefined}
        activeSubTab="telegram"
        initialTelegramSettings={{
          enabled: true,
          bot_token_configured: true,
          allowed_chat_ids: [123456789],
          api_base_url: "https://tg-proxy.example.com"
        }}
      />
    );
    expect(customApiHtml).toContain('<details class="wg-details" open="">');
    expect(customApiHtml).toContain("https://tg-proxy.example.com");
  });

  it("renders Subscription Page tab with progressive disclosure for custom HTML and custom Select controls", () => {
    const disabledCustomHtml = renderToStaticMarkup(
      <SettingsPage
        api={stubApi}
        admin={CURRENT_ADMIN}
        health={null}
        onAdminUpdated={() => undefined}
        activeSubTab="subscription-page"
        initialSubPageSettings={{
          title: "My VPN",
          subtitle: "Fast private access",
          support_url: "https://support.example.com",
          announcement: "",
          default_lang: "en",
          default_theme: "system",
          enabled_apps: ["happ", "v2rayng"],
          custom_template_enabled: false,
          custom_template_html: "",
          using_template_file: false
        }}
      />
    );
    expect(disabledCustomHtml).toContain("Quick-Import Buttons");
    expect(disabledCustomHtml).toContain("Does not block or restrict any VPN app");
    expect(disabledCustomHtml).not.toContain('id="wg-sp-html"');
    expect(disabledCustomHtml).not.toContain("Load starter template");
    expect(disabledCustomHtml).not.toContain("<select");

    const html = renderToStaticMarkup(
      <SettingsPage
        api={stubApi}
        admin={CURRENT_ADMIN}
        health={null}
        onAdminUpdated={() => undefined}
        activeSubTab="subscription-page"
        initialSubPageSettings={{
          title: "My VPN",
          subtitle: "Fast private access",
          support_url: "https://support.example.com",
          announcement: "Maintenance on Sunday",
          default_lang: "en",
          default_theme: "dark",
          enabled_apps: ["happ", "v2rayng", "clash"],
          custom_template_enabled: true,
          custom_template_html: "<h1>{{.Title}}</h1>",
          using_template_file: false
        }}
        initialPreviewHtml="<html><body><h1>Preview</h1></body></html>"
      />
    );
    expect(html).toContain("Subscription Page Branding");
    expect(html).toContain("My VPN");
    expect(html).toContain("Clash / Mihomo");
    expect(html).toContain("Load starter template");
    expect(html).toContain("{{.Title}}");
    expect(html).toContain("{{.QRSVG}}");
    expect(html).toContain('id="wg-sp-html"');
    expect(html).toContain('<iframe class="wg-preview-frame" sandbox=""');
    expect(html).toContain("Reset to Default");

    // Server-side template file notice + last remaining quick-import button lock.
    const lockedAppHtml = renderToStaticMarkup(
      <SettingsPage
        api={stubApi}
        admin={CURRENT_ADMIN}
        health={null}
        onAdminUpdated={() => undefined}
        activeSubTab="subscription-page"
        initialSubPageSettings={{
          title: "My VPN",
          subtitle: "",
          support_url: "",
          announcement: "",
          default_lang: "en",
          default_theme: "system",
          enabled_apps: ["happ"],
          custom_template_enabled: false,
          custom_template_html: "",
          using_template_file: true
        }}
      />
    );
    expect(lockedAppHtml).toContain("server-side HTML template file is currently active");
    expect(lockedAppHtml).toContain("wg-app-pill is-checked is-locked");
  });

  it("renders Admins tab disabling self-deletion and enabling deletion for other admins", () => {
    const html = renderToStaticMarkup(
      <SettingsPage
        api={stubApi}
        admin={CURRENT_ADMIN}
        health={null}
        onAdminUpdated={() => undefined}
        activeSubTab="admins"
        initialAdmins={ADMINS_LIST}
      />
    );
    expect(html).toContain("Administrator Accounts");
    expect(html).toContain("Create Admin");
    expect(html).toContain("ops-2");
    expect(html).toContain("You");
    expect(html).toContain("Reset Password");
    expect(html).toContain("Cannot delete your own active account");
  });

  it("renders Account & Security, Backup tab, and standalone AuditLogPage cleanly in RU and EN", () => {
    const secHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <SettingsPage
          api={stubApi}
          admin={CURRENT_ADMIN}
          health={null}
          onAdminUpdated={() => undefined}
          activeSubTab="security"
          initialSessions={[]}
        />
      </I18nProvider>
    );
    expect(secHtml).toContain("Аккаунт и безопасность");
    expect(secHtml).toContain("Смена пароля");
    expect(secHtml).toContain("Активные сессии");

    const backupHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <SettingsPage
          api={stubApi}
          admin={CURRENT_ADMIN}
          health={null}
          onAdminUpdated={() => undefined}
          activeSubTab="backup"
        />
      </I18nProvider>
    );
    expect(backupHtml).toContain("Database Backup");
    expect(backupHtml).toContain("Download Backup");
    expect(backupHtml).not.toContain("Backup &amp; Audit");

    const auditHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <AuditLogPage api={stubApi} initialAudit={AUDIT_ENTRIES} />
      </I18nProvider>
    );
    expect(auditHtml).toContain("Audit Log");
    expect(auditHtml).toContain("settings.general.update");
    expect(auditHtml).toContain("admin");
    expect(auditHtml).toContain("wg-ops-actor-tag");
    expect(auditHtml).toContain("wg-ops-pill-info");
    expect(auditHtml).toContain("wg-ops-audit-meta");
  });

  it("enforces admin/security/general validation bounds, inline admin modal errors, and Telegram 503 localization", () => {
    const createModalHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <CreateAdminModal
          open={true}
          username="op"
          password="example-password-123"
          busy={false}
          modalError="username already exists"
          onUsername={() => undefined}
          onPassword={() => undefined}
          onClose={() => undefined}
          onSubmit={() => undefined}
        />
      </I18nProvider>
    );
    expect(createModalHtml).toContain('role="alert"');
    expect(createModalHtml).toContain("username already exists");
    expect(createModalHtml).toMatch(/id="wg-adm-new-user"[^>]*minLength="2"/i);
    expect(createModalHtml).toMatch(/id="wg-adm-new-user"[^>]*maxLength="64"/i);
    expect(createModalHtml).toMatch(/id="wg-adm-new-pwd"[^>]*minLength="12"/i);
    expect(createModalHtml).toMatch(/id="wg-adm-new-pwd"[^>]*maxLength="1024"/i);

    const resetModalHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ResetAdminPasswordModal
          target={ADMINS_LIST[1]}
          newPwd=""
          currentPwd=""
          totpCode=""
          currentAdminTotp={false}
          busy={false}
          modalError="current password is incorrect"
          onNewPwd={() => undefined}
          onCurrentPwd={() => undefined}
          onTotpCode={() => undefined}
          onClose={() => undefined}
          onSubmit={() => undefined}
        />
      </I18nProvider>
    );
    expect(resetModalHtml).toContain('role="alert"');
    expect(resetModalHtml).toContain("current password is incorrect");
    expect(resetModalHtml).toMatch(/id="wg-adm-reset-new"[^>]*minLength="12"/i);
    expect(resetModalHtml).toMatch(/id="wg-adm-reset-new"[^>]*maxLength="1024"/i);

    const secHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <SettingsPage
          api={stubApi}
          admin={CURRENT_ADMIN}
          health={null}
          onAdminUpdated={() => undefined}
          activeSubTab="security"
          initialSessions={[]}
        />
      </I18nProvider>
    );
    expect(secHtml).toMatch(/id="wg-pwd-new"[^>]*minLength="12"/i);
    expect(secHtml).toMatch(/id="wg-pwd-new"[^>]*maxLength="1024"/i);
    expect(secHtml).toMatch(/id="wg-pwd-confirm"[^>]*minLength="12"/i);
    expect(secHtml).toMatch(/id="wg-pwd-confirm"[^>]*maxLength="1024"/i);

    const genHtml = renderToStaticMarkup(
      <SettingsPage
        api={stubApi}
        admin={CURRENT_ADMIN}
        health={null}
        onAdminUpdated={() => undefined}
        activeSubTab="general"
        initialGeneralSettings={{
          profile_title: "Waygate",
          profile_update_hours: 12,
          sub_base_url: "",
          sub_base_url_placeholder: false,
          sub_prefix: "edge-sub"
        }}
      />
    );
    expect(genHtml).toMatch(/id="wg-gen-title"[^>]*maxLength="128"/i);
    expect(genHtml).toMatch(/id="wg-gen-prefix"[^>]*maxLength="128"/i);

    const err503 = new ApiError(
      503,
      "service_unavailable",
      "telegram notifications are not enabled"
    );
    expect(formatTelegramTestError(err503, (k, v) => translate("en", k, v))).toBe(
      translate("en", "settings.telegram.testDisabledError")
    );
    expect(formatTelegramTestError(err503, (k, v) => translate("ru", k, v))).toBe(
      translate("ru", "settings.telegram.testDisabledError")
    );
    const err502 = new ApiError(502, "bad_gateway", "telegram API timeout");
    expect(formatTelegramTestError(err502, (k, v) => translate("en", k, v))).toBe(
      "telegram API timeout"
    );
  });

  it("validates profile_update_hours in 1..720 without coercing invalid values to 12 (#112)", async () => {
    expect(parseProfileUpdateHours("1")).toBe(1);
    expect(parseProfileUpdateHours("12")).toBe(12);
    expect(parseProfileUpdateHours("720")).toBe(720);
    expect(parseProfileUpdateHours(" 24 ")).toBe(24);

    for (const invalid of ["", "   ", "0", "-5", "721", "1.5", "abc", "Infinity"]) {
      expect(parseProfileUpdateHours(invalid), invalid).toBeNull();
    }

    const fetchSpy = vi.fn(async () =>
      Promise.resolve(
        new Response(
          JSON.stringify({
            profile_title: "Waygate Edge",
            profile_update_hours: 48,
            sub_base_url: "https://sub.example.com",
            sub_base_url_placeholder: false,
            sub_prefix: "edge-sub"
          }),
          { status: 200 }
        )
      )
    );
    const api = new WaygateApiClient({ fetchImpl: fetchSpy });
    const baseForm = {
      profile_title: " Waygate Edge ",
      profile_update_hours: 12,
      sub_base_url: " https://sub.example.com ",
      sub_base_url_placeholder: false,
      sub_prefix: " edge-sub "
    };

    const invalidEn = await submitGeneralSettingsForm(api, baseForm, "0", (k, v) =>
      translate("en", k, v)
    );
    expect(invalidEn).toEqual({
      ok: false,
      error: translate("en", "settings.general.profileUpdateHoursError")
    });
    expect(fetchSpy).not.toHaveBeenCalled();

    const invalidRu = await submitGeneralSettingsForm(api, baseForm, "1.5", (k, v) =>
      translate("ru", k, v)
    );
    expect(invalidRu).toEqual({
      ok: false,
      error: translate("ru", "settings.general.profileUpdateHoursError")
    });
    expect(fetchSpy).not.toHaveBeenCalled();

    const validRes = await submitGeneralSettingsForm(api, baseForm, "48", (k, v) =>
      translate("en", k, v)
    );
    expect(validRes.ok).toBe(true);
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    const [, init] = fetchSpy.mock.calls[0] as unknown as [string, RequestInit];
    expect(typeof init.body).toBe("string");
    expect(JSON.parse(init.body as string)).toEqual({
      profile_title: "Waygate Edge",
      profile_update_hours: 48,
      sub_base_url: "https://sub.example.com",
      sub_prefix: "edge-sub"
    });
  });

  it("renders loading, empty, and single-admin disabled states across Settings tabs and AuditLogPage", () => {
    const genLoadingHtml = renderToStaticMarkup(
      <SettingsPage
        api={stubApi}
        admin={CURRENT_ADMIN}
        health={null}
        onAdminUpdated={() => undefined}
        activeSubTab="general"
      />
    );
    expect(genLoadingHtml).toContain("Loading…");

    const tgLoadingHtml = renderToStaticMarkup(
      <SettingsPage
        api={stubApi}
        admin={CURRENT_ADMIN}
        health={null}
        onAdminUpdated={() => undefined}
        activeSubTab="telegram"
      />
    );
    expect(tgLoadingHtml).toContain("Loading…");

    const spLoadingHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <SettingsPage
          api={stubApi}
          admin={CURRENT_ADMIN}
          health={null}
          onAdminUpdated={() => undefined}
          activeSubTab="subscription-page"
        />
      </I18nProvider>
    );
    expect(spLoadingHtml).toContain("Загрузка…");

    const singleAdminHtml = renderToStaticMarkup(
      <SettingsPage
        api={stubApi}
        admin={{ id: 2, username: "ops-2", totp_enabled: false }}
        health={null}
        onAdminUpdated={() => undefined}
        activeSubTab="admins"
        initialAdmins={[ADMINS_LIST[0]]}
      />
    );
    expect(singleAdminHtml).toContain("Cannot delete the last remaining administrator");

    const emptyAdminsHtml = renderToStaticMarkup(
      <SettingsPage
        api={stubApi}
        admin={CURRENT_ADMIN}
        health={null}
        onAdminUpdated={() => undefined}
        activeSubTab="admins"
        initialAdmins={[]}
      />
    );
    expect(emptyAdminsHtml).toContain("No administrators found.");

    const emptyAuditHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <AuditLogPage api={stubApi} initialAudit={[]} />
      </I18nProvider>
    );
    expect(emptyAuditHtml).toContain("Журнал аудита");
  });

  it("renders Global Core Defaults (with Chrome warning) and Default Client Subscription Templates", async () => {
    const baseCoreSettings: CoreSettingsDTO = {
      default_fingerprint: "firefox",
      xhttp_path: "/xhttp",
      xhttp_mode: "stream-one",
      x_padding_bytes: "100-1000",
      clash_template: "proxies: []",
      singbox_template: '{"outbounds":[]}',
      xray_json_template: '{"inbounds":[]}'
    };

    const firefoxHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <SettingsGeneralTab
            api={stubApi}
            health={null}
            initialSettings={{
              profile_title: "Waygate",
              profile_update_hours: 12,
              sub_base_url: "https://sub.example.com",
              sub_base_url_placeholder: false,
              sub_prefix: "s"
            }}
            initialCoreSettings={baseCoreSettings}
          />
        </ToastProvider>
      </I18nProvider>
    );
    expect(firefoxHtml).toContain('id="wg-core-def-fingerprint"');
    expect(firefoxHtml).toContain('id="wg-core-def-xhttp-path"');
    expect(firefoxHtml).toContain('id="wg-core-def-xhttp-mode"');
    expect(firefoxHtml).toContain('id="wg-core-def-xpadding"');
    expect(firefoxHtml).toContain('id="wg-core-defaults-save"');
    expect(firefoxHtml).not.toContain('id="wg-core-def-chrome-warn"');

    const chromeHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <SettingsGeneralTab
            api={stubApi}
            health={null}
            initialSettings={{
              profile_title: "Waygate",
              profile_update_hours: 12,
              sub_base_url: "https://sub.example.com",
              sub_base_url_placeholder: false,
              sub_prefix: "s"
            }}
            initialCoreSettings={{ ...baseCoreSettings, default_fingerprint: "chrome" }}
          />
        </ToastProvider>
      </I18nProvider>
    );
    expect(chromeHtml).toContain('id="wg-core-def-chrome-warn"');
    expect(chromeHtml).toContain("DPI / SNI Warning");

    const subTemplatesHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <SettingsSubPageTab
            api={stubApi}
            initialSettings={{
              title: "Waygate",
              subtitle: "VPN",
              support_url: "",
              announcement: "",
              default_lang: "en",
              default_theme: "dark",
              enabled_apps: ["happ"],
              custom_template_enabled: false,
              custom_template_html: "",
              using_template_file: false
            }}
            initialCoreSettings={baseCoreSettings}
          />
        </ToastProvider>
      </I18nProvider>
    );
    expect(subTemplatesHtml).toContain('id="wg-tpl-clash"');
    expect(subTemplatesHtml).toContain('id="wg-tpl-singbox"');
    expect(subTemplatesHtml).toContain('id="wg-tpl-xray"');
    expect(subTemplatesHtml).toContain('id="wg-sub-templates-save"');
    expect(subTemplatesHtml).toContain('id="wg-sub-templates-clear"');

    const updateSpy = vi.fn((req: Record<string, unknown>) =>
      Promise.resolve({ ...baseCoreSettings, ...req })
    );
    const liveApi = new WaygateApiClient({
      fetchImpl: async (input, init) => {
        const reqUrl =
          typeof input === "string" ? input : input instanceof URL ? input.href : input.url;
        if (reqUrl.endsWith("/api/v1/settings") && init?.method === "PUT") {
          const payload =
            typeof init.body === "string"
              ? (JSON.parse(init.body) as Record<string, unknown>)
              : {};
          return new Response(JSON.stringify(await updateSpy(payload)), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          });
        }
        return new Response(JSON.stringify(baseCoreSettings), {
          status: 200,
          headers: { "Content-Type": "application/json" }
        });
      }
    });

    const updated = await liveApi.updateCoreSettings({
      default_fingerprint: "firefox",
      xhttp_path: "/xhttp",
      xhttp_mode: "stream-one",
      x_padding_bytes: "100-1000"
    });
    expect(updated.default_fingerprint).toBe("firefox");
    expect(updateSpy).toHaveBeenCalledWith({
      default_fingerprint: "firefox",
      xhttp_path: "/xhttp",
      xhttp_mode: "stream-one",
      x_padding_bytes: "100-1000"
    });
  });
});
