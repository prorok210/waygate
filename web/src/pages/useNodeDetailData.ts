import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  MetricsTimeseriesDTO,
  NodeDTO,
  NodeDetailDTO,
  NodeHostInfoDTO,
  TimeseriesRange
} from "../api/types";
import { useI18n } from "../i18n";
import { formatHostInfoError } from "./nodeDetailHelpers";

export interface UseNodeDetailDataParams {
  api: WaygateApiClient;
  node: NodeDTO | null;
  initialDetail?: NodeDetailDTO | null;
  initialHostInfo?: NodeHostInfoDTO | null;
  initialHostInfoError?: string | null;
  initialTimeseries?: MetricsTimeseriesDTO | null;
  initialChartsError?: string | null;
}

export function useHostInfoState(
  api: WaygateApiClient,
  initialHostInfo?: NodeHostInfoDTO | null,
  initialHostInfoError?: string | null
) {
  const { t } = useI18n();
  const seqRef = useRef(0);
  const [hostInfo, setHostInfo] = useState<NodeHostInfoDTO | null>(initialHostInfo ?? null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<{ offline: boolean; message: string } | null>(
    initialHostInfoError ? { offline: true, message: initialHostInfoError } : null
  );

  const fetchHostInfo = useCallback(
    async (nodeId: number) => {
      const seq = ++seqRef.current;
      setLoading(true);
      setError(null);
      try {
        const res = await api.getNodeHostInfo(nodeId);
        if (seqRef.current === seq) {
          setHostInfo(res);
        }
      } catch (err) {
        if (seqRef.current === seq) {
          setError(formatHostInfoError(err, t));
        }
      } finally {
        if (seqRef.current === seq) {
          setLoading(false);
        }
      }
    },
    [api, t]
  );

  const invalidate = useCallback(() => {
    seqRef.current += 1;
  }, []);

  return useMemo(
    () => ({ hostInfo, loading, error, fetchHostInfo, invalidate }),
    [hostInfo, loading, error, fetchHostInfo, invalidate]
  );
}

export function useNodeCardDetailState(
  api: WaygateApiClient,
  initialDetail?: NodeDetailDTO | null
) {
  const { t } = useI18n();
  const seqRef = useRef(0);
  const [detail, setDetail] = useState<NodeDetailDTO | null>(initialDetail ?? null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const fetchDetail = useCallback(
    async (nodeId: number) => {
      const seq = ++seqRef.current;
      setLoading(true);
      setError(null);
      try {
        const res = await api.getNodeDetail(nodeId);
        if (seqRef.current === seq) {
          setDetail(res);
        }
      } catch (err) {
        if (seqRef.current === seq) {
          setError(err instanceof Error ? err.message : t("nodes.detail.detailLoadError"));
        }
      } finally {
        if (seqRef.current === seq) {
          setLoading(false);
        }
      }
    },
    [api, t]
  );

  const invalidate = useCallback(() => {
    seqRef.current += 1;
  }, []);

  return useMemo(
    () => ({ detail, loading, error, fetchDetail, invalidate }),
    [detail, loading, error, fetchDetail, invalidate]
  );
}

export function useNodeChartsState(
  api: WaygateApiClient,
  initialTimeseries?: MetricsTimeseriesDTO | null,
  initialChartsError?: string | null
) {
  const seqRef = useRef(0);
  const [range, setRange] = useState<TimeseriesRange>("1h");
  const [timeseries, setTimeseries] = useState<MetricsTimeseriesDTO | null>(
    initialTimeseries ?? null
  );
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(initialChartsError ?? null);

  const fetchTimeseries = useCallback(
    async (nodeId: number, nextRange: TimeseriesRange) => {
      const seq = ++seqRef.current;
      setLoading(true);
      setError(null);
      try {
        const res = await api.getMetricsTimeseries(nodeId, nextRange);
        if (seqRef.current === seq) {
          setTimeseries(res);
        }
      } catch (err) {
        if (seqRef.current === seq) {
          setError(err instanceof Error ? err.message : String(err));
        }
      } finally {
        if (seqRef.current === seq) {
          setLoading(false);
        }
      }
    },
    [api]
  );

  const invalidate = useCallback(() => {
    seqRef.current += 1;
  }, []);

  return useMemo(
    () => ({ range, setRange, timeseries, loading, error, fetchTimeseries, invalidate }),
    [range, timeseries, loading, error, fetchTimeseries, invalidate]
  );
}

export function useNodeDetailData(params: UseNodeDetailDataParams) {
  const {
    api,
    node,
    initialDetail,
    initialHostInfo,
    initialHostInfoError,
    initialTimeseries,
    initialChartsError
  } = params;
  const host = useHostInfoState(api, initialHostInfo, initialHostInfoError);
  const card = useNodeCardDetailState(api, initialDetail);
  const charts = useNodeChartsState(api, initialTimeseries, initialChartsError);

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
    initialTimeseries !== undefined ||
    initialChartsError != null;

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
    detailError: card.error,
    hostInfo: host.hostInfo,
    hostInfoLoading: host.loading,
    hostInfoError: host.error,
    range: charts.range,
    setRange: charts.setRange,
    timeseries: charts.timeseries,
    chartsLoading: charts.loading,
    chartsError: charts.error,
    fetchDetail,
    fetchHostInfo,
    fetchTimeseries,
    refreshAll
  };
}
