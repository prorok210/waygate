import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { WaygateApiClient } from "../api/client";
import type { AdminAccountDTO, AdminDTO, AuditLogDTO } from "../api/types";
import { I18nProvider } from "../i18n";
import { SettingsPage } from "./SettingsPage";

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
          sub_prefix: "edge-sub",
          default_relay_label: "Relay",
          default_exit_label: "Exit"
        }}
      />
    );
    expect(html).toContain("General Settings");
    expect(html).toContain("Waygate Edge");
    expect(html).toContain('max="720"');
    expect(html).toContain("placeholder");
    expect(html).toContain("1.4.0");
    expect(html).toContain("abc1234");
  });

  it("renders Telegram tab with configured token badge, clear token toggle, and Send Test Message", () => {
    const html = renderToStaticMarkup(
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
    expect(html).toContain("Telegram Notifications &amp; Bot");
    expect(html).toContain("Configured");
    expect(html).toContain("Clear stored bot token");
    expect(html).toContain("123456789");
    expect(html).toContain("Send Test Message");
  });

  it("renders Subscription Page tab with branding fields, app checkboxes, template chips, and sandboxed preview iframe", () => {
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
          support_url: "https://t.me/support",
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
    expect(html).toContain("{{.Title}}");
    expect(html).toContain("{{.QRSVG}}");
    expect(html).toContain('<iframe class="wg-preview-frame" sandbox=""');
    expect(html).toContain("Reset to Default");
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

  it("renders Account & Security and Backup & Audit tabs cleanly in RU as well as EN", () => {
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
          activeSubTab="backup-audit"
          initialAudit={AUDIT_ENTRIES}
        />
      </I18nProvider>
    );
    expect(backupHtml).toContain("Database Backup");
    expect(backupHtml).toContain("Download Backup");
    expect(backupHtml).toContain("Audit Log");
    expect(backupHtml).toContain("settings.general.update");
  });
});
