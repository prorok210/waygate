import { useCallback, useEffect, useState, type ReactNode } from "react";
import { defaultApiClient, type WaygateApiClient } from "./api/client";
import type { AdminDTO, HealthResponse } from "./api/types";
import { LoginScreen, SecuritySettingsModal } from "./components/AuthViews";
import {
  ActivityIcon,
  GlobeIcon,
  LockIcon,
  LogOutIcon,
  MenuIcon,
  MoonIcon,
  RouteIcon,
  ServerIcon,
  ShieldIcon,
  SunIcon,
  UsersIcon
} from "./components/Icons";
import { DashboardPage } from "./pages/DashboardPage";
import { IpProvidersPage } from "./pages/IpProvidersPage";
import { NodesAuditPage } from "./pages/NodesAuditPage";
import { UpstreamsPage } from "./pages/UpstreamsPage";
import { UsersPage } from "./pages/UsersPage";
import { applyTheme, detectInitialTheme, type ThemeMode } from "./utils/format";

export type NavTab = "dashboard" | "users" | "upstreams" | "nodes" | "ip";

export interface AppProps {
  api?: WaygateApiClient;
  initialAdmin?: AdminDTO | null;
  initialTab?: NavTab;
  initialTheme?: ThemeMode;
}

const NAV_ITEMS: Array<{ id: NavTab; label: string; icon: ReactNode }> = [
  { id: "dashboard", label: "Мониторинг", icon: <ActivityIcon size={18} /> },
  { id: "users", label: "Пользователи", icon: <UsersIcon size={18} /> },
  { id: "upstreams", label: "Выходы / Upstreams", icon: <RouteIcon size={18} /> },
  { id: "nodes", label: "Узлы и аудит", icon: <ServerIcon size={18} /> },
  { id: "ip", label: "IP и провайдеры", icon: <GlobeIcon size={18} /> }
];

const TAB_TITLES: Record<NavTab, string> = {
  dashboard: "Мониторинг кластера",
  users: "Пользователи и подписки",
  upstreams: "Выходы (Egress) и Upstreams",
  nodes: "Узлы и журнал аудита",
  ip: "IP-адреса и провайдеры"
};

interface SidebarProps {
  admin: AdminDTO;
  health: HealthResponse | null;
  activeTab: NavTab;
  activeAlertsCount: number;
  drawerOpen: boolean;
  onSelectTab: (tab: NavTab) => void;
  onOpenSecurity: () => void;
  onLogout: () => void;
}

function AppSidebar({
  admin,
  health,
  activeTab,
  activeAlertsCount,
  drawerOpen,
  onSelectTab,
  onOpenSecurity,
  onLogout
}: SidebarProps) {
  return (
    <aside
      className={`wg-sidebar ${drawerOpen ? "is-open" : ""}`}
      aria-label="Основная навигация"
    >
      <div className="wg-brand">
        <span className="wg-brand-mark">
          <ShieldIcon size={20} />
        </span>
        <div>
          <div className="wg-brand-title">waygate</div>
          <div className="wg-brand-sub">{health ? `v${health.version}` : "Control Plane"}</div>
        </div>
      </div>

      <nav className="wg-nav" aria-label="Разделы панели">
        {NAV_ITEMS.map((item) => (
          <button
            key={item.id}
            type="button"
            className={`wg-nav-btn ${activeTab === item.id ? "is-active" : ""}`}
            aria-current={activeTab === item.id ? "page" : undefined}
            onClick={() => onSelectTab(item.id)}
          >
            {item.icon}
            <span>{item.label}</span>
            {item.id === "dashboard" && activeAlertsCount > 0 ? (
              <span className="wg-nav-pill">{activeAlertsCount}</span>
            ) : null}
          </button>
        ))}
      </nav>

      <div className="wg-sidebar-footer">
        <div className="wg-admin-chip">
          <span className="wg-admin-name">{admin.username}</span>
          <span className={`wg-badge ${admin.totp_enabled ? "wg-badge-ok" : "wg-badge-warn"}`}>
            {admin.totp_enabled ? "2FA" : "без 2FA"}
          </span>
        </div>
        <button type="button" className="wg-btn wg-btn-sm" onClick={onOpenSecurity}>
          <LockIcon size={14} />
          Безопасность / 2FA
        </button>
        <button type="button" className="wg-btn wg-btn-sm" onClick={onLogout}>
          <LogOutIcon size={14} />
          Выйти
        </button>
      </div>
    </aside>
  );
}

interface TopbarProps {
  activeTab: NavTab;
  theme: ThemeMode;
  onToggleDrawer: () => void;
  onToggleTheme: () => void;
}

