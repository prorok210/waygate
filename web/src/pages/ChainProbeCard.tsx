import type {
  ChainDTO,
  ChainHopKind,
  ChainHopProbeResultDTO,
  ChainProbeResultDTO
} from "../api/types";
import { AlertIcon, CloseIcon, GlobeIcon, ServerIcon } from "../components/Icons";
import { useI18n } from "../i18n";
import { formatRtt } from "../utils/format";
import { formatChainHopLabel, formatProbeEndpointLabel } from "./chainsHelpers";

function getEdgeStateClass(ok: boolean, skipped?: boolean): string {
  if (skipped) {
    return ok ? "is-skipped is-skipped-wg0" : "is-skipped is-skipped-fail";
  }
  return ok ? "is-ok" : "is-fail";
}

function ProbeEndpointTile({
  label,
  kind,
  stateClass
}: {
  label: string;
  kind: ChainHopKind | "egress";
  stateClass: string;
}) {
  const { t } = useI18n();
  const kindClass =
    kind === "gateway" ? "is-gateway" : kind === "egress" ? "is-egress" : "is-node";
  const kindLabel =
    kind === "gateway"
      ? t("chains.hopKindGateway")
      : kind === "egress"
        ? t("chains.probeEgressTarget")
        : t("chains.hopKindNode");

  return (
    <div className={`wg-probe-node ${kindClass} ${stateClass}`}>
      <div className="wg-probe-node-icon">
        {kind === "node" ? <ServerIcon size={15} /> : <GlobeIcon size={15} />}
      </div>
      <div className="wg-probe-node-body">
        <span className="wg-probe-node-kind">{kindLabel}</span>
        <strong className="wg-probe-node-name wg-mono">{label}</strong>
      </div>
    </div>
  );
}

function ProbeAnimatedArrow({ stateClass }: { stateClass: string }) {
  const isFail = stateClass.includes("is-fail");
  return (
    <svg className="wg-probe-svg" viewBox="0 0 132 28" aria-hidden="true">
      <line className="wg-probe-line-base" x1="4" y1="14" x2="118" y2="14" />
      <line className="wg-probe-line" x1="4" y1="14" x2="118" y2="14" />
      {isFail ? (
        <g className="wg-probe-fail-mark">
          <circle cx="64" cy="14" r="7" />
          <line x1="60.5" y1="10.5" x2="67.5" y2="17.5" />
          <line x1="67.5" y1="10.5" x2="60.5" y2="17.5" />
        </g>
      ) : null}
      <polygon className="wg-probe-arrow" points="116,8 128,14 116,20" />
    </svg>
  );
}

function ProbeStatusPill({
  ok,
  skipped,
  rttMs,
  error
}: {
  ok: boolean;
  skipped?: boolean;
  rttMs: number;
  error?: string;
}) {
  const { t } = useI18n();
  if (skipped) {
    return (
      <span className={`wg-badge ${ok ? "wg-badge-info" : "wg-badge-warn"}`}>
        {ok ? t("chains.probeSkipped") : t("chains.probeSkippedFailure")}
      </span>
    );
  }
  if (ok) {
    return (
      <span className="wg-badge wg-badge-ok">
        {t("chains.probeOk", { rtt: formatRtt(rttMs) })}
      </span>
    );
  }
  return (
    <span className="wg-badge wg-badge-danger" title={error || t("chains.probeOverallFail")}>
      <AlertIcon size={12} />
      {t("chains.probeOverallFail")}
    </span>
  );
}

