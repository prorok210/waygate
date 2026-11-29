import { ApiError } from "../api/client";
import type {
  MetricsTimeseriesDTO,
  NodeBoundProviderDTO,
  NodeDTO,
  NodeDetailDTO,
  NodeHostInfoDTO,
  NodeMTLSCertDTO,
  NodeRotateIPResponse,
  ProviderCategory,
  ProviderDTO,
  TimeseriesPointDTO
} from "../api/types";
import type { ChartSeries } from "../components/TimeSeriesChart";
import type { SelectOption } from "../components/Select";
import type { I18nKey, Lang, TranslateFn } from "../i18n";

const ROTATION_STEP_KEYS: Record<string, I18nKey> = {
  poweroff: "nodes.rotationSteps.poweroff",
  unassign_primary_ip: "nodes.rotationSteps.unassign_primary_ip",
  delete_primary_ip: "nodes.rotationSteps.delete_primary_ip",
  create_primary_ip: "nodes.rotationSteps.create_primary_ip",
  assign_primary_ip: "nodes.rotationSteps.assign_primary_ip",
  poweron: "nodes.rotationSteps.poweron",
  allocate_ip: "nodes.rotationSteps.allocate_ip",
  assign_ip: "nodes.rotationSteps.assign_ip",
  release_ip: "nodes.rotationSteps.release_ip"
};

export function meterTone(pct: number): string {
  if (!Number.isFinite(pct) || pct < 75) {
    return "";
  }
  if (pct >= 90) {
    return "is-danger";
  }
  return "is-warn";
}

export function calcMemoryUsagePct(used: number, total: number): number {
  if (!Number.isFinite(total) || total <= 0 || !Number.isFinite(used) || used <= 0) {
    return 0;
  }
  return Math.min(100, (used / total) * 100);
}

export function formatUptime(uptimeSec: number, t: TranslateFn): string {
  if (!Number.isFinite(uptimeSec) || uptimeSec < 0) {
    return "—";
  }
  const totalMinutes = Math.floor(uptimeSec / 60);
  const days = Math.floor(totalMinutes / (60 * 24));
  const hours = Math.floor((totalMinutes % (60 * 24)) / 60);
  const mins = totalMinutes % 60;
  if (days > 0) {
    return t("nodes.detail.uptimeDaysHours", { days, hours });
  }
  if (hours > 0) {
    return t("nodes.detail.uptimeHoursMins", { hours, mins });
  }
  return t("nodes.detail.uptimeMins", { mins });
}

export function formatHostInfoError(
  err: unknown,
  t: TranslateFn
): { offline: boolean; message: string } {
  const rawMessage = err instanceof Error ? err.message : String(err);
  if (
    err instanceof ApiError &&
    (err.status === 502 || err.status === 503 || err.code === "node_hostinfo_failed")
  ) {
    return {
      offline: true,
      message: t("nodes.detail.hostInfoOffline", { error: rawMessage })
    };
  }
  return {
    offline: false,
    message: t("nodes.detail.hostInfoError", { error: rawMessage })
  };
}

export function resolveCertBadge(
  cert: NodeMTLSCertDTO,
  t: TranslateFn
): { cls: string; label: string } {
  switch (cert.status) {
    case "valid":
      return { cls: "wg-badge-ok", label: t("nodes.detail.certStatus_valid") };
    case "expiring_soon":
      return { cls: "wg-badge-warn", label: t("nodes.detail.certStatus_expiring_soon") };
    case "expired":
      return { cls: "wg-badge-danger", label: t("nodes.detail.certStatus_expired") };
    case "unavailable":
    default:
      return { cls: "", label: t("nodes.detail.certStatus_unavailable") };
  }
}

export function formatRotationStep(step: string, t: TranslateFn): string {
  const key = Object.prototype.hasOwnProperty.call(ROTATION_STEP_KEYS, step)
    ? ROTATION_STEP_KEYS[step]
    : undefined;
  if (key) {
    return t(key);
  }
  return step.replace(/_/g, " ");
}