function AppTopbar({ activeTab, theme, onToggleDrawer, onToggleTheme }: TopbarProps) {
  return (
    <header className="wg-topbar">
      <div className="wg-topbar-left">
        <button
          type="button"
          className="wg-btn wg-btn-icon wg-menu-toggle"
          aria-label="Открыть меню"
          onClick={onToggleDrawer}
        >
          <MenuIcon size={18} />
        </button>
        <h1 className="wg-topbar-title">{TAB_TITLES[activeTab]}</h1>
      </div>

      <div className="wg-topbar-actions">
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          onClick={onToggleTheme}
          aria-label="Переключить тему"
        >
          {theme === "dark" ? <SunIcon size={15} /> : <MoonIcon size={15} />}
          {theme === "dark" ? "Светлая" : "Тёмная"}
        </button>
      </div>
    </header>
  );
}

function useAppSession(
  api: WaygateApiClient,
  initialAdmin: AdminDTO | null,
  onUnauthorized: () => void
) {
  const [admin, setAdmin] = useState<AdminDTO | null>(initialAdmin);
  const [authChecked, setAuthChecked] = useState<boolean>(initialAdmin !== null);
  const [authNotice, setAuthNotice] = useState<string | null>(null);
  const [health, setHealth] = useState<HealthResponse | null>(null);

  useEffect(() => {
    api.setUnauthorizedHandler(() => {
      setAdmin(null);
      onUnauthorized();
      setAuthNotice("Сессия завершена или истекла. Выполните вход снова.");
    });
    return () => api.setUnauthorizedHandler(undefined);
  }, [api, onUnauthorized]);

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

export function App({
  api = defaultApiClient,
  initialAdmin = null,
  initialTab = "dashboard",
  initialTheme
}: AppProps) {
  const [activeTab, setActiveTab] = useState<NavTab>(initialTab);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [securityOpen, setSecurityOpen] = useState(false);
  const [activeAlertsCount, setActiveAlertsCount] = useState(0);
  const [theme, setTheme] = useState<ThemeMode>(() => initialTheme ?? detectInitialTheme());

  const handleUnauthorized = useCallback(() => setSecurityOpen(false), []);
  const session = useAppSession(api, initialAdmin, handleUnauthorized);

  useEffect(() => {
    applyTheme(theme);
  }, [theme]);

  function toggleTheme() {
    setTheme((prev) => (prev === "dark" ? "light" : "dark"));
  }

  async function handleLogout() {
    try {
      await api.logout();
    } catch {
      // Clear local session state even if network call fails.
    } finally {
      session.setAdmin(null);
      setSecurityOpen(false);
      setDrawerOpen(false);
    }
  }

  if (!session.admin) {
    return (
      <LoginScreen
        api={api}
        theme={theme}
        onToggleTheme={toggleTheme}
        initialMessage={session.authChecked ? session.authNotice : null}
        onAuthenticated={(loggedInAdmin) => {
          session.setAdmin(loggedInAdmin);
          session.setAuthChecked(true);
          session.setAuthNotice(null);
        }}
      />
    );
  }

  return (
    <div className="wg-layout">
      <div
        className={`wg-drawer-backdrop ${drawerOpen ? "is-open" : ""}`}
        onClick={() => setDrawerOpen(false)}
      />

      <AppSidebar
        admin={session.admin}
        health={session.health}
        activeTab={activeTab}
        activeAlertsCount={activeAlertsCount}
        drawerOpen={drawerOpen}
        onSelectTab={(tab) => {
          setActiveTab(tab);
          setDrawerOpen(false);
        }}
        onOpenSecurity={() => {
          setSecurityOpen(true);
          setDrawerOpen(false);
        }}
        onLogout={() => void handleLogout()}
      />

      <div className="wg-main">
        <AppTopbar
          activeTab={activeTab}
          theme={theme}
          onToggleDrawer={() => setDrawerOpen((prev) => !prev)}
          onToggleTheme={toggleTheme}
        />

        <main className="wg-content">
          {activeTab === "dashboard" ? (
            <DashboardPage api={api} onAlertCountChange={setActiveAlertsCount} />
          ) : null}
          {activeTab === "users" ? <UsersPage api={api} /> : null}
          {activeTab === "upstreams" ? <UpstreamsPage api={api} /> : null}
          {activeTab === "nodes" ? <NodesAuditPage api={api} /> : null}
          {activeTab === "ip" ? <IpProvidersPage api={api} /> : null}
        </main>
      </div>

      <SecuritySettingsModal
        open={securityOpen}
        admin={session.admin}
        api={api}
        onClose={() => setSecurityOpen(false)}
        onAdminUpdated={(updated) => session.setAdmin(updated)}
      />
    </div>
  );
}
