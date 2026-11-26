import { useState } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  AdminAccountDTO,
  AdminDTO,
  AuditLogDTO,
  GeneralSettingsDTO,
  HealthResponse,
  SessionInfoDTO,
  SubscriptionPageSettingsDTO,
  TOTPSetupResponse,
  TelegramSettingsDTO
} from "../api/types";
import { SecuritySettingsPanel } from "../components/AuthViews";
import { useI18n } from "../i18n";
import { SettingsAdminsTab } from "./SettingsAdminsTab";
import { SettingsBackupAuditTab } from "./SettingsBackupAuditTab";
import { SettingsGeneralTab } from "./SettingsGeneralTab";
import { SettingsSubPageTab } from "./SettingsSubPageTab";
import { SettingsTelegramTab } from "./SettingsTelegramTab";

export type SettingsTab =
  "general" | "telegram" | "subscription-page" | "admins" | "security" | "backup-audit";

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
  initialAudit?: AuditLogDTO[];
}

export function SettingsPage(props: SettingsPageProps) {
  const { t } = useI18n();
  const [internalTab, setInternalTab] = useState<SettingsTab>(props.activeSubTab ?? "general");
  const currentTab = props.activeSubTab ?? internalTab;

  function selectTab(next: SettingsTab) {
    setInternalTab(next);
    props.onSubTabChange?.(next);
  }

  const tabs: Array<{ id: SettingsTab; label: string }> = [
    { id: "general", label: t("settings.tabs.general") },
    { id: "telegram", label: t("settings.tabs.telegram") },
    { id: "subscription-page", label: t("settings.tabs.subscriptionPage") },
    { id: "admins", label: t("settings.tabs.admins") },
    { id: "security", label: t("settings.tabs.security") },
    { id: "backup-audit", label: t("settings.tabs.backupAudit") }
  ];

  return (
    <div className="wg-form">
      <div className="wg-tabs" role="tablist" aria-label={t("settings.title")}>
        {tabs.map((tab) => (
          <button
            key={tab.id}
            type="button"
            role="tab"
            aria-selected={currentTab === tab.id}
            className={`wg-tab-btn ${currentTab === tab.id ? "is-active" : ""}`}
            onClick={() => selectTab(tab.id)}
          >
            {tab.label}
          </button>
        ))}
      </div>

      {currentTab === "general" ? (
        <SettingsGeneralTab
          api={props.api}
          health={props.health}
          initialSettings={props.initialGeneralSettings}
        />
      ) : null}

      {currentTab === "telegram" ? (
        <SettingsTelegramTab api={props.api} initialSettings={props.initialTelegramSettings} />
      ) : null}

      {currentTab === "subscription-page" ? (
        <SettingsSubPageTab
          api={props.api}
          initialSettings={props.initialSubPageSettings}
          initialPreviewHtml={props.initialPreviewHtml}
        />
      ) : null}

      {currentTab === "admins" ? (
        <SettingsAdminsTab
          api={props.api}
          currentAdmin={props.admin}
          initialAdmins={props.initialAdmins}
        />
      ) : null}

      {currentTab === "security" ? (
        <SecuritySettingsPanel
          api={props.api}
          admin={props.admin}
          onAdminUpdated={props.onAdminUpdated}
          initialSetupData={props.initialSetupData}
          initialSessions={props.initialSessions}
        />
      ) : null}

      {currentTab === "backup-audit" ? (
        <SettingsBackupAuditTab api={props.api} initialAudit={props.initialAudit} />
      ) : null}
    </div>
  );
}
