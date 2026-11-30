import { useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  ChainDTO,
  CoreSpecDTO,
  MetricsTimeseriesDTO,
  NodeBoundProviderDTO,
  NodeDTO,
  NodeDetailDTO,
  NodeHostInfoDTO,
  NodePatchInput,
  ProviderDTO,
  IPFamily,
  TimeseriesRange
} from "../api/types";
import { ConfirmModal } from "../components/ConfirmModal";
import { RefreshIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { Select } from "../components/Select";
import { TimeSeriesChart } from "../components/TimeSeriesChart";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import {
  formatBps,
  formatBytes,
  formatDateTime,
  formatPercent,
  shortHash
} from "../utils/format";
import { formatChainHopLabel, resolveNodeCoreType } from "./chainsHelpers";
import { RANGES } from "./dashboardHelpers";
import { resolveCoreDisplayName } from "./nodeCoreHelpers";
import { CoreSwitchCompatibilityBanners, NodeTransportBadges } from "./NodesSections";
import {
  buildDnsProviderMeta,
  buildIpProviderMeta,
  nodeToFormState,
  type NodeFormState
} from "./nodesAuditHelpers";
import {
  buildCoreSelectOptions,
  buildNodeDetailChartSeries,
  buildNodeProviderSelectOptions,
  calcMemoryUsagePct,
  checkCoreSwitchCompatibility,
  filterProvidersByCategory,
  formatInterfaceAddresses,
  formatNodeCoreBadge,
  formatRotationStep,
  formatUptime,
  meterTone,
  resolveBoundProviderMetaEntries,
  resolveCapabilityBadges,
  resolveCertBadge,
  resolveFailClosedStatus,
  resolveLiveTelemetrySnapshot,
  resolveProviderDomainNote
} from "./nodeDetailHelpers";

function TelemetryCpuCard({
  cpuPct,
  hostInfo
}: {
  cpuPct: number | null;
  hostInfo: NodeHostInfoDTO | null;
}) {
  const { t } = useI18n();
  return (
    <div className="wg-infra-telem-card">
      <div className="wg-infra-telem-head">
        <span>{t("nodes.detail.cpuLabel")}</span>
        {hostInfo ? (
          <span className="wg-mono wg-tabular">
            {t("nodes.detail.cpuCoresValue", { cores: hostInfo.cpu.cores })}
          </span>
        ) : null}
      </div>
      <strong className="wg-infra-telem-val wg-mono wg-tabular">
        {cpuPct !== null ? formatPercent(cpuPct) : "—"}
      </strong>
      {cpuPct !== null ? (
        <div className="wg-progress">
          <div
            className={`wg-progress-bar ${meterTone(cpuPct)}`.trim()}
            style={{ width: `${Math.min(100, cpuPct)}%` }}
          />
        </div>
      ) : null}
      <span className="wg-infra-telem-sub">{hostInfo?.cpu.model || "—"}</span>
    </div>
  );
}

function TelemetryRamCard({
  ramPct,
  ramUsedBytes,
  ramTotalBytes,
  hostInfo
}: {
  ramPct: number | null;
  ramUsedBytes: number | null;
  ramTotalBytes: number | null;
  hostInfo: NodeHostInfoDTO | null;
}) {
  const { t } = useI18n();
  const hasSwap = Boolean(hostInfo && hostInfo.memory.swap_total_bytes > 0);
  const swapPct = hostInfo
    ? calcMemoryUsagePct(hostInfo.memory.swap_used_bytes, hostInfo.memory.swap_total_bytes)
    : 0;
  const usageText =
    ramUsedBytes !== null && ramTotalBytes !== null
      ? `${formatBytes(ramUsedBytes)} / ${formatBytes(ramTotalBytes)}`
      : "—";

  return (
    <div className="wg-infra-telem-card">
      <div className="wg-infra-telem-head">
        <span>{t("nodes.detail.ramLabel")}</span>
        <span className={hasSwap ? "wg-mono wg-tabular" : "wg-muted"}>
          {t("nodes.detail.swapLabel")}:{" "}
          {hasSwap ? formatPercent(swapPct) : t("nodes.detail.noSwap")}
        </span>
      </div>
      <strong className="wg-infra-telem-val wg-mono wg-tabular">
        {ramPct !== null ? formatPercent(ramPct) : "—"}
      </strong>
      {ramPct !== null ? (
        <div className="wg-progress">
          <div
            className={`wg-progress-bar ${meterTone(ramPct)}`.trim()}
            style={{ width: `${Math.min(100, ramPct)}%` }}
          />
        </div>
      ) : null}
      <span className="wg-infra-telem-sub wg-mono wg-tabular">{usageText}</span>
    </div>
  );
}

function TelemetryThroughputCard({
  netRxBps,
  netTxBps
}: {
  netRxBps: number | null;
  netTxBps: number | null;
}) {
  const { t } = useI18n();
  const hasNet = netRxBps !== null && netTxBps !== null;
  return (
    <div className="wg-infra-telem-card">
      <div className="wg-infra-telem-head">
        <span>{t("nodes.detail.throughputLabel")}</span>
        <span className="wg-mono">RX / TX</span>
      </div>
      <strong className="wg-infra-telem-val wg-mono wg-tabular">
        {hasNet ? formatBps(netRxBps + netTxBps) : "—"}
      </strong>
      <span className="wg-infra-telem-sub wg-mono wg-tabular">
        {hasNet ? `↓ ${formatBps(netRxBps)} · ↑ ${formatBps(netTxBps)}` : "—"}
      </span>
    </div>
  );
}

function TelemetryConnectionsCard({
  hostInfo,
  detail
}: {
  hostInfo: NodeHostInfoDTO | null;
  detail: NodeDetailDTO | null;
}) {
  const { t } = useI18n();
  const connText = hostInfo
    ? t("nodes.detail.connectionsValue", {
        total: hostInfo.connections.total,
        tcp: hostInfo.connections.tcp,
        udp: hostInfo.connections.udp
      })
    : "—";
  const twText =
    hostInfo?.connections.tcp_time_wait !== undefined
      ? ` · ${t("nodes.detail.connectionsTimeWait", {
          count: hostInfo.connections.tcp_time_wait
        })}`
      : "";

  return (
    <div className="wg-infra-telem-card">
      <div className="wg-infra-telem-head">
        <span>{t("nodes.detail.connectionsLabel")}</span>
        {hostInfo?.tcp_congestion ? (
          <span className="wg-infra-pill is-info wg-mono">{hostInfo.tcp_congestion}</span>
        ) : null}
      </div>
      <strong className="wg-infra-telem-val wg-mono wg-tabular">
        {hostInfo ? hostInfo.connections.total : (detail?.xray_status.active_users ?? "—")}
      </strong>
      <span className="wg-infra-telem-sub wg-tabular">
        {connText}
        {twText}
      </span>
    </div>
  );
}

function LiveTelemetryCards({
  hostInfo,
  detail,
  timeseries
}: {
  hostInfo: NodeHostInfoDTO | null;
  detail: NodeDetailDTO | null;
  timeseries: MetricsTimeseriesDTO | null;
}) {
  const snap = resolveLiveTelemetrySnapshot(hostInfo, detail, timeseries);

  return (
    <div className="wg-infra-telem-grid">
      <TelemetryCpuCard cpuPct={snap.cpuPct} hostInfo={hostInfo} />
      <TelemetryRamCard
        ramPct={snap.ramPct}
        ramUsedBytes={snap.ramUsedBytes}
        ramTotalBytes={snap.ramTotalBytes}
        hostInfo={hostInfo}
      />
      <TelemetryThroughputCard netRxBps={snap.netRxBps} netTxBps={snap.netTxBps} />
      <TelemetryConnectionsCard hostInfo={hostInfo} detail={detail} />
    </div>
  );
}

export function NodeNetworkRealityConfigSection({
  node,
  detail,
  cores
}: {
  node: NodeDTO;
  detail: NodeDetailDTO | null;
  cores?: CoreSpecDTO[];
}) {
  const { t, lang } = useI18n();
  const validation = resolveFailClosedStatus(node, detail, lang);
  const coreBadge = formatNodeCoreBadge(node, cores);
  const isHaproxy = coreBadge.coreType === "haproxy";
  const clientTransport = node.client_transport ?? "xhttp";
  const transitTransport = node.transit_transport ?? "xhttp";

  const rows: Array<{ key: string; value: string }> = [
    { key: t("nodes.fieldCoreType"), value: coreBadge.label },
    { key: t("nodes.fieldAgentAddr"), value: node.agent_addr || "—" },
    {
      key: t("nodes.fieldPublicDomain"),
      value: node.public_domain || t("nodes.subEndpointFallbackIp")
    },
    { key: t("nodes.fieldIpv4"), value: node.public_ipv4 || "—" },
    {
      key: t("nodes.fieldIpv6"),
      value: node.public_ipv6
        ? `${node.public_ipv6}${node.publish_ipv6 ? ` (${t("nodes.publishIpv6Badge")})` : ""}`
        : "—"
    },
    { key: t("nodes.fieldWgIp"), value: node.wg_ip || "—" },
    ...(isHaproxy
      ? []
      : [
          {
            key: t("nodes.fieldTransport"),
            value: `${clientTransport} :${node.direct_port} / transit ${transitTransport} :${node.transit_port}`
          },
          {
            key: t("nodes.fieldRealityMode"),
            value:
              node.reality_mode === "self_steal"
                ? `${t("nodes.realitySelfSteal")} (:${node.cover_tls_port})`
                : `${t("nodes.realityExternal")} (${node.reality_dest || "—"})`
          },
          { key: t("nodes.fieldRealitySni"), value: node.reality_sni || "—" },
          {
            key: t("nodes.fieldPublicKey"),
            value: node.reality_public_key ? shortHash(node.reality_public_key, 20) : "—"
          },
          {
            key: t("nodes.fieldShortId"),
            value: node.reality_short_id || "—"
          }
        ])
  ];

  return (
    <section className="wg-detail-section" aria-label={t("nodes.detail.networkRealityTitle")}>
      <div className="wg-card-header" style={{ marginBottom: 0 }}>
        <h3 className="wg-detail-heading">{t("nodes.detail.networkRealityTitle")}</h3>
        <span
          className={`wg-infra-pill is-${validation.tone}`}
          title={validation.detail}
          data-fail-closed-status={validation.tone}
        >
          <span
            className={`wg-infra-dot is-${validation.tone === "healthy" ? "ok" : validation.tone}`}
            aria-hidden="true"
          />
          {validation.label}
        </span>
      </div>
      <div className="wg-infra-kv-list">
        {rows.map((row) => (
          <div key={row.key} className="wg-infra-kv-row">
            <span className="wg-infra-kv-key">{row.key}</span>
            <span className="wg-infra-kv-val wg-mono">{row.value}</span>
          </div>
        ))}
      </div>
    </section>
  );
}

function HostInfoMemoryAndDisks({ hostInfo }: { hostInfo: NodeHostInfoDTO }) {
  const { t } = useI18n();
  const ramPct = calcMemoryUsagePct(
    hostInfo.memory.ram_used_bytes,
    hostInfo.memory.ram_total_bytes
  );
  const swapPct = calcMemoryUsagePct(
    hostInfo.memory.swap_used_bytes,
    hostInfo.memory.swap_total_bytes
  );

  return (
    <>
      <div className="wg-grid-2">
        <div className="wg-metric-item">
          <div className="wg-metric-head wg-tabular">
            <span>{t("nodes.detail.ramLabel")}</span>
            <strong>
              {formatPercent(ramPct)} ({formatBytes(hostInfo.memory.ram_used_bytes)} /{" "}
              {formatBytes(hostInfo.memory.ram_total_bytes)})
            </strong>
          </div>
          <div className="wg-progress">
            <div
              className={`wg-progress-bar ${meterTone(ramPct)}`}
              style={{ width: `${Math.min(100, ramPct)}%` }}
            />
          </div>
        </div>

        <div className="wg-metric-item">
          <div className="wg-metric-head wg-tabular">
            <span>{t("nodes.detail.swapLabel")}</span>
            <strong>
              {hostInfo.memory.swap_total_bytes > 0
                ? `${formatPercent(swapPct)} (${formatBytes(hostInfo.memory.swap_used_bytes)} / ${formatBytes(hostInfo.memory.swap_total_bytes)})`
                : t("nodes.detail.noSwap")}
            </strong>
          </div>
          <div className="wg-progress">
            <div
              className={`wg-progress-bar ${meterTone(swapPct)}`}
              style={{ width: `${Math.min(100, swapPct)}%` }}
            />
          </div>
        </div>
      </div>

      <div className="wg-detail-subsection">
        <h4 className="wg-detail-subheading">{t("nodes.detail.disksTitle")}</h4>
        {hostInfo.disks.length === 0 ? (
          <div className="wg-small wg-muted">{t("nodes.detail.noDisks")}</div>
        ) : (
          <div className="wg-table-wrap">
            <table className="wg-table wg-detail-table">
              <thead>
                <tr>
                  <th>{t("nodes.detail.colMount")}</th>
                  <th>{t("nodes.detail.colDevice")}</th>
                  <th>{t("nodes.detail.colFs")}</th>
                  <th>{t("nodes.detail.colUsage")}</th>
                </tr>
              </thead>
              <tbody>
                {hostInfo.disks.map((disk) => (
                  <tr key={`${disk.mountpoint}-${disk.device}`}>
                    <td className="wg-mono">{disk.mountpoint}</td>
                    <td className="wg-mono wg-small wg-muted">{disk.device}</td>
                    <td className="wg-mono wg-small">{disk.fs_type}</td>
                    <td>
                      <div className="wg-load-meter">
                        <div className="wg-load-meter-head wg-tabular">
                          <strong>{formatPercent(disk.used_pct)}</strong>
                          <span className="wg-small wg-muted">
                            {formatBytes(disk.used_bytes)} / {formatBytes(disk.total_bytes)}
                          </span>
                        </div>
                        <div className="wg-progress">
                          <div
                            className={`wg-progress-bar ${meterTone(disk.used_pct)}`}
                            style={{ width: `${Math.min(100, disk.used_pct)}%` }}
                          />
                        </div>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </>
  );
}

function HostInfoInterfacesTable({ hostInfo }: { hostInfo: NodeHostInfoDTO }) {
  const { t } = useI18n();
  return (
    <div className="wg-detail-subsection">
      <h4 className="wg-detail-subheading">{t("nodes.detail.interfacesTitle")}</h4>
      {hostInfo.interfaces.length === 0 ? (
        <div className="wg-small wg-muted">{t("nodes.detail.noInterfaces")}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table wg-detail-table">
            <thead>
              <tr>
                <th>{t("nodes.detail.colIface")}</th>
                <th>{t("nodes.detail.colAddresses")}</th>
                <th>{t("nodes.detail.colMtu")}</th>
                <th>{t("nodes.detail.colLinkState")}</th>
              </tr>
            </thead>
            <tbody>
              {hostInfo.interfaces.map((iface) => {
                const isUp = iface.state.toLowerCase() === "up";
                return (
                  <tr key={iface.name}>
                    <td className="wg-mono">
                      <strong>{iface.name}</strong>
                    </td>
                    <td className="wg-mono wg-small wg-detail-kv-value">
                      {formatInterfaceAddresses(iface)}
                    </td>
                    <td className="wg-mono wg-tabular">{iface.mtu}</td>
                    <td>
                      <span className={`wg-badge ${isUp ? "wg-badge-ok" : "wg-badge-warn"}`}>
                        {iface.state || "—"}
                      </span>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

function HostInfoSpecTiles({ hostInfo }: { hostInfo: NodeHostInfoDTO }) {
  const { t } = useI18n();
  const osSummary = [
    hostInfo.distro || hostInfo.os,
    hostInfo.os && hostInfo.distro ? `(${hostInfo.os})` : ""
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <div className="wg-detail-kv-grid">
      <div className="wg-summary-tile">
        <span className="wg-kpi-label">{t("nodes.detail.hostnameLabel")}</span>
        <strong className="wg-mono wg-detail-kv-value">{hostInfo.hostname || "—"}</strong>
      </div>
      <div className="wg-summary-tile">
        <span className="wg-kpi-label">{t("nodes.detail.osLabel")}</span>
        <strong className="wg-detail-kv-value">{osSummary || "—"}</strong>
      </div>
      <div className="wg-summary-tile">
        <span className="wg-kpi-label">{t("nodes.detail.kernelLabel")}</span>
        <strong className="wg-mono wg-detail-kv-value">{hostInfo.kernel || "—"}</strong>
      </div>
      <div className="wg-summary-tile">
        <span className="wg-kpi-label">{t("nodes.detail.archLabel")}</span>
        <strong className="wg-mono">{hostInfo.arch || "—"}</strong>
      </div>
      <div className="wg-summary-tile">
        <span className="wg-kpi-label">{t("nodes.detail.uptimeLabel")}</span>
        <strong className="wg-tabular">{formatUptime(hostInfo.uptime_sec, t)}</strong>
      </div>
      <div className="wg-summary-tile">
        <span className="wg-kpi-label">{t("nodes.detail.tcpCongestionLabel")}</span>
        <div>
          <span className="wg-badge wg-badge-info">{hostInfo.tcp_congestion || "—"}</span>
        </div>
      </div>
    </div>
  );
}

export function NodeHostInfoSection({
  hostInfo,
  loading,
  offlineMessage,
  onRefresh,
  detail = null,
  timeseries = null
}: {
  hostInfo: NodeHostInfoDTO | null;
  loading: boolean;
  offlineMessage: string | null;
  onRefresh: () => void;
  detail?: NodeDetailDTO | null;
  timeseries?: MetricsTimeseriesDTO | null;
}) {
  const { t } = useI18n();
  const hasTelemetry = Boolean(
    hostInfo || detail?.latest_metrics || (timeseries?.points.length ?? 0) > 0
  );

  return (
    <section className="wg-detail-section" aria-label={t("nodes.detail.hostInfoTitle")}>
      <div className="wg-card-header" style={{ marginBottom: 0 }}>
        <h3 className="wg-detail-heading">{t("nodes.detail.hostInfoTitle")}</h3>
        <button
          id="wg-node-detail-refresh-hostinfo"
          type="button"
          className="wg-btn wg-btn-sm"
          disabled={loading}
          onClick={onRefresh}
        >
          <RefreshIcon size={14} />
          {t("nodes.detail.refreshHostInfo")}
        </button>
      </div>

      {offlineMessage ? (
        <div className="wg-banner wg-banner-warn" role="status">
          <span>{offlineMessage}</span>
        </div>
      ) : null}

      {loading && !hostInfo ? (
        <div className="wg-small wg-muted">{t("nodes.detail.hostInfoLoading")}</div>
      ) : !hostInfo && !offlineMessage ? (
        <div className="wg-small wg-muted">{t("nodes.detail.hostInfoEmpty")}</div>
      ) : null}

      {hasTelemetry ? (
        <LiveTelemetryCards hostInfo={hostInfo} detail={detail} timeseries={timeseries} />
      ) : null}

      {hostInfo ? (
        <>
          <HostInfoSpecTiles hostInfo={hostInfo} />
          <HostInfoMemoryAndDisks hostInfo={hostInfo} />
          <HostInfoInterfacesTable hostInfo={hostInfo} />
        </>
      ) : null}
    </section>
  );
}

export function NodeMetricsChartsSection({
  range,
  timeseries,
  loading,
  onSelectRange
}: {
  range: TimeseriesRange;
  timeseries: MetricsTimeseriesDTO | null;
  loading: boolean;
  onSelectRange: (nextRange: TimeseriesRange) => void;
}) {
  const { t } = useI18n();
  const points = timeseries?.points ?? [];
  const { timestamps, cpuSeries, ramSeries, netSeries } = buildNodeDetailChartSeries(
    points,
    t
  );

  return (
    <section className="wg-detail-section" aria-label={t("nodes.detail.chartsTitle")}>
      <div className="wg-card-header" style={{ marginBottom: 0 }}>
        <h3 className="wg-detail-heading">{t("nodes.detail.chartsTitle")}</h3>
        <div className="wg-segmented" role="group" aria-label={t("monitoring.rangeLabel")}>
          {RANGES.map((r) => (
            <button
              key={r}
              type="button"
              aria-pressed={range === r}
              className={range === r ? "is-active" : ""}
              onClick={() => onSelectRange(r)}
            >
              {r}
            </button>
          ))}
        </div>
      </div>

      <div className="wg-grid-2">
        <TimeSeriesChart
          title={t("monitoring.chartCpu")}
          timestamps={timestamps}
          range={range}
          fixedMax={100}
          loading={loading}
          yFormatter={formatPercent}
          series={cpuSeries}
        />
        <TimeSeriesChart
          title={t("monitoring.chartRam")}
          timestamps={timestamps}
          range={range}
          fixedMax={100}
          loading={loading}
          yFormatter={formatPercent}
          series={ramSeries}
        />
        <div className="wg-detail-chart-span">
          <TimeSeriesChart
            title={t("monitoring.chartNet")}
            timestamps={timestamps}
            range={range}
            loading={loading}
            yFormatter={formatBps}
            series={netSeries}
          />
        </div>
      </div>
    </section>
  );
}

function NodeChainsList({ chains }: { chains: ChainDTO[] }) {
  const { t } = useI18n();
  if (chains.length === 0) {
    return <div className="wg-small wg-muted">{t("nodes.detail.noChains")}</div>;
  }
  return (
    <div className="wg-detail-chains-list">
      {chains.map((chain) => (
        <div key={chain.id} className="wg-summary-tile">
          <div className="wg-kv">
            <strong>{chain.label || chain.name}</strong>
            <span className={`wg-badge ${chain.enabled ? "wg-badge-ok" : "wg-badge-warn"}`}>
              {chain.enabled ? t("common.enabled") : t("common.disabled")}
            </span>
            <span className="wg-badge">{chain.egress_mode}</span>
            <span className="wg-small wg-muted wg-mono">:{chain.entry_port}</span>
          </div>
          <div className="wg-small wg-muted wg-tabular">
            {t("nodes.detail.chainHopsCount", { count: chain.hops.length })}
            {chain.hops.length > 0
              ? ` · ${[...chain.hops]
                  .sort((a, b) => a.hop_order - b.hop_order)
                  .map((h) => formatChainHopLabel(h))
                  .join(" → ")}`
              : ""}
          </div>
        </div>
      ))}
    </div>
  );
}

export function NodeVpnContextSection({
  detail,
  cores
}: {
  detail: NodeDetailDTO;
  cores?: CoreSpecDTO[];
}) {
  const { t } = useI18n();
  const { xray_status: xray, mtls_cert: cert, chains } = detail;
  const certBadge = resolveCertBadge(cert, t);
  const coreType = resolveNodeCoreType(detail.node);
  const coreDisplayName =
    coreType === "xray"
      ? t("nodes.detail.xrayLabel")
      : resolveCoreDisplayName(coreType, cores);
  const coreVersion = detail.node.last_core_version || xray.last_xray_version || "—";

  return (
    <section className="wg-detail-section" aria-label={t("nodes.detail.vpnTitle")}>
      <h3 className="wg-detail-heading">{t("nodes.detail.vpnTitle")}</h3>

      <div className="wg-grid-2">
        <div className="wg-summary-tile">
          <div className="wg-kv" style={{ justifyContent: "space-between" }}>
            <span className="wg-kpi-label">{coreDisplayName}</span>
            <span className={`wg-badge ${xray.xray_up ? "wg-badge-ok" : "wg-badge-danger"}`}>
              {xray.xray_up ? t("dashboard.xrayUp") : t("dashboard.xrayDown")}
            </span>
          </div>
          <div className="wg-small">
            {t("nodes.detail.xrayVersionLabel")}:{" "}
            <strong className="wg-mono">{coreVersion}</strong>
          </div>
          <div className="wg-small">
            {t("nodes.detail.configHashLabel")}:{" "}
            <span className="wg-mono">{shortHash(xray.last_config_hash)}</span>
          </div>
          {coreType !== "haproxy" ? (
            <>
              <div className="wg-small wg-tabular">
                {t("nodes.detail.activeClientsLabel")}: <strong>{xray.active_users}</strong>
              </div>
              <div className="wg-detail-transport-row">
                <span className="wg-small wg-muted">
                  {t("nodes.detail.transportProfileLabel")}:
                </span>
                <NodeTransportBadges
                  clientTransport={detail.node.client_transport}
                  transitTransport={detail.node.transit_transport}
                  className="wg-detail-transport-badges"
                />
              </div>
            </>
          ) : null}
          <div className="wg-small wg-muted">
            {t("nodes.detail.lastSeenLabel")}: {formatDateTime(xray.last_seen_at)}
          </div>
          {xray.last_error ? (
            <div className="wg-small" style={{ color: "var(--danger)" }}>
              {xray.last_error}
            </div>
          ) : null}
        </div>

        <div className="wg-summary-tile">
          <div className="wg-kv" style={{ justifyContent: "space-between" }}>
            <span className="wg-kpi-label">{t("nodes.detail.certTitle")}</span>
            <span className={`wg-badge ${certBadge.cls}`}>{certBadge.label}</span>
          </div>
          <div className="wg-small">
            {t("nodes.detail.certExpiresLabel")}:{" "}
            <strong>{formatDateTime(cert.not_after ?? null)}</strong>
            {cert.days_left !== undefined ? (
              <span className="wg-muted wg-tabular">
                {" "}
                ({t("nodes.detail.certDaysLeft", { days: cert.days_left })})
              </span>
            ) : null}
          </div>
          {cert.subject_cn ? (
            <div className="wg-small wg-detail-kv-value">
              {t("nodes.detail.certSubjectLabel")}:{" "}
              <span className="wg-mono">{cert.subject_cn}</span>
            </div>
          ) : null}
          {cert.serial ? (
            <div className="wg-small wg-detail-kv-value">
              {t("nodes.detail.certSerialLabel")}:{" "}
              <span className="wg-mono">{cert.serial}</span>
            </div>
          ) : null}
        </div>
      </div>

      <div className="wg-detail-subsection">
        <h4 className="wg-detail-subheading">{t("nodes.detail.chainsTitle")}</h4>
        <NodeChainsList chains={chains} />
      </div>
    </section>
  );
}

function BoundProviderCard({
  title,
  provider,
  emptyLabel
}: {
  title: string;
  provider: NodeBoundProviderDTO | null;
  emptyLabel: string;
}) {
  const { t } = useI18n();
  if (!provider) {
    return (
      <div className="wg-summary-tile">
        <span className="wg-kpi-label">{title}</span>
        <span className="wg-small wg-muted">{emptyLabel}</span>
      </div>
    );
  }
  const metaEntries = resolveBoundProviderMetaEntries(provider.meta);
  const capBadges = resolveCapabilityBadges(provider, t);

  return (
    <div className="wg-summary-tile">
      <div className="wg-kv" style={{ justifyContent: "space-between" }}>
        <span className="wg-kpi-label">{title}</span>
        <span className="wg-badge">{provider.kind}</span>
      </div>
      <strong>{provider.name}</strong>
      {capBadges.length > 0 ? (
        <div className="wg-kv">
          {capBadges.map((b) => (
            <span key={b.label} className={`wg-badge ${b.cls}`}>
              {b.label}
            </span>
          ))}
        </div>
      ) : null}
      {metaEntries.length > 0 ? (
        <div className="wg-provider-meta-chips">
          {metaEntries.map(([k, v]) => (
            <span key={k} className="wg-badge wg-mono">
              {k}={v}
            </span>
          ))}
        </div>
      ) : null}
    </div>
  );
}

export function NodeProviderActionsSection({
  node,
  detail,
  busyAction,
  onSync,
  onRestart,
  onEdit,
  onOpenRotateIp,
  onOpenReboot,
  showQuickActions = true
}: {
  node: NodeDTO;
  detail: NodeDetailDTO | null;
  busyAction: string | null;
  onSync: () => void;
  onRestart: () => void;
  onEdit: () => void;
  onOpenRotateIp: () => void;
  onOpenReboot: () => void;
  showQuickActions?: boolean;
}) {
  const { t } = useI18n();
  const canRotateIp = detail?.ip_provider?.capabilities.can_rotate_ip === true;
  const canReboot = detail?.ip_provider?.capabilities.can_reboot_server === true;

  return (
    <section className="wg-detail-section" aria-label={t("nodes.detail.providersTitle")}>
      <h3 className="wg-detail-heading">{t("nodes.detail.providersTitle")}</h3>

      <div className="wg-grid-2">
        <BoundProviderCard
          title={t("nodes.fieldIpProvider")}
          provider={detail?.ip_provider ?? null}
          emptyLabel={t("nodes.detail.noIpProviderBound")}
        />
        <BoundProviderCard
          title={t("nodes.fieldDnsProvider")}
          provider={detail?.dns_provider ?? null}
          emptyLabel={t("nodes.detail.noDnsProviderBound")}
        />
      </div>

      {showQuickActions ? (
        <div className="wg-btn-group">
          <button
            id="wg-node-detail-sync"
            type="button"
            className="wg-btn wg-btn-primary wg-infra-cta-primary wg-btn-sm"
            disabled={busyAction !== null}
            onClick={onSync}
          >
            {t("nodes.syncButton")}
          </button>
          <button
            id="wg-node-detail-restart"
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={busyAction !== null}
            onClick={onRestart}
          >
            {t("nodes.restartButton")}
          </button>
          <button
            id="wg-node-detail-edit"
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={busyAction !== null}
            onClick={onEdit}
          >
            {t("nodes.detail.editNodeBtn")}
          </button>

          {canRotateIp ? (
            <button
              id="wg-node-detail-rotate-ip"
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={busyAction !== null}
              onClick={onOpenRotateIp}
            >
              {busyAction === "rotate-ip"
                ? t("nodes.detail.rotatingIpBtn")
                : t("nodes.detail.rotateIpBtn")}
            </button>
          ) : null}

          {canReboot ? (
            <button
              id="wg-node-detail-reboot"
              type="button"
              className="wg-btn wg-btn-danger wg-btn-sm"
              disabled={busyAction !== null}
              onClick={onOpenReboot}
            >
              {busyAction === "reboot"
                ? t("nodes.detail.rebootingBtn")
                : t("nodes.detail.rebootBtn")}
            </button>
          ) : null}
        </div>
      ) : null}

      {detail === null ? <div className="wg-small wg-muted">{node.agent_addr}</div> : null}
    </section>
  );
}

export function RotateIPConfirmModal({
  open,
  node,
  detail,
  family,
  busy,
  onSelectFamily,
  onConfirm,
  onClose
}: {
  open: boolean;
  node: NodeDTO;
  detail: NodeDetailDTO | null;
  family: IPFamily;
  busy: boolean;
  onSelectFamily: (family: IPFamily) => void;
  onConfirm: () => void;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const safeClose = busy ? () => undefined : onClose;
  const steps = detail?.ip_provider?.capabilities.rotation_flow ?? [];
  const dnsDomain = resolveProviderDomainNote(detail, node);

  return (
    <Modal
      open={open}
      small
      title={t("nodes.detail.rotateIpTitle", { name: node.name })}
      onClose={safeClose}
      footer={
        <>
          <button type="button" className="wg-btn" disabled={busy} onClick={safeClose}>
            {t("common.cancel")}
          </button>
          <button
            id="wg-rotate-ip-confirm"
            type="button"
            className="wg-btn wg-btn-primary"
            disabled={busy}
            onClick={onConfirm}
          >
            {busy ? t("nodes.detail.rotatingIpBtn") : t("nodes.detail.rotateIpConfirmBtn")}
          </button>
        </>
      }
    >
      <div className="wg-form">
        <div className="wg-banner wg-banner-warn" role="note">
          <span>{t("nodes.detail.rotateIpWarning")}</span>
        </div>

        <div className="wg-field">
          <span>{t("nodes.detail.rotateIpFamilyLabel")}</span>
          <div
            className="wg-segmented"
            role="group"
            aria-label={t("nodes.detail.rotateIpFamilyLabel")}
          >
            {(["ipv4", "ipv6"] as const).map((fam) => (
              <button
                key={fam}
                type="button"
                aria-pressed={family === fam}
                className={family === fam ? "is-active" : ""}
                disabled={busy}
                onClick={() => onSelectFamily(fam)}
              >
                {fam.toUpperCase()}
              </button>
            ))}
          </div>
        </div>

        {steps.length > 0 ? (
          <div className="wg-nested-panel">
            <strong className="wg-small">{t("nodes.detail.rotateIpFlowTitle")}</strong>
            <ol className="wg-rotation-flow">
              {steps.map((step, idx) => (
                <li key={`${step}-${idx}`}>{formatRotationStep(step, t)}</li>
              ))}
            </ol>
          </div>
        ) : null}

        {detail?.dns_provider ? (
          <div className="wg-small wg-muted">
            {dnsDomain
              ? t("nodes.detail.rotateIpDnsNote", { domain: dnsDomain })
              : t("nodes.detail.rotateIpDnsNoDomainNote")}
          </div>
        ) : null}
      </div>
    </Modal>
  );
}

export function RebootServerConfirmModal({
  open,
  node,
  detail,
  busy,
  onConfirm,
  onClose
}: {
  open: boolean;
  node: NodeDTO;
  detail: NodeDetailDTO | null;
  busy: boolean;
  onConfirm: () => void;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const serverId =
    detail?.ip_provider?.meta?.server_id || node.ip_provider_meta?.server_id || "—";

  return (
    <ConfirmModal
      open={open}
      title={t("nodes.detail.rebootConfirmTitle")}
      message={t("nodes.detail.rebootConfirmMessage", { name: node.name, serverId })}
      confirmLabel={busy ? t("nodes.detail.rebootingBtn") : t("nodes.detail.rebootConfirmBtn")}
      busy={busy}
      danger
      onConfirm={onConfirm}
      onClose={onClose}
    />
  );
}

function buildDetailSettingsPatchPayload(
  form: NodeFormState,
  coreType: string
): NodePatchInput {
  const ipProviderId = form.ip_provider_id.trim() ? Number(form.ip_provider_id) : null;
  const dnsProviderId = form.dns_provider_id.trim() ? Number(form.dns_provider_id) : null;
  return {
    name: form.name.trim(),
    agent_addr: form.agent_addr.trim(),
    core_type: coreType,
    public_domain: form.public_domain.trim(),
    wg_ip: form.wg_ip.trim(),
    public_ipv4: form.public_ipv4.trim(),
    public_ipv6: form.public_ipv6.trim(),
    publish_ipv6: form.publish_ipv6,
    ip_provider_id: ipProviderId,
    ip_provider_meta: ipProviderId !== null ? buildIpProviderMeta(form) : {},
    dns_provider_id: dnsProviderId,
    dns_provider_meta: dnsProviderId !== null ? buildDnsProviderMeta(form) : {},
    enabled: form.enabled
  };
}

function NodeDetailSettingsAddressFields({
  form,
  onChange
}: {
  form: NodeFormState;
  onChange: (next: NodeFormState) => void;
}) {
  const { t } = useI18n();
  return (
    <>
      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-detail-set-agent">{t("nodes.fieldAgentAddr")}</label>
          <input
            id="wg-detail-set-agent"
            className="wg-input wg-mono"
            required
            value={form.agent_addr}
            onChange={(e) => onChange({ ...form, agent_addr: e.target.value })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-detail-set-domain">{t("nodes.fieldPublicDomain")}</label>
          <input
            id="wg-detail-set-domain"
            className="wg-input wg-mono"
            value={form.public_domain}
            onChange={(e) => onChange({ ...form, public_domain: e.target.value })}
            placeholder={t("nodes.fieldPublicDomainPlaceholder")}
          />
        </div>
      </div>

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-detail-set-ipv4">{t("nodes.fieldIpv4")}</label>
          <input
            id="wg-detail-set-ipv4"
            className="wg-input wg-mono"
            value={form.public_ipv4}
            onChange={(e) => onChange({ ...form, public_ipv4: e.target.value })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-detail-set-ipv6">{t("nodes.fieldIpv6")}</label>
          <input
            id="wg-detail-set-ipv6"
            className="wg-input wg-mono"
            value={form.public_ipv6}
            onChange={(e) => onChange({ ...form, public_ipv6: e.target.value })}
          />
        </div>
      </div>

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-detail-set-wgip">{t("nodes.fieldWgIp")}</label>
          <input
            id="wg-detail-set-wgip"
            className="wg-input wg-mono"
            value={form.wg_ip}
            onChange={(e) => onChange({ ...form, wg_ip: e.target.value })}
          />
        </div>
        <div className="wg-field" style={{ justifyContent: "flex-end" }}>
          <label className="wg-checkbox">
            <input
              id="wg-detail-set-publish-ipv6"
              type="checkbox"
              checked={form.publish_ipv6}
              onChange={(e) => onChange({ ...form, publish_ipv6: e.target.checked })}
            />
            {t("nodes.fieldPublishIpv6")}
          </label>
        </div>
      </div>
    </>
  );
}

function NodeDetailSettingsProviderFields({
  form,
  providers,
  onChange
}: {
  form: NodeFormState;
  providers: ProviderDTO[];
  onChange: (next: NodeFormState) => void;
}) {
  const { t } = useI18n();
  const vmOptions = buildNodeProviderSelectOptions(
    filterProvidersByCategory(providers, "vm"),
    t("nodes.noIpProvider")
  );
  const dnsOptions = buildNodeProviderSelectOptions(
    filterProvidersByCategory(providers, "dns"),
    t("nodes.noDnsProvider")
  );
  return (
    <div className="wg-form-row">
      <div className="wg-field">
        <label htmlFor="wg-detail-set-ip-provider">{t("nodes.fieldIpProvider")}</label>
        <Select
          id="wg-detail-set-ip-provider"
          value={form.ip_provider_id}
          options={vmOptions}
          onChange={(val) =>
            onChange({
              ...form,
              ip_provider_id: val,
              ...(val === ""
                ? {
                    ip_meta_server_id: "",
                    ip_meta_location: "",
                    ip_meta_primary_ip_id: "",
                    ip_meta_ip_type: "",
                    ip_meta_extra: {}
                  }
                : {})
            })
          }
        />
      </div>
      <div className="wg-field">
        <label htmlFor="wg-detail-set-dns-provider">{t("nodes.fieldDnsProvider")}</label>
        <Select
          id="wg-detail-set-dns-provider"
          value={form.dns_provider_id}
          options={dnsOptions}
          onChange={(val) =>
            onChange({
              ...form,
              dns_provider_id: val,
              ...(val === ""
                ? { dns_meta_zone_id: "", dns_meta_record_name: "", dns_meta_extra: {} }
                : {})
            })
          }
        />
      </div>
    </div>
  );
}

function NodeDetailSettingsIdentityFields({
  form,
  coreType,
  coreOptions,
  onFormChange,
  onCoreTypeChange
}: {
  form: NodeFormState;
  coreType: string;
  coreOptions: Array<{ value: string; label: string }>;
  onFormChange: (next: NodeFormState) => void;
  onCoreTypeChange: (val: string) => void;
}) {
  const { t } = useI18n();
  return (
    <div className="wg-form-row">
      <div className="wg-field">
        <label htmlFor="wg-detail-set-name">{t("nodes.fieldName")}</label>
        <input
          id="wg-detail-set-name"
          className="wg-input"
          required
          value={form.name}
          onChange={(e) => onFormChange({ ...form, name: e.target.value })}
        />
      </div>
      <div className="wg-field">
        <label htmlFor="wg-detail-set-core-type">{t("nodes.fieldCoreType")}</label>
        <Select
          id="wg-detail-set-core-type"
          value={coreType}
          options={coreOptions}
          onChange={onCoreTypeChange}
        />
        <span className="wg-field-hint">{t("nodes.fieldCoreTypeHint")}</span>
      </div>
    </div>
  );
}

function NodeDetailSettingsForm({
  form,
  coreType,
  cores,
  providers,
  compat,
  saving,
  saveError,
  onFormChange,
  onCoreTypeChange,
  onSubmit
}: {
  form: NodeFormState;
  coreType: string;
  cores?: CoreSpecDTO[];
  providers: ProviderDTO[];
  compat: ReturnType<typeof checkCoreSwitchCompatibility>;
  saving: boolean;
  saveError: string | null;
  onFormChange: (next: NodeFormState) => void;
  onCoreTypeChange: (val: string) => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  const coreOptions = buildCoreSelectOptions(cores);
  return (
    <form className="wg-form" onSubmit={onSubmit}>
      {saveError ? (
        <div className="wg-banner wg-banner-error" role="alert">
          <span>{saveError}</span>
        </div>
      ) : null}

      <NodeDetailSettingsIdentityFields
        form={form}
        coreType={coreType}
        coreOptions={coreOptions}
        onFormChange={onFormChange}
        onCoreTypeChange={onCoreTypeChange}
      />

      <CoreSwitchCompatibilityBanners compat={compat} cores={cores} />
      <NodeDetailSettingsAddressFields form={form} onChange={onFormChange} />
      <NodeDetailSettingsProviderFields
        form={form}
        providers={providers}
        onChange={onFormChange}
      />

      <label className="wg-checkbox">
        <input
          id="wg-detail-set-enabled"
          type="checkbox"
          checked={form.enabled}
          onChange={(e) => onFormChange({ ...form, enabled: e.target.checked })}
        />
        {t("nodes.fieldEnabled")}
      </label>

      <div className="wg-modal-footer">
        <button
          id="wg-detail-set-save"
          type="submit"
          className="wg-btn wg-btn-primary wg-infra-cta-primary"
          disabled={saving || !compat.compatible}
        >
          {saving ? t("common.saving") : t("common.save")}
        </button>
      </div>
    </form>
  );
}

function NodeDetailSettingsHeader({ onOpenCoreConfig }: { onOpenCoreConfig: () => void }) {
  const { t } = useI18n();
  return (
    <div className="wg-card-header" style={{ marginBottom: 0 }}>
      <div>
        <h3 className="wg-detail-heading">{t("nodes.detail.settingsTabTitle")}</h3>
        <p className="wg-small wg-muted" style={{ margin: "2px 0 0" }}>
          {t("nodes.detail.settingsTabSubtitle")}
        </p>
      </div>
      <button
        id="wg-detail-set-go-core"
        type="button"
        className="wg-btn wg-btn-sm"
        onClick={onOpenCoreConfig}
      >
        {t("nodes.detail.goToCoreConfigBtn")}
      </button>
    </div>
  );
}

export function NodeDetailSettingsSection({
  api,
  node,
  cores,
  chains,
  nodes,
  providers,
  onSaved,
  onOpenCoreConfig
}: {
  api: WaygateApiClient;
  node: NodeDTO;
  cores?: CoreSpecDTO[];
  chains?: ChainDTO[];
  nodes?: NodeDTO[];
  providers?: ProviderDTO[];
  onSaved: () => Promise<void>;
  onOpenCoreConfig: () => void;
}) {
  const { t, lang } = useI18n();
  const toast = useToast();
  const initialCoreType = resolveNodeCoreType(node);
  const [form, setForm] = useState<NodeFormState>(() => nodeToFormState(node));
  const [coreType, setCoreType] = useState<string>(initialCoreType);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [confirmSwitchOpen, setConfirmSwitchOpen] = useState(false);

  const compat = checkCoreSwitchCompatibility({
    nodeId: node.id,
    currentCoreType: initialCoreType,
    nextCoreType: coreType,
    chains: chains ?? [],
    nodes: nodes && nodes.length > 0 ? nodes : [node],
    cores,
    lang
  });

  async function executeSave() {
    setSaving(true);
    setSaveError(null);
    try {
      const payload = buildDetailSettingsPatchPayload(form, coreType);
      await api.updateNode(node.id, payload);
      setConfirmSwitchOpen(false);
      toast.success(t("nodes.updateSuccess", { name: payload.name || node.name }));
      await onSaved();
    } catch (err) {
      const msg = err instanceof Error ? err.message : t("nodes.saveError");
      setSaveError(msg);
      toast.error(msg);
    } finally {
      setSaving(false);
    }
  }

  function handleSubmit(event: FormEvent) {
    event.preventDefault();
    if (!compat.compatible) {
      setSaveError(
        t("nodes.coreSwitchChainConflict", {
          to: resolveCoreDisplayName(compat.toCore, cores),
          chains: compat.conflictingChains.map((c) => c.chainName).join(", ")
        })
      );
      return;
    }
    if (compat.changed) {
      setConfirmSwitchOpen(true);
      return;
    }
    void executeSave();
  }

  return (
    <section
      className="wg-detail-section"
      aria-label={t("nodes.detail.settingsTabTitle")}
      data-testid="wg-node-detail-settings-tab"
    >
      <NodeDetailSettingsHeader onOpenCoreConfig={onOpenCoreConfig} />

      <NodeDetailSettingsForm
        form={form}
        coreType={coreType}
        cores={cores}
        providers={providers ?? []}
        compat={compat}
        saving={saving}
        saveError={saveError}
        onFormChange={setForm}
        onCoreTypeChange={(val) => {
          setCoreType(val);
          setSaveError(null);
        }}
        onSubmit={handleSubmit}
      />

      <ConfirmModal
        open={confirmSwitchOpen}
        title={t("nodes.coreSwitchConfirmTitle")}
        message={t("nodes.coreSwitchConfirmMessage", {
          name: form.name || node.name,
          from: resolveCoreDisplayName(compat.fromCore, cores),
          to: resolveCoreDisplayName(compat.toCore, cores)
        })}
        confirmLabel={saving ? t("common.saving") : t("nodes.coreSwitchConfirmBtn")}
        busy={saving}
        onConfirm={() => void executeSave()}
        onClose={() => setConfirmSwitchOpen(false)}
      />
    </section>
  );
}
