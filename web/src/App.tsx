import {
  lazy,
  Suspense,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode
} from "react";
import { defaultApiClient, type WaygateApiClient } from "./api/client";
import type {
  AdminDTO,
  HealthResponse,
  SSEAlertTransitionEvent,
  SSEMetricTickEvent,
  SSEStreamStatus
} from "./api/types";
import { LoginScreen } from "./components/AuthViews";
import {
  ActivityIcon,
  AlertIcon,
  ClipboardListIcon,
  DashboardIcon,
  GlobeIcon,
  LinkIcon,
  LogOutIcon,
  MenuIcon,
  MoonIcon,
  NetworkIcon,
  SearchIcon,
  ServerIcon,
  SettingsIcon,
  ShieldIcon,
  SunIcon,
  UsersIcon
} from "./components/Icons";
import { LiveStatusPill } from "./components/LiveStatusPill";
import { QuickJumpModal, type QuickJumpEntry } from "./components/QuickJumpModal";
import { ToastProvider } from "./components/ToastProvider";
import { useToast } from "./components/toastContext";
import { EventStreamContext } from "./hooks/eventStreamContext";
import { useEventStream } from "./hooks/useEventStream";
import { useSyncWarningToast } from "./hooks/useSyncWarningToast";
import { I18nProvider, LangSwitcher, useI18n, type I18nKey, type Lang } from "./i18n";
import {
  buildAlertTransitionKey,
  resolveAlertToastPayload,
  shouldEmitAlertToast
} from "./pages/alertsHelpers";
import type { SettingsTab } from "./pages/SettingsPage";
import {
  isChainsSubHash,
  parseRouteHash,
  writeRouteHash,
  type NavTab
} from "./appRouteHelpers";
import {
  applySidebarCollapsed,
  applyTheme,
  detectInitialTheme,
  detectSidebarCollapsed,
  type ThemeMode
} from "./utils/format";

export type { NavTab };

const AlertsPage = lazy(() =>
  import("./pages/AlertsPage").then((m) => ({ default: m.AlertsPage }))
);
const AuditLogPage = lazy(() =>
  import("./pages/AuditLogPage").then((m) => ({ default: m.AuditLogPage }))
);
const ChainsPage = lazy(() =>
  import("./pages/ChainsPage").then((m) => ({ default: m.ChainsPage }))
);
const DashboardPage = lazy(() =>
  import("./pages/DashboardPage").then((m) => ({ default: m.DashboardPage }))
);
const GatewaysPage = lazy(() =>
  import("./pages/GatewaysPage").then((m) => ({ default: m.GatewaysPage }))
);
const IpProvidersPage = lazy(() =>
  import("./pages/IpProvidersPage").then((m) => ({ default: m.IpProvidersPage }))
);
const MonitoringPage = lazy(() =>
  import("./pages/MonitoringPage").then((m) => ({ default: m.MonitoringPage }))
);
const NodesPage = lazy(() =>
  import("./pages/NodesPage").then((m) => ({ default: m.NodesPage }))
);
const SettingsPage = lazy(() =>
  import("./pages/SettingsPage").then((m) => ({ default: m.SettingsPage }))
);
const UsersPage = lazy(() =>
  import("./pages/UsersPage").then((m) => ({ default: m.UsersPage }))
);

export interface AppProps {
  api?: WaygateApiClient;
  initialAdmin?: AdminDTO | null;
  initialAuthChecked?: boolean;
  initialTab?: NavTab;
  initialSettingsTab?: SettingsTab;
  initialTheme?: ThemeMode;
  initialLang?: Lang;
  initialSidebarCollapsed?: boolean;
  initialAlertsCount?: number;
}

interface NavItemDef {
  id: NavTab;
  labelKey: I18nKey;
  icon: ReactNode;
  keywords: readonly string[];
}

interface NavGroup {
  id: "overview" | "infrastructure" | "access" | "system";
  labelEn: string;
  labelRu: string;
  items: NavItemDef[];
}