export function buildNodeDetailChartSeries(
  points: TimeseriesPointDTO[],
  t: TranslateFn
): {
  timestamps: number[];
  cpuSeries: ChartSeries[];
  ramSeries: ChartSeries[];
  netSeries: ChartSeries[];
} {
  const timestamps = points.map((p) => p.ts);
  const cpuSeries: ChartSeries[] = [
    {
      id: "cpu",
      label: t("dashboard.cpu"),
      color: "var(--info)",
      values: points.map((p) => p.cpu_pct)
    }
  ];
  const ramSeries: ChartSeries[] = [
    {
      id: "ram",
      label: t("dashboard.ram"),
      color: "var(--purple)",
      values: points.map((p) =>
        p.mem_total_bytes > 0 ? (p.mem_used_bytes / p.mem_total_bytes) * 100 : 0
      )
    }
  ];
  const netSeries: ChartSeries[] = [
    {
      id: "rx",
      label: "Rx",
      color: "var(--accent)",
      values: points.map((p) => p.net_rx_bps)
    },
    {
      id: "tx",
      label: "Tx",
      color: "var(--warn)",
      values: points.map((p) => p.net_tx_bps)
    }
  ];
  return { timestamps, cpuSeries, ramSeries, netSeries };
}

export function filterProvidersByCategory(
  providers: ProviderDTO[],
  category: ProviderCategory
): ProviderDTO[] {
  if (category === "dns") {
    return providers.filter((p) => p.category === "dns" || p.kind === "cloudflare");
  }
  return providers.filter((p) => p.category !== "dns" && p.kind !== "cloudflare");
}

export function buildNodeProviderSelectOptions(
  providers: ProviderDTO[],
  emptyLabel: string
): SelectOption[] {
  return [
    { value: "", label: emptyLabel },
    ...providers.map((p) => ({
      value: String(p.id),
      label: p.name,
      badge: p.kind
    }))
  ];
}

export function resolveBoundProviderMetaEntries(
  meta: Record<string, string> | undefined
): Array<[string, string]> {
  if (!meta) {
    return [];
  }
  return Object.entries(meta)
    .filter(([, value]) => typeof value === "string" && value.trim() !== "")
    .sort(([a], [b]) => a.localeCompare(b));
}

export function resolveProviderDomainNote(
  detail: NodeDetailDTO | null,
  node: NodeDTO
): string | null {
  const recordName = detail?.dns_provider?.meta?.record_name?.trim() ?? "";
  if (recordName) {
    return recordName;
  }
  const pubDomain = (detail?.node.public_domain ?? node.public_domain ?? "").trim();
  return pubDomain || null;
}

export function formatRotateIPToast(
  res: NodeRotateIPResponse,
  t: TranslateFn
): { level: "success" | "warning"; message: string } {
  const parts: string[] = [
    t("nodes.detail.rotateIpSuccess", {
      family: res.family.toUpperCase(),
      oldIp: res.old_ip || "—",
      newIp: res.new_ip
    })
  ];
  let hasWarning = false;
  if (res.dns_updated && res.dns_domain) {
    parts.push(t("nodes.detail.rotateIpDnsUpdated", { domain: res.dns_domain }));
  }
  if (res.dns_error) {
    hasWarning = true;
    parts.push(t("nodes.detail.rotateIpDnsWarn", { error: res.dns_error }));
  }
  if (res.reconcile_error) {
    hasWarning = true;
    parts.push(t("nodes.detail.rotateIpReconcileWarn", { error: res.reconcile_error }));
  }
  return {
    level: hasWarning ? "warning" : "success",
    message: parts.join(" ")
  };
}

export function resolveCapabilityBadges(
  provider: NodeBoundProviderDTO,
  t: TranslateFn
): Array<{ label: string; cls: string }> {
  const badges: Array<{ label: string; cls: string }> = [];
  if (provider.capabilities.can_rotate_ip) {
    badges.push({ label: t("nodes.detail.capRotateIp"), cls: "wg-badge-info" });
  }
  if (provider.capabilities.can_reboot_server) {
    badges.push({ label: t("nodes.detail.capRebootServer"), cls: "wg-badge-warn" });
  }
  if (provider.capabilities.can_manage_dns) {
    badges.push({ label: t("nodes.detail.capManageDns"), cls: "wg-badge-ok" });
  }
  if (provider.capabilities.requires_manual_ip && badges.length === 0) {
    badges.push({ label: t("nodes.detail.capStaticIp"), cls: "" });
  }
  return badges;
}

