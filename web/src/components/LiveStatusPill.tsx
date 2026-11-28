import type { SSEStreamStatus } from "../api/types";
import { useI18n } from "../i18n";
import { formatLocalClock } from "../utils/format";

export interface LiveStatusPillProps {
  liveEnabled: boolean;
  status?: SSEStreamStatus;
  lastUpdatedAt: number | null;
  onToggleLive: () => void;
}

export function LiveStatusPill({
  liveEnabled,
  status,
  lastUpdatedAt,
  onToggleLive
}: LiveStatusPillProps) {
  const { t } = useI18n();
  const effectiveStatus: SSEStreamStatus = !liveEnabled ? "paused" : (status ?? "live");
  const clock = formatLocalClock(lastUpdatedAt);
  const stateClass =
    effectiveStatus === "live"
      ? "is-live"
      : effectiveStatus === "reconnecting"
        ? "is-reconnecting"
        : "";
  const label =
    effectiveStatus === "live"
      ? t("monitoring.liveOn")
      : effectiveStatus === "reconnecting"
        ? t("monitoring.liveReconnecting")
        : t("monitoring.livePaused");

  return (
    <button
      type="button"
      className={`wg-live-pill ${stateClass}`.trim()}
      aria-pressed={liveEnabled}
      aria-label={t("monitoring.liveToggleAria")}
      onClick={onToggleLive}
    >
      <span className="wg-live-dot" aria-hidden="true" />
      <span>{label}</span>
      {clock ? <span className="wg-live-time wg-mono wg-tabular">{clock}</span> : null}
    </button>
  );
}