const NAV_GROUPS: NavGroup[] = [
  {
    id: "overview",
    labelEn: "Overview",
    labelRu: "Сводка",
    items: [
      {
        id: "dashboard",
        labelKey: "nav.dashboard",
        icon: <DashboardIcon size={16} />,
        keywords: ["home", "summary", "kpi", "обзор", "дашборд"]
      },
      {
        id: "monitoring",
        labelKey: "nav.monitoring",
        icon: <ActivityIcon size={16} />,
        keywords: ["telemetry", "metrics", "cpu", "ram", "traffic", "метрики"]
      },
      {
        id: "alerts",
        labelKey: "nav.alerts",
        icon: <AlertIcon size={16} />,
        keywords: ["incidents", "mutes", "rules", "webhook", "инциденты"]
      }
    ]
  },
  {
    id: "infrastructure",
    labelEn: "Infrastructure",
    labelRu: "Инфраструктура",
    items: [
      {
        id: "nodes",
        labelKey: "nav.nodes",
        icon: <ServerIcon size={16} />,
        keywords: ["servers", "hosts", "xray", "reality", "узлы", "серверы"]
      },
      {
        id: "gateways",
        labelKey: "nav.gateways",
        icon: <LinkIcon size={16} />,
        keywords: ["egress", "upstream", "socks", "proxy", "шлюзы"]
      },
      {
        id: "chains",
        labelKey: "nav.chains",
        icon: <NetworkIcon size={16} />,
        keywords: ["routes", "hops", "multi-hop", "builder", "цепочки", "маршруты"]
      },
      {
        id: "ip",
        labelKey: "nav.ip",
        icon: <GlobeIcon size={16} />,
        keywords: ["dns", "rotation", "providers", "hetzner", "cloudflare", "ротация"]
      }
    ]
  },
  {
    id: "access",
    labelEn: "Access",
    labelRu: "Доступ",
    items: [
      {
        id: "users",
        labelKey: "nav.users",
        icon: <UsersIcon size={16} />,
        keywords: ["subscriptions", "clients", "vless", "qr", "подписки", "пользователи"]
      }
    ]
  },
  {
    id: "system",
    labelEn: "System",
    labelRu: "Система",
    items: [
      {
        id: "audit",
        labelKey: "nav.audit",
        icon: <ClipboardListIcon size={16} />,
        keywords: ["log", "history", "events", "журнал", "аудит"]
      },
      {
        id: "settings",
        labelKey: "nav.settings",
        icon: <SettingsIcon size={16} />,
        keywords: ["security", "2fa", "totp", "telegram", "backup", "admins", "настройки"]
      }
    ]
  }
];

function resolveNavGroupLabel(tab: NavTab, lang: Lang): string {
  const group = NAV_GROUPS.find((g) => g.items.some((item) => item.id === tab));
  if (!group) {
    return lang === "ru" ? "Сводка" : "Overview";
  }
  return lang === "ru" ? group.labelRu : group.labelEn;
}

const PAGE_TITLE_KEYS: Record<NavTab, I18nKey> = {
  dashboard: "pageTitles.dashboard",
  monitoring: "pageTitles.monitoring",
  alerts: "pageTitles.alerts",
  users: "pageTitles.users",
  nodes: "pageTitles.nodes",
  gateways: "pageTitles.gateways",
  chains: "pageTitles.chains",
  ip: "pageTitles.ip",
  audit: "pageTitles.audit",
  settings: "pageTitles.settings"
};

function SessionBootScreen() {
  const { t } = useI18n();
  return (
    <div
      className="wg-boot-shell"
      role="status"
      aria-live="polite"
      aria-label={t("common.loading")}
    >
      <div className="wg-boot-mark">
        <ShieldIcon size={24} />
      </div>
      <div className="wg-boot-bar" aria-hidden="true">
        <div className="wg-boot-bar-fill" />
      </div>
    </div>
  );
}

