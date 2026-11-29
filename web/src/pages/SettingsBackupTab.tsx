import { useState } from "react";
import type { WaygateApiClient } from "../api/client";
import { DownloadIcon } from "../components/Icons";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import { downloadAndSaveBackup } from "./nodesAuditHelpers";

export function SettingsBackupTab({ api }: { api: WaygateApiClient }) {
  const { t, lang } = useI18n();
  const toast = useToast();
  const [downloading, setDownloading] = useState(false);
  const isRu = lang === "ru";

  async function handleDownloadBackup() {
    setDownloading(true);
    try {
      const filename = await downloadAndSaveBackup(api);
      toast.success(t("settings.backup.backupSuccess", { filename }));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.backup.backupError"));
    } finally {
      setDownloading(false);
    }
  }

  return (
    <div className="wg-ops-stack">
      <section className="wg-card wg-ops-card" aria-label={t("settings.backup.title")}>
        <div className="wg-ops-card-header" style={{ marginBottom: 0 }}>
          <div className="wg-ops-card-head-main">
            <h3 className="wg-card-title">{t("settings.backup.title")}</h3>
            <p className="wg-card-subtitle">{t("settings.backup.subtitle")}</p>
          </div>
          <button
            type="button"
            className="wg-btn wg-btn-primary"
            disabled={downloading}
            onClick={() => void handleDownloadBackup()}
          >
            <DownloadIcon size={15} />
            {downloading
              ? t("settings.backup.preparingBackup")
              : t("settings.backup.downloadBackup")}
          </button>
        </div>

        <div className="wg-ops-backup-meta">
          <span className="wg-ops-pill wg-ops-pill-healthy">
            <span className="wg-ops-pill-dot" aria-hidden="true" />
            SQLite WAL
          </span>
          <span className="wg-ops-pill wg-mono">
            {isRu ? "Консистентный снапшот" : "Consistent Snapshot"}
          </span>
          <span className="wg-ops-pill">
            {isRu ? "Без остановки сервиса" : "Zero Downtime"}
          </span>
        </div>
      </section>
    </div>
  );
}