function ChainProbeEdge({ hop }: { hop: ChainHopProbeResultDTO }) {
  const { t } = useI18n();
  const stateClass = getEdgeStateClass(hop.ok, hop.skipped);
  const showErrorDetail = Boolean(hop.error && (!hop.ok || hop.skipped));

  return (
    <div
      className={`wg-probe-edge ${stateClass}`}
      data-probe-hop={hop.hop_order}
      data-probe-state={hop.skipped ? "skipped" : hop.ok ? "ok" : "fail"}
    >
      <div className="wg-probe-edge-meta">
        <span className={`wg-badge ${hop.transit_family === "auto" ? "wg-badge-purple" : ""}`}>
          {hop.transit_family}
        </span>
        {hop.via_gateway_name ? (
          <span className="wg-badge wg-badge-purple">
            {t("chains.probeViaGateway", { name: hop.via_gateway_name })}
          </span>
        ) : null}
      </div>

      <ProbeAnimatedArrow stateClass={stateClass} />

      <div className="wg-probe-edge-status">
        <ProbeStatusPill
          ok={hop.ok}
          skipped={hop.skipped}
          rttMs={hop.rtt_ms}
          error={hop.error}
        />
        {hop.target ? <span className="wg-probe-target wg-mono">{hop.target}</span> : null}
      </div>

      {showErrorDetail && hop.error ? (
        <div
          className="wg-probe-error-note"
          role="note"
          tabIndex={0}
          aria-label={t("chains.probeErrorTooltipLabel", { error: hop.error })}
          title={hop.error}
        >
          <span className="wg-probe-error-text">{hop.error}</span>
          <span className="wg-probe-tooltip" role="tooltip">
            {hop.error}
          </span>
        </div>
      ) : null}
    </div>
  );
}

function ChainProbeEgressStep({
  gatewayProbe
}: {
  gatewayProbe: NonNullable<ChainProbeResultDTO["gateway_probe"]>;
}) {
  const { t } = useI18n();
  const isSkipped = Boolean(!gatewayProbe.ok && gatewayProbe.error?.startsWith("skipped:"));
  const stateClass = getEdgeStateClass(gatewayProbe.ok, isSkipped);

  return (
    <>
      <div
        className={`wg-probe-edge ${stateClass}`}
        data-probe-hop="egress"
        data-probe-state={isSkipped ? "skipped" : gatewayProbe.ok ? "ok" : "fail"}
      >
        <div className="wg-probe-edge-meta">
          <span className="wg-badge wg-badge-purple">{t("chains.probeGatewayLabel")}</span>
        </div>
        <ProbeAnimatedArrow stateClass={stateClass} />
        <div className="wg-probe-edge-status">
          <ProbeStatusPill
            ok={gatewayProbe.ok}
            skipped={isSkipped}
            rttMs={gatewayProbe.rtt_ms}
            error={gatewayProbe.error}
          />
          {gatewayProbe.egress_ip ? (
            <span className="wg-probe-target wg-mono">{gatewayProbe.egress_ip}</span>
          ) : null}
        </div>
        {!gatewayProbe.ok && gatewayProbe.error ? (
          <div
            className="wg-probe-error-note"
            role="note"
            tabIndex={0}
            aria-label={t("chains.probeErrorTooltipLabel", { error: gatewayProbe.error })}
            title={gatewayProbe.error}
          >
            <span className="wg-probe-error-text">{gatewayProbe.error}</span>
            <span className="wg-probe-tooltip" role="tooltip">
              {gatewayProbe.error}
            </span>
          </div>
        ) : null}
      </div>
      <ProbeEndpointTile
        label={gatewayProbe.egress_ip || t("chains.probeEgressTarget")}
        kind="egress"
        stateClass={stateClass}
      />
    </>
  );
}

function ChainProbeDiagram({
  result,
  chain
}: {
  result: ChainProbeResultDTO;
  chain?: ChainDTO;
}) {
  const { t } = useI18n();
  const sortedHops = [...result.hops].sort((a, b) => a.hop_order - b.hop_order);

  if (sortedHops.length === 0 && !result.gateway_probe) {
    return null;
  }

  const firstHop = sortedHops[0];
  const fallbackEntryHop =
    !firstHop && chain
      ? [...chain.hops].sort((a, b) => a.hop_order - b.hop_order)[0]
      : undefined;

  return (
    <div
      className="wg-probe-diagram-scroll"
      role="region"
      aria-label={t("chains.probeDiagramAria")}
    >
      <div className="wg-probe-diagram">
        {firstHop ? (
          <ProbeEndpointTile
            label={formatProbeEndpointLabel(firstHop, "from")}
            kind={firstHop.from_kind}
            stateClass="is-ok"
          />
        ) : fallbackEntryHop ? (
          <ProbeEndpointTile
            label={formatChainHopLabel(fallbackEntryHop)}
            kind={fallbackEntryHop.kind === "gateway" ? "gateway" : "node"}
            stateClass="is-ok"
          />
        ) : null}

        {sortedHops.map((hop) => (
          <div key={`probe-step-${hop.hop_order}`} className="wg-probe-step-pair">
            <ChainProbeEdge hop={hop} />
            <ProbeEndpointTile
              label={formatProbeEndpointLabel(hop, "to")}
              kind={hop.to_kind}
              stateClass={getEdgeStateClass(hop.ok, hop.skipped)}
            />
          </div>
        ))}

        {result.gateway_probe ? (
          <ChainProbeEgressStep gatewayProbe={result.gateway_probe} />
        ) : null}
      </div>
    </div>
  );
}

