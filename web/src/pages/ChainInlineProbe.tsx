import type { CSSProperties } from "react";
import type {
  ChainDTO,
  ChainHopDTO,
  ChainHopProbeResultDTO,
  ChainProbeResultDTO,
  GatewayDTO
} from "../api/types";
import { AlertIcon, CloseIcon } from "../components/Icons";
import { InlineActivityBadge } from "../components/InlineActivity";
import { useI18n } from "../i18n";
import { formatRtt } from "../utils/format";
import { CHAIN_HIGH_LATENCY_MS } from "./chainsHelpers";

export type InlineProbeState =
  "idle" | "probing" | "ok" | "degraded" | "fail" | "skipped-wg0" | "skipped-fail";

function resolveHopProbeState(
  probing: boolean,
  probe?: ChainHopProbeResultDTO
): InlineProbeState {
  if (probing) {
    return "probing";
  }
  if (!probe) {
    return "idle";
  }
  if (probe.skipped) {
    return probe.ok ? "skipped-wg0" : "skipped-fail";
  }
  if (!probe.ok) {
    return "fail";
  }
  return probe.rtt_ms >= CHAIN_HIGH_LATENCY_MS ? "degraded" : "ok";
}

function resolveEgressProbeState(
  probing: boolean,
  gatewayProbe?: ChainProbeResultDTO["gateway_probe"]
): InlineProbeState {
  if (probing) {
    return "probing";
  }
  if (!gatewayProbe) {
    return "idle";
  }
  if (!gatewayProbe.ok && gatewayProbe.error?.startsWith("skipped:")) {
    return "skipped-fail";
  }
  if (!gatewayProbe.ok) {
    return "fail";
  }
  return gatewayProbe.rtt_ms >= CHAIN_HIGH_LATENCY_MS ? "degraded" : "ok";
}

function stateToDataAttr(state: InlineProbeState): string {
  if (state === "skipped-wg0" || state === "skipped-fail") {
    return "skipped";
  }
  return state;
}

function stateToClass(state: InlineProbeState): string {
  switch (state) {
    case "probing":
      return "is-probing";
    case "ok":
      return "is-ok";
    case "degraded":
      return "is-degraded";
    case "fail":
      return "is-fail";
    case "skipped-wg0":
      return "is-skipped is-skipped-wg0";
    case "skipped-fail":
      return "is-skipped is-skipped-fail";
    default:
      return "is-idle";
  }
}

function InlineEdgeSvg({ state, delayMs = 0 }: { state: InlineProbeState; delayMs?: number }) {
  const isFail = state === "fail";
  const lineStyle: CSSProperties | undefined =
    state === "probing" && delayMs > 0 ? { animationDelay: `${delayMs}ms` } : undefined;

  return (
    <svg className="wg-route-arrow-svg" viewBox="0 0 72 14" aria-hidden="true">
      <line className="wg-route-line-base" x1="4" y1="7" x2="60" y2="7" />
      <line className="wg-route-line" x1="4" y1="7" x2="60" y2="7" style={lineStyle} />
      {isFail ? (
        <g className="wg-route-fail-mark">
          <circle cx="31" cy="7" r="5.5" />
          <line x1="28.3" y1="4.3" x2="33.7" y2="9.7" />
          <line x1="33.7" y1="4.3" x2="28.3" y2="9.7" />
        </g>
      ) : (
        <circle className="wg-route-dot" cx="5" cy="7" r="2.6" />
      )}
      <polygon className="wg-route-arrow-head" points="58,3 70,7 58,11" />
    </svg>
  );
}

