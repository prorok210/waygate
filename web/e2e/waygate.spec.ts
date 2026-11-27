import fs from "node:fs";
import path from "node:path";
import type { Page, TestInfo } from "@playwright/test";
import { expect, loginAsAdmin, startWaygatedInstance, test } from "./fixture";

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

    // Verify theme toggle inside authenticated shell
    const shellThemeBefore = await page.locator("html").getAttribute("data-theme");
    await page.locator(".wg-topbar-actions button").nth(2).click();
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
      "Users & Subscriptions",
      "Egress & Upstreams",
      "Nodes",
      "IP & Providers",
      "Settings"
    ];
    for (const label of desktopNavLabels) {
      await page.locator("aside.wg-sidebar").getByRole("button", { name: label }).click();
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
    await assertNoHorizontalOverflow(page, "mobile Dashboard");

    await saveNamedScreenshot(page, testInfo, "mobile-375.png");
  });

  test("3. Dashboard placeholder banner, General settings, Admins, Backup & Audit", async ({
    page,
    waygate
  }, testInfo) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    // Placeholder banner visible on Dashboard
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
    await expect(page.getByText('Administrator "operator" deleted.')).toBeVisible();
    await expect(page.locator("tbody tr")).toHaveCount(1);

    // Settings -> Backup & Audit: download SQLite backup + verify Audit Log
    await page.getByRole("tab", { name: "Backup & Audit" }).click();
    const downloadPromise = page.waitForEvent("download");
    await page.getByRole("button", { name: "Download Backup" }).click();
    const download = await downloadPromise;
    const backupPath = await download.path();
    expect(backupPath).not.toBeNull();
    if (backupPath) {
      const header = fs.readFileSync(backupPath).subarray(0, 16).toString("ascii");
      expect(header.startsWith("SQLite format 3")).toBe(true);
    }

    const auditRows = page.locator("table.wg-table tbody tr");
    await expect(auditRows.first()).toBeVisible();
    const auditText = await page.locator("table.wg-table").innerText();
    expect(auditText).toContain("admin");
  });

  test("4. Users & Subscriptions (1:N), dropdown actions & egress slot labels", async ({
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

    // Rename Slot 0 label to Direct Server IP in Egress & Upstreams
    await page
      .locator("aside.wg-sidebar")
      .getByRole("button", { name: "Egress & Upstreams" })
      .click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("Egress & Upstreams");
    const slot0Card = page.locator("article.wg-card").first();
    await slot0Card.getByRole("button", { name: "Rename" }).click();
    await slot0Card.getByLabel("Rename").fill("Direct Server IP");
    await slot0Card.getByRole("button", { name: "Save label" }).click();
    await expect(page.getByText("Profile label updated.")).toBeVisible();
    await expect(slot0Card).toContainText("Direct Server IP");

    // Users & Subscriptions: create alice + iphone, then add laptop
    await page
      .locator("aside.wg-sidebar")
      .getByRole("button", { name: "Users & Subscriptions" })
      .click();
    await page.getByRole("button", { name: "Create User" }).click();
    await page.locator("#wg-u-username").fill("alice");
    await page.locator("#wg-u-display").fill("Alice Johnson");
    await page.locator("#wg-user-init-sub-name").fill("iphone");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText('User "alice" created.')).toBeVisible();

    const aliceRow = page.locator("tbody tr").filter({ hasText: "@alice" }).first();
    await aliceRow.getByRole("button", { name: "Subscription", exact: true }).click();
    await page.locator("#wg-sub-name").fill("laptop");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText('Subscription "laptop" created.')).toBeVisible();

    await expect(aliceRow).toContainText("2 / 2 active");
    await expect(aliceRow).toContainText("0 B / ∞");

    // Expand alice's nested subscriptions
    await page.getByRole("button", { name: "Show devices (alice)" }).click();
    const nestedTable = page.locator("table.wg-table-nested");
    await expect(nestedTable).toBeVisible();
    await expect(nestedTable.locator("thead")).toContainText("Egress Route");
    await expect(nestedTable.locator("thead")).toContainText("Direct Exit");

    const iphoneRow = nestedTable.locator("tbody tr").filter({ hasText: "iphone" }).first();
    await expect(iphoneRow).toContainText("Direct Server IP");
    await saveNamedScreenshot(page, testInfo, "users-1n.png");

    // Switch to All Subscriptions view and verify separate Egress Route & Direct Exit columns
    await page.getByRole("button", { name: "All Subscriptions" }).click();
    const allSubsTable = page.locator("table.wg-table");
    await expect(allSubsTable.locator("thead th").nth(4)).toHaveText("Egress Route");
    await expect(allSubsTable.locator("thead th").nth(5)).toHaveText("Direct Exit");

    // Open dropdown menu on iphone and trigger +30d & Rotate token
    const iphoneAllRow = allSubsTable
      .locator("tbody tr")
      .filter({ hasText: "iphone" })
      .first();
    await iphoneAllRow.getByRole("button", { name: "More actions (iphone)" }).click();
    await page.getByRole("menuitem", { name: "+30 days" }).click();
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
    await page.getByRole("button", { name: "Show devices (alice)" }).click();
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

    // Visit live Remnawave subscription page in Chromium
    await page.goto(liveSubUrl);
    await expect(page.locator("h1")).toBeVisible();
    await expect(page.locator("body")).toContainText("alice");
    await expect(page.locator("body")).toContainText("iphone");
    await expect(page.getByRole("heading", { name: "Quick Setup" })).toBeVisible();
    await expect(page.locator(".os-panel:visible ol.steps li").first()).not.toContainText(
      /^1\.\s/
    );
    const formatHeights = await page
      .locator("section", { has: page.getByRole("heading", { name: "Download Formats" }) })
      .locator(".btn-grid a.btn")
      .evaluateAll((els) => els.map((el) => Math.round(el.getBoundingClientRect().height)));
    expect(formatHeights).toHaveLength(4);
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
    await page.getByLabel("Use Custom HTML Template Override").check();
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
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await loginAsAdmin(page, waygate);

    await page
      .locator("aside.wg-sidebar")
      .getByRole("button", { name: "IP & Providers" })
      .click();
    await expect(page.locator("h1.wg-topbar-title")).toHaveText("IP & Providers");

    const vmTab = page.getByRole("tab", { name: /VM \/ Cloud Providers/ });
    const dnsTab = page.getByRole("tab", { name: /DNS Providers/ });
    await expect(vmTab).toBeVisible();
    await expect(dnsTab).toBeVisible();
    await expect(vmTab).toHaveAttribute("aria-selected", "true");

    // Create manual VM provider
    await page.getByRole("button", { name: "Add VM / Cloud Provider" }).click();
    await page.locator("#wg-prov-name").fill("manual-vm-1");
    await page.locator("#wg-prov-kind").selectOption("manual");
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

    // Verify IP Rotation Wizard form renders cleanly
    await expect(page.getByRole("heading", { name: "IP Rotation Wizard" })).toBeVisible();
    await expect(page.locator("#wg-rot-node")).toBeVisible();
    await expect(page.locator("#wg-rot-prov")).toBeVisible();
    await expect(page.locator("#wg-rot-ipv4")).toBeVisible();
    await expect(page.locator("#wg-rot-ipv6")).toBeVisible();
    await expect(page.locator("#wg-rot-dns-prov")).toBeVisible();
    await expect(page.getByRole("button", { name: "Create Rotation Plan" })).toBeVisible();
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

      const vmTab = page.getByRole("tab", { name: /VM \/ Cloud Providers/ });
      const dnsTab = page.getByRole("tab", { name: /DNS Providers/ });

      await page.getByRole("button", { name: "Add VM / Cloud Provider" }).click();
      const kindSelect = page.locator("#wg-prov-kind");
      await expect(kindSelect.locator('option[value="hetzner"]')).toHaveText(/Hetzner Cloud/);
      await expect(kindSelect.locator('option[value="example-vm"]')).toHaveText(
        /Example Cloud VM Plugin.*Plugin/
      );

      await kindSelect.selectOption("example-vm");
      const modal = page.locator(".wg-modal");
      await expect(modal).toContainText("Example Cloud VM Plugin");
      await expect(modal.locator(".wg-badge", { hasText: "Plugin" })).toBeVisible();

      const apiTokenInput = page.locator("#wg-prov-key-api_token");
      const regionSelect = page.locator("#wg-prov-key-region");
      const endpointInput = page.locator("#wg-prov-key-endpoint");
      await expect(apiTokenInput).toHaveAttribute("type", "password");
      await expect(apiTokenInput).toHaveAttribute("required", "");
      await expect(regionSelect).toBeVisible();
      await expect(endpointInput).toBeVisible();

      await page.locator("#wg-prov-name").fill("example-vm-1");
      await apiTokenInput.fill("example-vm-token-001");
      await regionSelect.selectOption("eu-central");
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
      await page
        .locator("#wg-rot-prov")
        .selectOption({ label: "example-vm-1 (Example Cloud VM Plugin)" });
      await expect(page.locator("#wg-rot-alloc-v4")).toBeVisible();
      await expect(page.locator("#wg-rot-alloc-v6")).toBeVisible();
    } finally {
      await waygate.stop();
    }
  });
});
