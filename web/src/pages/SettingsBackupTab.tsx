import { useState } from "react";
import type { WaygateApiClient } from "../api/client";
import { DownloadIcon } from "../components/Icons";
import { StatusBanners } from "../components/StatusBanners";
import { useI18n } from "../i18n";
import { downloadAndSaveBackup } from "./nodesAuditHelpers";

export function SettingsBackupTab({ api }: { api: WaygateApiClient }) {
  const { t } = useI18n();
  const [downloading, setDownloading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  async function handleDownloadBackup() {
    setDownloading(true);
    setError(null);
    setNotice(null);
    try {
      const filename = await downloadAndSaveBackup(api);
      setNotice(t("settings.backup.backupSuccess", { filename }));
    } catch (err) {
      setError(err instanceof Error ? err.message : t("settings.backup.backupError"));
    } finally {
      setDownloading(false);
    }
  }

  return (
    <div className="wg-form">
      <StatusBanners
        error={error}
        notice={notice}
        onDismissError={() => setError(null)}
        onDismissNotice={() => setNotice(null)}
      />

      <section className="wg-card" aria-label={t("settings.backup.title")}>
        <div className="wg-card-header" style={{ marginBottom: 0 }}>
          <div>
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
      </section>
    </div>
  );
}