function InlineProbeResultPill({
  state,
  rttMs,
  error
}: {
  state: InlineProbeState;
  rttMs?: number;
  error?: string;
}) {
  const { t } = useI18n();
  if (state === "ok") {
    return (
      <span className="wg-route-status-pill is-ok wg-tabular">
        {t("chains.probeOk", { rtt: formatRtt(rttMs ?? 0) })}
      </span>
    );
  }
  if (state === "degraded") {
    return (
      <span className="wg-route-status-pill is-degraded wg-tabular">
        {t("chains.probeOk", { rtt: formatRtt(rttMs ?? 0) })}
      </span>
    );
  }
  if (state === "fail") {
    return (
      <span
        className="wg-route-status-pill is-fail"
        title={error || t("chains.probeOverallFail")}
      >
        <AlertIcon size={11} />
        {t("chains.probeOverallFail")}
      </span>
    );
  }
  if (state === "skipped-wg0") {
    return <span className="wg-route-status-pill is-info">{t("chains.probeSkipped")}</span>;
  }
  if (state === "skipped-fail") {
    return (
      <span className="wg-route-status-pill is-warn" title={error}>
        {t("chains.probeSkippedFailure")}
      </span>
    );
  }
  return null;
}

function buildEdgeTitle(
  hopProbe: ChainHopProbeResultDTO | undefined,
  t: ReturnType<typeof useI18n>["t"]
): string | undefined {
  if (!hopProbe) {
    return undefined;
  }
  const parts = [
    hopProbe.target || "",
    hopProbe.via_gateway_name
      ? t("chains.probeViaGateway", { name: hopProbe.via_gateway_name })
      : "",
    hopProbe.error || ""
  ].filter(Boolean);
  return parts.length > 0 ? parts.join(" · ") : undefined;
}

export function ChainInlineEdge({
  hop,
  hopIndex,
  probing,
  hopProbe,
  compact = false
}: {
  hop: Pick<ChainHopDTO, "hop_order" | "transit_family">;
  hopIndex: number;
  probing: boolean;
  hopProbe?: ChainHopProbeResultDTO;
  compact?: boolean;
}) {
  const { t } = useI18n();
  const state = resolveHopProbeState(probing, hopProbe);
  const family = hopProbe?.transit_family ?? hop.transit_family;
  const edgeClass = `wg-route-edge ${stateToClass(state)}${compact ? " is-compact" : ""}`;
  const viaName = !probing ? hopProbe?.via_gateway_name : undefined;
  const targetLabel = !compact && !probing ? hopProbe?.target : undefined;

  return (
    <span
      className={edgeClass}
      data-probe-hop={hop.hop_order}
      data-probe-state={stateToDataAttr(state)}
      title={buildEdgeTitle(hopProbe, t)}
    >
      <span className="wg-route-edge-meta">
        <span className={`wg-route-family-chip ${family === "auto" ? "is-auto" : ""}`.trim()}>
          {family}
        </span>
        {viaName ? (
          <span className="wg-route-via-chip">
            {t("chains.probeViaGateway", { name: viaName })}
          </span>
        ) : null}
        <InlineProbeResultPill
          state={state}
          rttMs={hopProbe?.rtt_ms}
          error={hopProbe?.error}
        />
      </span>
      <InlineEdgeSvg state={state} delayMs={Math.max(0, hopIndex - 1) * 120} />
      {targetLabel ? (
        <span className="wg-route-edge-target wg-mono">{targetLabel}</span>
      ) : null}
    </span>
  );
}

function EgressProbeEdge({
  egressState,
  delayMs,
  gatewayProbe
}: {
  egressState: InlineProbeState;
  delayMs: number;
  gatewayProbe?: ChainProbeResultDTO["gateway_probe"];
}) {
  const title = gatewayProbe
    ? gatewayProbe.error || gatewayProbe.egress_ip || undefined
    : undefined;
  return (
    <span
      className={`wg-route-edge is-compact ${stateToClass(egressState)}`}
      data-probe-hop="egress"
      data-probe-state={stateToDataAttr(egressState)}
      title={title}
    >
      <span className="wg-route-edge-meta">
        <InlineProbeResultPill
          state={egressState}
          rttMs={gatewayProbe?.rtt_ms}
          error={gatewayProbe?.error}
        />
      </span>
      <InlineEdgeSvg state={egressState} delayMs={delayMs} />
    </span>
  );
}