function AppSidebar({
  admin,
  health,
  activeTab,
  activeAlertsCount,
  drawerOpen,
  collapsed,
  theme,
  onSelectTab,
  onToggleTheme,
  onOpenAccountSecurity,
  onLogout
}: {
  admin: AdminDTO;
  health: HealthResponse | null;
  activeTab: NavTab;
  activeAlertsCount: number;
  drawerOpen: boolean;
  collapsed: boolean;
  theme: ThemeMode;
  onSelectTab: (tab: NavTab) => void;
  onToggleTheme: () => void;
  onOpenAccountSecurity: () => void;
  onLogout: () => void;
}) {
  const { lang, setLang, t } = useI18n();
  const avatarInitial = (admin.username.trim().slice(0, 1) || "A").toUpperCase();
  const themeLabel = theme === "dark" ? t("common.themeLight") : t("common.themeDark");

  return (
    <aside
      className={`wg-sidebar ${drawerOpen ? "is-open" : ""} ${collapsed ? "is-collapsed" : ""}`}
      aria-label={t("nav.mainNavigation")}
    >
      <div className="wg-brand">
        <span className="wg-brand-mark">
          <ShieldIcon size={18} />
        </span>
        <div className="wg-brand-copy">
          <div className="wg-brand-title">{t("common.brandName")}</div>
          <div className="wg-brand-sub">
            {health ? `v${health.version}` : t("common.brandSubtitle")}
          </div>
        </div>
      </div>

      <nav className="wg-nav" aria-label={t("nav.sectionsLabel")}>
        {NAV_GROUPS.map((group, groupIndex) => (
          <div
            key={group.id}
            className={groupIndex > 0 ? "wg-nav-group" : "wg-nav-group-first"}
          >
            <div className="wg-nav-group-heading">
              {lang === "ru" ? group.labelRu : group.labelEn}
            </div>
            {group.items.map((item) => {
              const label = t(item.labelKey);
              return (
                <button
                  key={item.id}
                  type="button"
                  className={`wg-nav-btn ${activeTab === item.id ? "is-active" : ""}`}
                  aria-current={activeTab === item.id ? "page" : undefined}
                  aria-label={label}
                  title={collapsed ? label : undefined}
                  onClick={() => onSelectTab(item.id)}
                >
                  <span className="wg-nav-icon">{item.icon}</span>
                  <span className="wg-nav-label">{label}</span>
                  {item.id === "alerts" && activeAlertsCount > 0 ? (
                    <span className="wg-nav-pill">{activeAlertsCount}</span>
                  ) : null}
                </button>
              );
            })}
          </div>
        ))}
      </nav>

      <div className="wg-sidebar-footer">
        <button
          type="button"
          className="wg-sidebar-account-card"
          title={t("nav.accountButtonTitle")}
          onClick={onOpenAccountSecurity}
        >
          <span className="wg-admin-avatar" aria-hidden="true">
            {avatarInitial}
          </span>
          <span className="wg-admin-meta">
            <span className="wg-admin-name">{admin.username}</span>
            <span
              className={`wg-badge ${admin.totp_enabled ? "wg-badge-ok" : "wg-badge-warn"}`}
            >
              {admin.totp_enabled ? t("nav.twoFaOn") : t("nav.twoFaOff")}
            </span>
          </span>
        </button>

        <div className="wg-sidebar-utils">
          <div className="wg-sidebar-lang-wrap">
            <LangSwitcher lang={lang} onChange={setLang} />
          </div>
          <div className="wg-sidebar-util-group">
            <button
              type="button"
              className="wg-btn wg-btn-icon wg-sidebar-util-btn wg-theme-toggle"
              onClick={onToggleTheme}
              aria-label={
                theme === "dark" ? t("common.switchToLight") : t("common.switchToDark")
              }
              title={themeLabel}
            >
              {theme === "dark" ? <SunIcon size={15} /> : <MoonIcon size={15} />}
              <span className="wg-sr-only">{themeLabel}</span>
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-icon wg-sidebar-util-btn wg-logout-btn"
              aria-label={t("nav.logout")}
              title={t("nav.logout")}
              onClick={onLogout}
            >
              <LogOutIcon size={15} />
            </button>
          </div>
        </div>
      </div>
    </aside>
  );
}

