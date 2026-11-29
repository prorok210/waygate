import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { WaygateApiClient } from "../api/client";
import type { SubscriptionDTO, UserDTO, UserSubscriptionDTO } from "../api/types";
import { I18nProvider } from "../i18n";
import {
  buildClientDeepLinks,
  filterUsersAndSubscriptions,
  getUserInitials
} from "./usersHelpers";
import { ExtendSubscriptionModal } from "./UsersModals";
import { UsersPage } from "./UsersPage";

const stubApi = {} as unknown as WaygateApiClient;

const TEST_USERS: UserDTO[] = [
  {
    id: 1,
    username: "alice",
    display_name: "Alice Johnson",
    telegram_id: "123456",
    status: "active",
    note: "VIP",
    subscriptions_count: 2,
    active_subscriptions_count: 2,
    total_traffic_used_bytes: 512 * 1024 * 1024,
    total_traffic_limit_bytes: 2 * 1024 * 1024 * 1024,
    connected_ip: "198.51.100.72",
    created_at: "2026-05-01T00:00:00Z",
    updated_at: "2026-05-01T00:00:00Z"
  },
  {
    id: 2,
    username: "bob",
    display_name: "Bob Stone",
    telegram_id: "",
    status: "active",
    note: "",
    subscriptions_count: 1,
    active_subscriptions_count: 1,
    total_traffic_used_bytes: 0,
    total_traffic_limit_bytes: 0,
    connected_ip: null,
    created_at: "2026-05-01T00:00:00Z",
    updated_at: "2026-05-01T00:00:00Z"
  }
];

const TEST_SUBS: SubscriptionDTO[] = [
  {
    id: 101,
    user_id: 1,
    username: "alice",
    user_display_name: "Alice Johnson",
    user_status: "active",
    name: "primary",
    xray_email: "alice/primary",
    vless_uuid: "11111111-2222-4333-8444-555555555555",
    sub_token: "tok-101",
    sub_url: "https://sub.example.com/sub/tok-101",
    status: "active",
    traffic_limit_bytes: 1024 * 1024 * 1024,
    traffic_used_bytes: 512 * 1024 * 1024,
    traffic_reset_strategy: "month",
    last_reset_at: null,
    expire_at: "2027-01-01T00:00:00Z",
    chain_ids: [10],
    chains: [
      {
        chain_id: 10,
        chain_name: "eu-direct",
        chain_label: "EU Direct",
        client_uuid: "11111111-2222-4333-8444-555555555555"
      }
    ],
    connected_ip: "198.51.100.72",
    note: "",
    created_at: "2026-05-01T00:00:00Z",
    updated_at: "2026-05-01T00:00:00Z"
  },
  {
    id: 102,
    user_id: 1,
    username: "alice",
    user_display_name: "Alice Johnson",
    user_status: "active",
    name: "backup",
    xray_email: "alice/backup",
    vless_uuid: "22222222-3333-4444-8555-666666666666",
    sub_token: "tok-102",
    sub_url: "https://sub.example.com/sub/tok-102",
    status: "active",
    traffic_limit_bytes: 1024 * 1024 * 1024,
    traffic_used_bytes: 0,
    traffic_reset_strategy: "none",
    last_reset_at: null,
    expire_at: null,
    chain_ids: [],
    chains: [],
    connected_ip: null,
    note: "",
    created_at: "2026-05-01T00:00:00Z",
    updated_at: "2026-05-01T00:00:00Z"
  }
];

const TEST_LINKS: UserSubscriptionDTO = {
  sub_url: "https://sub.example.com/sub/tok-101",
  formats: {
    vless: "https://sub.example.com/sub/tok-101?format=vless",
    singbox: "https://sub.example.com/sub/tok-101?format=singbox",
    clash: "https://sub.example.com/sub/tok-101?format=clash",
    html: "https://sub.example.com/sub/tok-101?format=html",
    json: "https://sub.example.com/sub/tok-101?format=json"
  },
  qr_svg:
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path d="M0 0h1v1z"/></svg>'
};

