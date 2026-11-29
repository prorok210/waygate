import { useCallback, useEffect, useState, type FormEvent } from "react";
import "../styles-ops.css";
import type { WaygateApiClient } from "../api/client";
import type { AuditLogDTO } from "../api/types";
import { RefreshIcon } from "../components/Icons";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import { formatDateTime } from "../utils/format";
import { classifyAuditActionTone, type AuditActionTone } from "./dashboardHelpers";

interface AuditFilters {
  actor: string;
  action: string;
  targetKind: string;
  targetId: string;
}

const EMPTY_FILTERS: AuditFilters = {
  actor: "",
  action: "",
  targetKind: "",
  targetId: ""
};

function actionPillClass(tone: AuditActionTone): string {
  switch (tone) {
    case "healthy":
      return "wg-ops-pill wg-ops-pill-healthy wg-mono";
    case "danger":
      return "wg-ops-pill wg-ops-pill-danger wg-mono";
    case "warn":
      return "wg-ops-pill wg-ops-pill-warn wg-mono";
    case "info":
      return "wg-ops-pill wg-ops-pill-info wg-mono";
    case "purple":
      return "wg-ops-pill wg-ops-pill-purple wg-mono";
    default:
      return "wg-ops-pill wg-mono";
  }
}

function AuditFiltersForm({
  filters,
  loading,
  onChange,
  onReset,
  onSubmit
}: {
  filters: AuditFilters;
  loading: boolean;
  onChange: (next: AuditFilters) => void;
  onReset: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  const hasFilters = Boolean(
    filters.actor.trim() ||
    filters.action.trim() ||
    filters.targetKind.trim() ||
    filters.targetId.trim()
  );

  return (
    <form className="wg-ops-audit-filters" onSubmit={onSubmit}>
      <input
        aria-label={t("audit.filterActor")}
        className="wg-input wg-mono"
        placeholder={t("audit.filterActor")}
        value={filters.actor}
        onChange={(e) => onChange({ ...filters, actor: e.target.value })}
      />
      <input
        aria-label={t("audit.filterAction")}
        className="wg-input wg-mono"
        placeholder={t("audit.filterAction")}
        value={filters.action}
        onChange={(e) => onChange({ ...filters, action: e.target.value })}
      />
      <input
        aria-label={t("audit.filterTargetKind")}
        className="wg-input wg-mono"
        placeholder={t("audit.filterTargetKind")}
        value={filters.targetKind}
        onChange={(e) => onChange({ ...filters, targetKind: e.target.value })}
      />
      <input
        aria-label={t("audit.filterTargetId")}
        className="wg-input wg-mono"
        placeholder={t("audit.filterTargetId")}
        value={filters.targetId}
        onChange={(e) => onChange({ ...filters, targetId: e.target.value })}
      />
      <div className="wg-ops-audit-filter-actions">
        <button type="submit" className="wg-btn wg-btn-primary wg-btn-sm" disabled={loading}>
          {t("audit.applyFilters")}
        </button>
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          disabled={loading || !hasFilters}
          onClick={onReset}
        >
          {t("audit.resetFilters")}
        </button>
      </div>
    </form>
  );
}

function AuditLogTable({ audit, loading }: { audit: AuditLogDTO[]; loading: boolean }) {
  const { t } = useI18n();
  if (loading && audit.length === 0) {
    return <div className="wg-empty">{t("common.loading")}</div>;
  }
  if (audit.length === 0) {
    return <div className="wg-empty">{t("audit.noAudit")}</div>;
  }
  return (
    <div className="wg-table-wrap">
      <table className="wg-table wg-ops-audit-table">
        <thead>
          <tr>
            <th>{t("audit.colTime")}</th>
            <th>{t("audit.colActor")}</th>
            <th>{t("audit.colAction")}</th>
            <th>{t("audit.colTarget")}</th>
            <th>{t("audit.colDetails")}</th>
          </tr>
        </thead>
        <tbody>
          {audit.map((entry) => {
            const actionTone = classifyAuditActionTone(entry.action);
            const hasMeta = entry.meta && Object.keys(entry.meta).length > 0;
            return (
              <tr key={entry.id}>
                <td className="wg-small wg-muted wg-mono wg-tabular">
                  {formatDateTime(entry.created_at)}
                </td>
                <td className="wg-mono wg-ops-actor-tag">{entry.actor}</td>
                <td>
                  <span className={actionPillClass(actionTone)}>{entry.action}</span>
                </td>
                <td className="wg-mono wg-small">
                  <span className="wg-ops-audit-target">
                    <span className="wg-ops-audit-target-kind">{entry.target_kind}:</span>
                    <span>{entry.target_id}</span>
                  </span>
                </td>
                <td>
                  {hasMeta ? (
                    <code className="wg-ops-audit-meta wg-mono">
                      {JSON.stringify(entry.meta)}
                    </code>
                  ) : (
                    <span className="wg-muted wg-mono wg-small">—</span>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

export function AuditLogPage({
  api,
  initialAudit
}: {
  api: WaygateApiClient;
  initialAudit?: AuditLogDTO[];
}) {
  const { t } = useI18n();
  const toast = useToast();
  const [audit, setAudit] = useState<AuditLogDTO[]>(initialAudit ?? []);
  const [filters, setFilters] = useState<AuditFilters>(EMPTY_FILTERS);
  const [loading, setLoading] = useState(!initialAudit);

  const requestAudit = useCallback(
    (activeFilters: AuditFilters) =>
      api.listAudit({
        actor: activeFilters.actor.trim() || undefined,
        action: activeFilters.action.trim() || undefined,
        target_kind: activeFilters.targetKind.trim() || undefined,
        target_id: activeFilters.targetId.trim() || undefined,
        limit: 100
      }),
    [api]
  );

  const fetchAudit = useCallback(
    async (activeFilters: AuditFilters) => {
      setLoading(true);
      toast.dismiss("audit-load");
      try {
        setAudit((await requestAudit(activeFilters)).items);
      } catch (err) {
        toast.error(err instanceof Error ? err.message : t("audit.loadError"), {
          id: "audit-load"
        });
      } finally {
        setLoading(false);
      }
    },
    [requestAudit, t, toast]
  );

  useEffect(() => {
    if (initialAudit) {
      return;
    }
    let cancelled = false;
    void requestAudit(EMPTY_FILTERS)
      .then((res) => {
        if (!cancelled) {
          setAudit(res.items);
          toast.dismiss("audit-load");
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          toast.error(err instanceof Error ? err.message : t("audit.loadError"), {
            id: "audit-load"
          });
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [initialAudit, requestAudit, t, toast]);

  function handleReset() {
    setFilters(EMPTY_FILTERS);
    void fetchAudit(EMPTY_FILTERS);
  }

  return (
    <div className="wg-ops-stack">
      <section className="wg-card wg-ops-card" aria-label={t("audit.title")}>
        <div className="wg-ops-card-header">
          <div className="wg-ops-card-head-main">
            <div className="wg-ops-card-title-row">
              <h2 className="wg-card-title">{t("audit.title")}</h2>
              <span className="wg-ops-count-pill">{audit.length}</span>
            </div>
            <p className="wg-card-subtitle">{t("audit.subtitle")}</p>
          </div>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={loading}
            onClick={() => void fetchAudit(filters)}
          >
            <RefreshIcon size={14} />
            {loading ? t("common.refreshing") : t("common.refresh")}
          </button>
        </div>

        <AuditFiltersForm
          filters={filters}
          loading={loading}
          onChange={setFilters}
          onReset={handleReset}
          onSubmit={(e) => {
            e.preventDefault();
            void fetchAudit(filters);
          }}
        />

        <AuditLogTable audit={audit} loading={loading} />
      </section>
    </div>
  );
}