function AppTopbar({
  activeTab,
  liveEnabled,
  liveStatus,
  liveLastUpdatedAt,
  onToggleMenu,
  onOpenQuickJump,
  onToggleLive
}: {
  activeTab: NavTab;
  liveEnabled: boolean;
  liveStatus: SSEStreamStatus;
  liveLastUpdatedAt: number | null;
  onToggleMenu: () => void;
  onOpenQuickJump: () => void;
  onToggleLive: () => void;
}) {
  const { lang, t } = useI18n();
  const sectionLabel = resolveNavGroupLabel(activeTab, lang);
  const quickJumpAria = lang === "ru" ? "Быстрый переход" : "Quick jump";
  const quickJumpLabel = lang === "ru" ? "Перейти…" : "Quick jump…";

  return (
    <header className="wg-topbar">
      <div className="wg-topbar-left">
        <button
          type="button"
          className="wg-btn wg-btn-icon wg-btn-ghost wg-menu-toggle"
          aria-label={t("nav.toggleSidebar")}
          title={t("nav.toggleSidebar")}
          onClick={onToggleMenu}
        >
          <MenuIcon size={17} />
        </button>
        <div className="wg-topbar-breadcrumb">
          <span className="wg-topbar-section">{sectionLabel}</span>
          <span className="wg-topbar-sep" aria-hidden="true">
            /
          </span>
          <h1 className="wg-topbar-title">{t(PAGE_TITLE_KEYS[activeTab])}</h1>
        </div>
      </div>

      <div className="wg-topbar-actions">
        <button
          type="button"
          className="wg-topbar-cmdk-btn"
          aria-label={quickJumpAria}
          title={`${quickJumpAria} (⌘K / Ctrl+K)`}
          onClick={onOpenQuickJump}
        >
          <SearchIcon size={13} />
          <span className="wg-topbar-cmdk-label">{quickJumpLabel}</span>
          <kbd className="wg-kbd">⌘K</kbd>
        </button>
        <LiveStatusPill
          liveEnabled={liveEnabled}
          status={liveStatus}
          lastUpdatedAt={liveLastUpdatedAt}
          onToggleLive={onToggleLive}
        />
      </div>
    </header>
  );
}

function useAppSession(
  api: WaygateApiClient,
  initialAdmin: AdminDTO | null,
  initialAuthChecked: boolean | undefined,
  onUnauthorized: () => void
) {
  const { t } = useI18n();
  const [admin, setAdmin] = useState<AdminDTO | null>(initialAdmin);
  const [authChecked, setAuthChecked] = useState<boolean>(
    () => initialAuthChecked ?? (initialAdmin !== null || typeof window === "undefined")
  );
  const [authNotice, setAuthNotice] = useState<string | null>(null);
  const [health, setHealth] = useState<HealthResponse | null>(null);

  useEffect(() => {
    api.setUnauthorizedHandler(() => {
      setAdmin(null);
      setAuthChecked(true);
      onUnauthorized();
      setAuthNotice(t("auth.sessionExpired"));
    });
    return () => api.setUnauthorizedHandler(undefined);
  }, [api, onUnauthorized, t]);

  useEffect(() => {
    let cancelled = false;
    if (initialAdmin !== null) {
      return;
    }

    async function bootstrap() {
      try {
        const [meRes, healthRes] = await Promise.allSettled([api.me(), api.health()]);
        if (cancelled) {
          return;
        }
        if (healthRes.status === "fulfilled") {
          setHealth(healthRes.value);
        }
        if (meRes.status === "fulfilled") {
          setAdmin(meRes.value.admin);
          setAuthNotice(null);
        } else {
          setAdmin(null);
        }
      } finally {
        if (!cancelled) {
          setAuthChecked(true);
        }
      }
    }

    void bootstrap();
    return () => {
      cancelled = true;
    };
  }, [api, initialAdmin]);

  return { admin, setAdmin, authChecked, setAuthChecked, authNotice, setAuthNotice, health };
}

function PageLoadingFallback() {
  const { t } = useI18n();
  return (
    <section
      className="wg-card"
      role="status"
      aria-live="polite"
      aria-label={t("common.loading")}
    >
      <div className="wg-empty">{t("common.loading")}</div>
    </section>
  );
}