describe("UsersPage Obsidian redesign & Connected IP UI", () => {
  it("computes user initials, builds safe client deep links, and filters by connected_ip", () => {
    expect(getUserInitials("Alice Johnson", "alice")).toBe("AJ");
    expect(getUserInitials("", "bob")).toBe("BO");

    const safeLinks = buildClientDeepLinks(
      "https://sub.example.com/sub/tok-101",
      "alice · primary"
    );
    expect(safeLinks.map((l) => l.name)).toEqual(["Happ", "Hiddify", "v2rayN", "Clash Meta"]);
    expect(safeLinks[0].href).toBe("happ://add/https://sub.example.com/sub/tok-101");
    expect(safeLinks[1].href).toBe("hiddify://import/https://sub.example.com/sub/tok-101");
    expect(safeLinks[2].href).toContain("v2rayng://install-sub?url=");
    expect(safeLinks[3].href).toContain("clash://install-config?url=");

    const relativeLinks = buildClientDeepLinks("/sub/tok-101", "alice · primary");
    expect(relativeLinks.every((l) => l.href === null)).toBe(true);

    const byIp = filterUsersAndSubscriptions(TEST_USERS, TEST_SUBS, "198.51.100.72", "all");
    expect(byIp.filteredUsers.map((u) => u.username)).toEqual(["alice"]);
    expect(byIp.filteredSubscriptions.map((s) => s.name)).toEqual(["primary"]);
  });

  it("renders Connected IP, recessed nested subscriptions well with indigo bar, and no device framing", () => {
    const html = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <UsersPage
          api={stubApi}
          initialUsers={TEST_USERS}
          initialSubscriptions={TEST_SUBS}
          initialExpandedUserIds={[1]}
          initialLinksModal={{ subscription: TEST_SUBS[0], data: TEST_LINKS }}
        />
      </I18nProvider>
    );

    // No "device" framing anywhere on the page.
    expect(html.toLowerCase()).not.toContain("device");

    // Connected IP column + live RFC 5737 IP + Offline fallback.
    expect(html).toContain("Connected IP");
    expect(html).toContain("198.51.100.72");
    expect(html).toContain("Offline");

    // Parent user avatar & visually separated recessed nested well + inset card.
    expect(html).toContain("wg-user-avatar");
    expect(html).toContain(">AJ<");
    expect(html).toContain("wg-users-nested-well");
    expect(html).toContain("wg-users-nested-card");
    expect(html).toContain("Subscription (2)");

    // Right-side Subscription QR & Links Inspector Drawer with deep links & Extend CTA.
    expect(html).toContain("wg-users-drawer");
    expect(html).toContain("Happ");
    expect(html).toContain("Hiddify");
    expect(html).toContain("v2rayN");
    expect(html).toContain("Clash Meta");
    expect(html).toContain("Open Sub Page");
    expect(html).toContain(">Extend<");
    expect(html).not.toContain("Extend +30d");
  });

  it("renders customizable ExtendSubscriptionModal cleanly in EN and RU", () => {
    const enHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ExtendSubscriptionModal
          subscription={TEST_SUBS[0]}
          days="30"
          saving={false}
          onDaysChange={() => undefined}
          onClose={() => undefined}
          onSubmit={() => undefined}
        />
      </I18nProvider>
    );
    expect(enHtml).toContain("Extend Subscription: primary");
    expect(enHtml).toContain('id="wg-extend-days"');
    expect(enHtml).toContain(">Extend<");

    const ruHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <ExtendSubscriptionModal
          subscription={TEST_SUBS[0]}
          days="90"
          saving={false}
          onDaysChange={() => undefined}
          onClose={() => undefined}
          onSubmit={() => undefined}
        />
      </I18nProvider>
    );
    expect(ruHtml).toContain("Продлить подписку: primary");
    expect(ruHtml).toContain(">Продлить<");
  });
});
