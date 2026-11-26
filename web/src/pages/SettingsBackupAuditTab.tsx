import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { AuditLogDTO } from "../api/types";
import { DownloadIcon } from "../components/Icons";
import { StatusBanners } from "../components/StatusBanners";
import { useI18n } from "../i18n";
import { formatDateTime } from "../utils/format";
import { downloadAndSaveBackup } from "./nodesAuditHelpers";

function AuditLogCard({
  audit,
  actorFilter,
  actionFilter,
  targetKindFilter,
  targetIdFilter,
  loading,
  onActorChange,
  onActionChange,
  onTargetKindChange,
  onTargetIdChange,
  onSubmit
}: {
  audit: AuditLogDTO[];
  actorFilter: string;
  actionFilter: string;
  targetKindFilter: string;
  targetIdFilter: string;
  loading: boolean;
  onActorChange: (val: string) => void;
  onActionChange: (val: string) => void;
  onTargetKindChange: (val: string) => void;
  onTargetIdChange: (val: string) => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  return (
    <section className="wg-card" aria-label={t("settings.backupAudit.auditTitle")}>
      <div className="wg-card-header">
        <div>
          <h3 className="wg-card-title">{t("settings.backupAudit.auditTitle")}</h3>
          <p className="wg-card-subtitle">{t("settings.backupAudit.auditSubtitle")}</p>
        </div>
        <form className="wg-filters" onSubmit={onSubmit}>
          <input
            aria-label={t("settings.backupAudit.filterActor")}
            className="wg-input"
            placeholder={t("settings.backupAudit.filterActor")}
            value={actorFilter}
            onChange={(e) => onActorChange(e.target.value)}
          />
          <input
            aria-label={t("settings.backupAudit.filterAction")}
            className="wg-input"
            placeholder={t("settings.backupAudit.filterAction")}
            value={actionFilter}
            onChange={(e) => onActionChange(e.target.value)}
          />
          <input
            aria-label={t("settings.backupAudit.filterTargetKind")}
            className="wg-input"
            placeholder={t("settings.backupAudit.filterTargetKind")}
            value={targetKindFilter}
            onChange={(e) => onTargetKindChange(e.target.value)}
          />
          <input
            aria-label={t("settings.backupAudit.filterTargetId")}
            className="wg-input"
            placeholder={t("settings.backupAudit.filterTargetId")}
            value={targetIdFilter}
            onChange={(e) => onTargetIdChange(e.target.value)}
          />
          <button type="submit" className="wg-btn wg-btn-sm" disabled={loading}>
            {t("settings.backupAudit.applyFilters")}
          </button>
        </form>
      </div>

      {audit.length === 0 ? (
        <div className="wg-empty">{t("settings.backupAudit.noAudit")}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>{t("settings.backupAudit.colTime")}</th>
                <th>{t("settings.backupAudit.colActor")}</th>
                <th>{t("settings.backupAudit.colAction")}</th>
                <th>{t("settings.backupAudit.colTarget")}</th>
                <th>{t("settings.backupAudit.colDetails")}</th>
              </tr>
            </thead>
            <tbody>
              {audit.map((entry) => (
                <tr key={entry.id}>
                  <td className="wg-small wg-muted">{formatDateTime(entry.created_at)}</td>
                  <td className="wg-mono">{entry.actor}</td>
                  <td>
                    <span className="wg-badge">{entry.action}</span>
                  </td>
                  <td className="wg-mono wg-small">
                    {entry.target_kind}:{entry.target_id}
                  </td>
                  <td className="wg-mono wg-small">
                    {entry.meta ? JSON.stringify(entry.meta) : "—"}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

export function SettingsBackupAuditTab({
  api,
  initialAudit
}: {
  api: WaygateApiClient;
  initialAudit?: AuditLogDTO[];
}) {
  const { t } = useI18n();
  const [audit, setAudit] = useState<AuditLogDTO[]>(initialAudit ?? []);
  const [actorFilter, setActorFilter] = useState("");
  const [actionFilter, setActionFilter] = useState("");
  const [targetKindFilter, setTargetKindFilter] = useState("");
  const [targetIdFilter, setTargetIdFilter] = useState("");
  const [loading, setLoading] = useState(!initialAudit);
  const [downloading, setDownloading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const loadAudit = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await api.listAudit({
        actor: actorFilter.trim() || undefined,
        action: actionFilter.trim() || undefined,
        target_kind: targetKindFilter.trim() || undefined,
        target_id: targetIdFilter.trim() || undefined,
        limit: 100
      });
      setAudit(res.items);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("settings.backupAudit.loadError"));
    } finally {
      setLoading(false);
    }
  }, [actionFilter, actorFilter, api, t, targetIdFilter, targetKindFilter]);

  useEffect(() => {
    if (initialAudit) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const res = await api.listAudit({ limit: 100 });
        if (!cancelled) {
          setAudit(res.items);
          setError(null);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : t("settings.backupAudit.loadError"));
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, initialAudit, t]);

  async function handleDownloadBackup() {
    setDownloading(true);
    setError(null);
    setNotice(null);
    try {
      const filename = await downloadAndSaveBackup(api);
      setNotice(t("settings.backupAudit.backupSuccess", { filename }));
    } catch (err) {
      setError(err instanceof Error ? err.message : t("settings.backupAudit.backupError"));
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

      <section className="wg-card" aria-label={t("settings.backupAudit.backupTitle")}>
        <div className="wg-card-header" style={{ marginBottom: 0 }}>
          <div>
            <h3 className="wg-card-title">{t("settings.backupAudit.backupTitle")}</h3>
            <p className="wg-card-subtitle">{t("settings.backupAudit.backupSubtitle")}</p>
          </div>
          <button
            type="button"
            className="wg-btn wg-btn-primary"
            disabled={downloading}
            onClick={() => void handleDownloadBackup()}
          >
            <DownloadIcon size={15} />
            {downloading
              ? t("settings.backupAudit.preparingBackup")
              : t("settings.backupAudit.downloadBackup")}
          </button>
        </div>
      </section>

      <AuditLogCard
        audit={audit}
        actorFilter={actorFilter}
        actionFilter={actionFilter}
        targetKindFilter={targetKindFilter}
        targetIdFilter={targetIdFilter}
        loading={loading}
        onActorChange={setActorFilter}
        onActionChange={setActionFilter}
        onTargetKindChange={setTargetKindFilter}
        onTargetIdChange={setTargetIdFilter}
        onSubmit={(e) => {
          e.preventDefault();
          void loadAudit();
        }}
      />
    </div>
  );
}
