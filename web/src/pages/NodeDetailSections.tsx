import type {
  ChainDTO,
  MetricsTimeseriesDTO,
  NodeBoundProviderDTO,
  NodeDTO,
  NodeDetailDTO,
  NodeHostInfoDTO,
  IPFamily,
  TimeseriesRange
} from "../api/types";
import { ConfirmModal } from "../components/ConfirmModal";
import { RefreshIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { TimeSeriesChart } from "../components/TimeSeriesChart";
import { useI18n } from "../i18n";
import {
  formatBps,
  formatBytes,
  formatDateTime,
  formatPercent,
  shortHash
} from "../utils/format";
import { formatChainHopLabel } from "./chainsHelpers";
import { RANGES } from "./dashboardHelpers";
import { NodeTransportBadges } from "./NodesSections";
import {
  buildNodeDetailChartSeries,
  calcMemoryUsagePct,
  formatInterfaceAddresses,
  formatRotationStep,
  formatUptime,
  meterTone,
  resolveBoundProviderMetaEntries,
  resolveCapabilityBadges,
  resolveCertBadge,
  resolveProviderDomainNote
} from "./nodeDetailHelpers";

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

export function NodeHostInfoSection({
  hostInfo,
  loading,
  offlineMessage,
  onRefresh
}: {
  hostInfo: NodeHostInfoDTO | null;
  loading: boolean;
  offlineMessage: string | null;
  onRefresh: () => void;
}) {
  const { t } = useI18n();
  const osSummary = hostInfo
    ? [
        hostInfo.distro || hostInfo.os,
        hostInfo.os && hostInfo.distro ? `(${hostInfo.os})` : ""
      ]
        .filter(Boolean)
        .join(" ")
    : "—";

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

      {hostInfo ? (
        <>
          <div className="wg-detail-kv-grid">
            <div className="wg-summary-tile">
              <span className="wg-kpi-label">{t("nodes.detail.hostnameLabel")}</span>
              <strong className="wg-mono wg-detail-kv-value">
                {hostInfo.hostname || "—"}
              </strong>
            </div>
            <div className="wg-summary-tile">
              <span className="wg-kpi-label">{t("nodes.detail.osLabel")}</span>
              <strong className="wg-detail-kv-value">{osSummary}</strong>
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
              <span className="wg-kpi-label">{t("nodes.detail.cpuLabel")}</span>
              <strong className="wg-detail-kv-value">{hostInfo.cpu.model || "—"}</strong>
              <span className="wg-small wg-muted wg-tabular">
                {t("nodes.detail.cpuCoresValue", { cores: hostInfo.cpu.cores })}
              </span>
            </div>
            <div className="wg-summary-tile">
              <span className="wg-kpi-label">{t("nodes.detail.tcpCongestionLabel")}</span>
              <div>
                <span className="wg-badge wg-badge-info">
                  {hostInfo.tcp_congestion || "—"}
                </span>
              </div>
            </div>
            <div className="wg-summary-tile">
              <span className="wg-kpi-label">{t("nodes.detail.connectionsLabel")}</span>
              <strong className="wg-small wg-tabular">
                {t("nodes.detail.connectionsValue", {
                  total: hostInfo.connections.total,
                  tcp: hostInfo.connections.tcp,
                  udp: hostInfo.connections.udp
                })}
              </strong>
              {hostInfo.connections.tcp_time_wait !== undefined ? (
                <span className="wg-small wg-muted wg-tabular">
                  {t("nodes.detail.connectionsTimeWait", {
                    count: hostInfo.connections.tcp_time_wait
                  })}
                </span>
              ) : null}
            </div>
          </div>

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

export function NodeVpnContextSection({ detail }: { detail: NodeDetailDTO }) {
  const { t } = useI18n();
  const { xray_status: xray, mtls_cert: cert, chains } = detail;
  const certBadge = resolveCertBadge(cert, t);

  return (
    <section className="wg-detail-section" aria-label={t("nodes.detail.vpnTitle")}>
      <h3 className="wg-detail-heading">{t("nodes.detail.vpnTitle")}</h3>

      <div className="wg-grid-2">
        <div className="wg-summary-tile">
          <div className="wg-kv" style={{ justifyContent: "space-between" }}>
            <span className="wg-kpi-label">{t("nodes.detail.xrayLabel")}</span>
            <span className={`wg-badge ${xray.xray_up ? "wg-badge-ok" : "wg-badge-danger"}`}>
              {xray.xray_up ? t("dashboard.xrayUp") : t("dashboard.xrayDown")}
            </span>
          </div>
          <div className="wg-small">
            {t("nodes.detail.xrayVersionLabel")}:{" "}
            <strong className="wg-mono">{xray.last_xray_version || "—"}</strong>
          </div>
          <div className="wg-small">
            {t("nodes.detail.configHashLabel")}:{" "}
            <span className="wg-mono">{shortHash(xray.last_config_hash)}</span>
          </div>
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
  onOpenReboot
}: {
  node: NodeDTO;
  detail: NodeDetailDTO | null;
  busyAction: string | null;
  onSync: () => void;
  onRestart: () => void;
  onEdit: () => void;
  onOpenRotateIp: () => void;
  onOpenReboot: () => void;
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

      <div className="wg-btn-group">
        <button
          id="wg-node-detail-sync"
          type="button"
          className="wg-btn wg-btn-info wg-btn-sm"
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
            className="wg-btn wg-btn-primary wg-btn-sm"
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
