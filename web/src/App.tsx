import { useEffect, useState, type ReactNode } from "react";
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

export function App({
  api = defaultApiClient,
  initialAdmin = null,
  initialTab = "dashboard",
  initialTheme
}: AppProps) {
  const [admin, setAdmin] = useState<AdminDTO | null>(initialAdmin);
  const [authChecked, setAuthChecked] = useState<boolean>(initialAdmin !== null);
  const [authNotice, setAuthNotice] = useState<string | null>(null);
  const [activeTab, setActiveTab] = useState<NavTab>(initialTab);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [securityOpen, setSecurityOpen] = useState(false);
  const [activeAlertsCount, setActiveAlertsCount] = useState(0);
  const [health, setHealth] = useState<HealthResponse | null>(null);
  const [theme, setTheme] = useState<ThemeMode>(
    () => initialTheme ?? detectInitialTheme()
  );

  useEffect(() => {
    applyTheme(theme);
  }, [theme]);

  useEffect(() => {
    api.setUnauthorizedHandler(() => {
      setAdmin(null);
      setSecurityOpen(false);
      setAuthNotice("Сессия завершена или истекла. Выполните вход снова.");
    });
    return () => api.setUnauthorizedHandler(undefined);
  }, [api]);

  useEffect(() => {
    let cancelled = false;
    if (initialAdmin !== null) {
      return;
    }

    async function bootstrap() {
      try {
        const [meRes, healthRes] = await Promise.allSettled([
          api.me(),
          api.health()
        ]);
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

  function toggleTheme() {
    setTheme((prev) => (prev === "dark" ? "light" : "dark"));
  }

  async function handleLogout() {
    try {
      await api.logout();
    } catch {
      // Clear local session state even if network call fails.
    } finally {
      setAdmin(null);
      setSecurityOpen(false);
      setDrawerOpen(false);
    }
  }

  if (!admin) {
    return (
      <LoginScreen
        api={api}
        theme={theme}
        onToggleTheme={toggleTheme}
        initialMessage={authChecked ? authNotice : null}
        onAuthenticated={(loggedInAdmin) => {
          setAdmin(loggedInAdmin);
          setAuthChecked(true);
          setAuthNotice(null);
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
            <div className="wg-brand-sub">
              {health ? `v${health.version}` : "Control Plane"}
            </div>
          </div>
        </div>

        <nav className="wg-nav" aria-label="Разделы панели">
          {NAV_ITEMS.map((item) => (
            <button
              key={item.id}
              type="button"
              className={`wg-nav-btn ${activeTab === item.id ? "is-active" : ""}`}
              aria-current={activeTab === item.id ? "page" : undefined}
              onClick={() => {
                setActiveTab(item.id);
                setDrawerOpen(false);
              }}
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
            <span
              className={`wg-badge ${
                admin.totp_enabled ? "wg-badge-ok" : "wg-badge-warn"
              }`}
            >
              {admin.totp_enabled ? "2FA" : "без 2FA"}
            </span>
          </div>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            onClick={() => {
              setSecurityOpen(true);
              setDrawerOpen(false);
            }}
          >
            <LockIcon size={14} />
            Безопасность / 2FA
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            onClick={() => void handleLogout()}
          >
            <LogOutIcon size={14} />
            Выйти
          </button>
        </div>
      </aside>

      <div className="wg-main">
        <header className="wg-topbar">
          <div className="wg-topbar-left">
            <button
              type="button"
              className="wg-btn wg-btn-icon wg-menu-toggle"
              aria-label="Открыть меню"
              onClick={() => setDrawerOpen((prev) => !prev)}
            >
              <MenuIcon size={18} />
            </button>
            <h1 className="wg-topbar-title">{TAB_TITLES[activeTab]}</h1>
          </div>

          <div className="wg-topbar-actions">
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              onClick={toggleTheme}
              aria-label="Переключить тему"
            >
              {theme === "dark" ? <SunIcon size={15} /> : <MoonIcon size={15} />}
              {theme === "dark" ? "Светлая" : "Тёмная"}
            </button>
          </div>
        </header>

        <main className="wg-content">
          {activeTab === "dashboard" ? (
            <DashboardPage
              api={api}
              onAlertCountChange={setActiveAlertsCount}
            />
          ) : null}
          {activeTab === "users" ? <UsersPage api={api} /> : null}
          {activeTab === "upstreams" ? <UpstreamsPage api={api} /> : null}
          {activeTab === "nodes" ? <NodesAuditPage api={api} /> : null}
          {activeTab === "ip" ? <IpProvidersPage api={api} /> : null}
        </main>
      </div>

      <SecuritySettingsModal
        open={securityOpen}
        admin={admin}
        api={api}
        onClose={() => setSecurityOpen(false)}
        onAdminUpdated={(updated) => setAdmin(updated)}
      />
    </div>
  );
}
