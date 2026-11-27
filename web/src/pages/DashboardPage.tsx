import { useCallback, useEffect, useState } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  AlertEventDTO,
  AuditLogDTO,
  GeneralSettingsDTO,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO
} from "../api/types";
import { StatusBanners } from "../components/StatusBanners";
import { useI18n } from "../i18n";
import {
  CompactNodesGrid,
  DashboardAlertsAndAudit,
  ExecutiveKpiGrid,
  PlaceholderUrlBanner,
  QuickActionsRow,
  SummaryTrafficCard
} from "./DashboardSections";

export interface DashboardNavigateActions {
  toMonitoring: () => void;
  toUsers: () => void;
  toUpstreams: () => void;
  toNodes: () => void;
  toIp: () => void;
  toAudit: () => void;
  toSettingsGeneral: () => void;
}

interface DashboardPageProps {
  api: WaygateApiClient;
  initialSummary?: MetricsSummaryDTO | null;
  initialTimeseries?: MetricsTimeseriesDTO | null;
  initialEvents?: AlertEventDTO[];
  initialAudit?: AuditLogDTO[];
  initialGeneralSettings?: GeneralSettingsDTO | null;
  onAlertCountChange?: (count: number) => void;
  onNavigate?: Partial<DashboardNavigateActions>;
}

function useOverviewData(props: DashboardPageProps) {
  const { t } = useI18n();
  const {
    api,
    initialSummary = null,
    initialTimeseries = null,
    initialEvents = [],
    initialAudit = [],
    initialGeneralSettings = null,
    onAlertCountChange
  } = props;

  const [summary, setSummary] = useState<MetricsSummaryDTO | null>(initialSummary);
  const [selectedNodeId, setSelectedNodeId] = useState<number | null>(
    initialTimeseries?.node_id ?? initialSummary?.nodes[0]?.node_id ?? null
  );
  const [timeseries, setTimeseries] = useState<MetricsTimeseriesDTO | null>(initialTimeseries);
  const [events, setEvents] = useState<AlertEventDTO[]>(initialEvents);
  const [audit, setAudit] = useState<AuditLogDTO[]>(initialAudit);
  const [generalSettings, setGeneralSettings] = useState<GeneralSettingsDTO | null>(
    initialGeneralSettings
  );
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const applyOverviewResults = useCallback(
    (
      results: [
        PromiseSettledResult<MetricsSummaryDTO>,
        PromiseSettledResult<{ items: AlertEventDTO[] }>,
        PromiseSettledResult<{ items: AuditLogDTO[] }>,
        PromiseSettledResult<GeneralSettingsDTO>
      ]
    ) => {
      const [sumRes, eventsRes, auditRes, generalRes] = results;
      if (sumRes.status === "fulfilled") {
        setSummary(sumRes.value);
        onAlertCountChange?.(sumRes.value.active_alerts_count);
        setSelectedNodeId((prev) =>
          prev !== null && sumRes.value.nodes.some((n) => n.node_id === prev)
            ? prev
            : (sumRes.value.nodes[0]?.node_id ?? null)
        );
      } else {
        setError(
          sumRes.reason instanceof Error ? sumRes.reason.message : t("dashboard.loadError")
        );
      }
      if (eventsRes.status === "fulfilled") {
        setEvents(eventsRes.value.items);
      }
      if (auditRes.status === "fulfilled") {
        setAudit(auditRes.value.items);
      }
      if (generalRes.status === "fulfilled") {
        setGeneralSettings(generalRes.value);
      }
    },
    [onAlertCountChange, t]
  );

  const loadOverview = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const results = await Promise.allSettled([
        api.getMetricsSummary(),
        api.listAlertEvents({ limit: 15 }),
        api.listAudit({ limit: 5 }),
        api.getGeneralSettings()
      ]);
      applyOverviewResults(results);
    } finally {
      setLoading(false);
    }
  }, [api, applyOverviewResults]);

  useEffect(() => {
    if (initialSummary) {
      return;
    }
    let cancelled = false;
    void (async () => {
      const results = await Promise.allSettled([
        api.getMetricsSummary(),
        api.listAlertEvents({ limit: 15 }),
        api.listAudit({ limit: 5 }),
        api.getGeneralSettings()
      ]);
      if (!cancelled) {
        applyOverviewResults(results);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, applyOverviewResults, initialSummary]);

  useEffect(() => {
    if (
      selectedNodeId === null ||
      (initialTimeseries && initialTimeseries.node_id === selectedNodeId)
    ) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const res = await api.getMetricsTimeseries(selectedNodeId, "1h");
        if (!cancelled) {
          setTimeseries(res);
        }
      } catch {
        // Summary chart remains resilient if timeseries endpoint returns empty/error.
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, initialTimeseries, selectedNodeId]);

  return {
    summary,
    selectedNodeId,
    setSelectedNodeId,
    timeseries,
    events,
    audit,
    generalSettings,
    loading,
    error,
    setError,
    loadOverview
  };
}

export function DashboardPage(props: DashboardPageProps) {
  const [notice, setNotice] = useState<string | null>(null);
  const data = useOverviewData(props);
  const nav = props.onNavigate;
  const nodes = data.summary?.nodes ?? [];

  return (
    <>
      <StatusBanners
        error={data.error}
        notice={notice}
        onDismissError={() => data.setError(null)}
        onDismissNotice={() => setNotice(null)}
      />

      {data.generalSettings?.sub_base_url_placeholder &&
      data.generalSettings.sub_base_url.trim() !== "" ? (
        <PlaceholderUrlBanner onOpenGeneralSettings={() => nav?.toSettingsGeneral?.()} />
      ) : null}

      <ExecutiveKpiGrid summary={data.summary} />

      <CompactNodesGrid
        nodes={nodes}
        loading={data.loading}
        onRefresh={() => void data.loadOverview()}
      />

      <SummaryTrafficCard
        nodes={nodes}
        selectedNodeId={data.selectedNodeId}
        timeseries={data.selectedNodeId === null ? null : data.timeseries}
        onSelectNode={data.setSelectedNodeId}
      />

      <DashboardAlertsAndAudit
        events={data.events}
        audit={data.audit}
        onOpenMonitoring={() => nav?.toMonitoring?.()}
        onOpenAudit={() => nav?.toAudit?.()}
      />

      <QuickActionsRow
        onOpenUsers={() => nav?.toUsers?.()}
        onOpenNodes={() => nav?.toNodes?.()}
        onOpenUpstreams={() => nav?.toUpstreams?.()}
        onOpenIp={() => nav?.toIp?.()}
        onOpenSettings={() => nav?.toSettingsGeneral?.()}
      />
    </>
  );
}
