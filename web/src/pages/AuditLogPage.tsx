import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { AuditLogDTO } from "../api/types";
import { RefreshIcon } from "../components/Icons";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import { formatDateTime } from "../utils/format";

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
    <form className="wg-filters" onSubmit={onSubmit} style={{ marginBottom: 14 }}>
      <input
        aria-label={t("audit.filterActor")}
        className="wg-input"
        placeholder={t("audit.filterActor")}
        value={filters.actor}
        onChange={(e) => onChange({ ...filters, actor: e.target.value })}
      />
      <input
        aria-label={t("audit.filterAction")}
        className="wg-input"
        placeholder={t("audit.filterAction")}
        value={filters.action}
        onChange={(e) => onChange({ ...filters, action: e.target.value })}
      />
      <input
        aria-label={t("audit.filterTargetKind")}
        className="wg-input"
        placeholder={t("audit.filterTargetKind")}
        value={filters.targetKind}
        onChange={(e) => onChange({ ...filters, targetKind: e.target.value })}
      />
      <input
        aria-label={t("audit.filterTargetId")}
        className="wg-input"
        placeholder={t("audit.filterTargetId")}
        value={filters.targetId}
        onChange={(e) => onChange({ ...filters, targetId: e.target.value })}
      />
      <button type="submit" className="wg-btn wg-btn-primary wg-btn-sm" disabled={loading}>
        {t("audit.applyFilters")}
      </button>
      {hasFilters ? (
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          disabled={loading}
          onClick={onReset}
        >
          {t("audit.resetFilters")}
        </button>
      ) : null}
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
      <table className="wg-table">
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
          {audit.map((entry) => (
            <tr key={entry.id}>
              <td className="wg-small wg-muted wg-tabular">
                {formatDateTime(entry.created_at)}
              </td>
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
    <div className="wg-form">
      <section className="wg-card" aria-label={t("audit.title")}>
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">{t("audit.title")}</h2>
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