export interface RowKeyDownEventLike {
  key: string;
  target: unknown;
  currentTarget: unknown;
  preventDefault: () => void;
}

export function handleClickableRowKeyDown(
  event: RowKeyDownEventLike,
  onActivate: () => void
): boolean {
  if (event.target !== event.currentTarget) {
    return false;
  }
  if (event.key === "Enter" || event.key === " ") {
    event.preventDefault();
    onActivate();
    return true;
  }
  return false;
}

export function findProviderNameById(
  providers: ProviderDTO[],
  id: number | null | undefined
): string | null {
  if (!id) {
    return null;
  }
  const found = providers.find((p) => p.id === id);
  return found ? found.name : `#${id}`;
}

export function formatInterfaceAddresses(
  iface: NodeHostInfoDTO["interfaces"][number]
): string {
  const addrs = [...(iface.ipv4 ?? []), ...(iface.ipv6 ?? [])];
  return addrs.length > 0 ? addrs.join(", ") : "—";
}

export interface LiveTelemetrySnapshot {
  cpuPct: number | null;
  ramPct: number | null;
  ramUsedBytes: number | null;
  ramTotalBytes: number | null;
  netRxBps: number | null;
  netTxBps: number | null;
}

export function resolveLiveTelemetrySnapshot(
  hostInfo: NodeHostInfoDTO | null,
  detail: NodeDetailDTO | null,
  timeseries: MetricsTimeseriesDTO | null
): LiveTelemetrySnapshot {
  const points = timeseries?.points ?? [];
  const lastPoint = points.length > 0 ? points[points.length - 1] : null;
  const src = detail?.latest_metrics ?? lastPoint;

  const ramTotalBytes = hostInfo?.memory.ram_total_bytes ?? src?.mem_total_bytes ?? null;
  const ramUsedBytes = hostInfo?.memory.ram_used_bytes ?? src?.mem_used_bytes ?? null;
  const ramPct =
    ramUsedBytes !== null && ramTotalBytes !== null && ramTotalBytes > 0
      ? calcMemoryUsagePct(ramUsedBytes, ramTotalBytes)
      : null;

  return {
    cpuPct: src ? src.cpu_pct : null,
    ramPct,
    ramUsedBytes,
    ramTotalBytes,
    netRxBps: src ? src.net_rx_bps : null,
    netTxBps: src ? src.net_tx_bps : null
  };
}

export interface FailClosedStatusInfo {
  tone: "healthy" | "warn" | "danger";
  label: string;
  detail: string;
}

export function resolveFailClosedStatus(
  node: NodeDTO,
  detail: NodeDetailDTO | null,
  lang: Lang
): FailClosedStatusInfo {
  const lastError = (detail?.xray_status.last_error || node.last_error || "").trim();
  if (lastError) {
    return {
      tone: "danger",
      label: lang === "ru" ? "Ошибка fail-closed" : "Fail-closed error",
      detail: lastError
    };
  }
  const configHash = (
    detail?.xray_status.last_config_hash ||
    node.last_config_hash ||
    ""
  ).trim();
  const isUp = detail ? detail.xray_status.xray_up : Boolean(node.last_seen_at);
  if (node.enabled && isUp && configHash) {
    return {
      tone: "healthy",
      label: lang === "ru" ? "Fail-closed валиден" : "Fail-closed valid",
      detail: configHash
    };
  }
  return {
    tone: "warn",
    label: lang === "ru" ? "Ожидает проверки" : "Pending validation",
    detail: !node.enabled
      ? lang === "ru"
        ? "Узел отключён"
        : "Node disabled"
      : lang === "ru"
        ? "Нет подтверждённого хеша конфигурации"
        : "No validated config hash yet"
  };
}
