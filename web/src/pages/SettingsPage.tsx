import { useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import "../styles-ops.css";
import type { WaygateApiClient } from "../api/client";
import type {
  AdminAccountDTO,
  AdminDTO,
  GeneralSettingsDTO,
  HealthResponse,
  SessionInfoDTO,
  SubscriptionPageSettingsDTO,
  TOTPSetupResponse,
  TelegramSettingsDTO
} from "../api/types";
import { SecuritySettingsPanel } from "../components/AuthViews";
import {
  DownloadIcon,
  GlobeIcon,
  SendIcon,
  SettingsIcon,
  ShieldIcon,
  UsersIcon
} from "../components/Icons";
import { useI18n, type TranslateFn } from "../i18n";
import { SettingsAdminsTab } from "./SettingsAdminsTab";
import { SettingsBackupTab } from "./SettingsBackupTab";
import { SettingsGeneralTab } from "./SettingsGeneralTab";
import { SettingsSubPageTab } from "./SettingsSubPageTab";
import { SettingsTelegramTab } from "./SettingsTelegramTab";

export type SettingsTab =
  "general" | "telegram" | "subscription-page" | "admins" | "security" | "backup";

interface SettingsPageProps {
  api: WaygateApiClient;
  admin: AdminDTO;
  health: HealthResponse | null;
  onAdminUpdated: (admin: AdminDTO) => void;
  activeSubTab?: SettingsTab;
  onSubTabChange?: (tab: SettingsTab) => void;
  initialGeneralSettings?: GeneralSettingsDTO | null;
  initialTelegramSettings?: TelegramSettingsDTO | null;
  initialSubPageSettings?: SubscriptionPageSettingsDTO | null;
  initialPreviewHtml?: string | null;
  initialAdmins?: AdminAccountDTO[];
  initialSetupData?: TOTPSetupResponse | null;
  initialSessions?: SessionInfoDTO[];
}

interface SettingsNavItem {
  id: SettingsTab;
  label: string;
  subtitle: string;
  icon: ReactNode;
}

function buildSettingsNavItems(t: TranslateFn, lang: string): SettingsNavItem[] {
  const isRu = lang === "ru";
  return [
    {
      id: "general",
      label: t("settings.tabs.general"),
      subtitle: isRu ? "Подписки и рантайм" : "Subscriptions & runtime",
      icon: <SettingsIcon size={15} />
    },
    {
      id: "telegram",
      label: t("settings.tabs.telegram"),
      subtitle: isRu ? "Алерты и бот" : "Alert delivery & bot",
      icon: <SendIcon size={15} />
    },
    {
      id: "subscription-page",
      label: t("settings.tabs.subscriptionPage"),
      subtitle: isRu ? "Брендинг и шаблон" : "Branding & HTML template",
      icon: <GlobeIcon size={15} />
    },
    {
      id: "admins",
      label: t("settings.tabs.admins"),
      subtitle: isRu ? "Учётные записи" : "Operator accounts",
      icon: <UsersIcon size={15} />
    },
    {
      id: "security",
      label: t("settings.tabs.security"),
      subtitle: isRu ? "2FA, пароль и сессии" : "2FA, password & sessions",
      icon: <ShieldIcon size={15} />
    },
    {
      id: "backup",
      label: t("settings.tabs.backup"),
      subtitle: isRu ? "Снапшот SQLite" : "SQLite snapshot export",
      icon: <DownloadIcon size={15} />
    }
  ];
}

function SettingsActivePanel({
  currentTab,
  props
}: {
  currentTab: SettingsTab;
  props: SettingsPageProps;
}) {
  switch (currentTab) {
    case "general":
      return (
        <SettingsGeneralTab
          api={props.api}
          health={props.health}
          initialSettings={props.initialGeneralSettings}
        />
      );
    case "telegram":
      return (
        <SettingsTelegramTab api={props.api} initialSettings={props.initialTelegramSettings} />
      );
    case "subscription-page":
      return (
        <SettingsSubPageTab
          api={props.api}
          initialSettings={props.initialSubPageSettings}
          initialPreviewHtml={props.initialPreviewHtml}
        />
      );
    case "admins":
      return (
        <SettingsAdminsTab
          api={props.api}
          currentAdmin={props.admin}
          initialAdmins={props.initialAdmins}
        />
      );
    case "security":
      return (
        <SecuritySettingsPanel
          api={props.api}
          admin={props.admin}
          onAdminUpdated={props.onAdminUpdated}
          initialSetupData={props.initialSetupData}
          initialSessions={props.initialSessions}
        />
      );
    case "backup":
      return <SettingsBackupTab api={props.api} />;
  }
}

export function SettingsPage(props: SettingsPageProps) {
  const { t, lang } = useI18n();
  const [internalTab, setInternalTab] = useState<SettingsTab>(props.activeSubTab ?? "general");
  const currentTab = props.activeSubTab ?? internalTab;
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);
  const tabs = buildSettingsNavItems(t, lang);

  function selectTab(next: SettingsTab) {
    setInternalTab(next);
    props.onSubTabChange?.(next);
  }

  function handleTabKeyDown(event: KeyboardEvent<HTMLButtonElement>, idx: number) {
    let nextIdx: number | null = null;
    if (event.key === "ArrowDown" || event.key === "ArrowRight") {
      nextIdx = (idx + 1) % tabs.length;
    } else if (event.key === "ArrowUp" || event.key === "ArrowLeft") {
      nextIdx = (idx - 1 + tabs.length) % tabs.length;
    } else if (event.key === "Home") {
      nextIdx = 0;
    } else if (event.key === "End") {
      nextIdx = tabs.length - 1;
    }
    if (nextIdx !== null) {
      event.preventDefault();
      selectTab(tabs[nextIdx].id);
      tabRefs.current[nextIdx]?.focus();
    }
  }

  return (
    <div className="wg-ops-settings-layout">
      <div
        className="wg-ops-settings-nav"
        role="tablist"
        aria-orientation="vertical"
        aria-label={t("settings.title")}
      >
        {tabs.map((tab, idx) => {
          const isActive = currentTab === tab.id;
          return (
            <button
              key={tab.id}
              ref={(el) => {
                tabRefs.current[idx] = el;
              }}
              type="button"
              role="tab"
              aria-label={tab.label}
              aria-selected={isActive}
              tabIndex={isActive ? 0 : -1}
              className={`wg-ops-settings-nav-btn ${isActive ? "is-active" : ""}`.trim()}
              onClick={() => selectTab(tab.id)}
              onKeyDown={(e) => handleTabKeyDown(e, idx)}
            >
              <span className="wg-ops-settings-nav-icon" aria-hidden="true">
                {tab.icon}
              </span>
              <span className="wg-ops-settings-nav-copy">
                <span className="wg-ops-settings-nav-title">{tab.label}</span>
                <span className="wg-ops-settings-nav-sub" aria-hidden="true">
                  {tab.subtitle}
                </span>
              </span>
            </button>
          );
        })}
      </div>

      <div className="wg-ops-settings-panel" role="tabpanel">
        <SettingsActivePanel currentTab={currentTab} props={props} />
      </div>
    </div>
  );
}
