import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  MetricsTimeseriesDTO,
  NodeDTO,
  NodeDetailDTO,
  NodeHostInfoDTO,
  TimeseriesRange
} from "../api/types";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import { formatHostInfoError } from "./nodeDetailHelpers";

export interface UseNodeDetailDataParams {
  api: WaygateApiClient;
  node: NodeDTO | null;
  initialDetail?: NodeDetailDTO | null;
  initialHostInfo?: NodeHostInfoDTO | null;
  initialHostInfoError?: string | null;
  initialTimeseries?: MetricsTimeseriesDTO | null;
}

export function useHostInfoState(
  api: WaygateApiClient,
  initialHostInfo?: NodeHostInfoDTO | null,
  initialHostInfoError?: string | null
) {
  const { t } = useI18n();
  const toast = useToast();
  const seqRef = useRef(0);
  const [hostInfo, setHostInfo] = useState<NodeHostInfoDTO | null>(initialHostInfo ?? null);
  const [loading, setLoading] = useState(false);
  const [offlineMessage, setOfflineMessage] = useState<string | null>(
    initialHostInfoError ?? null
  );

  const fetchHostInfo = useCallback(
    async (nodeId: number) => {
      const seq = ++seqRef.current;
      setLoading(true);
      setOfflineMessage(null);
      toast.dismiss("node-detail-hostinfo");
      try {
        const res = await api.getNodeHostInfo(nodeId);
        if (seqRef.current === seq) {
          setHostInfo(res);
        }
      } catch (err) {
        if (seqRef.current === seq) {
          const formatted = formatHostInfoError(err, t);
          if (formatted.offline) {
            setOfflineMessage(formatted.message);
          } else {
            toast.error(formatted.message, { id: "node-detail-hostinfo" });
          }
        }
      } finally {
        if (seqRef.current === seq) {
          setLoading(false);
        }
      }
    },
    [api, t, toast]
  );

  const invalidate = useCallback(() => {
    seqRef.current += 1;
  }, []);

  return useMemo(
    () => ({ hostInfo, loading, offlineMessage, fetchHostInfo, invalidate }),
    [hostInfo, loading, offlineMessage, fetchHostInfo, invalidate]
  );
}

export function useNodeCardDetailState(
  api: WaygateApiClient,
  initialDetail?: NodeDetailDTO | null
) {
  const { t } = useI18n();
  const toast = useToast();
  const seqRef = useRef(0);
  const [detail, setDetail] = useState<NodeDetailDTO | null>(initialDetail ?? null);
  const [loading, setLoading] = useState(false);

  const fetchDetail = useCallback(
    async (nodeId: number) => {
      const seq = ++seqRef.current;
      setLoading(true);
      toast.dismiss("node-detail-load");
      try {
        const res = await api.getNodeDetail(nodeId);
        if (seqRef.current === seq) {
          setDetail(res);
        }
      } catch (err) {
        if (seqRef.current === seq) {
          toast.error(err instanceof Error ? err.message : t("nodes.detail.detailLoadError"), {
            id: "node-detail-load"
          });
        }
      } finally {
        if (seqRef.current === seq) {
          setLoading(false);
        }
      }
    },
    [api, t, toast]
  );

  const invalidate = useCallback(() => {
    seqRef.current += 1;
  }, []);

  return useMemo(
    () => ({ detail, loading, fetchDetail, invalidate }),
    [detail, loading, fetchDetail, invalidate]
  );
}

export function useNodeChartsState(
  api: WaygateApiClient,
  initialTimeseries?: MetricsTimeseriesDTO | null
) {
  const { t } = useI18n();
  const toast = useToast();
  const seqRef = useRef(0);
  const [range, setRange] = useState<TimeseriesRange>("1h");
  const [timeseries, setTimeseries] = useState<MetricsTimeseriesDTO | null>(
    initialTimeseries ?? null
  );
  const [loading, setLoading] = useState(false);

  const fetchTimeseries = useCallback(
    async (nodeId: number, nextRange: TimeseriesRange) => {
      const seq = ++seqRef.current;
      setLoading(true);
      toast.dismiss("node-detail-charts");
      try {
        const res = await api.getMetricsTimeseries(nodeId, nextRange);
        if (seqRef.current === seq) {
          setTimeseries(res);
        }
      } catch (err) {
        if (seqRef.current === seq) {
          const rawErr = err instanceof Error ? err.message : String(err);
          toast.warning(t("nodes.detail.chartsError", { error: rawErr }), {
            id: "node-detail-charts"
          });
        }
      } finally {
        if (seqRef.current === seq) {
          setLoading(false);
        }
      }
    },
    [api, t, toast]
  );

  const invalidate = useCallback(() => {
    seqRef.current += 1;
  }, []);

  return useMemo(
    () => ({ range, setRange, timeseries, loading, fetchTimeseries, invalidate }),
    [range, timeseries, loading, fetchTimeseries, invalidate]
  );
}

export function useNodeDetailData(params: UseNodeDetailDataParams) {
  const {
    api,
    node,
    initialDetail,
    initialHostInfo,
    initialHostInfoError,
    initialTimeseries
  } = params;
  const host = useHostInfoState(api, initialHostInfo, initialHostInfoError);
  const card = useNodeCardDetailState(api, initialDetail);
  const charts = useNodeChartsState(api, initialTimeseries);

  const { fetchHostInfo, invalidate: invalidateHostInfo } = host;
  const { fetchDetail, invalidate: invalidateDetail } = card;
  const { fetchTimeseries, invalidate: invalidateTimeseries } = charts;

  const refreshAll = useCallback(
    async (targetNodeId: number, activeRange: TimeseriesRange) => {
      await Promise.allSettled([
        fetchDetail(targetNodeId),
        fetchHostInfo(targetNodeId),
        fetchTimeseries(targetNodeId, activeRange)
      ]);
    },
    [fetchDetail, fetchHostInfo, fetchTimeseries]
  );

  const nodeId = node?.id ?? null;
  const hasInjected =
    initialDetail !== undefined ||
    initialHostInfo !== undefined ||
    initialHostInfoError != null ||
    initialTimeseries !== undefined;

  useEffect(() => {
    if (nodeId === null || hasInjected) {
      return;
    }
    let cancelled = false;
    void (async () => {
      await Promise.resolve();
      if (!cancelled) {
        await refreshAll(nodeId, "1h");
      }
    })();
    return () => {
      cancelled = true;
      invalidateDetail();
      invalidateHostInfo();
      invalidateTimeseries();
    };
  }, [
    hasInjected,
    invalidateDetail,
    invalidateHostInfo,
    invalidateTimeseries,
    nodeId,
    refreshAll
  ]);

  return {
    detail: card.detail,
    detailLoading: card.loading,
    hostInfo: host.hostInfo,
    hostInfoLoading: host.loading,
    hostInfoOfflineMessage: host.offlineMessage,
    range: charts.range,
    setRange: charts.setRange,
    timeseries: charts.timeseries,
    chartsLoading: charts.loading,
    fetchDetail,
    fetchHostInfo,
    fetchTimeseries,
    refreshAll
  };
}