function AppMainContent({
  api,
  admin,
  health,
  activeTab,
  settingsTab,
  onSelectTab,
  onOpenSettings,
  onSetAlertsCount,
  onAdminUpdated
}: {
  api: WaygateApiClient;
  admin: AdminDTO;
  health: HealthResponse | null;
  activeTab: NavTab;
  settingsTab: SettingsTab;
  onSelectTab: (tab: NavTab) => void;
  onOpenSettings: (tab: SettingsTab) => void;
  onSetAlertsCount: (count: number) => void;
  onAdminUpdated: (admin: AdminDTO) => void;
}) {
  return (
    <main className="wg-content">
      <Suspense fallback={<PageLoadingFallback />}>
        {activeTab === "dashboard" ? (
          <DashboardPage
            api={api}
            onAlertCountChange={onSetAlertsCount}
            onNavigate={{
              toMonitoring: () => onSelectTab("monitoring"),
              toAlerts: () => onSelectTab("alerts"),
              toUsers: () => onSelectTab("users"),
              toChains: () => onSelectTab("chains"),
              toNodes: () => onSelectTab("nodes"),
              toGateways: () => onSelectTab("gateways"),
              toIp: () => onSelectTab("ip"),
              toAudit: () => onSelectTab("audit"),
              toSettingsGeneral: () => onOpenSettings("general")
            }}
          />
        ) : null}
        {activeTab === "monitoring" ? (
          <MonitoringPage api={api} onAlertCountChange={onSetAlertsCount} />
        ) : null}
        {activeTab === "alerts" ? (
          <AlertsPage api={api} onAlertCountChange={onSetAlertsCount} />
        ) : null}
        {activeTab === "users" ? <UsersPage api={api} /> : null}
        {activeTab === "nodes" ? <NodesPage api={api} /> : null}
        {activeTab === "gateways" ? <GatewaysPage api={api} /> : null}
        {activeTab === "chains" ? <ChainsPage api={api} /> : null}
        {activeTab === "ip" ? <IpProvidersPage api={api} /> : null}
        {activeTab === "audit" ? <AuditLogPage api={api} /> : null}
        {activeTab === "settings" ? (
          <SettingsPage
            api={api}
            admin={admin}
            health={health}
            activeSubTab={settingsTab}
            onSubTabChange={onOpenSettings}
            onAdminUpdated={onAdminUpdated}
          />
        ) : null}
      </Suspense>
    </main>
  );
}

function useHashRouteSync(
  isAuthenticated: boolean,
  activeTab: NavTab,
  settingsTab: SettingsTab,
  onSelectTab: (tab: NavTab) => void,
  onSelectSettingsTab: (tab: SettingsTab) => void
) {
  useEffect(() => {
    if (!isAuthenticated) {
      return;
    }
    writeRouteHash(activeTab, settingsTab);
  }, [isAuthenticated, activeTab, settingsTab]);

  useEffect(() => {
    if (typeof window === "undefined") {
      return;
    }
    const onHashChange = () => {
      const parsed = parseRouteHash();
      if (parsed.tab) {
        onSelectTab(parsed.tab);
      }
      if (parsed.settingsTab) {
        onSelectSettingsTab(parsed.settingsTab);
      }
    };
    window.addEventListener("hashchange", onHashChange);
    return () => window.removeEventListener("hashchange", onHashChange);
  }, [onSelectTab, onSelectSettingsTab]);
}

