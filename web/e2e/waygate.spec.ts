import fs from "node:fs";
import path from "node:path";
import type { Page, TestInfo } from "@playwright/test";
import {
  allowExpectedConsoleError,
  expect,
  loginAsAdmin,
  startMockAgentPeer,
  startWaygatedInstance,
  test
} from "./fixture";

async function saveNamedScreenshot(
  page: Page,
  testInfo: TestInfo,
  filename: string
): Promise<void> {
  const customDir = process.env.WAYGATE_E2E_SCREENSHOT_DIR?.trim();
  const targetPath = customDir
    ? path.join(customDir, filename)
    : testInfo.outputPath(filename);
  fs.mkdirSync(path.dirname(targetPath), { recursive: true });
  await page.screenshot({ path: targetPath, fullPage: true });
}

async function selectCustomOption(
  page: Page,
  triggerSelector: string,
  target: { value?: string; text?: string | RegExp }
): Promise<void> {
  const trigger = page.locator(triggerSelector);
  await trigger.click();
  const popover = page.locator(".wg-select-popover");
  await expect(popover).toBeVisible();
  const option =
    target.value !== undefined
      ? popover.locator(`[role="option"][data-value="${target.value}"]`)
      : popover.locator('[role="option"]', { hasText: target.text });
  await option.click();
  await expect(popover).toBeHidden();
}

async function waitForLazyRouteContent(page: Page): Promise<void> {
  await expect(
    page.locator('main.wg-content > section[role="status"][aria-label="Loading…"]')
  ).toHaveCount(0);
  await expect(
    page
      .locator('main.wg-content h2, main.wg-content h3, main.wg-content [role="tablist"]')
      .first()
  ).toBeVisible();
}

async function confirmDeleteModal(page: Page, expectedText?: string): Promise<void> {
  const modal = page.locator(".wg-modal");
  await expect(modal).toBeVisible();
  if (expectedText) {
    await expect(modal).toContainText(expectedText);
  }
  await modal.getByRole("button", { name: "Delete" }).click();
  await expect(modal).toBeHidden();
}

async function assertNoHorizontalOverflow(page: Page, label: string): Promise<void> {
  const dims = await page.evaluate(() => ({
    scrollWidth: document.documentElement.scrollWidth,
    innerWidth: window.innerWidth
  }));
  expect(
    dims.scrollWidth,
    `Horizontal overflow detected on ${label}: scrollWidth=${dims.scrollWidth} > innerWidth=${dims.innerWidth}`
  ).toBeLessThanOrEqual(dims.innerWidth);
}

interface CreateNodeOptions {
  name: string;
  agentAddr: string;
  ipv4?: string;
  ipv6?: string;
  wgIp?: string;
  publicDomain?: string;
  publishIpv6?: boolean;
  behindSniMux?: boolean;
  sni: string;
  enabled?: boolean;
  ipProviderText?: string | RegExp;
  ipServerId?: string;
  ipLocation?: string;
  ipPrimaryId?: string;
  ipType?: string;
  dnsProviderText?: string | RegExp;
  dnsZoneId?: string;
  dnsRecordName?: string;
}

async function createNodeViaUI(page: Page, opts: CreateNodeOptions): Promise<void> {
  await page.locator("aside.wg-sidebar").getByRole("button", { name: "Nodes" }).click();
  await expect(page.locator("h1.wg-topbar-title")).toHaveText("Nodes");
  await page.getByRole("button", { name: "Add Node" }).click();
  await page.locator("#wg-node-name").fill(opts.name);
  await page.locator("#wg-node-agent").fill(opts.agentAddr);
  if (opts.publicDomain !== undefined) {
    await page.locator("#wg-node-domain").fill(opts.publicDomain);
  }
  if (opts.dnsProviderText !== undefined) {
    await selectCustomOption(page, "#wg-node-dns-provider", { text: opts.dnsProviderText });
    if (opts.dnsZoneId !== undefined) {
      await page.locator("#wg-node-dns-zone").fill(opts.dnsZoneId);
    }
    if (opts.dnsRecordName !== undefined) {
      await page.locator("#wg-node-dns-record").fill(opts.dnsRecordName);
    }
  }
  if (opts.ipv4 !== undefined) {
    await page.locator("#wg-node-ipv4").fill(opts.ipv4);
  }
  if (opts.ipv6 !== undefined) {
    await page.locator("#wg-node-ipv6").fill(opts.ipv6);
  }
  if (opts.wgIp !== undefined) {
    await page.locator("#wg-node-wgip").fill(opts.wgIp);
  }
  if (opts.publishIpv6) {
    await page.locator("#wg-node-publish-ipv6").check();
  }
  if (opts.behindSniMux) {
    await page.locator("#wg-node-sni-mux").check();
  }
  if (opts.enabled === false) {
    await page.locator("#wg-node-enabled").uncheck();
  }
  if (opts.ipProviderText !== undefined) {
    await selectCustomOption(page, "#wg-node-ip-provider", { text: opts.ipProviderText });
    if (opts.ipServerId !== undefined) {
      await page.locator("#wg-node-ip-server-id").fill(opts.ipServerId);
    }
    if (opts.ipLocation !== undefined) {
      await page.locator("#wg-node-ip-location").fill(opts.ipLocation);
    }
    if (opts.ipPrimaryId !== undefined) {
      await page.locator("#wg-node-ip-primary-id").fill(opts.ipPrimaryId);
    }
    if (opts.ipType !== undefined) {
      await selectCustomOption(page, "#wg-node-ip-type", { value: opts.ipType });
    }
  }
  await page.locator("#wg-node-sni").fill(opts.sni);
  await page.getByRole("button", { name: "Generate Keys" }).click();
  await expect(page.locator("#wg-node-pubkey")).not.toHaveValue("");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText(`Node "${opts.name}" created.`)).toBeVisible();
}