function GatewayEgressProbeContent({
  chain,
  gatewayById,
  probing,
  gatewayProbe
}: {
  chain: ChainDTO;
  gatewayById: Map<number, GatewayDTO>;
  probing: boolean;
  gatewayProbe?: ChainProbeResultDTO["gateway_probe"];
}) {
  const { t } = useI18n();
  const egressState = resolveEgressProbeState(probing, gatewayProbe);
  const gwName =
    chain.gateway_id != null
      ? (gatewayById.get(chain.gateway_id)?.name ?? `#${chain.gateway_id}`)
      : "—";
  const egressIp = !probing && gatewayProbe ? gatewayProbe.egress_ip : "";
  const egressError = !probing && gatewayProbe && !gatewayProbe.ok ? gatewayProbe.error : "";

  return (
    <div className="wg-egress-probe-cell">
      <div className="wg-kv">
        {probing || gatewayProbe ? (
          <EgressProbeEdge
            egressState={egressState}
            delayMs={chain.hops.length * 120}
            gatewayProbe={gatewayProbe}
          />
        ) : null}
        <span className="wg-egress-target-group">
          <span className="wg-infra-pill is-purple">{t("chains.egressGateway")}</span>
          <span className="wg-small wg-mono">{gwName}</span>
        </span>
      </div>
      {egressIp ? (
        <div className="wg-small wg-mono wg-muted" style={{ marginTop: 3 }}>
          {egressIp}
        </div>
      ) : null}
      {egressError ? (
        <div className="wg-route-error-caption" role="note" title={egressError}>
          {egressError}
        </div>
      ) : null}
    </div>
  );
}

export function ChainInlineEgressCell({
  chain,
  gatewayById,
  probing,
  probeResult
}: {
  chain: ChainDTO;
  gatewayById: Map<number, GatewayDTO>;
  probing: boolean;
  probeResult?: ChainProbeResultDTO;
}) {
  const { t } = useI18n();
  if (chain.egress_mode === "gateway") {
    return (
      <GatewayEgressProbeContent
        chain={chain}
        gatewayById={gatewayById}
        probing={probing}
        gatewayProbe={probeResult?.gateway_probe}
      />
    );
  }
  if (chain.egress_mode === "blackhole") {
    return <span className="wg-infra-pill is-danger">{t("chains.egressBlackhole")}</span>;
  }
  return <span className="wg-infra-pill is-healthy">{t("chains.egressDirect")}</span>;
}

function resolveTopLevelProbeError(
  chain: ChainDTO,
  probeResult: ChainProbeResultDTO | undefined,
  hasFailedHops: boolean
): string | null {
  if (!probeResult || probeResult.ok || hasFailedHops || !probeResult.error) {
    return null;
  }
  const egressErrorShown =
    chain.egress_mode === "gateway" &&
    Boolean(
      probeResult.gateway_probe &&
      !probeResult.gateway_probe.ok &&
      probeResult.gateway_probe.error
    );
  return egressErrorShown ? null : probeResult.error;
}