function ChainProbeDetailsTable({ hops }: { hops: ChainHopProbeResultDTO[] }) {
  const { t } = useI18n();
  if (hops.length === 0) {
    return null;
  }
  return (
    <details className="wg-details" style={{ marginTop: 12 }}>
      <summary className="wg-details-summary">{t("chains.probeDetailsToggle")}</summary>
      <div className="wg-table-wrap" style={{ marginTop: 10 }}>
        <table className="wg-table">
          <thead>
            <tr>
              <th>{t("chains.colRoute")}</th>
              <th>{t("chains.hopFieldFamily")}</th>
              <th>{t("chains.colTarget")}</th>
              <th>{t("chains.colProbe")}</th>
            </tr>
          </thead>
          <tbody>
            {hops.map((hop) => (
              <tr key={`probe-row-${hop.hop_order}`}>
                <td>
                  <span>{formatProbeEndpointLabel(hop, "from")}</span>
                  <span className="wg-muted"> → </span>
                  <span>{formatProbeEndpointLabel(hop, "to")}</span>
                  {hop.via_gateway_name ? (
                    <span className="wg-small wg-muted">
                      {" "}
                      ({t("chains.probeViaGateway", { name: hop.via_gateway_name })})
                    </span>
                  ) : null}
                </td>
                <td>
                  <span
                    className={`wg-badge ${hop.transit_family === "auto" ? "wg-badge-purple" : ""}`}
                  >
                    {hop.transit_family}
                  </span>
                </td>
                <td className="wg-mono wg-small">{hop.target || "—"}</td>
                <td className="wg-small">
                  <ProbeStatusPill
                    ok={hop.ok}
                    skipped={hop.skipped}
                    rttMs={hop.rtt_ms}
                    error={hop.error}
                  />
                  {hop.error ? <div className="wg-muted">{hop.error}</div> : null}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </details>
  );
}

export function ChainProbeResultCard({
  result,
  chains = [],
  onClose
}: {
  result: ChainProbeResultDTO | null;
  chains?: ChainDTO[];
  onClose: () => void;
}) {
  const { t } = useI18n();
  if (!result) {
    return null;
  }
  const matchedChain = chains.find((c) => c.id === result.chain_id);
  const chainName = matchedChain?.name ?? `#${result.chain_id}`;

  return (
    <section
      id="wg-chain-probe-result"
      className="wg-card"
      aria-label={t("chains.probeResultTitle", { name: chainName })}
    >
      <div className="wg-card-header">
        <div className="wg-kv">
          <h3 className="wg-card-title">
            {t("chains.probeResultTitle", { name: chainName })}
          </h3>
          <span className={`wg-badge ${result.ok ? "wg-badge-ok" : "wg-badge-danger"}`}>
            {result.ok ? t("chains.probeOverallOk") : t("chains.probeOverallFail")}
          </span>
        </div>
        <button type="button" className="wg-btn wg-btn-sm" onClick={onClose}>
          <CloseIcon size={14} />
          {t("common.close")}
        </button>
      </div>

      {result.error ? (
        <div className="wg-banner wg-banner-error" role="alert" style={{ marginBottom: 12 }}>
          <span>{result.error}</span>
        </div>
      ) : null}

      <ChainProbeDiagram result={result} chain={matchedChain} />
      <ChainProbeDetailsTable hops={result.hops} />
    </section>
  );
}