test.describe("Waygate Control Plane Chromium E2E", () => {
  test("1. Login, jargon-free UI, theme & EN/RU i18n", async ({ page, waygate }, testInfo) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto(waygate.adminBaseUrl);

    await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
    const loginText = await page.locator("body").innerText();
    expect(loginText).not.toContain("Embedded TypeScript SPA");
    expect(loginText).not.toContain("go:embed");

    await expect(page.locator("html")).toHaveAttribute("lang", "en");
    await expect(page.getByText("Control Plane Console")).toBeVisible();

    await saveNamedScreenshot(page, testInfo, "login.png");

    // Switch EN -> RU -> EN
    await page.getByRole("button", { name: "RU" }).click();
    await expect(page.locator("html")).toHaveAttribute("lang", "ru");
    await expect(page.getByRole("button", { name: "Войти" })).toBeVisible();
    await expect(page.getByText("Консоль управления сетью")).toBeVisible();

    await page.getByRole("button", { name: "EN" }).click();
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
    await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();

    // Toggle Light/Dark theme on login screen
    const initialTheme = await page.locator("html").getAttribute("data-theme");
    const themeToggle = page.locator(".wg-auth-topbar button").last();
    await themeToggle.click();
    const toggledTheme = await page.locator("html").getAttribute("data-theme");
    expect(toggledTheme).not.toBe(initialTheme);
    await themeToggle.click();
    await expect(page.locator("html")).toHaveAttribute("data-theme", initialTheme ?? "dark");

    // Login as admin and verify no dev jargon inside app
    await loginAsAdmin(page, waygate);
    const appText = await page.locator("body").innerText();
    expect(appText).not.toContain("Embedded TypeScript SPA");
    expect(appText).not.toContain("go:embed");

    // Verify theme toggle inside authenticated shell (unified sidebar footer)
    const shellThemeBefore = await page.locator("html").getAttribute("data-theme");
    await page.locator("aside.wg-sidebar button.wg-theme-toggle").click();
    const shellThemeAfter = await page.locator("html").getAttribute("data-theme");
    expect(shellThemeAfter).not.toBe(shellThemeBefore);
  });

  test("2. Responsive layout & working 3-bar sidebar toggle", async ({
    page,
    waygate
  }, testInfo) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    const sidebar = page.locator("aside.wg-sidebar");
    const menuToggle = page.locator("button.wg-menu-toggle");

    const expandedBox = await sidebar.boundingBox();
    expect(expandedBox).not.toBeNull();
    expect(expandedBox?.width ?? 0).toBeGreaterThanOrEqual(220);

    // Collapse sidebar
    await menuToggle.click();
    await expect(sidebar).toHaveClass(/is-collapsed/);
    await expect
      .poll(async () => (await sidebar.boundingBox())?.width ?? 999)
      .toBeLessThanOrEqual(80);

    // Expand sidebar back
    await menuToggle.click();
    await expect(sidebar).not.toHaveClass(/is-collapsed/);
    await expect
      .poll(async () => (await sidebar.boundingBox())?.width ?? 0)
      .toBeGreaterThanOrEqual(220);

    // Assert 0 horizontal overflow across all desktop pages
    const desktopNavLabels = [
      "Dashboard",
      "Monitoring",
      "Alerts",
      "Users & Subscriptions",
      "Gateways",
      "Chains",
      "Nodes",
      "IP & Providers",
      "Audit Log",
      "Settings"
    ];
    for (const label of desktopNavLabels) {
      await page.locator("aside.wg-sidebar").getByRole("button", { name: label }).click();
      await waitForLazyRouteContent(page);
      await assertNoHorizontalOverflow(page, `desktop ${label}`);
    }

    // Tablet 768x1024: mobile drawer behavior
    await page.setViewportSize({ width: 768, height: 1024 });
    await expect(sidebar).not.toHaveClass(/is-open/);
    await menuToggle.click();
    await expect(sidebar).toHaveClass(/is-open/);
    await expect
      .poll(async () => (await sidebar.boundingBox())?.x ?? -100)
      .toBeGreaterThanOrEqual(0);

    await sidebar.getByRole("button", { name: "Users & Subscriptions" }).click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Users & Subscriptions");
    await expect(sidebar).not.toHaveClass(/is-open/);
    await expect
      .poll(async () => (await sidebar.boundingBox())?.x ?? 0)
      .toBeLessThanOrEqual(-200);
    await waitForLazyRouteContent(page);
    await assertNoHorizontalOverflow(page, "tablet Users & Subscriptions");

    // Mobile 375x812: mobile drawer + 0 horizontal overflow
    await page.setViewportSize({ width: 375, height: 812 });
    await menuToggle.click();
    await expect(sidebar).toHaveClass(/is-open/);
    await expect
      .poll(async () => (await sidebar.boundingBox())?.x ?? -100)
      .toBeGreaterThanOrEqual(0);
    await sidebar.getByRole("button", { name: "Dashboard" }).click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Dashboard");
    await expect(sidebar).not.toHaveClass(/is-open/);
    await expect
      .poll(async () => (await sidebar.boundingBox())?.x ?? 0)
      .toBeLessThanOrEqual(-200);
    const titleFits = await page
      .locator("h1.wg-topbar-title")
      .evaluate((el) => el.scrollWidth <= el.clientWidth);
    expect(titleFits).toBe(true);
    await waitForLazyRouteContent(page);
    await assertNoHorizontalOverflow(page, "mobile Dashboard");

    await saveNamedScreenshot(page, testInfo, "mobile-375.png");
  });

  test("3. Dashboard placeholder banner, General settings, Admins, Backup & Audit", async ({
    page,
    waygate
  }, testInfo) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    // Dashboard has no Quick Actions block, KPI cards & status panels are clickable (mouse + keyboard)
    await expect(page.getByText("Quick Actions")).toHaveCount(0);
    await expect(page.locator(".wg-kpi.wg-kpi-interactive")).toHaveCount(4);

    // Clicking Nodes Online KPI navigates to #nodes
    await page.locator(".wg-kpi.wg-kpi-interactive").first().click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Nodes");
    await expect(page).toHaveURL(/#nodes$/);

    // Keyboard Enter on Users & Subscriptions KPI navigates to #users
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Dashboard" }).click();
    const usersKpi = page
      .locator(".wg-kpi.wg-kpi-interactive")
      .filter({ hasText: "Users & Subscriptions" });
    await usersKpi.focus();
    await page.keyboard.press("Enter");
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Users & Subscriptions");
    await expect(page).toHaveURL(/#users$/);

    // Clicking Live Bandwidth KPI navigates to #monitoring
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Dashboard" }).click();
    await page
      .locator(".wg-kpi.wg-kpi-interactive")
      .filter({ hasText: "Live Bandwidth" })
      .click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Monitoring");
    await expect(page).toHaveURL(/#monitoring$/);

    // Placeholder banner visible on Dashboard
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Dashboard" }).click();
    await expect(
      page.getByText("Subscription base URL is still set to a placeholder.")
    ).toBeVisible();
    await saveNamedScreenshot(page, testInfo, "dashboard.png");

    // Click through to Settings -> General and set RFC 5737 public HTTPS origin
    await page.getByRole("button", { name: "Configure in General Settings" }).click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Settings");
    await expect(page.locator("#wg-gen-url")).toHaveValue("https://sub.example.com");

    await page.locator("#wg-gen-url").fill("https://198.51.100.10");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText("General settings saved.")).toBeVisible();
    await saveNamedScreenshot(page, testInfo, "settings.png");

    // Return to Dashboard and verify warning disappears
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Dashboard" }).click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Dashboard");
    await expect(
      page.getByText("Subscription base URL is still set to a placeholder.")
    ).toHaveCount(0);

    // Settings -> Admins: create operator, verify self delete disabled, delete operator
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Settings" }).click();
    await page.getByRole("tab", { name: "Admins" }).click();
    await expect(page.locator("tbody tr")).toHaveCount(1);

    await page.getByRole("button", { name: "Create Admin" }).click();
    await page.locator("#wg-adm-new-user").fill("operator");
    await page.locator("#wg-adm-new-pwd").fill("waygate-e2e-operator-1");
    await page.getByRole("button", { name: "Create", exact: true }).click();
    await expect(page.getByText('Administrator "operator" created.')).toBeVisible();
    await expect(page.locator("tbody tr")).toHaveCount(2);

    const adminRow = page.locator("tbody tr").filter({ hasText: "admin" }).first();
    await expect(adminRow.getByRole("button", { name: "Delete" })).toBeDisabled();

    const operatorRow = page.locator("tbody tr").filter({ hasText: "operator" }).first();
    await expect(operatorRow.getByRole("button", { name: "Delete" })).toBeEnabled();
    await operatorRow.getByRole("button", { name: "Delete" }).click();
    const confirmAdminModal = page.locator(".wg-modal");
    await expect(confirmAdminModal).toBeVisible();
    await expect(confirmAdminModal).toContainText("operator");
    await confirmAdminModal.getByRole("button", { name: "Cancel" }).click();
    await expect(confirmAdminModal).toBeHidden();
    await expect(page.locator("tbody tr")).toHaveCount(2);

    await operatorRow.getByRole("button", { name: "Delete" }).click();
    await confirmDeleteModal(page, "operator");
    await expect(page.getByText('Administrator "operator" deleted.')).toBeVisible();
    await expect(page.locator("tbody tr")).toHaveCount(1);

    // Settings -> Backup: download SQLite backup (Audit Log is now a dedicated top-level section)
    await page.getByRole("tab", { name: "Backup", exact: true }).click();
    const downloadPromise = page.waitForEvent("download");
    await page.getByRole("button", { name: "Download Backup" }).click();
    const download = await downloadPromise;
    const backupPath = await download.path();
    expect(backupPath).not.toBeNull();
    if (backupPath) {
      const header = fs.readFileSync(backupPath).subarray(0, 16).toString("ascii");
      expect(header.startsWith("SQLite format 3")).toBe(true);
    }

    // Standalone Audit Log top-level section
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Audit Log" }).click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Audit Log");
    const auditRows = page.locator("table.wg-table tbody tr");
    await expect(auditRows.first()).toBeVisible();
    const auditText = await page.locator("table.wg-table").innerText();
    expect(auditText).toContain("admin");

    // Dashboard "View full log" and clickable audit rows navigate directly to Audit Log
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Dashboard" }).click();
    const auditBtn = page.locator(".wg-activity-btn").first();
    await expect(auditBtn).toBeVisible();
    await auditBtn.click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Audit Log");
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Dashboard" }).click();
    await page.getByRole("button", { name: "View full log" }).click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Audit Log");
  });

  test("4. Users & Subscriptions (1:N), dropdown actions & chains column", async ({
    page,
    waygate
  }, testInfo) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    // Update sub_base_url to non-placeholder HTTPS origin first
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Settings" }).click();
    await page.locator("#wg-gen-url").fill("https://198.51.100.10");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText("General settings saved.")).toBeVisible();

    // Users & Subscriptions: create alice + iphone with default ∞ Never expires
    await page
      .locator("aside.wg-sidebar")
      .getByRole("button", { name: "Users & Subscriptions" })
      .click();
    await page.getByRole("button", { name: "Create User" }).click();
    await expect(page.getByRole("button", { name: "∞ Never expires" })).toHaveAttribute(
      "aria-pressed",
      "true"
    );
    await expect(page.locator("#wg-user-init-sub-expire")).toHaveCount(0);
    await page.locator("#wg-u-username").fill("alice");
    await page.locator("#wg-u-display").fill("Alice Johnson");
    await page.locator("#wg-user-init-sub-name").fill("iphone");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText('User "alice" created.')).toBeVisible();

    // New Subscription modal also defaults to ∞ Never expires and supports all presets (+7d/+30d/+90d/+1y/custom)
    const aliceRow = page.locator("tbody tr").filter({ hasText: "@alice" }).first();
    await aliceRow.getByRole("button", { name: "Subscription", exact: true }).click();
    const subModal = page.locator(".wg-modal");
    await expect(subModal.getByRole("button", { name: "∞ Never expires" })).toHaveAttribute(
      "aria-pressed",
      "true"
    );
    await subModal.getByRole("button", { name: "+7d" }).click();
    await expect(page.locator("#wg-sub-expire")).not.toHaveValue("");
    await subModal.getByRole("button", { name: "+90d" }).click();
    await expect(page.locator("#wg-sub-expire")).not.toHaveValue("");
    await subModal.getByRole("button", { name: "+1y" }).click();
    await expect(page.locator("#wg-sub-expire")).not.toHaveValue("");
    await subModal.getByRole("button", { name: "Custom date" }).click();
    await expect(page.locator("#wg-sub-expire")).toBeVisible();
    await subModal.getByRole("button", { name: "∞ Never expires" }).click();
    await expect(page.locator("#wg-sub-expire")).toHaveCount(0);
    await page.locator("#wg-sub-name").fill("laptop");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText('Subscription "laptop" created.')).toBeVisible();

    await expect(aliceRow).toContainText("2 / 2 active");
    await expect(aliceRow).toContainText("0 B / ∞");

    // Expand alice's nested subscriptions and verify ∞ badge with accessible tooltip
    await page.getByRole("button", { name: "Show profiles (alice)" }).click();
    const nestedTable = page.locator("table.wg-table-nested");
    await expect(nestedTable).toBeVisible();
    await expect(nestedTable.locator("thead")).toContainText("Chains");
    await expect(nestedTable.locator("thead")).not.toContainText("Direct Exit");

    const iphoneRow = nestedTable.locator("tbody tr").filter({ hasText: "iphone" }).first();
    await expect(iphoneRow).toContainText("None");
    await expect(iphoneRow.locator('[aria-label="Never expires (∞)"]')).toHaveText("∞");
    await saveNamedScreenshot(page, testInfo, "users-1n.png");

    // Switch to All Subscriptions view and verify Chains & Actions columns
    await page.getByRole("button", { name: "All Subscriptions" }).click();
    const allSubsTable = page.locator("table.wg-table");
    await expect(allSubsTable.locator("thead th").nth(4)).toHaveText("Chains");
    await expect(allSubsTable.locator("thead th").nth(5)).toHaveText("Actions");

    // Open dropdown menu on iphone and trigger Extend modal (default +30d) & Rotate token
    const iphoneAllRow = allSubsTable
      .locator("tbody tr")
      .filter({ hasText: "iphone" })
      .first();
    await iphoneAllRow.getByRole("button", { name: "More actions (iphone)" }).click();
    await page.getByRole("menuitem", { name: "Extend" }).click();
    const extendModal = page.locator(
      '[role="dialog"][aria-label="Extend Subscription: iphone"]'
    );
    await expect(extendModal).toBeVisible();
    await expect(extendModal.locator("#wg-extend-days")).toHaveValue("30");
    await extendModal.getByRole("button", { name: "Extend", exact: true }).click();
    await expect(extendModal).toBeHidden();
    await expect(page.getByText('Extended "iphone" by 30 days.')).toBeVisible();

    await iphoneAllRow.getByRole("button", { name: "More actions (iphone)" }).click();
    await page.getByRole("menuitem", { name: "Rotate token" }).click();
    await expect(page.getByText('Subscription token rotated for "iphone".')).toBeVisible();

    // Open QR / Links modal and verify subscription URL starts with https://198.51.100.10/sub/
    await iphoneAllRow.getByRole("button", { name: "QR / Links" }).click();
    const subUrlInput = page.locator(".wg-modal input.wg-input.wg-mono").first();
    await expect(subUrlInput).toBeVisible();
    const subUrlValue = await subUrlInput.inputValue();
    expect(subUrlValue.startsWith("https://198.51.100.10/sub/")).toBe(true);
  });

  test("5. Live Remnawave subscription page, JSON metadata & custom override", async ({
    page,
    waygate
  }, testInfo) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    // Create user alice with initial subscription iphone
    await page
      .locator("aside.wg-sidebar")
      .getByRole("button", { name: "Users & Subscriptions" })
      .click();
    await page.getByRole("button", { name: "Create User" }).click();
    await page.locator("#wg-u-username").fill("alice");
    await page.locator("#wg-user-init-sub-name").fill("iphone");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText('User "alice" created.')).toBeVisible();

    // Extract live sub_token via QR / Links modal
    await page.getByRole("button", { name: "Show profiles (alice)" }).click();
    const iphoneRow = page
      .locator("table.wg-table-nested tbody tr")
      .filter({ hasText: "iphone" })
      .first();
    await iphoneRow.getByRole("button", { name: "QR / Links" }).click();
    const subUrlValue = await page
      .locator(".wg-modal input.wg-input.wg-mono")
      .first()
      .inputValue();
    const parsedSubUrl = new URL(subUrlValue);
    const liveSubUrl = `${waygate.subBaseUrl}${parsedSubUrl.pathname}`;

    // Visit live subscription page in Chromium
    await page.goto(liveSubUrl);
    await expect(page.locator("h1")).toBeVisible();
    await expect(page.locator("body")).toContainText("Account:");
    await expect(page.locator("body")).toContainText("alice");
    await expect(page.locator("body")).toContainText("Device:");
    await expect(page.locator("body")).toContainText("iphone");
    await expect(page.locator("body")).not.toContainText("Available Nodes");
    await expect(page.getByRole("heading", { name: "Quick Setup" })).toBeVisible();
    await expect(page.locator(".os-panel:visible ol.steps li").first()).not.toContainText(
      /^1\.\s/
    );
    const formatHeights = await page
      .locator("section", { has: page.getByRole("heading", { name: "Download Formats" }) })
      .locator(".btn-grid a.btn")
      .evaluateAll((els) => els.map((el) => Math.round(el.getBoundingClientRect().height)));
    expect(formatHeights).toHaveLength(5);
    expect(new Set(formatHeights).size).toBe(1);

    // Verify OS setup tabs switch platforms
    const androidTab = page.locator("button.os-tab[data-os='android']");
    await androidTab.click();
    await expect(androidTab).toHaveAttribute("aria-selected", "true");
    await expect(page.locator(".os-panel[data-os-panel='android']")).toBeVisible();

    const windowsTab = page.locator("button.os-tab[data-os='windows']");
    await windowsTab.click();
    await expect(windowsTab).toHaveAttribute("aria-selected", "true");
    await expect(page.locator(".os-panel[data-os-panel='windows']")).toBeVisible();

    // Verify EN | RU language toggle
    const langBtn = page.locator("#lang-toggle-btn");
    await langBtn.click();
    await expect(page.locator("html")).toHaveAttribute("lang", "ru");
    await expect(page.getByRole("heading", { name: "Быстрая настройка" })).toBeVisible();
    await langBtn.click();
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
    await expect(page.getByRole("heading", { name: "Quick Setup" })).toBeVisible();

    await saveNamedScreenshot(page, testInfo, "sub-page.png");

    // Verify ?format=json endpoint returns valid JSON metadata
    const jsonResp = await page.request.get(`${liveSubUrl}?format=json`);
    expect(jsonResp.status()).toBe(200);
    const jsonMeta = (await jsonResp.json()) as Record<string, unknown>;
    expect(jsonMeta.username).toBe("alice");
    expect(jsonMeta.subscription_name).toBe("iphone");
    expect(jsonMeta.is_active).toBe(true);

    // Admin UI Settings -> Subscription Page: branding + custom HTML + Preview + Save
    await page.goto(waygate.adminBaseUrl);
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Dashboard");
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Settings" }).click();
    await page.getByRole("tab", { name: "Subscription Page" }).click();

    await page.locator("#wg-sp-title").fill("Atlas");
    await expect(page.locator("#wg-sp-html")).toHaveCount(0);
    await page.getByLabel("Use Custom HTML Template Override").check();
    await expect(page.locator("#wg-sp-html")).toBeVisible();
    await expect(page.getByRole("button", { name: "Load starter template" })).toBeVisible();
    await page
      .locator("#wg-sp-html")
      .fill("<h1>Custom Atlas {{.Username}} - {{.SubscriptionName}}</h1>");

    await page.getByRole("button", { name: "Preview" }).click();
    const previewFrame = page.locator("iframe.wg-preview-frame");
    await expect(previewFrame).toBeVisible();
    const srcDoc = await previewFrame.getAttribute("srcdoc");
    expect(srcDoc).toContain("Custom Atlas");

    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText("Subscription page settings saved.")).toBeVisible();

    // Revisit live subscription page and verify custom HTML renders
    await page.goto(liveSubUrl);
    await expect(page.locator("h1")).toHaveText("Custom Atlas alice - iphone");

    // Reset to Default in Admin UI and verify default Remnawave page is restored
    await page.goto(waygate.adminBaseUrl);
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Settings" }).click();
    await page.getByRole("tab", { name: "Subscription Page" }).click();
    await page.getByRole("button", { name: "Reset to Default" }).click();
    await expect(
      page.getByText("Subscription page settings reset to defaults.")
    ).toBeVisible();

    await page.goto(liveSubUrl);
    await expect(page.getByRole("heading", { name: "Quick Setup" })).toBeVisible();
    await expect(page.locator("body")).not.toContainText("Custom Atlas alice - iphone");
  });

  test("6. Separated VM/Cloud & DNS providers + IP Rotation Wizard", async ({
    page,
    waygate
  }, testInfo) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    await page
      .locator("aside.wg-sidebar")
      .getByRole("button", { name: "IP & Providers" })
      .click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("IP & Providers");

    // IP Rotation Wizard must be immediately visible above the fold on the default tab
    const wizardHeading = page.getByRole("heading", { name: "IP Rotation Wizard" });
    await expect(wizardHeading).toBeVisible();
    const wizardBox = await wizardHeading.boundingBox();
    expect(wizardBox).not.toBeNull();
    expect(wizardBox?.y ?? 9999).toBeLessThan(600);
    await expect(page.locator("#wg-rot-node")).toBeVisible();
    await expect(page.locator("#wg-rot-prov")).toBeVisible();
    await expect(page.locator("#wg-rot-ipv4")).toBeVisible();
    await expect(page.locator("#wg-rot-ipv6")).toBeVisible();
    await expect(page.locator("#wg-rot-dns-prov")).toBeVisible();
    await expect(page.getByRole("button", { name: "Create Rotation Plan" })).toBeVisible();
    await saveNamedScreenshot(page, testInfo, "ip-rotation.png");

    // Switch to Providers tab
    await page.getByRole("tab", { name: /^Providers/ }).click();
    const vmTab = page.getByRole("tab", { name: /VM \/ Cloud Providers/ });
    const dnsTab = page.getByRole("tab", { name: /DNS Providers/ });
    await expect(vmTab).toBeVisible();
    await expect(dnsTab).toBeVisible();
    await expect(vmTab).toHaveAttribute("aria-selected", "true");

    // Create manual VM provider
    await page.getByRole("button", { name: "Add VM / Cloud Provider" }).click();
    await page.locator("#wg-prov-name").fill("manual-vm-1");
    await selectCustomOption(page, "#wg-prov-kind", { value: "manual" });
    await page.getByRole("button", { name: "Save Provider" }).click();
    await expect(page.getByText('Provider "manual-vm-1" added.')).toBeVisible();

    // Appears under VM/Cloud tab
    await expect(page.locator("table.wg-table")).toContainText("manual-vm-1");

    // Does NOT appear under DNS tab
    await dnsTab.click();
    await expect(dnsTab).toHaveAttribute("aria-selected", "true");
    const providersSection = page.locator("section").filter({ has: dnsTab });
    await expect(providersSection.getByText("No DNS providers configured yet.")).toBeVisible();
    await expect(providersSection).not.toContainText("manual-vm-1");

    // Reachability & History tab holds full check history
    await page.getByRole("tab", { name: /Reachability & History/ }).click();
    await expect(
      page.getByRole("heading", { name: "IP Reachability & Health" })
    ).toBeVisible();
    await expect(page.getByRole("heading", { name: "Check History" })).toBeVisible();
  });

  test("7. External VM provider plugin via dynamic catalog", async ({ page }) => {
    const waygate = await startWaygatedInstance({ withExamplePlugin: true });
    try {
      await page.setViewportSize({ width: 1440, height: 900 });
      await loginAsAdmin(page, waygate);

      await page
        .locator("aside.wg-sidebar")
        .getByRole("button", { name: "IP & Providers" })
        .click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("IP & Providers");

      await page.getByRole("tab", { name: /^Providers/ }).click();
      const vmTab = page.getByRole("tab", { name: /VM \/ Cloud Providers/ });
      const dnsTab = page.getByRole("tab", { name: /DNS Providers/ });

      await page.getByRole("button", { name: "Add VM / Cloud Provider" }).click();
      const kindSelect = page.locator("#wg-prov-kind");
      await kindSelect.click();
      const kindPopover = page.locator(".wg-select-popover");
      await expect(kindPopover).toBeVisible();
      await expect(kindPopover.locator('[role="option"][data-value="hetzner"]')).toHaveText(
        /Hetzner Cloud/
      );
      await expect(kindPopover.locator('[role="option"][data-value="example-vm"]')).toHaveText(
        /Example Cloud VM Plugin.*Plugin/
      );

      await kindPopover.locator('[role="option"][data-value="example-vm"]').click();
      await expect(kindPopover).toBeHidden();
      const modal = page.locator(".wg-modal");
      await expect(modal).toContainText("Example Cloud VM Plugin");
      await expect(
        modal.locator(".wg-nested-panel .wg-badge", { hasText: "Plugin" })
      ).toBeVisible();

      const apiTokenInput = page.locator("#wg-prov-key-api_token");
      const regionSelect = page.locator("#wg-prov-key-region");
      const endpointInput = page.locator("#wg-prov-key-endpoint");
      await expect(apiTokenInput).toHaveAttribute("type", "password");
      await expect(apiTokenInput).toHaveAttribute("required", "");
      await expect(regionSelect).toBeVisible();
      await expect(endpointInput).toBeVisible();

      await page.locator("#wg-prov-name").fill("example-vm-1");
      await apiTokenInput.fill("example-vm-token-001");
      await selectCustomOption(page, "#wg-prov-key-region", { value: "eu-central" });
      await endpointInput.fill("https://api.example.com");
      await page.getByRole("button", { name: "Save Provider" }).click();

      await expect(page.getByText('Provider "example-vm-1" added.')).toBeVisible();
      const providersSection = page.locator("section").filter({ has: vmTab });
      await expect(providersSection.locator("table.wg-table")).toContainText("example-vm-1");
      await expect(providersSection.locator("table.wg-table")).toContainText(
        "Example Cloud VM Plugin"
      );
      await expect(providersSection.locator("table.wg-table")).toContainText("Plugin");

      // Does NOT appear under DNS tab
      await dnsTab.click();
      await expect(dnsTab).toHaveAttribute("aria-selected", "true");
      await expect(
        providersSection.getByText("No DNS providers configured yet.")
      ).toBeVisible();
      await expect(providersSection).not.toContainText("example-vm-1");

      // Selecting external VM plugin in Rotation Wizard unlocks cloud IP allocation checkboxes
      await page.getByRole("tab", { name: /^IP Rotation/ }).click();
      await selectCustomOption(page, "#wg-rot-prov", {
        text: /example-vm-1/
      });
      await expect(page.locator("#wg-rot-alloc-v4")).toBeVisible();
      await expect(page.locator("#wg-rot-alloc-v6")).toBeVisible();
    } finally {
      if (!page.isClosed()) {
        await page.goto("about:blank").catch(() => undefined);
      }
      await waygate.stop();
    }
  });

  test("8. Monitoring cluster load overview, node public_domain & subscription VLESS host", async ({
    page,
    waygate
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    const peerDom = await startMockAgentPeer(waygate, { nodeName: "node-dom" });

    try {
      // Monitoring displays Cluster System Load overview card
      await page
        .locator("aside.wg-sidebar")
        .getByRole("button", { name: "Monitoring" })
        .click();
      await expect(page.getByRole("heading", { name: "Cluster System Load" })).toBeVisible();
      await expect(page.getByText("Cluster CPU Load")).toBeVisible();
      await expect(page.getByText("Cluster Memory")).toBeVisible();
      await expect(page.getByText("Total Traffic")).toBeVisible();

      // Nodes: configure two universal nodes (one with public_domain backed by live peer),
      // and verify Escape on open Select does not close the modal
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Nodes" }).click();
      await page.getByRole("button", { name: "Add Node" }).click();
      await page.locator("#wg-node-transport").click();
      await expect(page.locator(".wg-select-popover")).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(page.locator(".wg-select-popover")).toBeHidden();
      await expect(page.locator(".wg-modal")).toBeVisible();

      await page.locator("#wg-node-name").fill("node-2");
      await page.locator("#wg-node-agent").fill("127.0.0.1:19991");
      await page.locator("#wg-node-ipv4").fill("203.0.113.20");
      await page.locator("#wg-node-sni").fill("edge2.example.com");
      await page.locator("#wg-node-enabled").uncheck();
      await page.getByRole("button", { name: "Generate Keys" }).click();
      await expect(page.locator("#wg-node-pubkey")).not.toHaveValue("");
      await page.getByRole("button", { name: "Save" }).click();
      await expect(page.getByText('Node "node-2" created.')).toBeVisible();

      await page.getByRole("button", { name: "Add Node" }).click();
      await page.locator("#wg-node-name").fill("node-dom");
      await page.locator("#wg-node-agent").fill(peerDom.addr);
      await page.locator("#wg-node-ipv4").fill("198.51.100.10");
      await page.locator("#wg-node-sni").fill("node.example.com");
      await page.locator("#wg-node-domain").fill("node.example.com");
      await page.getByRole("button", { name: "Generate Keys" }).click();
      await expect(page.locator("#wg-node-pubkey")).not.toHaveValue("");
      await page.getByRole("button", { name: "Save" }).click();
      await expect(page.getByText('Node "node-dom" created.')).toBeVisible();
      await expect(page.locator("table.wg-table")).toContainText("node.example.com");

      // Revisit Monitoring with 2 nodes: verify cluster aggregate option, node load breakdown rows,
      // and Refresh -> 6h -> 1h refetch (no stale skipSeriesEffectKeyRef)
      await page
        .locator("aside.wg-sidebar")
        .getByRole("button", { name: "Monitoring" })
        .click();
      await expect(page.getByRole("heading", { name: "Cluster System Load" })).toBeVisible();
      await expect(page.locator("tr.wg-node-load-row")).toHaveCount(2);
      await expect(
        page.getByRole("combobox", { name: "Select node for charts" })
      ).toContainText("All nodes (Cluster aggregate)");
      const refreshBtn = page.getByRole("button", { name: "Refresh" }).first();
      await Promise.all([
        page.waitForResponse(
          (res) =>
            res.url().includes("/api/v1/metrics/timeseries") && res.url().includes("range=1h")
        ),
        refreshBtn.click()
      ]);
      await expect(refreshBtn).toBeEnabled();
      await Promise.all([
        page.waitForRequest(
          (req) =>
            req.url().includes("/api/v1/metrics/timeseries") && req.url().includes("range=6h")
        ),
        page.getByRole("button", { name: "6h", exact: true }).click()
      ]);
      await Promise.all([
        page.waitForRequest(
          (req) =>
            req.url().includes("/api/v1/metrics/timeseries") && req.url().includes("range=1h")
        ),
        page.getByRole("button", { name: "1h", exact: true }).click()
      ]);

      // Create an enabled 1-hop chain on node-dom so subscriptions emit VLESS endpoints
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Chains" }).click();
      await page.locator("#wg-chain-add-btn").click();
      const domBuilder = page.locator("form.wg-infra-builder");
      await expect(domBuilder).toBeVisible();
      await page.locator("#wg-chain-name").fill("dom-chain");
      await selectCustomOption(page, "#wg-chain-hop-0-node", { text: /node-dom/ });
      await domBuilder.locator("#wg-chain-builder-save").click();
      await expect(page.getByText('Chain "dom-chain" created.')).toBeVisible();

      // Verify generated VLESS subscription uses node public_domain instead of raw IP
      await page
        .locator("aside.wg-sidebar")
        .getByRole("button", { name: "Users & Subscriptions" })
        .click();
      await page.getByRole("button", { name: "Create User" }).click();
      await page.locator("#wg-u-username").fill("domuser");
      await page.locator("#wg-user-init-sub-name").fill("macbook");
      await page.locator('input[id^="wg-user-init-sub-chain-"]').first().check();
      await page.getByRole("button", { name: "Save" }).click();
      await expect(page.getByText('User "domuser" created.')).toBeVisible();
      await page.getByRole("button", { name: "Show profiles (domuser)" }).click();
      await page
        .locator("table.wg-table-nested tbody tr")
        .filter({ hasText: "macbook" })
        .first()
        .getByRole("button", { name: "QR / Links" })
        .click();
      const domSubUrl = await page
        .locator(".wg-modal input.wg-input.wg-mono")
        .first()
        .inputValue();
      await page.keyboard.press("Escape");
      const domSubPath = new URL(domSubUrl).pathname;
      const vlessResp = await page.request.get(
        `${waygate.subBaseUrl}${domSubPath}?format=vless`
      );
      expect(vlessResp.status()).toBe(200);
      const decodedVless = Buffer.from((await vlessResp.text()).trim(), "base64").toString(
        "utf8"
      );
      expect(decodedVless).toContain("@node.example.com:");
      expect(decodedVless).not.toContain("@198.51.100.10:");

      // Telegram settings hides API Base URL inside collapsed Advanced settings
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Settings" }).click();
      await page.getByRole("tab", { name: "Telegram" }).click();
      await expect(page.locator("#wg-tg-api")).toBeHidden();
      await page.getByText("Advanced settings").click();
      await expect(page.locator("#wg-tg-api")).toBeVisible();
    } finally {
      await peerDom.stop();
    }
  });

  test("9. Edge-case hardening: empty sub_base_url auto-derive & preview, Telegram details, SubPage guards & Select scroll/validation", async ({
    page,
    waygate
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    // Create a user to obtain a live subscription path
    await page
      .locator("aside.wg-sidebar")
      .getByRole("button", { name: "Users & Subscriptions" })
      .click();
    await page.getByRole("button", { name: "Create User" }).click();
    await page.locator("#wg-u-username").fill("autourl");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText('User "autourl" created.')).toBeVisible();
    await page.getByRole("button", { name: "Show profiles (autourl)" }).click();
    await page
      .locator("table.wg-table-nested tbody tr")
      .first()
      .getByRole("button", { name: "QR / Links" })
      .click();
    const initialSubUrl = await page
      .locator(".wg-modal input.wg-input.wg-mono")
      .first()
      .inputValue();
    const subPath = new URL(initialSubUrl).pathname;
    await page.keyboard.press("Escape");

    // 1. Clear sub_base_url to "": shows auto-detect info (not placeholder warn), preview succeeds, and live sub server derives request Host
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Settings" }).click();
    await page.locator("#wg-gen-url").fill("");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText("General settings saved.")).toBeVisible();
    await expect(page.getByText(/Auto-detect mode is active/i)).toBeVisible();
    await expect(page.locator(".wg-banner-warn")).toHaveCount(0);

    // Dashboard also avoids false placeholder warning when sub_base_url is intentionally empty
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Dashboard" }).click();
    await expect(page.locator(".wg-banner-warn")).toHaveCount(0);

    // Users QR / Links modal warns clearly when links are relative
    await page
      .locator("aside.wg-sidebar")
      .getByRole("button", { name: "Users & Subscriptions" })
      .click();
    await page.getByRole("button", { name: "Show profiles (autourl)" }).click();
    await page
      .locator("table.wg-table-nested tbody tr")
      .first()
      .getByRole("button", { name: "QR / Links" })
      .click();
    await expect(page.getByText(/Subscription Base URL is not set/i)).toBeVisible();
    await page.keyboard.press("Escape");

    // Live subscription server must derive request Host instead of stale startup sub.example.com
    const liveHtmlResp = await page.request.get(`${waygate.subBaseUrl}${subPath}?format=html`);
    expect(liveHtmlResp.status()).toBe(200);
    const liveHtml = await liveHtmlResp.text();
    expect(liveHtml).toContain(`${waygate.subBaseUrl}${subPath}`);
    expect(liveHtml).not.toContain("https://sub.example.com");

    // Subscription Page Preview must succeed even with empty sub_base_url
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Settings" }).click();
    await page.getByRole("tab", { name: "Subscription Page" }).click();
    await page.getByRole("button", { name: "Preview" }).click();
    await expect(page.locator("iframe.wg-preview-frame")).toBeVisible();

    // 2. SubPage: enabling custom HTML pre-fills valid starter template; unchecking with invalid draft still saves; last app button stays locked
    await page.getByLabel("Use Custom HTML Template Override").check();
    await expect(page.locator("#wg-sp-html")).toHaveValue(/\{\{if \.IsActive\}\}/);
    await page.locator("#wg-sp-html").fill("<html>{{.BrokenField}}</html>");
    await page.getByLabel("Use Custom HTML Template Override").uncheck();
    for (const app of ["v2rayNG", "Hiddify", "Streisand", "Shadowrocket", "Clash / Mihomo"]) {
      await page.getByLabel(app).uncheck();
    }
    await expect(page.getByLabel("Happ")).toBeDisabled();
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText("Subscription page settings saved.")).toBeVisible();
    await expect(page.locator(".wg-app-pill input:checked")).toHaveCount(1);

    // 3. Telegram: Advanced settings <details> remains open when clearing a custom URL
    await page.getByRole("tab", { name: "Telegram" }).click();
    await page.getByText("Advanced settings").click();
    await expect(page.locator("#wg-tg-api")).toBeVisible();
    await page.locator("#wg-tg-api").fill("https://tg-proxy.example.com");
    await page.locator("#wg-tg-api").fill("");
    await expect(page.locator("#wg-tg-api")).toBeVisible();

    // 4. Select required validation forwards focus to combobox trigger and marks aria-invalid
    await page
      .locator("aside.wg-sidebar")
      .getByRole("button", { name: "IP & Providers" })
      .click();
    await page.getByRole("button", { name: "Create Rotation Plan" }).click();
    await expect(page.locator("#wg-rot-node")).toBeFocused();
    await expect(page.locator("#wg-rot-node")).toHaveAttribute("aria-invalid", "true");

    // 5. Select Cyrillic type-ahead in RU mode (real Russian keyboard dispatches keydown with Cyrillic key)
    await page.getByRole("button", { name: "RU" }).click();
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Узлы" }).click();
    await page.getByRole("button", { name: "Добавить узел" }).click();
    await page.locator("#wg-node-rmode").focus();
    await page.locator("#wg-node-rmode").dispatchEvent("keydown", { key: "в", bubbles: true });
    await expect(page.locator(".wg-select-popover")).toBeVisible();
    await expect(
      page.locator('.wg-select-option.is-highlighted[data-value="external"]')
    ).toBeVisible();
    await page.keyboard.press("Escape");
    await page.keyboard.press("Escape");
    await expect(page.locator(".wg-modal")).toBeHidden();

    // 6. General Settings: typing a real URL from auto-detect mode must not flash placeholder warning
    await page.getByRole("button", { name: "EN" }).click();
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Settings" }).click();
    await page.getByRole("tab", { name: "General" }).click();
    await page.locator("#wg-gen-url").fill("https://198.51.100.10");
    await expect(
      page.getByText("Subscription base URL is currently a placeholder")
    ).toBeHidden();
    await page.locator("#wg-gen-url").fill("");

    // 7. Select <label htmlFor> click cleanly toggles open -> closed
    await page.getByRole("tab", { name: "Subscription Page" }).click();
    await page.locator('label[for="wg-sp-lang"]').click();
    await expect(page.locator(".wg-select-popover")).toBeVisible();
    await page.locator('label[for="wg-sp-lang"]').click();
    await expect(page.locator(".wg-select-popover")).toBeHidden();

    // 8. Mobile 375x667 modal scroll: scrolling open Select trigger out of view closes popover cleanly
    await page.getByRole("button", { name: "RU" }).click();
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Узлы" }).click();
    await page.getByRole("button", { name: "Добавить узел" }).click();
    await page.setViewportSize({ width: 375, height: 667 });
    await page.locator("#wg-node-transport").scrollIntoViewIfNeeded();
    await page.locator("#wg-node-transport").click();
    await expect(page.locator(".wg-select-popover")).toBeVisible();
    await page.locator(".wg-modal").evaluate((el) => {
      el.scrollTop = el.scrollHeight;
    });
    await expect(page.locator(".wg-select-popover")).toBeHidden();
  });

  test("10. UI bug regressions: modal focus, portaled user actions, zero auth flash on reload, and live charts", async ({
    page,
    waygate
  }, testInfo) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    // 1. Modal focus never drops when typing char-by-char or clicking buttons inside modal
    await page
      .locator("aside.wg-sidebar")
      .getByRole("button", { name: "Users & Subscriptions" })
      .click();
    await page.getByRole("button", { name: "Create User" }).click();

    const modal = page.locator(".wg-modal");
    await expect(modal).toBeVisible();
    await expect(modal.locator('label[for="wg-user-init-sub-name"]')).toHaveText(
      "Profile Name"
    );

    const usernameInput = page.locator("#wg-u-username");
    await usernameInput.click();
    await page.keyboard.type("focususer");
    await expect(usernameInput).toBeFocused();
    await expect(usernameInput).toHaveValue("focususer");

    // Click preset button inside modal, then type into Profile Name without focus breaking
    await modal.getByRole("button", { name: "+30d" }).click();
    const profileInput = page.locator("#wg-user-init-sub-name");
    await profileInput.click();
    await profileInput.fill("");
    await page.keyboard.type("work-profile");
    await expect(profileInput).toBeFocused();
    await expect(profileInput).toHaveValue("work-profile");

    await modal.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText('User "focususer" created.')).toBeVisible();

    // 2. Portaled user & subscription actions menus + inline Edit render cleanly without clipping
    const userRow = page.locator("tbody tr").filter({ hasText: "@focususer" }).first();
    await expect(userRow.getByRole("button", { name: "Edit User (focususer)" })).toBeVisible();
    await userRow.getByRole("button", { name: "More actions (focususer)" }).click();

    const menu = page.locator('body > .wg-dropdown-menu[role="menu"]');
    await expect(menu).toBeVisible();
    const menuBox = await menu.boundingBox();
    expect(menuBox).not.toBeNull();
    expect(menuBox?.height ?? 0).toBeGreaterThan(80);
    expect(menuBox?.y ?? -1).toBeGreaterThan(0);
    expect((menuBox?.x ?? 0) + (menuBox?.width ?? 0)).toBeLessThanOrEqual(1440);
    await saveNamedScreenshot(page, testInfo, "users-actions-open.png");

    await menu.getByRole("menuitem", { name: "Edit User" }).click();
    await expect(page.getByRole("heading", { name: "Edit User" })).toBeVisible();
    await page.keyboard.press("Escape");

    // Verify crisp icon actions & portaled DropdownMenu on expanded nested profile row and All Subscriptions
    await page.getByRole("button", { name: "Show profiles (focususer)" }).click();
    const nestedRow = page
      .locator("table.wg-table-nested tbody tr")
      .filter({ hasText: "work-profile" })
      .first();
    await expect(
      nestedRow.getByRole("button", { name: "QR / Links (work-profile)" })
    ).toBeVisible();
    await nestedRow.getByRole("button", { name: "More actions (work-profile)" }).click();
    await expect(menu).toBeVisible();
    await expect(menu.getByRole("menuitem", { name: "Edit" })).toBeVisible();
    await page.keyboard.press("Escape");

    await page.getByRole("button", { name: "All Subscriptions" }).click();
    const allSubsRow = page
      .locator("table.wg-table tbody tr")
      .filter({ hasText: "work-profile" })
      .first();
    await expect(
      allSubsRow.getByRole("button", { name: "QR / Links (work-profile)" })
    ).toBeVisible();
    await allSubsRow.getByRole("button", { name: "More actions (work-profile)" }).click();
    await expect(menu.getByRole("menuitem", { name: "Edit" })).toBeVisible();
    await page.keyboard.press("Escape");

    // Verify long RU menu labels stay within viewport right edge
    await page.getByRole("button", { name: "RU" }).click();
    await page.getByRole("button", { name: "По пользователям" }).click();
    const ruUserRow = page.locator("tbody tr").filter({ hasText: "@focususer" }).first();
    await ruUserRow
      .getByRole("button", { name: /Дополнительные действия \(focususer\)/ })
      .click();
    await expect(menu).toBeVisible();
    const ruMenuBox = await menu.boundingBox();
    expect(ruMenuBox).not.toBeNull();
    expect((ruMenuBox?.x ?? 0) + (ruMenuBox?.width ?? 0)).toBeLessThanOrEqual(1440);
    await page.keyboard.press("Escape");
    await page.getByRole("button", { name: "EN" }).click();

    // 3. Reloading while authenticated NEVER flashes LoginScreen and preserves active route hash
    await page.addInitScript(() => {
      const win = window as unknown as {
        __sawLoginFlash?: boolean;
        __observerAttached?: boolean;
        __observedMutations?: number;
      };
      win.__sawLoginFlash = false;
      win.__observerAttached = false;
      win.__observedMutations = 0;
      const check = () => {
        if (document.querySelector(".wg-auth-card")) {
          win.__sawLoginFlash = true;
        }
      };
      const obs = new MutationObserver(() => {
        win.__observedMutations = (win.__observedMutations ?? 0) + 1;
        check();
      });
      obs.observe(document, { childList: true, subtree: true });
      win.__observerAttached = true;
      document.addEventListener("DOMContentLoaded", check);
    });
    await page.reload();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Users & Subscriptions");
    const reloadProbe = await page.evaluate(() => {
      const win = window as unknown as {
        __sawLoginFlash?: boolean;
        __observerAttached?: boolean;
        __observedMutations?: number;
      };
      return {
        sawLoginFlash: win.__sawLoginFlash ?? false,
        observerAttached: win.__observerAttached ?? false,
        observedMutations: win.__observedMutations ?? 0
      };
    });
    expect(reloadProbe.observerAttached).toBe(true);
    expect(reloadProbe.observedMutations).toBeGreaterThan(0);
    expect(reloadProbe.sawLoginFlash).toBe(false);

    // 4. Dashboard & Monitoring live toggles and range buttons
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Dashboard" }).click();
    const dashLivePill = page.getByRole("button", { name: "Toggle live updates" });
    await expect(dashLivePill).toHaveAttribute("aria-pressed", "true");
    await dashLivePill.click();
    await expect(dashLivePill).toHaveAttribute("aria-pressed", "false");

    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Monitoring" }).click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Monitoring");
    const livePill = page.getByRole("button", { name: "Toggle live updates" });
    await expect(livePill).toBeVisible();
    await expect(livePill).toHaveAttribute("aria-pressed", "true");
    await livePill.click();
    await expect(livePill).toHaveAttribute("aria-pressed", "false");
    await livePill.click();
    await expect(livePill).toHaveAttribute("aria-pressed", "true");

    await page.getByRole("button", { name: "6h", exact: true }).click();
    await expect(page.getByRole("button", { name: "6h", exact: true })).toHaveAttribute(
      "aria-pressed",
      "true"
    );
    await saveNamedScreenshot(page, testInfo, "monitoring.png");
  });

  test("11. Universal Nodes: wg_ip, publish_ipv6, behind_sni_mux, validation & EN/RU badges", async ({
    page,
    waygate
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Nodes" }).click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Nodes");
    await page.getByRole("button", { name: "Add Node" }).click();

    const modal = page.locator(".wg-modal");
    await expect(modal).toBeVisible();
    await expect(page.locator("#wg-node-role")).toHaveCount(0);
    await expect(page.locator("#wg-node-slotports")).toHaveCount(0);

    // R4: public_domain is prominent near the top of the modal (above IPv4 & wg_ip) with IP-resilience hint
    await expect(modal).toContainText("Recommended");
    await expect(modal).toContainText("rotating the server IP will not break client links");
    const domainBox = await page.locator("#wg-node-domain").boundingBox();
    const ipv4Box = await page.locator("#wg-node-ipv4").boundingBox();
    expect(domainBox).not.toBeNull();
    expect(ipv4Box).not.toBeNull();
    expect(domainBox?.y ?? 9999).toBeLessThan(ipv4Box?.y ?? 0);

    // External REALITY mode requires #wg-node-dest
    await selectCustomOption(page, "#wg-node-rmode", { value: "external" });
    await expect(page.locator("#wg-node-dest")).toHaveAttribute("required", "");
    await selectCustomOption(page, "#wg-node-rmode", { value: "self_steal" });

    await page.locator("#wg-node-name").fill("uni-node-1");
    await page.locator("#wg-node-agent").fill("127.0.0.1:19991");
    await page.locator("#wg-node-ipv4").fill("198.51.100.31");
    await page.locator("#wg-node-ipv6").fill("2001:db8::31");
    await page.locator("#wg-node-wgip").fill("10.250.0.31");
    await page.locator("#wg-node-publish-ipv6").check();
    await page.locator("#wg-node-sni-mux").check();
    await page.locator("#wg-node-sni").fill("uni1.example.com");
    await page.getByRole("button", { name: "Generate Keys" }).click();
    await expect(page.locator("#wg-node-pubkey")).not.toHaveValue("");

    // Backend 400 on invalid wg_ip renders inside modal
    allowExpectedConsoleError(page, { status: 400, urlIncludes: "/api/v1/nodes" });
    await page.locator("#wg-node-wgip").fill("198.51.100.99");
    await modal.getByRole("button", { name: "Save" }).click();
    const modalError = modal.locator('.wg-banner.wg-banner-error[role="alert"]');
    await expect(modalError).toBeVisible();
    await expect(modalError).toContainText("wg_ip");

    // Fix wg_ip and save valid universal node
    await page.locator("#wg-node-wgip").fill("10.250.0.31");
    await modal.getByRole("button", { name: "Save" }).click();
    await expect(modal).toBeHidden();
    await expect(page.getByText('Node "uni-node-1" created.')).toBeVisible();

    const row = page
      .locator("table.wg-table tbody tr")
      .filter({ hasText: "uni-node-1" })
      .first();
    await expect(row).toContainText("Sub: Fallback IP");
    await expect(row).toContainText("wg: 10.250.0.31");
    await expect(row).toContainText("IPv6 published");

    // Verify RU localization of fallback IP & IPv6 published badges
    await page.getByRole("button", { name: "RU" }).click();
    await expect(row).toContainText("Подписка: Fallback IP");
    await expect(row).toContainText("IPv6 в подписке");
    await page.getByRole("button", { name: "EN" }).click();
  });

  test("12. External Gateways: inline 400 modal error, CRUD, blank raw_config preservation & offline/live Probe", async ({
    page,
    waygate
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Gateways" }).click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("External Gateways");
    await expect(page).toHaveURL(/#gateways$/);

    // Inline backend 400 modal error (loopback raw_config rejected by SSRF validator)
    allowExpectedConsoleError(page, { status: 400, urlIncludes: "/api/v1/gateways" });
    await page.locator("#wg-gw-add-btn").click();
    const modal = page.locator(".wg-modal");
    await expect(modal).toBeVisible();
    await page.locator("#wg-gw-name").fill("bad-gw");
    await page.locator("#wg-gw-raw").fill("socks5://127.0.0.1:1080");
    await modal.getByRole("button", { name: "Save Gateway" }).click();
    const modalError = modal.locator('.wg-banner.wg-banner-error[role="alert"]');
    await expect(modalError).toBeVisible();
    await expect(modalError).toContainText("forbidden");

    // Create valid Gateway with RFC 5737 literal IP
    await page.locator("#wg-gw-name").fill("gw-eu-1");
    await page.locator("#wg-gw-raw").fill("socks5://user:pass@203.0.113.50:1080#gw-eu");
    await modal.getByRole("button", { name: "Save Gateway" }).click();
    await expect(modal).toBeHidden();
    await expect(page.getByText('Gateway "gw-eu-1" created.')).toBeVisible();

    const gwRow1 = page
      .locator("table.wg-table tbody tr")
      .filter({ hasText: "gw-eu-1" })
      .first();
    await expect(gwRow1).toContainText("socks");
    await expect(gwRow1).toContainText("203.0.113.50:1080");
    await expect(gwRow1).toContainText("Not probed");

    // Edit name with blank raw_config -> preserves encrypted upstream config
    await page.getByRole("button", { name: "Edit (gw-eu-1)" }).click();
    await expect(page.locator("#wg-gw-raw")).toHaveValue("");
    await page.locator("#wg-gw-name").fill("gw-eu-2");
    await page.locator(".wg-modal").getByRole("button", { name: "Save Gateway" }).click();
    await expect(page.getByText('Gateway "gw-eu-2" updated.')).toBeVisible();
    const gwRow2 = page
      .locator("table.wg-table tbody tr")
      .filter({ hasText: "gw-eu-2" })
      .first();
    await expect(gwRow2).toContainText("203.0.113.50:1080");

    // Probe with 0 enabled nodes -> real 409 error toast
    allowExpectedConsoleError(page, { status: 409, urlIncludes: "/api/v1/gateways/" });
    await page.getByRole("button", { name: "Probe (gw-eu-2)" }).click();
    const errorToast409 = page.locator('.wg-toast.wg-toast-error[role="alert"]');
    await expect(errorToast409).toContainText("no enabled node available for probing");
    await errorToast409.getByRole("button", { name: "Close notification" }).click();
    await expect(errorToast409).toHaveCount(0);

    // Create offline enabled node -> Probe returns real 502 error toast
    await createNodeViaUI(page, {
      name: "gw-probe-offline",
      agentAddr: "127.0.0.1:19991",
      ipv4: "198.51.100.40",
      sni: "gw-off.example.com"
    });
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Gateways" }).click();
    await selectCustomOption(page, "#wg-gw-probe-node", { text: /gw-probe-offline/ });
    allowExpectedConsoleError(page, { status: 502, urlIncludes: "/api/v1/gateways/" });
    await page.getByRole("button", { name: "Probe (gw-eu-2)" }).click();
    await expect(page.locator('.wg-toast.wg-toast-error[role="alert"]')).toContainText(
      "gateway probe failed"
    );

    // Probe via live mTLS agent peer -> 200 OK status & egress IP in table
    const peerLive = await startMockAgentPeer(waygate, {
      nodeName: "gw-probe-live",
      upstreamProbeResult: {
        ok: true,
        rtt_ms: 17,
        egress_ip: "203.0.113.55",
        status_code: 204
      }
    });
    try {
      await createNodeViaUI(page, {
        name: "gw-probe-live",
        agentAddr: peerLive.addr,
        ipv4: "198.51.100.41",
        sni: "gw-live.example.com"
      });
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Gateways" }).click();
      await selectCustomOption(page, "#wg-gw-probe-node", { text: /gw-probe-live/ });
      await page.getByRole("button", { name: "Probe (gw-eu-2)" }).click();
      await expect(
        page.getByText("Gateway probe succeeded: 17 ms, egress IP 203.0.113.55.")
      ).toBeVisible();
      await expect(gwRow2).toContainText("OK · 17 ms");
      await expect(gwRow2).toContainText("203.0.113.55");
      expect(
        peerLive.requests.some(
          (r) => r.method === "POST" && r.path === "/agent/v1/probe/upstream"
        )
      ).toBe(true);
    } finally {
      await peerLive.stop();
    }

    // Delete gateway via row overflow menu
    await gwRow2.getByRole("button", { name: "More actions (gw-eu-2)" }).click();
    await page.getByRole("menuitem", { name: "Delete" }).click();
    await confirmDeleteModal(page, "gw-eu-2");
    await expect(page.getByText('Gateway "gw-eu-2" deleted.')).toBeVisible();
    await expect(page.getByText("No external gateways configured yet.")).toBeVisible();
  });

  test("13. Multi-Hop Chains: hop builder, duplicate/missing-IP/502 errors, disabled wg0 probe & enabled 2-hop CRUD + probe", async ({
    page,
    waygate
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    const peerA = await startMockAgentPeer(waygate, {
      nodeName: "hop-a",
      transitProbeResult: { ok: true, rtt_ms: 9 }
    });
    const peerB = await startMockAgentPeer(waygate, {
      nodeName: "hop-b",
      transitProbeResult: { ok: true, rtt_ms: 11 }
    });

    try {
      await createNodeViaUI(page, {
        name: "hop-no-wg",
        agentAddr: "127.0.0.1:19999",
        ipv4: "198.51.100.41",
        sni: "nowg.example.com"
      });
      await createNodeViaUI(page, {
        name: "hop-a",
        agentAddr: peerA.addr,
        ipv4: "198.51.100.42",
        wgIp: "10.250.0.42",
        sni: "hopa.example.com"
      });
      await createNodeViaUI(page, {
        name: "hop-b",
        agentAddr: peerB.addr,
        ipv4: "203.0.113.43",
        wgIp: "10.250.0.43",
        sni: "hopb.example.com"
      });

      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Chains" }).click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Multi-Hop Chains");
      await expect(page).toHaveURL(/#chains$/);

      await page.locator("#wg-chain-add-btn").click();
      const builder = page.locator("form.wg-infra-builder");
      await expect(builder).toBeVisible();
      await expect(page).toHaveURL(/#chains\/new$/);

      await page.locator("#wg-chain-name").fill("chain-test");
      await page.locator("#wg-chain-label").fill("EU -> NL");
      await page.locator("#wg-chain-entry-port").fill("8445");
      await page
        .locator("#wg-chain-egress-mode")
        .getByRole("button", { name: "Direct" })
        .click();
      await selectCustomOption(page, "#wg-chain-hop-0-node", { text: /hop-a/ });
      await page.locator("#wg-chain-add-hop").click();

      // Duplicate hop node client validation error
      await selectCustomOption(page, "#wg-chain-hop-1-node", { text: /hop-a/ });
      await builder.locator("#wg-chain-builder-save").click();
      const builderError = builder.locator('.wg-banner.wg-banner-error[role="alert"]');
      await expect(builderError).toBeVisible();
      await expect(builderError).toContainText(
        "Each hop in a chain must use a distinct node."
      );

      // Missing wg_ip warning when selecting node without wg_ip and family=wg0
      await selectCustomOption(page, "#wg-chain-hop-1-node", { text: /hop-no-wg/ });
      await selectCustomOption(page, "#wg-chain-hop-1-family", { value: "wg0" });
      await expect(builder.locator('.wg-banner.wg-banner-warn[role="status"]')).toContainText(
        "Selected node has no wg_ip configured; saving an enabled chain will fail."
      );

      // Fail-closed 502 when enabled: true tries to reconcile an offline node
      await selectCustomOption(page, "#wg-chain-hop-1-family", { value: "ipv4" });
      allowExpectedConsoleError(page, { status: 502, urlIncludes: "/api/v1/chains" });
      await builder.locator("#wg-chain-builder-save").click();
      await expect(builderError).toBeVisible();
      await expect(builderError).toContainText("cluster reconcile failed");

      // Create disabled chain (wg0) -> persists without reconcile, ProbeChain performs real tcp probe via peerA
      await selectCustomOption(page, "#wg-chain-hop-1-node", { text: /hop-b/ });
      await selectCustomOption(page, "#wg-chain-hop-1-family", { value: "wg0" });
      await page.locator("#wg-chain-enabled").uncheck();
      await builder.locator("#wg-chain-builder-save").click();
      await expect(builder).toBeHidden();
      await expect(page.getByText('Chain "chain-test" created.')).toBeVisible();

      const chainRow = page
        .locator("table.wg-table tbody tr")
        .filter({ hasText: "chain-test" })
        .first();
      await expect(chainRow).toContainText("Disabled");
      await expect(chainRow).toContainText("EU -> NL");
      await expect(chainRow).toContainText("wg0");
      await expect(chainRow).toContainText("Port 8445");

      await page.getByRole("button", { name: "Probe (chain-test)" }).click();
      await expect(page.locator("#wg-chain-probe-result")).toHaveCount(0);
      await expect(chainRow.locator(".wg-route-edge.is-ok")).toHaveCount(1);
      await expect(chainRow).toContainText("OK · 9 ms");
      await expect(chainRow).not.toContainText("Skipped (wg0)");
      await expect(chainRow).toContainText("10.250.0.43:8444");
      expect(
        peerA.requests.some((r) => {
          if (r.method !== "POST" || r.path !== "/agent/v1/probe/transit") {
            return false;
          }
          const body = (r.body ?? {}) as { target_ip?: string; port?: number; mode?: string };
          return body.target_ip === "10.250.0.43" && body.port === 8444 && body.mode === "tcp";
        })
      ).toBe(true);
      await chainRow
        .getByRole("button", { name: "Clear probe status for chain-test" })
        .click();
      await expect(chainRow.locator("[data-chain-probe-summary]")).toHaveCount(0);

      // Remove offline node hop-no-wg via row overflow menu so cluster reconcile only targets live peers
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Nodes" }).click();
      const noWgRow = page
        .locator("table.wg-table tbody tr")
        .filter({ hasText: "hop-no-wg" })
        .first();
      await noWgRow.getByRole("button", { name: /More actions \(hop-no-wg\)/ }).click();
      await page.getByRole("menuitem", { name: "Delete" }).click();
      await confirmDeleteModal(page, "hop-no-wg");
      await expect(page.getByText('Node "hop-no-wg" deleted.')).toBeVisible();
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Chains" }).click();

      // Edit chain in dedicated Route Builder: switch to ipv4, enable chain -> reconciles both mTLS peers & probes OK
      await page.getByRole("button", { name: "Edit (chain-test)" }).click();
      await expect(builder).toBeVisible();
      await expect(page).toHaveURL(/#chains\/\d+\/edit$/);
      await page.locator("#wg-chain-label").fill("EU -> NL Live");
      await selectCustomOption(page, "#wg-chain-hop-1-family", { value: "ipv4" });
      await page.locator("#wg-chain-enabled").check();
      await builder.locator("#wg-chain-builder-save").click();
      await expect(builder).toBeHidden();
      await expect(page.getByText('Chain "chain-test" updated.')).toBeVisible();
      await expect(chainRow).toContainText("Enabled");
      await expect(chainRow).toContainText("EU -> NL Live");
      await expect(chainRow).toContainText("ipv4");

      expect(
        peerA.requests.some((r) => r.method === "PUT" && r.path === "/agent/v1/xray/config")
      ).toBe(true);
      expect(
        peerB.requests.some((r) => r.method === "PUT" && r.path === "/agent/v1/xray/config")
      ).toBe(true);

      await page.getByRole("button", { name: "Probe (chain-test)" }).click();
      await expect(page.locator("#wg-chain-probe-result")).toHaveCount(0);
      await expect(chainRow.locator(".wg-route-edge.is-ok")).toHaveCount(1);
      await expect(chainRow).toContainText("OK · 9 ms");
      await expect(chainRow).toContainText("203.0.113.43:8444");
      expect(
        peerA.requests.some((r) => r.method === "POST" && r.path === "/agent/v1/probe/transit")
      ).toBe(true);

      // Create a disabled gateway-egress chain so gateway selector is covered and deleting the enabled chain reconciles in graph mode
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Gateways" }).click();
      await page.locator("#wg-gw-add-btn").click();
      await page.locator("#wg-gw-name").fill("chain-gw");
      await page.locator("#wg-gw-raw").fill("socks5://user:pass@203.0.113.56:1080#cgw");
      await page.locator(".wg-modal").getByRole("button", { name: "Save Gateway" }).click();
      await expect(page.getByText('Gateway "chain-gw" created.')).toBeVisible();

      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Chains" }).click();
      await page.locator("#wg-chain-add-btn").click();
      await expect(builder).toBeVisible();
      await page.locator("#wg-chain-name").fill("chain-gw-disabled");
      await page
        .locator("#wg-chain-egress-mode")
        .getByRole("button", { name: "Gateway" })
        .click();
      await expect(page.locator("#wg-chain-gateway")).toBeVisible();
      await selectCustomOption(page, "#wg-chain-gateway", { text: /chain-gw/ });
      await selectCustomOption(page, "#wg-chain-hop-0-node", { text: /hop-a/ });
      await page.locator("#wg-chain-enabled").uncheck();
      await builder.locator("#wg-chain-builder-save").click();
      await expect(page.getByText('Chain "chain-gw-disabled" created.')).toBeVisible();

      // Delete enabled chain (reconciles both mTLS peers cleanly), then delete disabled chain
      await page.getByRole("button", { name: "Delete (chain-test)" }).click();
      await confirmDeleteModal(page, "chain-test");
      await expect(page.getByText('Chain "chain-test" deleted.')).toBeVisible();
      await page.getByRole("button", { name: "Delete (chain-gw-disabled)" }).click();
      await confirmDeleteModal(page, "chain-gw-disabled");
      await expect(page.getByText('Chain "chain-gw-disabled" deleted.')).toBeVisible();
      await expect(page.getByText("No multi-hop chains configured yet.")).toBeVisible();
    } finally {
      await peerA.stop();
      await peerB.stop();
    }
  });

  test("14. Users & Subscriptions: reserved names, chain_ids/chains, VLESS output, duplicate modal error & X-Waygate-Sync-Warning", async ({
    page,
    waygate
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    const peer1 = await startMockAgentPeer(waygate, { nodeName: "sub-n1" });
    const peer2 = await startMockAgentPeer(waygate, { nodeName: "sub-n2" });

    try {
      await createNodeViaUI(page, {
        name: "sub-n1",
        agentAddr: peer1.addr,
        ipv4: "198.51.100.61",
        wgIp: "10.250.0.61",
        sni: "sub1.example.com"
      });
      await createNodeViaUI(page, {
        name: "sub-n2",
        agentAddr: peer2.addr,
        ipv4: "203.0.113.62",
        wgIp: "10.250.0.62",
        sni: "sub2.example.com"
      });

      // Create enabled 2-hop chain
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Chains" }).click();
      await page.locator("#wg-chain-add-btn").click();
      const subBuilder = page.locator("form.wg-infra-builder");
      await expect(subBuilder).toBeVisible();
      await page.locator("#wg-chain-name").fill("sub-chain");
      await page.locator("#wg-chain-label").fill("EU -> NL");
      await page.locator("#wg-chain-entry-port").fill("8445");
      await selectCustomOption(page, "#wg-chain-hop-0-node", { text: /sub-n1/ });
      await page.locator("#wg-chain-add-hop").click();
      await selectCustomOption(page, "#wg-chain-hop-1-node", { text: /sub-n2/ });
      await selectCustomOption(page, "#wg-chain-hop-1-family", { value: "wg0" });
      await subBuilder.locator("#wg-chain-builder-save").click();
      await expect(page.getByText('Chain "sub-chain" created.')).toBeVisible();

      // Navigate to Users & Subscriptions
      await page
        .locator("aside.wg-sidebar")
        .getByRole("button", { name: "Users & Subscriptions" })
        .click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Users & Subscriptions");

      // Reserved usernames transit-0 & chain-1 rejected (400) inside UserAccountModal
      allowExpectedConsoleError(page, { status: 400, urlIncludes: "/api/v1/users" });
      await page.getByRole("button", { name: "Create User" }).click();
      const modal = page.locator(".wg-modal");
      const modalError = modal.locator('.wg-banner.wg-banner-error[role="alert"]');

      for (const reserved of ["transit-0", "chain-1"]) {
        await page.locator("#wg-u-username").fill(reserved);
        await modal.getByRole("button", { name: "Save" }).click();
        await expect(modalError).toBeVisible();
        await expect(modalError).toContainText("reserved");
      }

      // Create user + initial subscription with chain_ids, status, note
      await page.locator("#wg-u-username").fill("chainuser");
      await page.locator("#wg-user-init-sub-name").fill("pixel");
      await selectCustomOption(page, "#wg-user-init-sub-status", { value: "active" });
      await page.locator("#wg-user-init-sub-note").fill("chain-route-note");
      await page.locator('input[id^="wg-user-init-sub-chain-"]').first().check();
      await modal.getByRole("button", { name: "Save" }).click();
      await expect(modal).toBeHidden();
      await expect(page.getByText('User "chainuser" created.')).toBeVisible();

      // Standalone subscription with blank #wg-sub-name ("default") + #wg-sub-chain-*
      const userRow = page.locator("tbody tr").filter({ hasText: "@chainuser" }).first();
      await userRow.getByRole("button", { name: "Subscription", exact: true }).click();
      await expect(page.locator("#wg-sub-name")).toHaveAttribute("placeholder", "default");
      await expect(page.locator("#wg-sub-name")).toHaveValue("");
      await page.locator('input[id^="wg-sub-chain-"]').first().check();
      await modal.getByRole("button", { name: "Save" }).click();
      await expect(modal).toBeHidden();
      await expect(page.getByText('Subscription "default" created.')).toBeVisible();

      // Duplicate blank name ("default") triggers inline 409 modal error in SubscriptionFormModal
      allowExpectedConsoleError(page, { status: 409, urlIncludes: "/api/v1/subscriptions" });
      await userRow.getByRole("button", { name: "Subscription", exact: true }).click();
      await modal.getByRole("button", { name: "Save" }).click();
      await expect(modalError).toBeVisible();
      await expect(modalError).toContainText("already exists");
      await modal.getByRole("button", { name: "Cancel" }).click();
      await expect(modal).toBeHidden();

      // Verify chain badge in Chains column
      await page.getByRole("button", { name: "Show profiles (chainuser)" }).click();
      const nestedTable = page.locator("table.wg-table-nested");
      await expect(nestedTable.locator("tbody tr").filter({ hasText: "pixel" })).toContainText(
        "EU -> NL"
      );
      await expect(
        nestedTable.locator("tbody tr").filter({ hasText: "default" })
      ).toContainText("EU -> NL");

      // Fetch ?format=json and ?format=vless from live subscription listener
      await nestedTable
        .locator("tbody tr")
        .filter({ hasText: "pixel" })
        .first()
        .getByRole("button", { name: "QR / Links" })
        .click();
      const subUrlValue = await page
        .locator(".wg-modal input.wg-input.wg-mono")
        .first()
        .inputValue();
      const subPath = new URL(subUrlValue).pathname;
      await page.keyboard.press("Escape");

      const jsonResp = await page.request.get(`${waygate.subBaseUrl}${subPath}?format=json`);
      expect(jsonResp.status()).toBe(200);
      const jsonBody = (await jsonResp.json()) as Record<string, unknown>;
      expect(jsonBody.username).toBe("chainuser");
      expect(jsonBody.subscription_name).toBe("pixel");
      expect(jsonBody.is_active).toBe(true);

      const vlessResp = await page.request.get(`${waygate.subBaseUrl}${subPath}?format=vless`);
      expect(vlessResp.status()).toBe(200);
      const decodedVless = Buffer.from((await vlessResp.text()).trim(), "base64").toString(
        "utf8"
      );
      expect(decodedVless).toContain("@198.51.100.61:8445?");
      expect(decodedVless).toContain("#EU%20-%3E%20NL");

      // Stop entry node agent peer -> mutation triggers real X-Waygate-Sync-Warning banner
      await peer1.stop();
      await page.getByRole("button", { name: "Create User" }).click();
      await page.locator("#wg-u-username").fill("syncwarnuser");
      await page.locator("#wg-user-init-sub-name").fill("laptop");
      await page.locator('input[id^="wg-user-init-sub-chain-"]').first().check();
      await modal.getByRole("button", { name: "Save" }).click();
      await expect(modal).toBeHidden();
      await expect(page.getByText('User "syncwarnuser" created.')).toBeVisible();

      await expect(page.locator("#wg-users-sync-warning")).toHaveCount(0);
      const syncWarnToast = page
        .locator(".wg-toast.wg-toast-warning")
        .filter({ hasText: "Live node sync warning:" })
        .last();
      await expect(syncWarnToast).toBeVisible();
      await syncWarnToast.getByRole("button", { name: "Close notification" }).click();
      await expect(syncWarnToast).toBeHidden();
    } finally {
      await peer1.stop();
      await peer2.stop();
    }
  });

  test("15. Telegram 503 EN/RU localization & inline modal errors in Admins", async ({
    page,
    waygate
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    // Settings -> Telegram: real 503 localized error in EN & RU
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Settings" }).click();
    await page.getByRole("tab", { name: "Telegram" }).click();

    allowExpectedConsoleError(page, { status: 503, urlIncludes: "/api/v1/notify/test" });
    await page.getByRole("button", { name: "Send Test Message" }).click();
    const pageErrorToast = page.locator('.wg-toast.wg-toast-error[role="alert"]');
    await expect(pageErrorToast).toBeVisible();
    await expect(pageErrorToast).toContainText(
      "Telegram notifications are currently disabled or not configured."
    );
    await pageErrorToast.getByRole("button", { name: "Close notification" }).click();
    await expect(pageErrorToast).toHaveCount(0);

    await page.getByRole("button", { name: "RU" }).click();
    await page.getByRole("button", { name: "Отправить тестовое сообщение" }).click();
    await expect(pageErrorToast).toBeVisible();
    await expect(pageErrorToast).toContainText(
      "Интеграция Telegram отключена или не настроена."
    );
    await pageErrorToast.getByRole("button", { name: "Закрыть уведомление" }).click();
    await page.getByRole("button", { name: "EN" }).click();

    // Settings -> Admins: CreateAdminModal inline 409 error on duplicate "admin"
    await page.getByRole("tab", { name: "Admins" }).click();
    allowExpectedConsoleError(page, { status: 409, urlIncludes: "/api/v1/admins" });
    await page.getByRole("button", { name: "Create Admin" }).click();
    const modal = page.locator(".wg-modal");
    const modalError = modal.locator('.wg-banner.wg-banner-error[role="alert"]');
    await page.locator("#wg-adm-new-user").fill("admin");
    await page.locator("#wg-adm-new-pwd").fill("waygate-e2e-duplicate-pass");
    await modal.getByRole("button", { name: "Create", exact: true }).click();
    await expect(modalError).toBeVisible();
    await modal.getByRole("button", { name: "Cancel" }).click();
    await expect(modal).toBeHidden();
  });

  test("16. Overlay Toast system: portal, zero layout shift, above modal, hover pause, auto-dismiss, persistent error & copy", async ({
    page,
    waygate
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Settings" }).click();
    await page.getByRole("tab", { name: "General" }).click();

    const mainContent = page.locator("main.wg-content");
    const boxBefore = await mainContent.boundingBox();
    expect(boxBefore).not.toBeNull();

    await page.locator("#wg-gen-url").fill("https://198.51.100.10");
    await page.getByRole("button", { name: "Save" }).click();

    const successToast = page.locator('.wg-toast.wg-toast-success[role="status"]');
    await expect(successToast).toBeVisible();
    await expect(successToast).toContainText("General settings saved.");

    // Zero layout shift + portal fixed positioning above modals
    const boxDuring = await mainContent.boundingBox();
    expect(boxDuring?.y).toBe(boxBefore?.y);

    const toastMetrics = await page.locator("body > .wg-toast-viewport").evaluate((el) => {
      const cs = window.getComputedStyle(el);
      return { position: cs.position, zIndex: Number(cs.zIndex) };
    });
    expect(toastMetrics.position).toBe("fixed");
    expect(toastMetrics.zIndex).toBeGreaterThanOrEqual(100);

    // Auto-dismisses after ~4s when not hovered
    await expect(successToast).toBeHidden({ timeout: 7000 });

    // Hover pauses progress animation and holds toast open longer, then auto-dismisses after mouse leaves
    await page.getByRole("button", { name: "Save" }).click();
    await expect(successToast).toBeVisible();
    await successToast.hover();
    const pausedState = await successToast
      .locator(".wg-toast-progress")
      .evaluate((el) => window.getComputedStyle(el).animationPlayState);
    expect(pausedState).toBe("paused");
    await page.mouse.move(10, 10);
    await expect(successToast).toBeHidden({ timeout: 7000 });

    // Toast renders cleanly above open modal (copy inside SubscriptionLinksModal)
    await page
      .locator("aside.wg-sidebar")
      .getByRole("button", { name: "Users & Subscriptions" })
      .click();
    await page.getByRole("button", { name: "Create User" }).click();
    await page.locator("#wg-u-username").fill("toastuser");
    await page.locator("#wg-user-init-sub-name").fill("phone");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText('User "toastuser" created.')).toBeVisible();
    await page.getByRole("button", { name: "Show profiles (toastuser)" }).click();
    await page.getByRole("button", { name: "QR / Links" }).click();
    const linksModal = page.locator(".wg-modal");
    await expect(linksModal).toBeVisible();
    await linksModal.getByRole("button", { name: "Copy" }).first().click();
    const copyToast = page.locator(".wg-toast").last();
    await expect(copyToast).toBeVisible();
    const modalZ = await page
      .locator(".wg-modal-backdrop")
      .evaluate((el) => Number(window.getComputedStyle(el).zIndex));
    expect(toastMetrics.zIndex).toBeGreaterThan(modalZ);
    await linksModal.getByRole("button", { name: "Close" }).first().click();

    // Error toast persists without auto-dismiss and provides Copy error + manual close
    await page.locator("aside.wg-sidebar").getByRole("button", { name: "Settings" }).click();
    await page.getByRole("tab", { name: "Telegram" }).click();
    allowExpectedConsoleError(page, { status: 503, urlIncludes: "/api/v1/notify/test" });
    await page.getByRole("button", { name: "Send Test Message" }).click();
    const errToast = page.locator('.wg-toast.wg-toast-error[role="alert"]');
    await expect(errToast).toBeVisible();
    await expect(errToast.locator(".wg-toast-progress")).toHaveCount(0);
    await errToast.getByRole("button", { name: "Copy error" }).click();
    await errToast.getByRole("button", { name: "Close notification" }).click();
    await expect(errToast).toHaveCount(0);

    // Dismissing a toast without options.id and re-triggering same variant + message within < 180ms
    // cancels the armed exit timer so the revived toast stays visible past > 250ms (R2-EXIT-TIMER-RACE)
    const chatIdsInput = page.locator("#wg-tg-chats");
    await chatIdsInput.fill("not-a-number");
    const tgSaveBtn = page.getByRole("button", { name: "Save", exact: true });
    await tgSaveBtn.click();
    await expect(errToast).toBeVisible();
    await errToast.getByRole("button", { name: "Close notification" }).click();
    await tgSaveBtn.click();
    await page.waitForTimeout(300);
    await expect(errToast).toHaveCount(1);
    await expect(errToast).toBeVisible();
    await expect(errToast).not.toHaveClass(/is-closing/);
    await errToast.getByRole("button", { name: "Close notification" }).click();
    await expect(errToast).toHaveCount(0);
    await chatIdsInput.fill("");
  });

  test("17. Clickable Node detail card, HostInfo telemetry, charts, VPN context & provider-driven IP rotation / reboot", async ({
    page
  }) => {
    const waygate = await startWaygatedInstance({
      withExamplePlugin: true,
      withExampleDnsPlugin: true,
      metricsIntervalSec: 5
    });
    const peer = await startMockAgentPeer(waygate, { nodeName: "detail-live" });

    try {
      await page.setViewportSize({ width: 1440, height: 900 });
      await loginAsAdmin(page, waygate);

      // 1. Create manual VM provider, example-vm VM provider, and example-dns DNS provider
      await page
        .locator("aside.wg-sidebar")
        .getByRole("button", { name: "IP & Providers" })
        .click();
      await page.getByRole("tab", { name: /^Providers/ }).click();

      await page.getByRole("button", { name: "Add VM / Cloud Provider" }).click();
      await page.locator("#wg-prov-name").fill("manual-vm");
      await selectCustomOption(page, "#wg-prov-kind", { value: "manual" });
      await page.getByRole("button", { name: "Save Provider" }).click();
      await expect(page.getByText('Provider "manual-vm" added.')).toBeVisible();

      await page.getByRole("button", { name: "Add VM / Cloud Provider" }).click();
      await page.locator("#wg-prov-name").fill("ex-vm");
      await selectCustomOption(page, "#wg-prov-kind", { value: "example-vm" });
      await page.locator("#wg-prov-key-api_token").fill("example-vm-token-001");
      await selectCustomOption(page, "#wg-prov-key-region", { value: "eu-central" });
      await page.locator("#wg-prov-key-endpoint").fill("https://api.example.com");
      await page.getByRole("button", { name: "Save Provider" }).click();
      await expect(page.getByText('Provider "ex-vm" added.')).toBeVisible();

      await page.getByRole("tab", { name: /DNS Providers/ }).click();
      await page.getByRole("button", { name: "Add DNS Provider" }).click();
      await page.locator("#wg-prov-name").fill("ex-dns");
      await selectCustomOption(page, "#wg-prov-kind", { value: "example-dns" });
      await page.locator("#wg-prov-key-api_token").fill("example-dns-token-001");
      await page.locator("#wg-prov-key-zone_id").fill("zone-example-001");
      await page.getByRole("button", { name: "Save Provider" }).click();
      await expect(page.getByText('Provider "ex-dns" added.')).toBeVisible();

      // 2. Create disabled manual-bound node + live example-vm/example-dns node with metadata
      await createNodeViaUI(page, {
        name: "manual-node",
        agentAddr: "127.0.0.1:19992",
        ipv4: "198.51.100.20",
        sni: "manual.example.com",
        enabled: false,
        ipProviderText: /manual-vm/
      });

      await createNodeViaUI(page, {
        name: "detail-live",
        agentAddr: peer.addr,
        ipv4: "198.51.100.10",
        wgIp: "10.250.0.2",
        publicDomain: "edge.example.com",
        sni: "edge.example.com",
        ipProviderText: /ex-vm/,
        ipServerId: "123456",
        ipLocation: "fsn1-dc14",
        ipPrimaryId: "ex-ipv4-100",
        ipType: "primary",
        dnsProviderText: /ex-dns/,
        dnsZoneId: "zone-example-001",
        dnsRecordName: "edge.example.com"
      });

      const manualRow = page
        .locator("tr.wg-node-row")
        .filter({ hasText: "manual-node" })
        .first();
      await expect(manualRow).toContainText("IP: manual-vm");

      const detailRow = page
        .locator("tr.wg-node-row")
        .filter({ hasText: "detail-live" })
        .first();
      await expect(detailRow).toContainText("IP: ex-vm");
      await expect(detailRow).toContainText("DNS: ex-dns");

      // 3. Create an enabled 1-hop chain referencing detail-live for VPN context
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Chains" }).click();
      await page.locator("#wg-chain-add-btn").click();
      const detailChainBuilder = page.locator("form.wg-infra-builder");
      await expect(detailChainBuilder).toBeVisible();
      await page.locator("#wg-chain-name").fill("detail-chain");
      await page.locator("#wg-chain-label").fill("Edge Route");
      await page.locator("#wg-chain-entry-port").fill("8445");
      await selectCustomOption(page, "#wg-chain-hop-0-node", { text: /detail-live/ });
      await detailChainBuilder.locator("#wg-chain-builder-save").click();
      await expect(page.getByText('Chain "detail-chain" created.')).toBeVisible();

      // Wait for metrics_interval_sec: 5 collector tick to store at least one sample for detail-live
      const nodesResp = await page.request.get(`${waygate.adminBaseUrl}/api/v1/nodes`);
      expect(nodesResp.status()).toBe(200);
      const nodesData = (await nodesResp.json()) as {
        items: Array<{ id: number; name: string }>;
      };
      const liveNode = nodesData.items.find((n) => n.name === "detail-live");
      expect(liveNode).toBeDefined();
      const liveNodeId = liveNode?.id ?? 0;

      await expect
        .poll(
          async () => {
            const tsResp = await page.request.get(
              `${waygate.adminBaseUrl}/api/v1/metrics/timeseries?node_id=${liveNodeId}&range=1h`
            );
            if (tsResp.status() !== 200) {
              return 0;
            }
            const body = (await tsResp.json()) as { points?: unknown[] };
            return Array.isArray(body.points) ? body.points.length : 0;
          },
          { timeout: 15_000, intervals: [500] }
        )
        .toBeGreaterThanOrEqual(1);

      // 4. Verify row overflow actions menu does NOT open NodeDetailModal (stopPropagation)
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Nodes" }).click();
      await expect(detailRow).toBeVisible();
      const detailDialog = page.locator(
        '[role="dialog"][aria-label="Node Details: detail-live"]'
      );
      const detailOverflowBtn = detailRow.getByRole("button", {
        name: /More actions \(detail-live\)/
      });

      await detailOverflowBtn.click();
      await page.getByRole("menuitem", { name: "Sync" }).click();
      await expect(
        page
          .locator(".wg-toast.wg-toast-success")
          .filter({ hasText: 'Node "detail-live" synced' })
      ).toBeVisible();
      await expect(detailDialog).toHaveCount(0);

      await detailOverflowBtn.click();
      await page.getByRole("menuitem", { name: "Restart" }).click();
      await expect(
        page
          .locator(".wg-toast.wg-toast-success")
          .filter({ hasText: 'Engine on "detail-live" restarted' })
      ).toBeVisible();
      await expect(detailDialog).toHaveCount(0);

      await detailOverflowBtn.click();
      await page.getByRole("menuitem", { name: "Edit" }).click();
      const editDialog = page.locator('[role="dialog"][aria-label="Edit Node: detail-live"]');
      await expect(editDialog).toBeVisible();
      await expect(detailDialog).toHaveCount(0);
      await editDialog.getByRole("button", { name: "Cancel" }).click();
      await expect(editDialog).toBeHidden();

      await detailOverflowBtn.click();
      await page.getByRole("menuitem", { name: "Delete" }).click();
      const deleteDialog = page.locator('[role="dialog"][aria-label="Delete node?"]');
      await expect(deleteDialog).toBeVisible();
      await expect(detailDialog).toHaveCount(0);
      await deleteDialog.getByRole("button", { name: "Cancel" }).click();
      await expect(deleteDialog).toBeHidden();

      // 5. Keyboard accessibility: Enter and Space on focused row open NodeDetailModal
      await detailRow.focus();
      await page.keyboard.press("Enter");
      await expect(detailDialog).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(detailDialog).toBeHidden();

      await detailRow.focus();
      await page.keyboard.press("Space");
      await expect(detailDialog).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(detailDialog).toBeHidden();

      // 6. Click row to open NodeDetailModal and verify all sections
      await detailRow.click();
      await expect(detailDialog).toBeVisible();

      // Host Telemetry
      const hostSection = detailDialog.locator('section[aria-label="Host Telemetry"]');
      await expect(hostSection).toContainText("detail-live");
      await expect(hostSection).toContainText("Debian GNU/Linux 12 (bookworm) (linux)");
      await expect(hostSection).toContainText("6.8.0-45-generic");
      await expect(hostSection).toContainText("amd64");
      await expect(hostSection).toContainText("AMD EPYC 7763");
      await expect(hostSection).toContainText("4 cores");
      await expect(hostSection.locator(".wg-progress .wg-progress-bar").first()).toBeVisible();
      await expect(hostSection).toContainText("/dev/vda1");
      await expect(hostSection).toContainText("ext4");
      await expect(hostSection).toContainText("eth0");
      await expect(hostSection).toContainText("198.51.100.10/24");
      await expect(hostSection).toContainText("wg0");
      await expect(hostSection).toContainText("10.250.0.2/24");
      await expect(hostSection).toContainText("bbr");
      await expect(hostSection).toContainText("51 total · TCP 42 · UDP 9");

      const hostInfoHitsBefore = peer.requests.filter(
        (r) => r.method === "GET" && r.path === "/agent/v1/hostinfo"
      ).length;
      await page.locator("#wg-node-detail-refresh-hostinfo").click();
      await expect
        .poll(
          () =>
            peer.requests.filter((r) => r.method === "GET" && r.path === "/agent/v1/hostinfo")
              .length
        )
        .toBeGreaterThan(hostInfoHitsBefore);

      // Offline HostInfo fallback -> recovery
      allowExpectedConsoleError(page, { status: 502, urlIncludes: "/hostinfo" });
      peer.setHostInfoOffline(true);
      await page.locator("#wg-node-detail-refresh-hostinfo").click();
      const offlineBanner = hostSection.locator('.wg-banner.wg-banner-warn[role="status"]');
      await expect(offlineBanner).toBeVisible();
      await expect(offlineBanner).toContainText("Node agent is offline or unreachable:");

      peer.setHostInfoOffline(false);
      await page.locator("#wg-node-detail-refresh-hostinfo").click();
      await expect(offlineBanner).toHaveCount(0);
      await expect(hostSection).toContainText("AMD EPYC 7763");

      // Mini Load Charts + range switch (6h / 1h)
      const chartsSection = detailDialog.locator('section[aria-label="Node Load History"]');
      await expect(chartsSection.locator("svg.wg-chart-svg")).toHaveCount(3);
      await expect(
        chartsSection.locator('svg.wg-chart-svg[aria-label="CPU Usage %"]')
      ).toBeVisible();
      await expect(
        chartsSection.locator('svg.wg-chart-svg[aria-label="Memory Usage %"]')
      ).toBeVisible();
      await expect(
        chartsSection.locator('svg.wg-chart-svg[aria-label="Network Rx / Tx"]')
      ).toBeVisible();

      await Promise.all([
        page.waitForRequest(
          (req) =>
            req.url().includes("/api/v1/metrics/timeseries") && req.url().includes("range=6h")
        ),
        chartsSection.getByRole("button", { name: "6h", exact: true }).click()
      ]);
      await Promise.all([
        page.waitForRequest(
          (req) =>
            req.url().includes("/api/v1/metrics/timeseries") && req.url().includes("range=1h")
        ),
        chartsSection.getByRole("button", { name: "1h", exact: true }).click()
      ]);

      // VPN & Security Context: Xray Healthy, Valid mTLS cert, and Chain
      const vpnSection = detailDialog.locator('section[aria-label="VPN & Security Context"]');
      await expect(vpnSection).toContainText("Healthy");
      await expect(vpnSection).toContainText("1.8.24");
      await expect(vpnSection).toContainText("Valid");
      await expect(vpnSection).toContainText("d left)");
      await expect(vpnSection).toContainText("detail-live");
      await expect(vpnSection).toContainText("Serial:");
      await expect(vpnSection).toContainText("Edge Route");
      await expect(vpnSection).toContainText(":8445");
      await expect(vpnSection).toContainText("1 hops · detail-live");

      // Responsive overflow check with NodeDetailModal open (desktop + mobile)
      await assertNoHorizontalOverflow(page, "NodeDetailModal desktop 1440x900");
      await page.setViewportSize({ width: 375, height: 812 });
      await assertNoHorizontalOverflow(page, "NodeDetailModal mobile 375x812");
      await page.setViewportSize({ width: 1440, height: 900 });

      // Quick Sync & Restart inside NodeDetailModal
      const configHitsBefore = peer.requests.filter(
        (r) => r.method === "PUT" && r.path === "/agent/v1/xray/config"
      ).length;
      await page.locator("#wg-node-detail-sync").click();
      await expect
        .poll(
          () =>
            peer.requests.filter(
              (r) => r.method === "PUT" && r.path === "/agent/v1/xray/config"
            ).length
        )
        .toBeGreaterThan(configHitsBefore);
      const detailSyncToast = page
        .locator(".wg-toast.wg-toast-success")
        .filter({ hasText: 'Node "detail-live" synced' })
        .last();
      await expect(detailSyncToast).toBeVisible();

      const restartHitsBefore = peer.requests.filter(
        (r) => r.method === "POST" && r.path === "/agent/v1/xray/restart"
      ).length;
      await page.locator("#wg-node-detail-restart").click();
      await expect
        .poll(
          () =>
            peer.requests.filter(
              (r) => r.method === "POST" && r.path === "/agent/v1/xray/restart"
            ).length
        )
        .toBeGreaterThan(restartHitsBefore);
      const detailRestartToast = page
        .locator(".wg-toast.wg-toast-success")
        .filter({ hasText: 'Engine on "detail-live" restarted' })
        .last();
      await expect(detailRestartToast).toBeVisible();

      // Bound providers & capability-driven Rotate IP + Reboot VPS
      const providersSection = detailDialog.locator(
        'section[aria-label="Bound Providers & Node Operations"]'
      );
      await expect(providersSection).toContainText("ex-vm");
      await expect(providersSection).toContainText("ex-dns");
      await expect(providersSection).toContainText("server_id=123456");
      await expect(providersSection).toContainText("location=fsn1-dc14");
      await expect(providersSection).toContainText("zone_id=zone-example-001");

      // Rotate IP modal + Escape stack safety + confirm rotation
      await page.locator("#wg-node-detail-rotate-ip").click();
      const rotateModal = page.locator(
        '[role="dialog"][aria-label="Rotate Node IP: detail-live"]'
      );
      await expect(rotateModal).toBeVisible();
      const flowSteps = rotateModal.locator("ol.wg-rotation-flow li");
      await expect(flowSteps).toHaveCount(3);
      await expect(flowSteps.nth(0)).toContainText("Allocate new IP address");
      await expect(flowSteps.nth(1)).toContainText("Assign new IP address");
      await expect(flowSteps.nth(2)).toContainText("Release previous IP address");
      await expect(rotateModal).toContainText(
        "Bound DNS provider will automatically update records for edge.example.com."
      );

      // Escape closes only stacked RotateIPConfirmModal, leaving NodeDetailModal open
      await page.keyboard.press("Escape");
      await expect(rotateModal).toBeHidden();
      await expect(detailDialog).toBeVisible();

      await page.locator("#wg-node-detail-rotate-ip").click();
      await expect(rotateModal).toBeVisible();
      await page.locator("#wg-rotate-ip-confirm").click();
      await expect(rotateModal).toBeHidden();
      const rotateToast = page
        .locator(".wg-toast.wg-toast-success")
        .filter({ hasText: "198.51.100.10 → 203.0.113.200" });
      await expect(rotateToast).toBeVisible();
      await expect(rotateToast).toContainText("DNS updated: edge.example.com.");
      await expect(detailDialog).toContainText("v4: 203.0.113.200");

      // Reboot VPS modal + confirm
      await page.locator("#wg-node-detail-reboot").click();
      const rebootModal = page.locator('[role="dialog"][aria-label="Reboot VPS?"]');
      await expect(rebootModal).toBeVisible();
      await expect(rebootModal).toContainText("server ID: 123456");
      await rebootModal.getByRole("button", { name: "Reboot Server" }).click();
      await expect(rebootModal).toBeHidden();
      await expect(
        page
          .locator(".wg-toast.wg-toast-success")
          .filter({ hasText: 'VPS reboot initiated for "detail-live" (status: success).' })
      ).toBeVisible();

      // Close detail modal and verify updated IP in table
      await page.keyboard.press("Escape");
      await expect(detailDialog).toBeHidden();
      await expect(detailRow).toContainText("203.0.113.200");

      // 7. Verify manual-bound node hides Rotate IP and Reboot VPS buttons
      await manualRow.click();
      const manualDialog = page.locator(
        '[role="dialog"][aria-label="Node Details: manual-node"]'
      );
      await expect(manualDialog).toBeVisible();
      await expect(manualDialog).toContainText("Manual / Static");
      await expect(page.locator("#wg-node-detail-rotate-ip")).toHaveCount(0);
      await expect(page.locator("#wg-node-detail-reboot")).toHaveCount(0);
      await page.keyboard.press("Escape");
      await expect(manualDialog).toBeHidden();

      // 8. Edit detail-live from NodeDetailModal and clear provider bindings
      await detailRow.click();
      await expect(detailDialog).toBeVisible();
      await page.locator("#wg-node-detail-edit").click();
      await expect(detailDialog).toBeHidden();
      await expect(editDialog).toBeVisible();
      await expect(page.locator("#wg-node-ip-server-id")).toHaveValue("123456");
      await expect(page.locator("#wg-node-ip-location")).toHaveValue("fsn1-dc14");

      await selectCustomOption(page, "#wg-node-ip-provider", { value: "" });
      await selectCustomOption(page, "#wg-node-dns-provider", { value: "" });
      await editDialog.getByRole("button", { name: "Save" }).click();
      await expect(editDialog).toBeHidden();
      await expect(page.getByText('Node "detail-live" updated.')).toBeVisible();
      await expect(detailRow).not.toContainText("IP: ex-vm");
      await expect(detailRow).not.toContainText("DNS: ex-dns");

      await detailRow.click();
      await expect(detailDialog).toBeVisible();
      await expect(detailDialog).toContainText("No IP / VPS provider bound to this node.");
      await expect(detailDialog).toContainText("No DNS provider bound to this node.");
      await expect(page.locator("#wg-node-detail-rotate-ip")).toHaveCount(0);
      await expect(page.locator("#wg-node-detail-reboot")).toHaveCount(0);
      await page.keyboard.press("Escape");
      await expect(detailDialog).toBeHidden();

      // 9. Audit Log records node.rotate_ip and node.reboot
      await page
        .locator("aside.wg-sidebar")
        .getByRole("button", { name: "Audit Log" })
        .click();
      const auditTable = page.locator("table.wg-table");
      await expect(auditTable).toContainText("node.rotate_ip");
      await expect(auditTable).toContainText("node.reboot");
    } finally {
      if (!page.isClosed()) {
        await page.goto("about:blank").catch(() => undefined);
      }
      await peer.stop();
      await waygate.stop();
    }
  });

  test("18. Puzzle Chains Builder & Animated Probe: polymorphic Node->Gw1->Gw2->Node, instant guards, reorder, dialerProxy probe & responsive", async ({
    page,
    waygate
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    let failGw1 = false;
    const peerEntry = await startMockAgentPeer(waygate, {
      nodeName: "pzl-entry",
      onUpstreamProbe: (req) => {
        const hasChain =
          Array.isArray(req.dialer_chain_json) && req.dialer_chain_json.length > 0;
        if (failGw1 && !hasChain) {
          return {
            ok: false,
            rtt_ms: 0,
            error: "dial tcp 198.51.100.91:1080: connection refused"
          };
        }
        return {
          ok: true,
          rtt_ms: hasChain ? 17 : 11,
          egress_ip: "198.51.100.95",
          status_code: 204
        };
      },
      onTransitProbe: () => ({ ok: true, rtt_ms: 23 })
    });
    const peerExit = await startMockAgentPeer(waygate, {
      nodeName: "pzl-exit",
      transitProbeResult: { ok: true, rtt_ms: 19 }
    });

    try {
      await createNodeViaUI(page, {
        name: "pzl-entry",
        agentAddr: peerEntry.addr,
        ipv4: "198.51.100.81",
        wgIp: "10.250.0.81",
        sni: "pzlentry.example.com"
      });
      await createNodeViaUI(page, {
        name: "pzl-exit",
        agentAddr: peerExit.addr,
        ipv4: "203.0.113.82",
        wgIp: "10.250.0.82",
        sni: "pzlexit.example.com"
      });

      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Gateways" }).click();
      for (const gw of [
        { name: "gw-mid-1", raw: "socks5://198.51.100.91:1080#m1" },
        { name: "gw-mid-2", raw: "socks5://203.0.113.92:1080#m2" }
      ]) {
        await page.locator("#wg-gw-add-btn").click();
        await page.locator("#wg-gw-name").fill(gw.name);
        await page.locator("#wg-gw-raw").fill(gw.raw);
        await page.locator(".wg-modal").getByRole("button", { name: "Save Gateway" }).click();
        await expect(page.getByText(`Gateway "${gw.name}" created.`)).toBeVisible();
      }

      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Chains" }).click();
      await page.locator("#wg-chain-add-btn").click();
      const builder = page.locator("form.wg-infra-builder");
      await expect(builder).toBeVisible();
      await expect(page).toHaveURL(/#chains\/new$/);
      await page.locator("#wg-chain-name").fill("poly-e2e");
      await page.locator("#wg-chain-entry-port").fill("9445");

      const nodesTab = builder.getByRole("tab", { name: /^Nodes \(/ });
      const gatewaysTab = builder.getByRole("tab", { name: /^Gateways \(/ });

      // Instant guard: clicking Gateway before entry node triggers warning toast (no duplicated inline banner)
      await gatewaysTab.click();
      const gw1Btn = builder
        .locator(".wg-puzzle-chip.is-gateway")
        .filter({ hasText: "gw-mid-1" })
        .first();
      await gw1Btn.click();
      await expect(
        page.locator(".wg-toast.wg-toast-warning").filter({ hasText: "Hop #1 (entry)" }).last()
      ).toBeVisible();
      await expect(builder.locator("#wg-chain-builder-hint")).toHaveCount(0);

      // Build pzl-entry -> gw-mid-1 -> gw-mid-2 -> pzl-exit via tabbed Resource Catalog clicks
      await nodesTab.click();
      const entryBtn = builder
        .locator(".wg-puzzle-chip.is-node")
        .filter({ hasText: "pzl-entry" })
        .first();
      const exitBtn = builder
        .locator(".wg-puzzle-chip.is-node")
        .filter({ hasText: "pzl-exit" })
        .first();

      await entryBtn.click();
      await expect(entryBtn).toHaveClass(/is-in-use/);
      // Duplicate node click triggers instant warning toast
      await entryBtn.click();
      await expect(
        page.locator(".wg-toast.wg-toast-warning").filter({ hasText: "distinct node" }).last()
      ).toBeVisible();

      await gatewaysTab.click();
      const gw2Btn = builder
        .locator(".wg-puzzle-chip.is-gateway")
        .filter({ hasText: "gw-mid-2" })
        .first();
      await gw1Btn.click();
      await gw2Btn.click();

      // Duplicate gateway click triggers instant warning toast
      await gw1Btn.click();
      await expect(
        page.locator(".wg-toast.wg-toast-warning").filter({ hasText: "must be unique" }).last()
      ).toBeVisible();

      await nodesTab.click();
      await exitBtn.click();

      // wg0 is disabled right after gw-mid-2
      await expect(builder.locator(".wg-puzzle-track")).toContainText(
        "wg0 transit is unavailable immediately after a gateway hop."
      );
      await page.locator("#wg-chain-hop-3-family").click();
      await expect(page.locator('[role="listbox"] button[data-value="wg0"]')).toBeDisabled();
      await page.keyboard.press("Escape");

      // Move-left guard: moving gw-mid-1 into hop 0 is rejected
      await page.locator("#wg-chain-hop-1-move-left").click();
      await expect(
        page.locator(".wg-toast.wg-toast-warning").filter({ hasText: "Hop #1 (entry)" }).last()
      ).toBeVisible();

      // Reorder via button + keyboard ArrowRight
      await page.locator("#wg-chain-hop-3-move-left").click();
      await expect(builder.locator("#wg-chain-hop-2")).toHaveAttribute(
        "data-hop-kind",
        "node"
      );
      await expect(builder.locator("#wg-chain-hop-3")).toHaveAttribute(
        "data-hop-kind",
        "gateway"
      );
      await page.locator("#wg-chain-hop-2-handle").focus();
      await page.keyboard.press("ArrowRight");
      await expect(builder.locator("#wg-chain-hop-2")).toHaveAttribute(
        "data-hop-kind",
        "gateway"
      );
      await expect(builder.locator("#wg-chain-hop-3")).toHaveAttribute(
        "data-hop-kind",
        "node"
      );

      // Egress gateway conflict guard
      await page
        .locator("#wg-chain-egress-mode")
        .getByRole("button", { name: "Gateway" })
        .click();
      await selectCustomOption(page, "#wg-chain-gateway", { text: /gw-mid-1/ });
      await expect(
        page
          .locator(".wg-toast.wg-toast-warning")
          .filter({ hasText: "both as a hop and as the chain egress target" })
          .last()
      ).toBeVisible();
      await page
        .locator("#wg-chain-egress-mode")
        .getByRole("button", { name: "Direct" })
        .click();

      // Responsive overflow check with dedicated full-page Route Builder open
      await assertNoHorizontalOverflow(page, "Puzzle Builder desktop 1440x900");
      await page.setViewportSize({ width: 768, height: 1024 });
      await assertNoHorizontalOverflow(page, "Puzzle Builder tablet 768x1024");
      await page.setViewportSize({ width: 375, height: 812 });
      await assertNoHorizontalOverflow(page, "Puzzle Builder mobile 375x812");
      await page.setViewportSize({ width: 1440, height: 900 });

      await builder.locator("#wg-chain-builder-save").click();
      await expect(builder).toBeHidden();
      await expect(page.getByText('Chain "poly-e2e" created.')).toBeVisible();

      const chainRow = page
        .locator("table.wg-table tbody tr")
        .filter({ hasText: "poly-e2e" })
        .first();
      await expect(chainRow).toContainText("pzl-entry");
      await expect(chainRow).toContainText("gw-mid-1");
      await expect(chainRow).toContainText("gw-mid-2");
      await expect(chainRow).toContainText("pzl-exit");

      // Healthy probe: verifies inline animated SVG edges inside chainRow + dialer_chain_json sent to mock agent
      await page.getByRole("button", { name: "Probe (poly-e2e)" }).click();
      await expect(page.locator("#wg-chain-probe-result")).toHaveCount(0);
      await expect(chainRow.locator("svg.wg-route-arrow-svg")).toHaveCount(3);
      await expect(chainRow.locator(".wg-route-edge.is-ok")).toHaveCount(3);
      await expect(chainRow).toContainText("OK · 11 ms");
      await expect(chainRow).toContainText("OK · 17 ms");
      await expect(chainRow).toContainText("OK · 23 ms");
      await expect(chainRow).toContainText("via gw-mid-2");

      expect(
        peerEntry.requests.some(
          (r) =>
            r.method === "POST" &&
            r.path === "/agent/v1/probe/upstream" &&
            Array.isArray((r.body as { dialer_chain_json?: unknown[] }).dialer_chain_json) &&
            ((r.body as { dialer_chain_json?: unknown[] }).dialer_chain_json?.length ?? 0) ===
              1
        )
      ).toBe(true);
      expect(
        peerEntry.requests.some(
          (r) =>
            r.method === "POST" &&
            r.path === "/agent/v1/probe/transit" &&
            Array.isArray((r.body as { dialer_chain_json?: unknown[] }).dialer_chain_json) &&
            ((r.body as { dialer_chain_json?: unknown[] }).dialer_chain_json?.length ?? 0) ===
              2
        )
      ).toBe(true);

      // Broken mid-chain gateway probe: red failing link + inline error caption + skipped downstream
      failGw1 = true;
      await page.getByRole("button", { name: "Probe (poly-e2e)" }).click();
      await expect(page.locator("#wg-chain-probe-result")).toHaveCount(0);
      await expect(chainRow.locator(".wg-route-edge.is-fail")).toHaveCount(1);
      await expect(chainRow.locator(".wg-route-edge.is-skipped-fail")).toHaveCount(2);
      await expect(chainRow).toContainText("dial tcp 198.51.100.91:1080: connection refused");
      await expect(chainRow).toContainText("Skipped (upstream failed)");

      // Responsive overflow check with inline probe status active
      await assertNoHorizontalOverflow(page, "Inline Chain Probe desktop 1440x900");
      await page.setViewportSize({ width: 768, height: 1024 });
      await assertNoHorizontalOverflow(page, "Inline Chain Probe tablet 768x1024");
      await page.setViewportSize({ width: 375, height: 812 });
      await assertNoHorizontalOverflow(page, "Inline Chain Probe mobile 375x812");
      await page.setViewportSize({ width: 1440, height: 900 });

      // Edit to single mid-chain gateway (Node -> Gw1 -> Node) and verify dialer_outbound_json
      failGw1 = false;
      await page.getByRole("button", { name: "Edit (poly-e2e)" }).click();
      await expect(builder).toBeVisible();
      await expect(page).toHaveURL(/#chains\/\d+\/edit$/);
      await page.locator("#wg-chain-hop-2-remove").click();
      await builder.locator("#wg-chain-builder-save").click();
      await expect(builder).toBeHidden();
      await expect(page.getByText('Chain "poly-e2e" updated.')).toBeVisible();

      const transitBeforeSingleGw = peerEntry.requests.filter(
        (r) => r.method === "POST" && r.path === "/agent/v1/probe/transit"
      ).length;
      await page.getByRole("button", { name: "Probe (poly-e2e)" }).click();
      await expect(chainRow.locator(".wg-route-edge.is-ok")).toHaveCount(2);
      const transitReqs = peerEntry.requests.filter(
        (r) => r.method === "POST" && r.path === "/agent/v1/probe/transit"
      );
      expect(transitReqs.length).toBeGreaterThan(transitBeforeSingleGw);
      const lastTransitBody = transitReqs[transitReqs.length - 1]?.body as {
        dialer_outbound_json?: unknown;
      };
      expect(lastTransitBody.dialer_outbound_json).toBeTruthy();
    } finally {
      await peerEntry.stop();
      await peerExit.stop();
    }
  });

  test("19. Dedicated Alerts page, default rules, toggle, flexible mutes & inbound security webhook", async ({
    page,
    request
  }, testInfo) => {
    const waygate = await startWaygatedInstance({
      metricsIntervalSec: 5,
      securityWebhook: { enabled: true }
    });
    const peer = await startMockAgentPeer(waygate, {
      nodeName: "alert-node-1",
      healthResult: { xray_running: false }
    });

    try {
      await page.setViewportSize({ width: 1440, height: 900 });
      await loginAsAdmin(page, waygate);

      await createNodeViaUI(page, {
        name: "alert-node-1",
        agentAddr: peer.addr,
        ipv4: "198.51.100.81",
        wgIp: "10.250.0.81",
        sni: "alert1.example.com"
      });

      // 1. Navigate to Alerts via sidebar and verify 7 default built-in rules
      const sidebar = page.locator("aside.wg-sidebar");
      await sidebar.getByRole("button", { name: "Alerts" }).click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Alerts");
      await expect(page).toHaveURL(/#alerts$/);

      const rulesSection = page.locator('section[aria-label="Alert Rules"]');
      const defaultRuleNames = [
        "Node unreachable",
        "Xray down",
        "CPU > 90%",
        "RAM > 90%",
        "Disk > 85%",
        "mTLS cert < 14d",
        "IP probe failed"
      ];
      for (const name of defaultRuleNames) {
        const row = rulesSection.locator("tbody tr", { hasText: name }).first();
        await expect(row).toBeVisible();
        await expect(row).toContainText("Built-in");
        await expect(row.getByRole("button", { name: "Delete" })).toBeDisabled();
      }

      // 2. Toggle switch on a built-in rule and verify persistence across reload
      const cpuRow = rulesSection.locator("tbody tr", { hasText: "CPU > 90%" }).first();
      const cpuSwitch = cpuRow.getByRole("switch");
      await expect(cpuSwitch).toHaveAttribute("aria-checked", "true");
      await cpuSwitch.click();
      await expect(cpuSwitch).toHaveAttribute("aria-checked", "false");
      await expect(
        page.locator(".wg-toast.wg-toast-success").filter({ hasText: "disabled." }).last()
      ).toBeVisible();

      await page.reload();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Alerts");
      await expect(
        rulesSection.locator("tbody tr", { hasText: "CPU > 90%" }).first().getByRole("switch")
      ).toHaveAttribute("aria-checked", "false");

      // Re-enable rule
      await rulesSection
        .locator("tbody tr", { hasText: "CPU > 90%" })
        .first()
        .getByRole("switch")
        .click();
      await expect(
        rulesSection.locator("tbody tr", { hasText: "CPU > 90%" }).first().getByRole("switch")
      ).toHaveAttribute("aria-checked", "true");

      // 3. Create custom instant rule (duration 0s) for xray_down to trigger firing incident quickly
      await rulesSection.getByRole("button", { name: "Add Rule" }).click();
      const ruleModal = page.locator('[role="dialog"][aria-label="New Alert Rule"]');
      await expect(ruleModal).toBeVisible();
      await ruleModal.locator("#wg-rule-name").fill("E2E Instant Xray Down");
      await selectCustomOption(page, "#wg-rule-metric", { value: "xray_down" });
      await selectCustomOption(page, "#wg-rule-op", { value: "==" });
      await ruleModal.locator("#wg-rule-threshold").fill("1");
      await ruleModal.locator("#wg-rule-duration").fill("0");
      await selectCustomOption(page, "#wg-rule-severity", { value: "critical" });
      await ruleModal.getByRole("button", { name: "Save" }).click();
      await expect(ruleModal).toBeHidden();

      // Edit custom rule (just verify edit modal saves cleanly)
      const customRow = rulesSection
        .locator("tbody tr", { hasText: "E2E Instant Xray Down" })
        .first();
      await customRow.getByRole("button", { name: "Edit" }).click();
      const editModal = page.locator('[role="dialog"][aria-label="Edit Alert Rule"]');
      await expect(editModal).toBeVisible();
      await editModal.locator("#wg-rule-name").fill("E2E Xray Down Edited");
      await editModal.getByRole("button", { name: "Save" }).click();
      await expect(editModal).toBeHidden();
      await expect(
        rulesSection.locator("tbody tr", { hasText: "E2E Xray Down Edited" }).first()
      ).toBeVisible();

      // 4. Wait for active incident to appear and sidebar pill on Alerts
      const incidentsSection = page.locator('section[aria-label="Active Incidents"]');
      const incidentRow = incidentsSection
        .locator("tbody tr", { hasText: "E2E Xray Down Edited" })
        .first();
      await expect(incidentRow).toBeVisible({ timeout: 20_000 });
      const alertsNavPill = sidebar
        .getByRole("button", { name: "Alerts" })
        .locator(".wg-nav-pill");
      await expect(alertsNavPill).toBeVisible();

      // 5. Verify Dashboard KPI & Open Alerts CTA route to #alerts, and Monitoring has no alert management
      await sidebar.getByRole("button", { name: "Dashboard" }).click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Dashboard");
      await page.getByRole("button", { name: "Open Alerts" }).click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Alerts");

      await sidebar.getByRole("button", { name: "Dashboard" }).click();
      await page
        .locator(".wg-kpi.wg-kpi-interactive")
        .filter({ hasText: "Active Alerts" })
        .click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Alerts");

      await sidebar.getByRole("button", { name: "Monitoring" }).click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Monitoring");
      await expect(page.locator('section[aria-label="Alert Rules"]')).toHaveCount(0);
      await expect(page.locator('section[aria-label="Active Incidents"]')).toHaveCount(0);

      await sidebar.getByRole("button", { name: "Alerts" }).click();
      await expect(incidentRow).toBeVisible();

      // 6. Flexible mute: 1h -> Active Mutes summary -> instant Unmute
      await incidentRow.getByRole("button", { name: "Mute rule" }).click();
      const muteModal = page.locator('[role="dialog"][aria-label="Mute Alerts"]');
      await expect(muteModal).toBeVisible();
      await muteModal.getByRole("button", { name: "1h", exact: true }).click();
      await muteModal.locator("#wg-mute-reason").fill("e2e timed mute");
      await muteModal.getByRole("button", { name: "Mute" }).click();
      await expect(muteModal).toBeHidden();

      const mutesSection = page.locator('section[aria-label="Active Mutes"]');
      await expect(mutesSection).toContainText("e2e timed mute");
      await expect(incidentRow).toContainText("Muted");

      // Editing the muted rule must preserve its active rule-wide alert_mutes entry
      await rulesSection
        .locator("tbody tr", { hasText: "E2E Xray Down Edited" })
        .first()
        .getByRole("button", { name: "Edit" })
        .click();
      const editMutedModal = page.locator('[role="dialog"][aria-label="Edit Alert Rule"]');
      await expect(editMutedModal).toBeVisible();
      await expect(editMutedModal.locator("#wg-rule-muted")).toHaveValue("");
      await editMutedModal.locator("#wg-rule-name").fill("E2E Xray Down Preserved");
      await editMutedModal.getByRole("button", { name: "Save" }).click();
      await expect(editMutedModal).toBeHidden();
      await expect(
        rulesSection.locator("tbody tr", { hasText: "E2E Xray Down Preserved" }).first()
      ).toContainText("Muted");
      await expect(mutesSection).toContainText("e2e timed mute");
      await expect(incidentRow).toContainText("Muted");

      await mutesSection
        .locator("tbody tr", { hasText: "e2e timed mute" })
        .getByRole("button", { name: "Unmute" })
        .click();
      await expect(mutesSection).toContainText("No active mutes.");

      // 7. Until-resolved mute + recovery auto-clearance
      await incidentRow.getByRole("button", { name: "Mute rule" }).click();
      await expect(muteModal).toBeVisible();
      await muteModal.getByRole("button", { name: "Until resolved", exact: true }).click();
      await muteModal.locator("#wg-mute-reason").fill("until peer recovers");
      await muteModal.getByRole("button", { name: "Mute" }).click();
      await expect(muteModal).toBeHidden();
      await expect(mutesSection).toContainText("Until resolved");
      await expect(mutesSection).toContainText("until peer recovers");

      // Recover peer and wait for incident resolution + auto-clearance of until_resolved mute
      peer.setHealthResult({ xray_running: true });
      await expect(
        mutesSection.locator("tbody tr", { hasText: "until peer recovers" })
      ).toHaveCount(0, { timeout: 20_000 });

      // 8. Delete custom rule cleanly
      const editedCustomRow = rulesSection
        .locator("tbody tr", { hasText: "E2E Xray Down Preserved" })
        .first();
      await editedCustomRow.getByRole("button", { name: "Delete" }).click();
      await confirmDeleteModal(page, "E2E Xray Down Preserved");
      await expect(
        rulesSection.locator("tbody tr", { hasText: "E2E Xray Down Preserved" })
      ).toHaveCount(0);

      // 9. Verify Inbound Security Webhook card & strict secret non-disclosure
      const webhookSection = page.locator('section[aria-label="Inbound Security Webhook"]');
      await expect(webhookSection).toContainText("Enabled");
      await webhookSection.locator("summary.wg-details-summary").click();
      await expect(webhookSection).toContainText("/api/v1/alerts/webhook/security");
      const pageContent = await page.content();
      expect(pageContent).not.toContain(waygate.securityWebhookSecret ?? "");

      // 10. Negative + positive Security Webhook HTTP checks (admin vs sub_listen isolation)
      const webhookUrl = `${waygate.adminBaseUrl}/api/v1/alerts/webhook/security`;
      const badResp = await request.post(webhookUrl, {
        headers: { Authorization: "Bearer wrong-webhook-token" },
        data: { event_type: "ssh_login", host: "alert-node-1" }
      });
      expect(badResp.status()).toBe(401);

      const subResp = await request.post(
        `${waygate.subBaseUrl}/api/v1/alerts/webhook/security`,
        {
          headers: { Authorization: `Bearer ${waygate.securityWebhookSecret}` },
          data: { event_type: "ssh_login", host: "alert-node-1" }
        }
      );
      expect(subResp.status()).toBe(404);

      const okResp = await request.post(webhookUrl, {
        headers: { Authorization: `Bearer ${waygate.securityWebhookSecret}` },
        data: {
          event_type: "ssh_login",
          node: "alert-node-1",
          username: "ops",
          remote_ip: "198.51.100.42",
          severity: "warning",
          message: "SSH login accepted for ops"
        }
      });
      expect(okResp.status()).toBe(202);
      const okJson = (await okResp.json()) as {
        ok: boolean;
        event_id: number;
        muted: boolean;
      };
      expect(okJson.ok).toBe(true);

      // Verify event appears in Alert History when refreshed & filtered by Security Webhook
      const historySection = page.locator('section[aria-label="Alert History"]');
      await historySection.getByRole("button", { name: "Refresh" }).click();
      await selectCustomOption(
        page,
        'section[aria-label="Alert History"] button[role="combobox"][aria-label="Filter alert source"]',
        { value: "webhook" }
      );
      await expect(historySection).toContainText("ssh_login");
      await expect(historySection).toContainText("username: ops");
      await expect(historySection).toContainText("remote_ip: 198.51.100.42");

      // 11. Mobile 375x812: 0 horizontal overflow on #alerts
      await page.setViewportSize({ width: 375, height: 812 });
      await assertNoHorizontalOverflow(page, "mobile Alerts");

      await saveNamedScreenshot(page, testInfo, "alerts.png");

      // 12. Audit Log records security webhook ingestion
      await page.setViewportSize({ width: 1440, height: 900 });
      await sidebar.getByRole("button", { name: "Audit Log" }).click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Audit Log");
      await waitForLazyRouteContent(page);
      await expect(
        page.locator('section[aria-label="Audit Log"] table.wg-table')
      ).toContainText("security.webhook.event");
    } finally {
      if (!page.isClosed()) {
        await page.goto("about:blank").catch(() => undefined);
      }
      await peer.stop();
      await waygate.stop();
    }
  });

  test("20. Real-time SSE stream: metric_tick, node_status, alert_transition, Live/Pause & visibilitychange", async ({
    page,
    request
  }) => {
    const waygate = await startWaygatedInstance({
      metricsIntervalSec: 5,
      securityWebhook: { enabled: true }
    });
    const peer = await startMockAgentPeer(waygate, {
      nodeName: "sse-node-1",
      healthResult: { xray_running: true },
      metricsResult: {
        system: {
          cpu_pct: 21.5,
          mem_used_bytes: 1_073_741_824,
          mem_total_bytes: 4_294_967_296,
          mem_avail_bytes: 3_221_225_472,
          net_rx_bytes: 1_048_576,
          net_tx_bytes: 2_097_152,
          net_rx_bps: 125_000,
          net_tx_bps: 250_000,
          disk_used_bytes: 12_884_901_888,
          disk_total_bytes: 42_949_672_960,
          disk_used_pct: 30.0,
          load1: 0.42,
          load5: 0.35,
          load15: 0.28,
          uptime_sec: 93720
        }
      }
    });

    const sseResponses: Array<{ status: number; contentType: string }> = [];
    let metricsRestRequests = 0;

    page.on("response", (res) => {
      try {
        if (new URL(res.url()).pathname === "/api/v1/events/stream") {
          sseResponses.push({
            status: res.status(),
            contentType: res.headers()["content-type"] ?? ""
          });
        }
      } catch {
        // Ignore non-URL responses such as about:blank.
      }
    });
    page.on("request", (req) => {
      try {
        const pathname = new URL(req.url()).pathname;
        if (
          pathname === "/api/v1/metrics/summary" ||
          pathname === "/api/v1/metrics/timeseries"
        ) {
          metricsRestRequests += 1;
        }
      } catch {
        // Ignore non-URL requests.
      }
    });

    try {
      await page.setViewportSize({ width: 1440, height: 900 });
      await loginAsAdmin(page, waygate);

      // 1. Real SSE stream opens immediately on login (text/event-stream, 200)
      await expect
        .poll(() => sseResponses.length, { timeout: 10_000 })
        .toBeGreaterThanOrEqual(1);
      expect(sseResponses[0]?.status).toBe(200);
      expect(sseResponses[0]?.contentType).toContain("text/event-stream");

      // 2. Provision node and instant duration=0 alert rule
      await createNodeViaUI(page, {
        name: "sse-node-1",
        agentAddr: peer.addr,
        ipv4: "198.51.100.82",
        wgIp: "10.250.0.82",
        sni: "sse1.example.com"
      });

      const sidebar = page.locator("aside.wg-sidebar");
      await sidebar.getByRole("button", { name: "Alerts" }).click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Alerts");
      const rulesSection = page.locator('section[aria-label="Alert Rules"]');
      await rulesSection.getByRole("button", { name: "Add Rule" }).click();
      const ruleModal = page.locator('[role="dialog"][aria-label="New Alert Rule"]');
      await expect(ruleModal).toBeVisible();
      await ruleModal.locator("#wg-rule-name").fill("SSE Xray Down");
      await selectCustomOption(page, "#wg-rule-metric", { value: "xray_down" });
      await selectCustomOption(page, "#wg-rule-op", { value: "==" });
      await ruleModal.locator("#wg-rule-threshold").fill("1");
      await ruleModal.locator("#wg-rule-duration").fill("0");
      await selectCustomOption(page, "#wg-rule-severity", { value: "critical" });
      await ruleModal.getByRole("button", { name: "Save" }).click();
      await expect(ruleModal).toBeHidden();

      // 3. Dashboard: real-time metric_tick updates KPI, node card & traffic chart with zero REST polling
      await sidebar.getByRole("button", { name: "Dashboard" }).click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Dashboard");
      const livePill = page.getByRole("button", { name: "Toggle live updates" });
      await expect(livePill).toHaveAttribute("aria-pressed", "true");
      await expect(livePill).toHaveClass(/is-live/);
      await expect(livePill).toContainText("Live");

      const dashNodesSection = page.locator('section[aria-label="Cluster Nodes"]');
      const dashNodeCard = dashNodesSection.locator("button.wg-card-compact", {
        hasText: "sse-node-1"
      });
      await expect(dashNodeCard).toContainText("Healthy", { timeout: 15_000 });
      await expect(dashNodeCard).toContainText("21.5%");
      await expect(page.locator('svg.wg-chart-svg[aria-label="Network Rx / Tx"]')).toBeVisible(
        {
          timeout: 15_000
        }
      );

      metricsRestRequests = 0;
      peer.setMetricsResult({
        system: {
          cpu_pct: 77.3,
          net_rx_bps: 2_621_440,
          net_tx_bps: 5_242_880
        }
      });

      await expect(dashNodeCard).toContainText("77.3%", { timeout: 15_000 });
      const bandwidthKpi = page.locator(".wg-kpi", { hasText: "Live Bandwidth" });
      await expect(bandwidthKpi).toContainText("2.50 MiB/s", { timeout: 15_000 });
      await expect(bandwidthKpi).toContainText("5.00 MiB/s", { timeout: 15_000 });
      const dashChartCurrent = page
        .locator(".wg-chart-card", { hasText: "Network Rx / Tx" })
        .locator(".wg-chart-current");
      await expect(dashChartCurrent).toContainText("2.50 MiB/s", { timeout: 15_000 });
      expect(metricsRestRequests).toBe(0);

      // 4. Monitoring: real-time metric_tick updates row, KPI & 4 charts with zero REST polling
      await sidebar.getByRole("button", { name: "Monitoring" }).click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Monitoring");
      await expect(livePill).toHaveAttribute("aria-pressed", "true");
      await expect(livePill).toHaveClass(/is-live/);

      const cpuChartCurrent = page
        .locator(".wg-chart-card", { hasText: "CPU Usage %" })
        .locator(".wg-chart-current");
      const netChartCurrent = page
        .locator(".wg-chart-card", { hasText: "Network Rx / Tx" })
        .locator(".wg-chart-current");
      await expect(cpuChartCurrent).toContainText("77.3%", { timeout: 15_000 });
      await expect(netChartCurrent).toContainText("2.50 MiB/s", { timeout: 15_000 });

      metricsRestRequests = 0;
      peer.setMetricsResult({
        system: {
          cpu_pct: 48.6,
          net_rx_bps: 1_048_576,
          net_tx_bps: 2_097_152
        }
      });

      const monitoringRow = page.locator("tbody tr", { hasText: "sse-node-1" });
      await expect(monitoringRow).toContainText("48.6%", { timeout: 15_000 });
      await expect(cpuChartCurrent).toContainText("48.6%", { timeout: 15_000 });
      await expect(netChartCurrent).toContainText("1.00 MiB/s", { timeout: 15_000 });
      expect(metricsRestRequests).toBe(0);

      // 5. Real-time node_status & alert_transition updates + live sidebar badge across tabs
      const alertsNavPill = sidebar
        .getByRole("button", { name: "Alerts" })
        .locator(".wg-nav-pill");
      await expect(alertsNavPill).toHaveCount(0);

      peer.setHealthResult({ xray_running: false });
      await expect(monitoringRow).toContainText("Offline", { timeout: 15_000 });
      await expect(alertsNavPill).toHaveText("1", { timeout: 15_000 });
      await expect(
        page.locator(".wg-toast.wg-toast-error").filter({ hasText: "SSE Xray Down" }).last()
      ).toBeVisible({ timeout: 15_000 });

      // Cross-tab live toast from security webhook while on Settings
      await sidebar.getByRole("button", { name: "Settings" }).click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Settings");
      const webhookResp = await request.post(
        `${waygate.adminBaseUrl}/api/v1/alerts/webhook/security`,
        {
          headers: { Authorization: `Bearer ${waygate.securityWebhookSecret}` },
          data: {
            event_type: "ssh_login",
            node: "sse-node-1",
            username: "ops",
            remote_ip: "198.51.100.43",
            severity: "warning",
            message: "SSE E2E SSH login alert"
          }
        }
      );
      expect(webhookResp.status()).toBe(202);
      await expect(
        page
          .locator(".wg-toast.wg-toast-success")
          .filter({ hasText: "security:ssh_login" })
          .last()
      ).toBeVisible({ timeout: 10_000 });

      // Rule recovery clears sidebar Alerts badge live and emits resolved toast
      peer.setHealthResult({ xray_running: true });
      await expect(alertsNavPill).toHaveCount(0, { timeout: 15_000 });
      await expect(
        page.locator(".wg-toast.wg-toast-success").filter({ hasText: "SSE Xray Down" }).last()
      ).toBeVisible({ timeout: 15_000 });

      // 6. Manual Live/Pause toggle + document.hidden / visibilitychange auto-pause & auto-resume
      await sidebar.getByRole("button", { name: "Dashboard" }).click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Dashboard");
      await expect(livePill).toHaveAttribute("aria-pressed", "true");
      await expect(livePill).toHaveClass(/is-live/);
      await expect(livePill).toContainText("Live");

      await page.evaluate(() => {
        let hidden = false;
        Object.defineProperty(document, "hidden", {
          configurable: true,
          get: () => hidden
        });
        Object.defineProperty(document, "visibilityState", {
          configurable: true,
          get: () => (hidden ? "hidden" : "visible")
        });
        (window as unknown as { __setDocHidden: (val: boolean) => void }).__setDocHidden = (
          val: boolean
        ) => {
          hidden = val;
          document.dispatchEvent(new Event("visibilitychange"));
        };
      });

      const streamsBeforeHide = sseResponses.length;
      await page.evaluate(() => {
        (window as unknown as { __setDocHidden: (val: boolean) => void }).__setDocHidden(true);
      });
      await expect(livePill).toHaveAttribute("aria-pressed", "true");
      await expect(livePill).not.toHaveClass(/is-live/);
      await expect(livePill).toContainText("Paused");

      await page.evaluate(() => {
        (window as unknown as { __setDocHidden: (val: boolean) => void }).__setDocHidden(
          false
        );
      });
      await expect
        .poll(() => sseResponses.length, { timeout: 10_000 })
        .toBeGreaterThan(streamsBeforeHide);
      await expect(livePill).toHaveAttribute("aria-pressed", "true");
      await expect(livePill).toHaveClass(/is-live/);
      await expect(livePill).toContainText("Live");

      // Manual pause stays paused across visibilitychange hide/show and opens 0 new SSE connections
      await livePill.click();
      await expect(livePill).toHaveAttribute("aria-pressed", "false");
      await expect(livePill).not.toHaveClass(/is-live/);
      await expect(livePill).toContainText("Paused");

      const streamsDuringManualPause = sseResponses.length;
      await page.evaluate(() => {
        const setHidden = (window as unknown as { __setDocHidden: (val: boolean) => void })
          .__setDocHidden;
        setHidden(true);
        setHidden(false);
      });
      await expect(livePill).toHaveAttribute("aria-pressed", "false");
      await expect(livePill).toContainText("Paused");
      expect(sseResponses.length).toBe(streamsDuringManualPause);

      // Manual resume opens a fresh SSE stream
      await livePill.click();
      await expect
        .poll(() => sseResponses.length, { timeout: 10_000 })
        .toBeGreaterThan(streamsDuringManualPause);
      await expect(livePill).toHaveAttribute("aria-pressed", "true");
      await expect(livePill).toHaveClass(/is-live/);
      await expect(livePill).toContainText("Live");

      // 7. Clean logout closes SSE cleanly with zero console.error / pageerror
      await sidebar.getByRole("button", { name: "Sign out" }).click();
      await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
    } finally {
      if (!page.isClosed()) {
        await page.goto("about:blank");
      }
      await peer.stop();
      await waygate.stop();
    }
  });

  test("21. Per-node transit_transport: create, edit, reload persistence, NodeDetailModal & EN/RU badges", async ({
    page,
    waygate
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    const peer = await startMockAgentPeer(waygate, { nodeName: "transit-node-1" });
    try {
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Nodes" }).click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Nodes");

      // 1. Open Add Node modal and verify Client Transport (Entry) + Transit Transport controls & hint
      await page.getByRole("button", { name: "Add Node" }).click();
      const modal = page.locator(".wg-modal");
      await expect(modal).toBeVisible();
      await expect(modal.locator('label[for="wg-node-transport"]')).toHaveText(
        "Client Transport (Entry)"
      );
      await expect(modal.locator('label[for="wg-node-transit-transport"]')).toHaveText(
        "Transit Transport"
      );
      await expect(page.locator("#wg-node-transport")).toContainText("XHTTP (Default)");
      await expect(page.locator("#wg-node-transit-transport")).toContainText(
        "XHTTP (Default)"
      );
      await expect(modal).toContainText("wg0 stays on WireGuard tunnel");

      // Create node with client=xhttp, transit=vision
      await page.locator("#wg-node-name").fill("transit-node-1");
      await selectCustomOption(page, "#wg-node-transit-transport", { value: "vision" });
      await expect(page.locator("#wg-node-transit-transport")).toContainText("Vision TCP");
      await page.locator("#wg-node-domain").fill("transit1.example.com");
      await page.locator("#wg-node-agent").fill(peer.addr);
      await page.locator("#wg-node-ipv4").fill("198.51.100.41");
      await page.locator("#wg-node-wgip").fill("10.250.0.41");
      await page.locator("#wg-node-sni").fill("transit1.example.com");
      await page.getByRole("button", { name: "Generate Keys" }).click();
      await expect(page.locator("#wg-node-pubkey")).not.toHaveValue("");
      await modal.getByRole("button", { name: "Save" }).click();

      await expect(modal).toBeHidden();
      await expect(page.getByText('Node "transit-node-1" created.')).toBeVisible();

      const row = page
        .locator("table.wg-table tbody tr")
        .filter({ hasText: "transit-node-1" })
        .first();
      await expect(row).toContainText("client: xhttp");
      await expect(row).toContainText("transit: vision");
      await expect(row.locator(".wg-transport-badge.wg-badge-purple")).toContainText(
        "transit: vision"
      );

      // 2. Reload page and verify real SQLite persistence via bin/waygated
      await page.reload();
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Nodes" }).click();
      await expect(row).toContainText("client: xhttp");
      await expect(row).toContainText("transit: vision");
      await expect(row.locator(".wg-transport-badge.wg-badge-purple")).toContainText(
        "transit: vision"
      );

      // 3. Open NodeDetailModal drawer and verify transport badges in VPN & Security Context
      await row.click();
      const detailModal = page.locator(".wg-infra-drawer.wg-drawer-panel.wg-modal-xl");
      await expect(detailModal).toBeVisible();
      await expect(detailModal).toContainText("Node Details: transit-node-1");
      await expect(detailModal).toContainText("Transports:");
      await expect(detailModal).toContainText("client: xhttp");
      await expect(detailModal.locator(".wg-transport-badge.wg-badge-purple")).toContainText(
        "transit: vision"
      );

      // 4. Edit Node from detail card -> verify pre-populated transit=vision -> flip to client=vision, transit=xhttp
      await page.locator("#wg-node-detail-edit").click();
      await expect(modal).toBeVisible();
      await expect(page.locator("#wg-node-transport")).toContainText("XHTTP (Default)");
      await expect(page.locator("#wg-node-transit-transport")).toContainText("Vision TCP");

      await selectCustomOption(page, "#wg-node-transport", { value: "vision" });
      await selectCustomOption(page, "#wg-node-transit-transport", { value: "xhttp" });
      await modal.getByRole("button", { name: "Save" }).click();

      await expect(modal).toBeHidden();
      await expect(page.getByText('Node "transit-node-1" updated.')).toBeVisible();
      await expect(row.locator(".wg-transport-badge.wg-badge-info")).toContainText(
        "client: vision"
      );
      await expect(row).toContainText("transit: xhttp");
      await expect(row.locator(".wg-transport-badge.wg-badge-purple")).toHaveCount(0);

      // 5. Verify PATCH persistence across reload + RU localization of labels & badges
      await page.reload();
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Nodes" }).click();
      await expect(row.locator(".wg-transport-badge.wg-badge-info")).toContainText(
        "client: vision"
      );
      await expect(row).toContainText("transit: xhttp");

      await page.getByRole("button", { name: "RU" }).click();
      await expect(row).toContainText("клиент: vision");
      await expect(row).toContainText("транзит: xhttp");
      await row
        .getByRole("button", { name: /Дополнительные действия \(transit-node-1\)/ })
        .click();
      await page.getByRole("menuitem", { name: "Изменить" }).click();
      await expect(modal).toBeVisible();
      await expect(modal.locator('label[for="wg-node-transport"]')).toHaveText(
        "Клиентский транспорт (вход)"
      );
      await expect(modal.locator('label[for="wg-node-transit-transport"]')).toHaveText(
        "Транзитный транспорт"
      );
      await expect(modal).toContainText("wg0 остаётся в туннеле WireGuard");
      await modal.getByRole("button", { name: "Отмена" }).click();
      await page.getByRole("button", { name: "EN" }).click();
    } finally {
      if (!page.isClosed()) {
        await page.goto("about:blank");
      }
      await peer.stop();
    }
  });

  test("22. Precision UI redesign: Command-K, Chains colored arrows & scalable catalog, Users Connected IP & Extend modal, Settings vertical sub-nav & Light theme", async ({
    page
  }) => {
    const waygate = await startWaygatedInstance({ metricsIntervalSec: 5 });
    let transitRttMs = 185;
    let transitOk = true;
    const peerA = await startMockAgentPeer(waygate, {
      nodeName: "ux-entry",
      onTransitProbe: () =>
        transitOk
          ? { ok: true, rtt_ms: transitRttMs }
          : { ok: false, rtt_ms: 0, error: "dial tcp 203.0.113.72:8444: i/o timeout" }
    });
    const peerB = await startMockAgentPeer(waygate, {
      nodeName: "ux-exit",
      transitProbeResult: { ok: true, rtt_ms: 14 }
    });

    try {
      await page.setViewportSize({ width: 1440, height: 900 });
      await loginAsAdmin(page, waygate);

      // 1. Command-K quick jump modal: open via topbar button, filter & navigate to Settings
      await page.locator("button.wg-topbar-cmdk-btn").click();
      const cmdkDialog = page.locator('[role="dialog"][aria-label="Quick jump"]');
      await expect(cmdkDialog).toBeVisible();
      const cmdkInput = cmdkDialog.locator("input.wg-cmdk-input");
      await cmdkInput.fill("settings");
      await expect(cmdkDialog.locator('[role="option"]').first()).toContainText("Settings");
      await page.keyboard.press("Enter");
      await expect(cmdkDialog).toBeHidden();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Settings");

      // 2. Settings vertical sub-nav + keyboard navigation + clean runtime card (zero go:embed jargon)
      const settingsTablist = page.locator('[role="tablist"][aria-orientation="vertical"]');
      await expect(settingsTablist).toBeVisible();
      await expect(page.locator("main.wg-content")).toContainText("Embedded SQLite (WAL)");
      await expect(page.locator("main.wg-content")).toContainText("Isolated from Admin API");
      await expect(page.locator("main.wg-content")).not.toContainText("go:embed");

      const generalTab = settingsTablist.getByRole("tab", { name: "General" });
      await generalTab.focus();
      await page.keyboard.press("ArrowDown");
      await expect(settingsTablist.getByRole("tab", { name: "Telegram" })).toHaveAttribute(
        "aria-selected",
        "true"
      );
      await page.keyboard.press("ArrowUp");
      await expect(generalTab).toHaveAttribute("aria-selected", "true");

      // Set explicit HTTPS base URL so Users drawer Quick Client Import links become active
      await page.locator("#wg-gen-url").fill("https://198.51.100.10");
      await page.getByRole("button", { name: "Save" }).click();
      await expect(page.getByText("General settings saved.")).toBeVisible();

      // 3. Create 2 live nodes + 1 gateway for Chains colored link arrows & scalable catalog
      await createNodeViaUI(page, {
        name: "ux-entry",
        agentAddr: peerA.addr,
        ipv4: "198.51.100.71",
        wgIp: "10.250.0.71",
        sni: "ux-entry.example.com"
      });
      await createNodeViaUI(page, {
        name: "ux-exit",
        agentAddr: peerB.addr,
        ipv4: "203.0.113.72",
        sni: "ux-exit.example.com"
      });

      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Gateways" }).click();
      await page.locator("#wg-gw-add-btn").click();
      await page.locator("#wg-gw-name").fill("ux-gw-1");
      await page.locator("#wg-gw-raw").fill("socks5://203.0.113.79:1080#uxgw");
      await page.locator(".wg-modal").getByRole("button", { name: "Save Gateway" }).click();
      await expect(page.getByText('Gateway "ux-gw-1" created.')).toBeVisible();

      // Open Chains via Command-K keyboard shortcut (Ctrl+K)
      await page.keyboard.press("Control+k");
      await expect(cmdkDialog).toBeVisible();
      await cmdkInput.fill("chains");
      await page.keyboard.press("Enter");
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Multi-Hop Chains");

      // 4. Dedicated full-page Route Builder & scalable Resource Catalog (tabs, search, quick filters, counter)
      await expect(page.locator("form.wg-infra-builder")).toHaveCount(0);
      await page.locator("#wg-chain-add-btn").click();
      const builder = page.locator("form.wg-infra-builder");
      await expect(builder).toBeVisible();
      await expect(page).toHaveURL(/#chains\/new$/);

      const catalog = builder.locator("aside.wg-infra-catalog");
      await expect(catalog).toContainText("Resource Catalog");
      await expect(catalog).toContainText("Showing 2 of 2");

      // Quick filter wg0 narrows catalog from 2 nodes down to 1 (ux-entry)
      await catalog.getByRole("button", { name: "wg0", exact: true }).click();
      await expect(catalog).toContainText("Showing 1 of 2");
      await expect(catalog.locator(".wg-puzzle-chip.is-node")).toHaveCount(1);
      await catalog.getByRole("button", { name: "All", exact: true }).click();
      await expect(catalog).toContainText("Showing 2 of 2");

      // Search filters nodes and switches cleanly to Gateways tab
      await catalog.locator("#wg-chain-catalog-search").fill("ux-exit");
      await expect(catalog).toContainText("Showing 1 of 2");
      await catalog.locator("#wg-chain-catalog-search").fill("");
      await catalog.getByRole("tab", { name: "Gateways (1)" }).click();
      await expect(catalog).toContainText("Showing 1 of 1");
      await expect(catalog.locator(".wg-puzzle-chip.is-gateway")).toContainText("ux-gw-1");
      await catalog.getByRole("tab", { name: "Nodes (2)" }).click();

      // Compose ux-entry -> ux-exit (IPv4) and save
      await page.locator("#wg-chain-name").fill("ux-colored-chain");
      await catalog.locator(".wg-puzzle-chip.is-node", { hasText: "ux-entry" }).click();
      await catalog.locator(".wg-puzzle-chip.is-node", { hasText: "ux-exit" }).click();
      await selectCustomOption(page, "#wg-chain-hop-1-family", { value: "ipv4" });
      await builder.locator("#wg-chain-builder-save").click();
      await expect(builder).toBeHidden();
      await expect(page.getByText('Chain "ux-colored-chain" created.')).toBeVisible();

      // Verify Link Status legend bar & color-coded link arrows: high-latency amber (>=120ms), healthy emerald (<120ms), broken rose
      await expect(page.locator("footer.wg-infra-legend-bar")).toContainText(
        "Working link (<120 ms)"
      );
      await expect(page.locator("footer.wg-infra-legend-bar")).toContainText(
        "High latency (>120 ms)"
      );
      const chainRow = page
        .locator("table.wg-table tbody tr")
        .filter({ hasText: "ux-colored-chain" })
        .first();

      // High-latency amber probe (185ms)
      await page.getByRole("button", { name: "Probe (ux-colored-chain)" }).click();
      await expect(chainRow.locator(".wg-route-edge.is-degraded")).toHaveCount(1);
      await expect(chainRow).toContainText("185 ms");

      // Working emerald probe (24ms)
      transitRttMs = 24;
      await page.getByRole("button", { name: "Probe (ux-colored-chain)" }).click();
      await expect(chainRow.locator(".wg-route-edge.is-ok")).toHaveCount(1);
      await expect(chainRow).toContainText("OK · 24 ms");

      // Broken rose probe
      transitOk = false;
      await page.getByRole("button", { name: "Probe (ux-colored-chain)" }).click();
      await expect(chainRow.locator(".wg-route-edge.is-fail")).toHaveCount(1);
      await expect(chainRow).toContainText("i/o timeout");

      // In-builder Run Probe shows Hop-by-Hop Probe Diagnostics
      transitOk = true;
      transitRttMs = 31;
      await page.getByRole("button", { name: "Edit (ux-colored-chain)" }).click();
      await expect(builder).toBeVisible();
      await builder.locator("#wg-chain-builder-probe").click();
      const diagSection = builder.locator(
        'section[aria-label="Hop-by-Hop Probe Diagnostics"]'
      );
      await expect(diagSection).toContainText("31 ms");
      await builder.locator("#wg-chain-builder-back").click();
      await expect(builder).toBeHidden();

      // 5. Users: Connected IP telemetry, recessed nested subscriptions well, Extend modal (+90d), no "device" wording
      await page
        .locator("aside.wg-sidebar")
        .getByRole("button", { name: "Users & Subscriptions" })
        .click();
      await expect(page.locator("h1.wg-topbar-title")).toHaveText("Users & Subscriptions");
      const usersPageText = (await page.locator("main.wg-content").innerText()).toLowerCase();
      expect(usersPageText).not.toContain("device");

      await page.getByRole("button", { name: "Create User" }).click();
      await page.locator("#wg-u-username").fill("ipuser");
      await page.locator("#wg-u-display").fill("IP User");
      await page.locator("#wg-user-init-sub-name").fill("primary");
      await page.locator('input[id^="wg-user-init-sub-chain-"]').first().check();
      await page.getByRole("button", { name: "Save" }).click();
      await expect(page.getByText('User "ipuser" created.')).toBeVisible();

      // Lookup the generated subscription xray_email via API and report it online from mock agent
      const subsResp = await page.request.get(`${waygate.adminBaseUrl}/api/v1/subscriptions`);
      expect(subsResp.status()).toBe(200);
      const subsData = (await subsResp.json()) as {
        items: Array<{ id: number; name: string; xray_email: string }>;
      };
      const primarySub = subsData.items.find((s) => s.name === "primary");
      expect(primarySub).toBeDefined();

      peerA.setMetricsResult({
        user_online_ips: [
          {
            email: primarySub?.xray_email ?? "",
            ip: "198.51.100.77",
            last_seen: Math.floor(Date.now() / 1000)
          }
        ]
      });

      // Wait for collector cycle to populate connected_ip in API, then refresh Users page
      await expect
        .poll(
          async () => {
            const resp = await page.request.get(
              `${waygate.adminBaseUrl}/api/v1/subscriptions`
            );
            const body = (await resp.json()) as {
              items: Array<{ name: string; connected_ip?: string }>;
            };
            return body.items.find((s) => s.name === "primary")?.connected_ip ?? "";
          },
          { timeout: 15_000, intervals: [500] }
        )
        .toBe("198.51.100.77");

      await page.getByRole("button", { name: "Refresh" }).click();
      const ipUserRow = page.locator("tbody tr.wg-user-row", { hasText: "@ipuser" }).first();
      await expect(ipUserRow).toContainText("198.51.100.77");
      await expect(page.locator(".wg-users-kpi-strip")).toContainText("Connected Now");

      // Expand nested subscriptions well and verify recessed card + Connected IP + Extend modal (+90d)
      await page.getByRole("button", { name: "Show profiles (ipuser)" }).click();
      await expect(page.locator(".wg-users-nested-well .wg-users-nested-card")).toBeVisible();
      const nestedPrimaryRow = page
        .locator("table.wg-table-nested tbody tr")
        .filter({ hasText: "primary" })
        .first();
      await expect(nestedPrimaryRow).toContainText("198.51.100.77");

      // Open right-side Inspector Drawer and verify Connected IP + active Quick Client Import links
      await nestedPrimaryRow.getByRole("button", { name: "QR / Links (primary)" }).click();
      const subDrawer = page.locator(".wg-users-drawer");
      await expect(subDrawer).toBeVisible();
      await expect(subDrawer).toContainText("198.51.100.77");
      await expect(subDrawer).toContainText("Quick Client Import");
      await expect(subDrawer.locator("a.wg-users-deeplink-btn")).toHaveCount(4);

      // Trigger Extend modal directly from Inspector Drawer footer and choose +90d
      await subDrawer.getByRole("button", { name: "Extend", exact: true }).click();
      const extendModal = page.locator(
        '[role="dialog"][aria-label="Extend Subscription: primary"]'
      );
      await expect(extendModal).toBeVisible();
      await extendModal.getByRole("button", { name: "+90d", exact: true }).click();
      await expect(extendModal.locator("#wg-extend-days")).toHaveValue("90");
      await extendModal.getByRole("button", { name: "Extend", exact: true }).click();
      await expect(extendModal).toBeHidden();
      await expect(page.getByText('Extended "primary" by 90 days.')).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(subDrawer).toBeHidden();

      // Search by Connected IP matches ipuser
      await page
        .getByRole("searchbox", { name: "Search users and subscriptions" })
        .fill("198.51.100.77");
      await expect(page.locator("tbody tr.wg-user-row")).toHaveCount(1);

      // 6. Toggle between Obsidian Dark and Crisp Paper Light themes from unified sidebar footer & verify 0 horizontal overflow in both
      const initialShellTheme =
        (await page.locator("html").getAttribute("data-theme")) ?? "dark";
      const alternateTheme = initialShellTheme === "light" ? "dark" : "light";
      await page.locator("aside.wg-sidebar button.wg-theme-toggle").click();
      await expect(page.locator("html")).toHaveAttribute("data-theme", alternateTheme);
      await assertNoHorizontalOverflow(page, `Users ${alternateTheme} theme 1440x900`);
      await page.locator("aside.wg-sidebar button.wg-theme-toggle").click();
      await expect(page.locator("html")).toHaveAttribute("data-theme", initialShellTheme);
      await assertNoHorizontalOverflow(page, `Users ${initialShellTheme} theme 1440x900`);
    } finally {
      if (!page.isClosed()) {
        await page.goto("about:blank");
      }
      await peerA.stop();
      await peerB.stop();
      await waygate.stop();
    }
  });

  test("24. Multi-Core UI: Xray & HAProxy nodes, Cores & Templates tab, 3-tab Node Detail, Core Config Form/JSON/Diff/Apply/Reset, Settings & L4->Xray chains", async ({
    page
  }) => {
    const waygate = await startWaygatedInstance();
    const peerXray = await startMockAgentPeer(waygate, {
      nodeName: "mc-xray-1",
      coreType: "xray",
      enableCoreEndpoints: true
    });
    const peerHa = await startMockAgentPeer(waygate, {
      nodeName: "mc-ha-1",
      coreType: "haproxy",
      enableCoreEndpoints: true
    });

    try {
      await loginAsAdmin(page, waygate);

      // 1. Verify GET /api/v1/cores returns xray & haproxy drivers
      const coresResp = await page.request.get(`${waygate.adminBaseUrl}/api/v1/cores`);
      expect(coresResp.status()).toBe(200);
      const coresBody = (await coresResp.json()) as { items: Array<{ type: string }> };
      expect(coresBody.items.map((c) => c.type)).toEqual(
        expect.arrayContaining(["xray", "haproxy"])
      );

      // 2. Navigate to Nodes & create Xray and HAProxy nodes
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Nodes" }).click();
      await expect(page.locator("#wg-nodes-tab-nodes")).toBeVisible();
      await expect(page.locator("#wg-nodes-tab-cores")).toBeVisible();

      await page.getByRole("button", { name: "Add Node" }).click();
      await page.locator("#wg-node-name").fill("mc-xray-1");
      await page.locator("#wg-node-agent").fill(peerXray.addr);
      await page.locator("#wg-node-domain").fill("mc-xray.example.com");
      await page.locator("#wg-node-wgip").fill("10.250.0.21");
      await page.locator("#wg-node-ipv4").fill("198.51.100.21");
      await page.locator("#wg-node-ipv6").fill("2001:db8::21");
      await page.locator("#wg-node-sni").fill("mc-xray.example.com");
      await page.getByRole("button", { name: "Generate Keys" }).click();
      await expect(page.getByText(/New REALITY keys generated/)).toBeVisible();
      await page.getByRole("button", { name: "Save" }).click();
      await expect(page.getByText('Node "mc-xray-1" created.')).toBeVisible();

      await page.getByRole("button", { name: "Add Node" }).click();
      await page.locator("#wg-node-name").fill("mc-ha-1");
      await page.locator("#wg-node-core-type").click();
      await page.locator('.wg-select-option[data-value="haproxy"]').click();
      await expect(page.locator('[data-testid="wg-node-modal-haproxy-hint"]')).toBeVisible();
      await expect(page.locator("#wg-node-sni")).toBeHidden();
      await page.locator("#wg-node-agent").fill(peerHa.addr);
      await page.locator("#wg-node-domain").fill("mc-ha.example.com");
      await page.locator("#wg-node-wgip").fill("10.250.0.22");
      await page.locator("#wg-node-ipv4").fill("198.51.100.22");
      await page.locator("#wg-node-ipv6").fill("2001:db8::22");
      await page.getByRole("button", { name: "Save" }).click();
      await expect(page.getByText('Node "mc-ha-1" created.')).toBeVisible();

      const xrayRow = page.locator("tbody tr.wg-node-row", { hasText: "mc-xray-1" });
      const haRow = page.locator("tbody tr.wg-node-row", { hasText: "mc-ha-1" });
      await expect(xrayRow).toContainText("Xray · xhttp");
      await expect(haRow).toContainText("HAProxy · L4");

      const nodesListResp = await page.request.get(`${waygate.adminBaseUrl}/api/v1/nodes`);
      const nodesList = (await nodesListResp.json()) as {
        items: Array<{ id: number; name: string }>;
      };
      const xrayNodeId = nodesList.items.find((n) => n.name === "mc-xray-1")?.id;
      const haNodeId = nodesList.items.find((n) => n.name === "mc-ha-1")?.id;
      expect(xrayNodeId).toBeDefined();
      expect(haNodeId).toBeDefined();

      // 3. Cores & Templates tab + Quick Jump into Core / Proxy Config tab
      await page.locator("#wg-nodes-tab-cores").click();
      await expect(page.locator('[data-testid="wg-cores-templates-section"]')).toBeVisible();
      await expect(page.locator('[data-core-card="xray"]')).toContainText("mc-xray-1");
      await expect(page.locator('[data-core-card="haproxy"]')).toContainText("mc-ha-1");

      await page.locator(`#wg-cores-jump-node-${xrayNodeId}`).click();
      const drawer = page.locator('[role="dialog"]');
      await expect(drawer).toBeVisible();
      await expect(page.locator("#wg-node-detail-tab-core")).toHaveAttribute(
        "aria-selected",
        "true"
      );

      // 4. Switch tabs in Node Detail (Overview / Node Settings / Core / Proxy Config)
      await page.locator("#wg-node-detail-tab-overview").click();
      await expect(page.locator("#wg-node-detail-tab-overview")).toHaveAttribute(
        "aria-selected",
        "true"
      );
      await expect(drawer).toContainText("Host Telemetry");

      await page.locator("#wg-node-detail-tab-settings").click();
      await expect(page.locator('[data-testid="wg-node-detail-settings-tab"]')).toBeVisible();
      await expect(page.locator("#wg-detail-set-core-type")).toBeVisible();

      await page.locator("#wg-node-detail-tab-core").click();
      await expect(page.locator("#wg-core-fingerprint")).toBeVisible();

      // 5. Core Form Chrome DPI warning + JSON/Template edit + Validate + Diff + Save & Apply + Reset
      await page.locator("#wg-core-fingerprint").click();
      await page.locator('.wg-select-option[data-value="chrome"]').click();
      await expect(page.locator("#wg-core-chrome-warning")).toBeVisible();
      await page.locator("#wg-core-fingerprint").click();
      await page.locator('.wg-select-option[data-value="firefox"]').click();
      await expect(page.locator("#wg-core-chrome-warning")).toBeHidden();

      await page.locator("#wg-core-xhttp-path").fill("/edge-xhttp");
      await page.locator("#wg-core-validate-btn").click();
      await expect(page.locator("#wg-core-validation-banner")).toBeVisible();

      await page.locator("#wg-core-diff-btn").click();
      await expect(drawer.locator(".wg-core-diff")).toBeVisible();

      // Switch to JSON / Template editor, test JSON format + Template load/edit, then return to Form
      await page.locator("#wg-core-preview-editor").click();
      await expect(page.locator("#wg-core-json-textarea")).toBeVisible();
      await page.locator("#wg-core-format-json").click();
      // Switch back to Form & Save & Apply in Managed mode
      await page.locator("#wg-core-subtab-form").click();
      const putRequestsBefore = peerXray.requests.filter(
        (r) => r.method === "PUT" && r.path === "/agent/v1/core/config"
      ).length;
      await page.locator("#wg-core-save-apply-btn").click();
      await expect
        .poll(
          () =>
            peerXray.requests.filter(
              (r) => r.method === "PUT" && r.path === "/agent/v1/core/config"
            ).length
        )
        .toBeGreaterThan(putRequestsBefore);

      await expect(page.locator("#wg-core-xhttp-path")).toHaveValue("/edge-xhttp");

      // Switch to Template mode, load & edit template, Save & Apply, then Reset back to Managed
      await page.locator("#wg-core-subtab-editor").click();
      await page.locator("#wg-core-mode-template").click();
      if (await page.locator("#wg-core-load-rendered").isVisible()) {
        await page.locator("#wg-core-load-rendered").click();
      }
      const tplText = await page.locator("#wg-core-json-textarea").inputValue();
      expect(tplText.length).toBeGreaterThan(10);
      await page.locator("#wg-core-json-textarea").fill(`${tplText} `);
      await page.locator("#wg-core-save-apply-btn").click();
      await expect(page.locator("#wg-core-mode-template")).toHaveClass(/is-active/);

      await page.locator("#wg-core-reset-btn").click();
      const resetDialog = page.getByRole("dialog", { name: "Reset to Auto-Generation" });
      await expect(resetDialog).toBeVisible();
      await resetDialog.getByRole("button", { name: "Reset & Apply" }).click();
      await expect(
        page.getByText("Node configuration reset to managed auto-generation.")
      ).toBeVisible();
      await expect(page.locator("#wg-core-mode-managed")).toHaveClass(/is-active/);

      await page.locator("button[aria-label='Close']").first().click();
      await expect(drawer).toBeHidden();

      // 6. Settings: Global Core Defaults (with Chrome warning) + Client Subscription Templates
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Settings" }).click();
      await page.getByRole("tab", { name: "General" }).click();
      await expect(page.locator("#wg-core-def-fingerprint")).toBeVisible();
      await page.locator("#wg-core-def-fingerprint").click();
      await page.locator('.wg-select-option[data-value="chrome"]').click();
      await expect(page.locator("#wg-core-def-chrome-warn")).toBeVisible();
      await page.locator("#wg-core-def-fingerprint").click();
      await page.locator('.wg-select-option[data-value="firefox"]').click();
      await page.locator("#wg-core-def-xhttp-path").fill("/v2-xhttp");
      await page.locator("#wg-core-defaults-save").click();
      await expect(page.getByText("Global core defaults saved.")).toBeVisible();

      await page.getByRole("tab", { name: "Subscription Page" }).click();
      await page.locator("#wg-tpl-clash").fill("mixed-port: 7890\n");
      await page.locator("#wg-sub-templates-save").click();
      await expect(page.getByText("Client subscription templates saved.")).toBeVisible();
      await page.locator("#wg-sub-templates-clear").click();
      await page.locator("#wg-sub-templates-save").click();
      await expect(page.getByText("Client subscription templates saved.")).toBeVisible();

      // 7. ChainPuzzleBuilder: reject HAProxy-only & HAProxy-last, build valid HAProxy L4 -> Xray with IPv6 recommended notice
      await page.locator("aside.wg-sidebar").getByRole("button", { name: "Chains" }).click();
      await page.locator("#wg-chain-add-btn").click();
      await page.locator("#wg-chain-name").fill("ha-invalid");

      // Placing Xray first then attempting to append HAProxy must be blocked as non-entry / last hop
      await page.locator(`#wg-chain-palette-node-${xrayNodeId}`).click();
      await page.locator(`#wg-chain-palette-node-${haNodeId}`).click();
      await expect(page.getByText(/HAProxy L4/i).first()).toBeVisible();

      // Reset hop list to [HAProxy] alone and verify submission is blocked (Save & Sync disabled + alert shown)
      await page.locator("#wg-chain-builder-back").click();
      await page.locator("#wg-chain-add-btn").click();
      await page.locator("#wg-chain-name").fill("ha-only-invalid");
      await page.locator(`#wg-chain-palette-node-${haNodeId}`).click();
      await expect(page.locator("#wg-chain-builder-save")).toBeDisabled();
      await expect(page.locator('[role="alert"]').first()).toContainText(
        /HAProxy L4|terminate/i
      );

      // Build valid HAProxy L4 -> Xray chain and verify IPv6 recommended notice
      await page.locator("#wg-chain-name").fill("ha-to-xray");
      await page.locator(`#wg-chain-palette-node-${xrayNodeId}`).click();
      await expect(page.locator('[data-l4-passthrough-notice="true"]')).toBeVisible();
      await expect(page.locator('[data-recommended-transit="ipv6"]')).toBeVisible();
      await page.locator("#wg-chain-builder-save").click();
      await expect(page.getByText('Chain "ha-to-xray" created.')).toBeVisible();
    } finally {
      if (!page.isClosed()) {
        await page.goto("about:blank");
      }
      await peerXray.stop();
      await peerHa.stop();
      await waygate.stop();
    }
  });
});