export function ChainRowProbeFooter({
  chain,
  probing,
  probeResult,
  onClearProbe
}: {
  chain: ChainDTO;
  probing: boolean;
  probeResult?: ChainProbeResultDTO;
  onClearProbe: (chainId: number) => void;
}) {
  const { t } = useI18n();
  const failedHops = probeResult
    ? probeResult.hops.filter((h) => !h.ok && !h.skipped && h.error)
    : [];
  const topLevelError = resolveTopLevelProbeError(chain, probeResult, failedHops.length > 0);

  return (
    <div className="wg-route-meta-footer">
      <div className="wg-kv wg-small wg-muted">
        <span className="wg-mono">
          {chain.entry_port > 0
            ? t("chains.entryPortBadge", { port: chain.entry_port })
            : t("chains.entryPortDefault")}
        </span>
        {probing ? (
          <InlineActivityBadge label={t("chains.probingButton")} compact />
        ) : probeResult ? (
          <>
            <span
              className={`wg-route-status-pill ${probeResult.ok ? "is-ok" : "is-fail"}`}
              data-chain-probe-summary={probeResult.ok ? "ok" : "fail"}
            >
              {probeResult.ok ? t("chains.probeOverallOk") : t("chains.probeOverallFail")}
            </span>
            <button
              type="button"
              className="wg-route-clear-btn"
              aria-label={t("chains.clearProbeStatusAria", { name: chain.name })}
              title={t("common.close")}
              onClick={() => onClearProbe(chain.id)}
            >
              <CloseIcon size={11} />
            </button>
          </>
        ) : null}
      </div>

      {!probing && failedHops.length > 0 ? (
        <div className="wg-route-errors-list">
          {failedHops.map((hop) => (
            <div
              key={`err-${hop.hop_order}`}
              className="wg-route-error-caption"
              role="note"
              title={hop.error}
            >
              <AlertIcon size={12} />
              <span>
                {hop.target ? <code className="wg-mono">{hop.target}</code> : null}
                {hop.target ? " — " : ""}
                {hop.error}
              </span>
            </div>
          ))}
        </div>
      ) : null}

      {!probing && topLevelError ? (
        <div className="wg-route-error-caption" role="note" title={topLevelError}>
          <AlertIcon size={12} />
          <span>{topLevelError}</span>
        </div>
      ) : null}
    </div>
  );
}

export function ChainLinkLegend() {
  const { lang } = useI18n();
  return (
    <footer
      className="wg-infra-legend-bar"
      aria-label={lang === "ru" ? "Легенда статусов линков" : "Link status legend"}
    >
      <span className="wg-infra-legend-title">
        {lang === "ru" ? "Статус линка" : "Link Status"}
      </span>
      <span className="wg-infra-legend-item">
        <svg className="wg-infra-legend-swatch" viewBox="0 0 28 12" aria-hidden="true">
          <circle cx="4" cy="6" r="2.4" fill="var(--infra-healthy)" />
          <line x1="6" y1="6" x2="21" y2="6" stroke="var(--infra-healthy)" strokeWidth="2" />
          <polygon points="20,3 27,6 20,9" fill="var(--infra-healthy)" />
        </svg>
        <span>{lang === "ru" ? "Рабочий линк (<120 мс)" : "Working link (<120 ms)"}</span>
      </span>
      <span className="wg-infra-legend-item">
        <svg className="wg-infra-legend-swatch" viewBox="0 0 28 12" aria-hidden="true">
          <circle cx="4" cy="6" r="2.4" fill="var(--infra-warn)" />
          <line x1="6" y1="6" x2="21" y2="6" stroke="var(--infra-warn)" strokeWidth="2" />
          <polygon points="20,3 27,6 20,9" fill="var(--infra-warn)" />
        </svg>
        <span>{lang === "ru" ? "Высокая задержка (>120 мс)" : "High latency (>120 ms)"}</span>
      </span>
      <span className="wg-infra-legend-item">
        <svg className="wg-infra-legend-swatch" viewBox="0 0 28 12" aria-hidden="true">
          <line
            x1="2"
            y1="6"
            x2="21"
            y2="6"
            stroke="var(--infra-danger)"
            strokeWidth="2"
            strokeDasharray="3 3"
          />
          <polygon points="20,3 27,6 20,9" fill="var(--infra-danger)" />
        </svg>
        <span>{lang === "ru" ? "Сбой / недоступен" : "Broken / unreachable"}</span>
      </span>
      <span className="wg-infra-legend-item">
        <svg className="wg-infra-legend-swatch" viewBox="0 0 28 12" aria-hidden="true">
          <circle cx="4" cy="6" r="2.2" fill="var(--infra-muted)" />
          <line x1="6" y1="6" x2="21" y2="6" stroke="var(--infra-muted)" strokeWidth="1.8" />
          <polygon points="20,3 27,6 20,9" fill="var(--infra-muted)" />
        </svg>
        <span>{lang === "ru" ? "Не проверен" : "Unprobed"}</span>
      </span>
    </footer>
  );
}