function useAlertsCountBootstrap(
  api: WaygateApiClient,
  isAuthenticated: boolean,
  initialAlertsCount: number | undefined,
  onSetAlertsCount: (count: number) => void
) {
  useEffect(() => {
    if (!isAuthenticated) {
      onSetAlertsCount(0);
      return;
    }
    if (initialAlertsCount !== undefined) {
      return;
    }
    let cancelled = false;
    void api
      .getMetricsSummary()
      .then((res) => {
        if (!cancelled && typeof res?.active_alerts_count === "number") {
          onSetAlertsCount(res.active_alerts_count);
        }
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [api, initialAlertsCount, isAuthenticated, onSetAlertsCount]);
}

function useEscapeDrawerClose(drawerOpen: boolean, onClose: () => void) {
  useEffect(() => {
    if (!drawerOpen || typeof window === "undefined") {
      return;
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        onClose();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [drawerOpen, onClose]);
}

function useAppEventStream(
  api: WaygateApiClient,
  isAuthenticated: boolean,
  streamSuppressed: boolean,
  activeTab: NavTab,
  onSetAlertsCount: (count: number) => void
) {
  const { t } = useI18n();
  const toast = useToast();
  const seenTransitionsRef = useRef<Map<string, number>>(new Map());

  const handleMetricTick = useCallback(
    (ev: SSEMetricTickEvent) => {
      onSetAlertsCount(ev.active_alerts_count);
    },
    [onSetAlertsCount]
  );

  const handleAlertTransition = useCallback(
    (ev: SSEAlertTransitionEvent) => {
      onSetAlertsCount(ev.active_alerts_count);
      const key = buildAlertTransitionKey(ev.event);
      if (!shouldEmitAlertToast(seenTransitionsRef.current, key)) {
        return;
      }
      const payload = resolveAlertToastPayload(ev.event, t);
      toast.show(payload.variant, payload.message, {
        id: payload.id,
        durationMs: payload.durationMs
      });
    },
    [onSetAlertsCount, t, toast]
  );

  const eventStream = useEventStream({
    url: api.getEventStreamUrl(),
    enabled: isAuthenticated && !streamSuppressed,
    onMetricTick: handleMetricTick,
    onAlertTransition: handleAlertTransition
  });

  const { setManualPaused } = eventStream;
  useEffect(() => {
    setManualPaused(false);
  }, [activeTab, setManualPaused]);

  return eventStream;
}

function useCommandKShortcut(enabled: boolean, onToggle: () => void) {
  useEffect(() => {
    if (!enabled || typeof window === "undefined") {
      return;
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (
        (event.metaKey || event.ctrlKey) &&
        !event.altKey &&
        event.key.toLowerCase() === "k"
      ) {
        event.preventDefault();
        onToggle();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [enabled, onToggle]);
}

function AppAuthenticatedLayout({
  api,
  admin,
  health,
  activeTab,
  settingsTab,
  activeAlertsCount,
  drawerOpen,
  sidebarCollapsed,
  quickJumpOpen,
  theme,
  liveEnabled,
  liveStatus,
  liveLastUpdatedAt,
  onCloseDrawer,
  onToggleMenu,
  onToggleTheme,
  onOpenQuickJump,
  onCloseQuickJump,
  onToggleLive,
  onSelectTab,
  onOpenSettings,
  onSetAlertsCount,
  onAdminUpdated,
  onLogout
}: {
  api: WaygateApiClient;
  admin: AdminDTO;
  health: HealthResponse | null;
  activeTab: NavTab;
  settingsTab: SettingsTab;
  activeAlertsCount: number;
  drawerOpen: boolean;
  sidebarCollapsed: boolean;
  quickJumpOpen: boolean;
  theme: ThemeMode;
  liveEnabled: boolean;
  liveStatus: SSEStreamStatus;
  liveLastUpdatedAt: number | null;
  onCloseDrawer: () => void;
  onToggleMenu: () => void;
  onToggleTheme: () => void;
  onOpenQuickJump: () => void;
  onCloseQuickJump: () => void;
  onToggleLive: () => void;
  onSelectTab: (tab: NavTab) => void;
  onOpenSettings: (tab: SettingsTab) => void;
  onSetAlertsCount: (count: number) => void;
  onAdminUpdated: (admin: AdminDTO) => void;
  onLogout: () => void;
}) {
  const { lang, t } = useI18n();
  const quickJumpItems = useMemo<QuickJumpEntry[]>(
    () =>
      NAV_GROUPS.flatMap((group) =>
        group.items.map((item) => ({
          id: item.id,
          groupId: group.id,
          groupLabel: lang === "ru" ? group.labelRu : group.labelEn,
          label: t(item.labelKey),
          icon: item.icon,
          keywords: item.keywords,
          badgeCount: item.id === "alerts" ? activeAlertsCount : undefined
        }))
      ),
    [activeAlertsCount, lang, t]
  );

  return (
    <div className={`wg-layout ${sidebarCollapsed ? "is-collapsed" : ""}`}>
      <div
        className={`wg-drawer-backdrop ${drawerOpen ? "is-open" : ""}`}
        onClick={onCloseDrawer}
      />

      <AppSidebar
        admin={admin}
        health={health}
        activeTab={activeTab}
        activeAlertsCount={activeAlertsCount}
        drawerOpen={drawerOpen}
        collapsed={sidebarCollapsed}
        theme={theme}
        onSelectTab={onSelectTab}
        onToggleTheme={onToggleTheme}
        onOpenAccountSecurity={() => onOpenSettings("security")}
        onLogout={onLogout}
      />

      <div className="wg-main">
        <AppTopbar
          activeTab={activeTab}
          liveEnabled={liveEnabled}
          liveStatus={liveStatus}
          liveLastUpdatedAt={liveLastUpdatedAt}
          onToggleMenu={onToggleMenu}
          onOpenQuickJump={onOpenQuickJump}
          onToggleLive={onToggleLive}
        />

        <AppMainContent
          api={api}
          admin={admin}
          health={health}
          activeTab={activeTab}
          settingsTab={settingsTab}
          onSelectTab={onSelectTab}
          onOpenSettings={onOpenSettings}
          onSetAlertsCount={onSetAlertsCount}
          onAdminUpdated={onAdminUpdated}
        />
      </div>

      <QuickJumpModal
        open={quickJumpOpen}
        activeTab={activeTab}
        items={quickJumpItems}
        onSelect={onSelectTab}
        onClose={onCloseQuickJump}
      />
    </div>
  );
}

function useShellChromeState(
  initialTheme: ThemeMode | undefined,
  initialSidebarCollapsed: boolean | undefined,
  isAuthenticated: boolean
) {
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [quickJumpOpen, setQuickJumpOpen] = useState(false);
  const [sidebarCollapsed, setSidebarCollapsed] = useState<boolean>(
    () => initialSidebarCollapsed ?? detectSidebarCollapsed()
  );
  const [theme, setTheme] = useState<ThemeMode>(() => initialTheme ?? detectInitialTheme());

  const closeOverlays = useCallback(() => {
    setDrawerOpen(false);
    setQuickJumpOpen(false);
  }, []);

  const toggleQuickJump = useCallback(() => setQuickJumpOpen((prev) => !prev), []);

  useEscapeDrawerClose(drawerOpen, closeOverlays);
  useCommandKShortcut(isAuthenticated, toggleQuickJump);

  useEffect(() => {
    applyTheme(theme);
  }, [theme]);

  const toggleTheme = useCallback(() => {
    setTheme((prev) => (prev === "dark" ? "light" : "dark"));
  }, []);

  const handleToggleMenu = useCallback(() => {
    const isCompactViewport =
      typeof window !== "undefined" &&
      typeof window.matchMedia === "function" &&
      window.matchMedia("(max-width: 860px)").matches;
    if (isCompactViewport) {
      setDrawerOpen((prev) => !prev);
      return;
    }
    setSidebarCollapsed((prev) => {
      const next = !prev;
      applySidebarCollapsed(next);
      return next;
    });
  }, []);

  return {
    drawerOpen,
    setDrawerOpen,
    quickJumpOpen,
    setQuickJumpOpen,
    sidebarCollapsed,
    theme,
    closeOverlays,
    toggleTheme,
    handleToggleMenu
  };
}

function AppShell({
  api = defaultApiClient,
  initialAdmin = null,
  initialAuthChecked,
  initialTab,
  initialSettingsTab,
  initialTheme,
  initialSidebarCollapsed,
  initialAlertsCount
}: AppProps) {
  const [activeTab, setActiveTab] = useState<NavTab>(
    () => initialTab ?? parseRouteHash().tab ?? "dashboard"
  );
  const [settingsTab, setSettingsTab] = useState<SettingsTab>(
    () => initialSettingsTab ?? parseRouteHash().settingsTab ?? "general"
  );
  const [activeAlertsCount, setActiveAlertsCount] = useState(() => initialAlertsCount ?? 0);
  const [streamSuppressed, setStreamSuppressed] = useState(false);

  const closeOverlaysRef = useRef<() => void>(() => undefined);
  const handleUnauthorized = useCallback(() => {
    closeOverlaysRef.current();
  }, []);
  const session = useAppSession(api, initialAdmin, initialAuthChecked, handleUnauthorized);
  const chrome = useShellChromeState(
    initialTheme,
    initialSidebarCollapsed,
    session.admin !== null
  );
  useEffect(() => {
    closeOverlaysRef.current = chrome.closeOverlays;
  }, [chrome.closeOverlays]);

  useSyncWarningToast(api);
  const eventStream = useAppEventStream(
    api,
    session.admin !== null,
    streamSuppressed,
    activeTab,
    setActiveAlertsCount
  );

  useAlertsCountBootstrap(
    api,
    session.admin !== null,
    initialAlertsCount,
    setActiveAlertsCount
  );

  useHashRouteSync(
    session.admin !== null,
    activeTab,
    settingsTab,
    setActiveTab,
    setSettingsTab
  );

  function handleSelectTab(tab: NavTab) {
    eventStream.setManualPaused(false);
    if (
      tab === "chains" &&
      activeTab === "chains" &&
      typeof window !== "undefined" &&
      isChainsSubHash(window.location?.hash)
    ) {
      window.location.hash = "#chains";
    }
    setActiveTab(tab);
    chrome.setDrawerOpen(false);
  }

  function openSettings(tab: SettingsTab) {
    eventStream.setManualPaused(false);
    setSettingsTab(tab);
    setActiveTab("settings");
    chrome.setDrawerOpen(false);
  }

  async function handleLogout() {
    eventStream.close();
    setStreamSuppressed(true);
    try {
      await api.logout();
    } catch {
      // Clear local session state even if network call fails.
    } finally {
      session.setAdmin(null);
      chrome.closeOverlays();
    }
  }

  if (!session.admin) {
    if (!session.authChecked) {
      return <SessionBootScreen />;
    }
    return (
      <LoginScreen
        api={api}
        theme={chrome.theme}
        onToggleTheme={chrome.toggleTheme}
        initialMessage={session.authNotice}
        onAuthenticated={(loggedInAdmin) => {
          setStreamSuppressed(false);
          session.setAdmin(loggedInAdmin);
          session.setAuthChecked(true);
          session.setAuthNotice(null);
        }}
      />
    );
  }

  return (
    <EventStreamContext.Provider value={eventStream}>
      <AppAuthenticatedLayout
        api={api}
        admin={session.admin}
        health={session.health}
        activeTab={activeTab}
        settingsTab={settingsTab}
        activeAlertsCount={activeAlertsCount}
        drawerOpen={chrome.drawerOpen}
        sidebarCollapsed={chrome.sidebarCollapsed}
        quickJumpOpen={chrome.quickJumpOpen}
        theme={chrome.theme}
        liveEnabled={eventStream.liveEnabled}
        liveStatus={eventStream.status}
        liveLastUpdatedAt={eventStream.lastEventAt}
        onCloseDrawer={() => chrome.setDrawerOpen(false)}
        onToggleMenu={chrome.handleToggleMenu}
        onToggleTheme={chrome.toggleTheme}
        onOpenQuickJump={() => chrome.setQuickJumpOpen(true)}
        onCloseQuickJump={() => chrome.setQuickJumpOpen(false)}
        onToggleLive={eventStream.toggleLive}
        onSelectTab={handleSelectTab}
        onOpenSettings={openSettings}
        onSetAlertsCount={setActiveAlertsCount}
        onAdminUpdated={(updated) => session.setAdmin(updated)}
        onLogout={() => void handleLogout()}
      />
    </EventStreamContext.Provider>
  );
}

export function App(props: AppProps) {
  return (
    <I18nProvider initialLang={props.initialLang}>
      <ToastProvider>
        <AppShell {...props} />
      </ToastProvider>
    </I18nProvider>
  );
}
