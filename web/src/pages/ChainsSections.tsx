import { Fragment, useMemo, useState, type FormEvent } from "react";
import type {
  ChainDTO,
  ChainEgressMode,
  ChainProbeResultDTO,
  CoreSpecDTO,
  GatewayDTO,
  NodeDTO
} from "../api/types";
import {
  ActivityIcon,
  AlertIcon,
  ArrowLeftIcon,
  GlobeIcon,
  PlusIcon,
  RefreshIcon,
  SearchIcon,
  ServerIcon
} from "../components/Icons";
import { InlineActivityBadge } from "../components/InlineActivity";
import { Modal } from "../components/Modal";
import { Select } from "../components/Select";
import { useToast } from "../components/toastContext";
import { useI18n, type TranslateFn } from "../i18n";
import { formatRtt } from "../utils/format";
import {
  ChainInlineEdge,
  ChainInlineEgressCell,
  ChainLinkLegend,
  ChainRowProbeFooter
} from "./ChainInlineProbe";
import { ChainPuzzleBuilder } from "./ChainPuzzleBuilder";
import {
  analyzeChainL4Topology,
  CHAIN_HIGH_LATENCY_MS,
  chainToFormState,
  computeChainsKpiSummary,
  countChainsByStatus,
  filterChainsList,
  formatChainHopLabel,
  formatCoreTypeBadgeLabel,
  formatProbeEndpointLabel,
  getCoreBadgeToneClass,
  getHopPillProbeClass,
  getUsedGatewayIds,
  resolveNodeCoreType,
  type ChainFormState,
  type ChainStatusFilter
} from "./chainsHelpers";
import { useChainsL4I18n } from "./chainsL4I18n";

function KpiCard({
  dotClass,
  label,
  value,
  sub
}: {
  dotClass: string;
  label: string;
  value: string | number;
  sub: string;
}) {
  return (
    <div className="wg-infra-kpi-card">
      <span className="wg-infra-kpi-label">
        <span className={`wg-infra-dot ${dotClass}`} aria-hidden="true" />
        {label}
      </span>
      <strong className="wg-infra-kpi-value wg-mono wg-tabular">{value}</strong>
      <span className="wg-infra-kpi-sub wg-tabular">{sub}</span>
    </div>
  );
}

function resolveHealthDotClass(total: number, failed: number, degraded: number): string {
  if (total === 0) {
    return "is-info";
  }
  if (failed > 0) {
    return "is-fail";
  }
  return degraded > 0 ? "is-degraded" : "is-online";
}

function buildHealthKpiItem(
  kpi: ReturnType<typeof computeChainsKpiSummary>,
  t: TranslateFn
): { dotClass: string; label: string; value: string | number; sub: string } {
  const hasLinks = kpi.probedLinksTotal > 0;
  return {
    dotClass: resolveHealthDotClass(
      kpi.probedLinksTotal,
      kpi.probedLinksFailed,
      kpi.probedLinksDegraded
    ),
    label: t("chains.kpiLinkHealth"),
    value: hasLinks
      ? `${kpi.probedLinksOk} / ${kpi.probedLinksTotal}`
      : `${kpi.enabledChains} / ${kpi.totalChains}`,
    sub: hasLinks
      ? t("chains.kpiLinkHealthSub", {
          slow: kpi.probedLinksDegraded,
          failed: kpi.probedLinksFailed
        })
      : t("chains.kpiProbeAllHint")
  };
}

function buildBoundKpiItem(
  kpi: ReturnType<typeof computeChainsKpiSummary>,
  t: TranslateFn
): { dotClass: string; label: string; value: string | number; sub: string } {
  const hasSubs = kpi.boundSubscriptionsCount !== null;
  if (hasSubs) {
    return {
      dotClass: "is-online",
      label: t("chains.kpiBoundSubs"),
      value: kpi.boundSubscriptionsCount ?? 0,
      sub: t("chains.kpiBoundSubsSub", {
        enabled: kpi.enabledChains,
        total: kpi.totalChains
      })
    };
  }
  return {
    dotClass: "is-online",
    label: t("chains.kpiEnabledChains"),
    value: kpi.enabledChains,
    sub: t("chains.kpiEnabledChainsSub", { disabled: kpi.disabledChains })
  };
}

function ChainsKpiStrip({
  chains,
  probeResults,
  boundSubscriptionsCount
}: {
  chains: ChainDTO[];
  probeResults: Record<number, ChainProbeResultDTO>;
  boundSubscriptionsCount: number | null;
}) {
  const { t } = useI18n();
  const kpi = useMemo(
    () => computeChainsKpiSummary(chains, probeResults, boundSubscriptionsCount),
    [chains, probeResults, boundSubscriptionsCount]
  );

  const items = [
    {
      dotClass: "is-info",
      label: t("chains.kpiTotalChains"),
      value: kpi.totalChains,
      sub: t("chains.kpiTotalChainsSub", {
        enabled: kpi.enabledChains,
        avgHops: kpi.avgHops
      })
    },
    buildHealthKpiItem(kpi, t),
    {
      dotClass:
        kpi.avgProbeRttMs !== null && kpi.avgProbeRttMs >= CHAIN_HIGH_LATENCY_MS
          ? "is-degraded"
          : "is-online",
      label: t("chains.kpiAvgRtt"),
      value: kpi.avgProbeRttMs !== null ? formatRtt(kpi.avgProbeRttMs) : "—",
      sub:
        kpi.probedChains > 0
          ? t("chains.kpiProbedChainsSub", { count: kpi.probedChains })
          : t("chains.kpiNoSamples")
    },
    buildBoundKpiItem(kpi, t)
  ];

  return (
    <div className="wg-infra-kpi-strip" aria-label={t("chains.kpiSummaryAria")}>
      {items.map((item) => (
        <KpiCard key={item.label} {...item} />
      ))}
    </div>
  );
}

function ChainRowHopPill({
  chainId,
  hop,
  idx,
  nodeById,
  cores,
  probing,
  probeResult,
  hopProbe
}: {
  chainId: number;
  hop: ChainDTO["hops"][number];
  idx: number;
  nodeById: Map<number, NodeDTO>;
  cores?: CoreSpecDTO[];
  probing: boolean;
  probeResult?: ChainProbeResultDTO;
  hopProbe?: ChainProbeResultDTO["hops"][number];
}) {
  const { lang } = useChainsL4I18n();
  const pillProbeClass = getHopPillProbeClass(idx, probing, probeResult, hopProbe);
  const hopNode = hop.node_id != null ? nodeById.get(hop.node_id) : undefined;
  const hopCoreType = hop.kind === "node" ? resolveNodeCoreType(hopNode) : undefined;
  const hopCoreLabel =
    hopCoreType !== undefined ? formatCoreTypeBadgeLabel(hopCoreType, lang, cores) : undefined;
  const hopCoreTone =
    hopCoreType !== undefined ? getCoreBadgeToneClass(hopCoreType) : undefined;

  return (
    <Fragment key={`${chainId}-hop-${hop.hop_order}`}>
      {idx > 0 ? (
        <ChainInlineEdge hop={hop} hopIndex={idx} probing={probing} hopProbe={hopProbe} />
      ) : null}
      <span
        className={`wg-chain-hop-pill ${hop.kind === "gateway" ? "is-gateway" : "is-node"} ${pillProbeClass}`.trim()}
        data-core-type={hopCoreType}
      >
        {hop.kind === "gateway" ? <GlobeIcon size={12} /> : <ServerIcon size={12} />}
        <strong className="wg-mono">{formatChainHopLabel(hop)}</strong>
        {hopCoreLabel && hopCoreType ? (
          <span
            className={`wg-infra-pill ${hopCoreTone ?? ""}`.trim()}
            data-core-badge={hopCoreType}
          >
            {hopCoreLabel}
          </span>
        ) : null}
      </span>
    </Fragment>
  );
}

function ChainRow({
  chain,
  nodeById,
  nodesList,
  cores,
  gatewayById,
  busyKey,
  probing,
  probeResult,
  onProbe,
  onClearProbe,
  onEdit,
  onDelete
}: {
  chain: ChainDTO;
  nodeById: Map<number, NodeDTO>;
  nodesList: NodeDTO[];
  cores?: CoreSpecDTO[];
  gatewayById: Map<number, GatewayDTO>;
  busyKey: string | null;
  probing: boolean;
  probeResult?: ChainProbeResultDTO;
  onProbe: (chain: ChainDTO) => void;
  onClearProbe: (chainId: number) => void;
  onEdit: (chain: ChainDTO) => void;
  onDelete: (chain: ChainDTO) => void;
}) {
  const { t } = useI18n();
  const { lang, tL4 } = useChainsL4I18n();
  const sortedHops = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  const probeByOrder = new Map(probeResult?.hops.map((h) => [h.hop_order, h]) ?? []);
  const l4Meta = useMemo(
    () => analyzeChainL4Topology(chainToFormState(chain).hops, nodesList, cores, lang),
    [chain, nodesList, cores, lang]
  );
  const rowClass = probing
    ? "wg-chain-row is-probing is-row-active"
    : probeResult
      ? `wg-chain-row ${probeResult.ok ? "is-probe-ok" : "is-probe-fail"}`
      : "wg-chain-row";
  const dotClass = !chain.enabled
    ? "is-disabled"
    : probeResult
      ? probeResult.ok
        ? "is-online"
        : "is-fail"
      : "is-online";

  return (
    <tr className={rowClass} data-chain-id={chain.id}>
      <td>
        <div className="wg-infra-chain-name-cell">
          <div className="wg-infra-chain-title-row">
            <span className={`wg-infra-dot ${dotClass}`} aria-hidden="true" />
            <strong className="wg-mono">{chain.name}</strong>
            {!chain.enabled ? (
              <span className="wg-infra-pill is-warn">{t("common.disabled")}</span>
            ) : (
              <span className="wg-sr-only">{t("common.enabled")}</span>
            )}
          </div>
          {chain.label || (l4Meta.hasHAProxyHop && l4Meta.terminatingNode) ? (
            <div className="wg-infra-chain-meta-row">
              {chain.label ? <span>{chain.label}</span> : null}
              {l4Meta.hasHAProxyHop && l4Meta.terminatingNode ? (
                <span className="wg-infra-pill is-accent" data-l4-passthrough-summary="true">
                  {tL4("l4PassthroughTableBadge", { exit: l4Meta.terminatingNode.name })}
                </span>
              ) : null}
            </div>
          ) : null}
        </div>
      </td>
      <td className="wg-small">
        <div className="wg-chain-route-line">
          {sortedHops.map((hop, idx) => (
            <ChainRowHopPill
              key={`${chain.id}-hop-${hop.hop_order}`}
              chainId={chain.id}
              hop={hop}
              idx={idx}
              nodeById={nodeById}
              cores={cores}
              probing={probing}
              probeResult={probeResult}
              hopProbe={probeByOrder.get(hop.hop_order)}
            />
          ))}
        </div>
        <ChainRowProbeFooter
          chain={chain}
          probing={probing}
          probeResult={probeResult}
          onClearProbe={onClearProbe}
        />
      </td>
      <td>
        <ChainInlineEgressCell
          chain={chain}
          gatewayById={gatewayById}
          probing={probing}
          probeResult={probeResult}
        />
      </td>
      <td>
        <div className="wg-btn-group">
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            aria-label={`${t("chains.probeButton")} (${chain.name})`}
            disabled={probing}
            onClick={() => onProbe(chain)}
          >
            {probing ? t("chains.probingButton") : t("chains.probeButton")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            aria-label={`${t("common.edit")} (${chain.name})`}
            onClick={() => onEdit(chain)}
          >
            {t("common.edit")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-danger wg-btn-sm"
            aria-label={`${t("common.delete")} (${chain.name})`}
            disabled={busyKey === `del-${chain.id}`}
            onClick={() => onDelete(chain)}
          >
            {t("common.delete")}
          </button>
        </div>
      </td>
    </tr>
  );
}

function ChainsFilterToolbar({
  searchQuery,
  statusFilter,
  statusCounts,
  onSearchChange,
  onStatusChange
}: {
  searchQuery: string;
  statusFilter: ChainStatusFilter;
  statusCounts: Record<ChainStatusFilter, number>;
  onSearchChange: (val: string) => void;
  onStatusChange: (val: ChainStatusFilter) => void;
}) {
  const { t } = useI18n();
  const filterOptions: Array<{ value: ChainStatusFilter; label: string }> = [
    { value: "all", label: t("chains.filterAll") },
    { value: "enabled", label: t("common.enabled") },
    { value: "disabled", label: t("common.disabled") },
    { value: "issues", label: t("chains.filterIssues") }
  ];

  return (
    <div className="wg-infra-toolbar">
      <div className="wg-infra-toolbar-left">
        <div className="wg-infra-search-wrap">
          <SearchIcon size={13} className="wg-infra-search-icon" />
          <input
            id="wg-chains-search"
            type="search"
            className="wg-infra-search-input"
            value={searchQuery}
            onChange={(e) => onSearchChange(e.target.value)}
            placeholder={t("chains.searchPlaceholder")}
            aria-label={t("chains.searchAria")}
          />
        </div>
        <div className="wg-infra-seg" role="group" aria-label={t("chains.filterAria")}>
          {filterOptions.map((opt) => (
            <button
              key={opt.value}
              type="button"
              aria-pressed={statusFilter === opt.value}
              className={`wg-infra-seg-btn ${statusFilter === opt.value ? "is-active" : ""}`.trim()}
              onClick={() => onStatusChange(opt.value)}
            >
              <span>{opt.label}</span>
              <span className="wg-infra-seg-count wg-tabular">{statusCounts[opt.value]}</span>
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}

function ChainsCardHeader({
  loading,
  probingAll,
  chainsCount,
  onRefresh,
  onProbeAll,
  onCreate
}: {
  loading: boolean;
  probingAll: boolean;
  chainsCount: number;
  onRefresh: () => void;
  onProbeAll?: () => void;
  onCreate: () => void;
}) {
  const { t } = useI18n();
  return (
    <div className="wg-card-header">
      <div>
        <h2 className="wg-card-title">{t("chains.title")}</h2>
        <p className="wg-card-subtitle">{t("chains.subtitle")}</p>
      </div>
      <div className="wg-btn-group">
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          disabled={loading}
          onClick={onRefresh}
        >
          <RefreshIcon size={14} />
          {t("common.refresh")}
        </button>
        {onProbeAll ? (
          <button
            id="wg-chains-probe-all"
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={chainsCount === 0 || probingAll}
            onClick={onProbeAll}
          >
            <ActivityIcon size={14} />
            {probingAll ? t("chains.probingButton") : t("chains.probeAllButton")}
          </button>
        ) : null}
        <button
          id="wg-chain-add-btn"
          type="button"
          className="wg-btn wg-btn-primary wg-infra-cta-primary wg-btn-sm"
          onClick={onCreate}
        >
          <PlusIcon size={14} />
          {t("chains.createChain")}
        </button>
      </div>
    </div>
  );
}

export function ChainsTableSection({
  chains,
  nodes = [],
  cores,
  gateways,
  boundSubscriptionsCount = null,
  loading,
  busyKey,
  probingAll = false,
  probingIds,
  probeResults,
  onRefresh,
  onProbeAll,
  onCreate,
  onProbe,
  onClearProbe,
  onEdit,
  onDelete
}: {
  chains: ChainDTO[];
  nodes?: NodeDTO[];
  cores?: CoreSpecDTO[];
  gateways: GatewayDTO[];
  boundSubscriptionsCount?: number | null;
  loading: boolean;
  busyKey: string | null;
  probingAll?: boolean;
  probingIds: ReadonlySet<number>;
  probeResults: Record<number, ChainProbeResultDTO>;
  onRefresh: () => void;
  onProbeAll?: () => void;
  onCreate: () => void;
  onProbe: (chain: ChainDTO) => void;
  onClearProbe: (chainId: number) => void;
  onEdit: (chain: ChainDTO) => void;
  onDelete: (chain: ChainDTO) => void;
}) {
  const { t } = useI18n();
  const [searchQuery, setSearchQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState<ChainStatusFilter>("all");
  const nodeById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const gatewayById = useMemo(() => new Map(gateways.map((g) => [g.id, g])), [gateways]);
  const statusCounts = useMemo(
    () => countChainsByStatus(chains, probeResults),
    [chains, probeResults]
  );
  const filteredChains = useMemo(
    () => filterChainsList(chains, gateways, probeResults, searchQuery, statusFilter),
    [chains, gateways, probeResults, searchQuery, statusFilter]
  );

  return (
    <div className="wg-infra-page">
      <ChainsKpiStrip
        chains={chains}
        probeResults={probeResults}
        boundSubscriptionsCount={boundSubscriptionsCount}
      />

      <section className="wg-card wg-infra-table-card" aria-label={t("chains.title")}>
        <ChainsCardHeader
          loading={loading}
          probingAll={probingAll}
          chainsCount={chains.length}
          onRefresh={onRefresh}
          onProbeAll={onProbeAll}
          onCreate={onCreate}
        />

        {chains.length === 0 ? (
          <div className="wg-empty">{t("chains.noChains")}</div>
        ) : (
          <>
            <ChainsFilterToolbar
              searchQuery={searchQuery}
              statusFilter={statusFilter}
              statusCounts={statusCounts}
              onSearchChange={setSearchQuery}
              onStatusChange={setStatusFilter}
            />

            {filteredChains.length === 0 ? (
              <div className="wg-empty">{t("chains.noFilterMatches")}</div>
            ) : (
              <div className="wg-table-wrap">
                <table className="wg-table wg-infra-table">
                  <thead>
                    <tr>
                      <th>{t("chains.colChain")}</th>
                      <th>{t("chains.colRoute")}</th>
                      <th>{t("chains.colEgress")}</th>
                      <th>{t("chains.colActions")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {filteredChains.map((chain) => (
                      <ChainRow
                        key={chain.id}
                        chain={chain}
                        nodeById={nodeById}
                        nodesList={nodes}
                        cores={cores}
                        gatewayById={gatewayById}
                        busyKey={busyKey}
                        probing={probingIds.has(chain.id)}
                        probeResult={probeResults[chain.id]}
                        onProbe={onProbe}
                        onClearProbe={onClearProbe}
                        onEdit={onEdit}
                        onDelete={onDelete}
                      />
                    ))}
                  </tbody>
                </table>
              </div>
            )}

            <ChainLinkLegend />
          </>
        )}
      </section>
    </div>
  );
}

function ChainMetadataStrip({
  form,
  gateways,
  onChange
}: {
  form: ChainFormState;
  gateways: GatewayDTO[];
  onChange: (next: ChainFormState) => void;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const usedInHops = getUsedGatewayIds(form.hops, "direct", "").hopIds;
  const egressOptions: Array<{ value: ChainEgressMode; label: string }> = [
    { value: "direct", label: t("chains.egressDirect") },
    { value: "gateway", label: t("chains.egressGateway") },
    { value: "blackhole", label: t("chains.egressBlackhole") }
  ];

  return (
    <div className="wg-infra-meta-strip">
      <div className="wg-infra-meta-grid">
        <div className="wg-field">
          <label htmlFor="wg-chain-name">{t("chains.fieldName")}</label>
          <input
            id="wg-chain-name"
            className="wg-input wg-mono"
            required
            maxLength={128}
            value={form.name}
            onChange={(e) => onChange({ ...form, name: e.target.value })}
            placeholder={t("chains.fieldNamePlaceholder")}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-chain-label">{t("chains.fieldLabel")}</label>
          <input
            id="wg-chain-label"
            className="wg-input"
            maxLength={64}
            value={form.label}
            onChange={(e) => onChange({ ...form, label: e.target.value })}
            placeholder={t("chains.fieldLabelPlaceholder")}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-chain-entry-port">{t("chains.fieldEntryPort")}</label>
          <input
            id="wg-chain-entry-port"
            className="wg-input wg-mono"
            type="number"
            min={0}
            max={65535}
            step={1}
            value={form.entry_port}
            onChange={(e) => onChange({ ...form, entry_port: e.target.value })}
          />
        </div>
        <label className="wg-checkbox" style={{ paddingBottom: 8 }}>
          <input
            id="wg-chain-enabled"
            type="checkbox"
            checked={form.enabled}
            onChange={(e) => onChange({ ...form, enabled: e.target.checked })}
          />
          {t("chains.fieldEnabled")}
        </label>
      </div>

      <div className="wg-infra-egress-row">
        <div className="wg-field">
          <span>{t("chains.fieldEgressMode")}</span>
          <div
            id="wg-chain-egress-mode"
            className="wg-infra-seg"
            role="group"
            aria-label={t("chains.fieldEgressMode")}
          >
            {egressOptions.map((opt) => (
              <button
                key={opt.value}
                type="button"
                aria-pressed={form.egress_mode === opt.value}
                className={`wg-infra-seg-btn ${form.egress_mode === opt.value ? "is-active" : ""}`.trim()}
                onClick={() =>
                  onChange({
                    ...form,
                    egress_mode: opt.value,
                    gateway_id: opt.value === "gateway" ? form.gateway_id : ""
                  })
                }
              >
                {opt.label}
              </button>
            ))}
          </div>
        </div>

        {form.egress_mode === "gateway" ? (
          <div className="wg-field wg-infra-egress-gw-field">
            <label htmlFor="wg-chain-gateway">{t("chains.fieldGateway")}</label>
            <Select
              id="wg-chain-gateway"
              required
              placeholder={t("chains.selectGateway")}
              value={form.gateway_id}
              options={[
                { value: "", label: t("chains.selectGateway") },
                ...gateways.map((gw) => ({
                  value: String(gw.id),
                  label: gw.name,
                  badge: usedInHops.has(String(gw.id)) ? t("chains.badgeInChain") : gw.protocol
                }))
              ]}
              onChange={(val) => {
                if (val && usedInHops.has(val)) {
                  toast.warning(t("chains.errGatewayConflictsEgress"));
                  return;
                }
                onChange({ ...form, gateway_id: val });
              }}
            />
          </div>
        ) : null}
      </div>
    </div>
  );
}

function resolveDiagHopStyle(
  hop: ChainProbeResultDTO["hops"][number],
  t: TranslateFn
): { cardState: string; pillClass: string; statusText: string } {
  if (hop.skipped) {
    return {
      cardState: "",
      pillClass: hop.ok ? "is-info" : "is-warn",
      statusText: hop.ok ? t("chains.probeSkipped") : t("chains.probeSkippedFailure")
    };
  }
  if (!hop.ok) {
    return {
      cardState: "is-fail",
      pillClass: "is-fail",
      statusText: t("chains.probeOverallFail")
    };
  }
  if (hop.rtt_ms >= CHAIN_HIGH_LATENCY_MS) {
    return {
      cardState: "is-degraded",
      pillClass: "is-degraded",
      statusText: t("chains.probeSlow")
    };
  }
  return {
    cardState: "is-ok",
    pillClass: "is-ok",
    statusText: t("chains.probeOverallOk")
  };
}

function HopDiagnosticTile({ hop }: { hop: ChainProbeResultDTO["hops"][number] }) {
  const { t } = useI18n();
  const { cardState, pillClass, statusText } = resolveDiagHopStyle(hop, t);

  return (
    <div className={`wg-infra-diag-hop ${cardState}`.trim()}>
      <div className="wg-infra-diag-hop-top">
        <span className="wg-small wg-muted wg-tabular">
          #{hop.hop_order} → #{hop.hop_order + 1}
        </span>
        <span className={`wg-route-status-pill ${pillClass}`}>{statusText}</span>
      </div>
      <div className="wg-infra-diag-hop-route wg-mono">
        {formatProbeEndpointLabel(hop, "from")} → {formatProbeEndpointLabel(hop, "to")}
      </div>
      <div className="wg-infra-diag-hop-rtt wg-mono wg-tabular">
        {hop.skipped || !hop.ok ? "—" : formatRtt(hop.rtt_ms)}
      </div>
      <div className="wg-infra-diag-hop-meta wg-mono">
        <span className="wg-route-family-chip">{hop.transit_family}</span>
        {hop.via_gateway_name ? (
          <span className="wg-route-via-chip">
            {t("chains.probeViaGateway", { name: hop.via_gateway_name })}
          </span>
        ) : null}
        {hop.target ? <span>{hop.target}</span> : null}
      </div>
      {hop.error ? (
        <div className="wg-route-error-caption" role="note">
          <AlertIcon size={11} />
          <span>{hop.error}</span>
        </div>
      ) : null}
    </div>
  );
}

function EgressDiagnosticTile({
  gatewayProbe
}: {
  gatewayProbe: NonNullable<ChainProbeResultDTO["gateway_probe"]>;
}) {
  const { t } = useI18n();
  const tone = !gatewayProbe.ok
    ? "is-fail"
    : gatewayProbe.rtt_ms >= CHAIN_HIGH_LATENCY_MS
      ? "is-degraded"
      : "is-ok";

  return (
    <div className={`wg-infra-diag-hop ${tone}`}>
      <div className="wg-infra-diag-hop-top">
        <span className="wg-small wg-muted">{t("chains.probeEgressTarget")}</span>
        <span className={`wg-route-status-pill ${tone}`}>
          {gatewayProbe.ok ? t("chains.probeOverallOk") : t("chains.probeOverallFail")}
        </span>
      </div>
      <div className="wg-infra-diag-hop-route wg-mono">{t("chains.probeGatewayLabel")}</div>
      <div className="wg-infra-diag-hop-rtt wg-mono wg-tabular">
        {gatewayProbe.ok ? formatRtt(gatewayProbe.rtt_ms) : "—"}
      </div>
      <div className="wg-infra-diag-hop-meta wg-mono">
        {gatewayProbe.egress_ip ? (
          <span>
            {t("chains.probeExitIpLabel")} {gatewayProbe.egress_ip}
          </span>
        ) : null}
      </div>
      {gatewayProbe.error ? (
        <div className="wg-route-error-caption" role="note">
          <AlertIcon size={11} />
          <span>{gatewayProbe.error}</span>
        </div>
      ) : null}
    </div>
  );
}

function ProbeDiagnosticsHeader({
  canProbe,
  probing,
  probeResult,
  onRunProbe
}: {
  canProbe: boolean;
  probing: boolean;
  probeResult?: ChainProbeResultDTO;
  onRunProbe?: () => void;
}) {
  const { t } = useI18n();
  const exitIp = probeResult?.gateway_probe?.egress_ip;

  return (
    <div className="wg-infra-diag-head">
      <div className="wg-kv">
        <strong>{t("chains.probeDiagnosticsTitle")}</strong>
        {probing ? (
          <InlineActivityBadge label={t("chains.probingButton")} compact />
        ) : probeResult ? (
          <span
            className={`wg-route-status-pill ${probeResult.ok ? "is-ok" : "is-fail"}`}
            data-chain-probe-summary={probeResult.ok ? "ok" : "fail"}
          >
            {probeResult.ok ? t("chains.probeOverallOk") : t("chains.probeOverallFail")}
          </span>
        ) : null}
        {exitIp ? (
          <span className="wg-infra-pill is-healthy wg-mono">
            {t("chains.probeExitIpLabel")} {exitIp}
          </span>
        ) : null}
      </div>
      {canProbe ? (
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          disabled={probing}
          onClick={onRunProbe}
        >
          <ActivityIcon size={13} />
          {probing ? t("chains.probingButton") : t("chains.builderRunProbe")}
        </button>
      ) : null}
    </div>
  );
}

function ChainProbeDiagnosticsSection({
  form,
  probing,
  probeResult,
  onRunProbe
}: {
  form: ChainFormState;
  probing: boolean;
  probeResult?: ChainProbeResultDTO;
  onRunProbe?: () => void;
}) {
  const { t } = useI18n();
  const canProbe = form.id !== null && Boolean(onRunProbe);
  const emptyPrompt = canProbe
    ? t("chains.probeDiagnosticsPrompt")
    : t("chains.probeDiagnosticsSaveFirst");

  return (
    <section className="wg-infra-diag-card" aria-label={t("chains.probeDiagnosticsTitle")}>
      <ProbeDiagnosticsHeader
        canProbe={canProbe}
        probing={probing}
        probeResult={probeResult}
        onRunProbe={onRunProbe}
      />

      {!probeResult ? (
        <div className="wg-small wg-muted">{emptyPrompt}</div>
      ) : (
        <>
          <div className="wg-infra-diag-grid">
            {probeResult.hops.map((hop) => (
              <HopDiagnosticTile key={`diag-hop-${hop.hop_order}`} hop={hop} />
            ))}
            {probeResult.gateway_probe ? (
              <EgressDiagnosticTile gatewayProbe={probeResult.gateway_probe} />
            ) : null}
          </div>

          {!probeResult.ok && probeResult.error && probeResult.hops.length === 0 ? (
            <div className="wg-route-error-caption" role="note">
              <AlertIcon size={12} />
              <span>{probeResult.error}</span>
            </div>
          ) : null}
        </>
      )}
    </section>
  );
}

export function ChainRouteBuilderView({
  form,
  nodes,
  gateways,
  cores,
  saving,
  probing = false,
  probeResult,
  modalError,
  onChange,
  onRunProbe,
  onClose,
  onSubmit
}: {
  form: ChainFormState;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  cores?: CoreSpecDTO[];
  saving: boolean;
  probing?: boolean;
  probeResult?: ChainProbeResultDTO;
  modalError: string | null;
  onChange: (next: ChainFormState) => void;
  onRunProbe?: () => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  const { lang } = useChainsL4I18n();
  const isCreate = form.id === null;
  const l4Analysis = useMemo(
    () => analyzeChainL4Topology(form.hops, nodes, cores, lang),
    [form.hops, nodes, cores, lang]
  );
  const l4ErrorMsg = l4Analysis.error?.message ?? null;
  const saveDisabled = saving || Boolean(l4ErrorMsg);

  return (
    <form className="wg-infra-builder" onSubmit={onSubmit} aria-label={t("chains.hopsTitle")}>
      <header className="wg-infra-builder-topbar">
        <div className="wg-infra-builder-crumb">
          <button
            id="wg-chain-builder-back"
            type="button"
            className="wg-infra-builder-back"
            onClick={onClose}
          >
            <ArrowLeftIcon size={13} />
            <span>{t("nav.chains")}</span>
          </button>
          <span className="wg-infra-builder-sep" aria-hidden="true">
            /
          </span>
          <h2 className="wg-infra-builder-title">{t("chains.builderTitle")}</h2>
          {!isCreate && form.name ? (
            <span className="wg-infra-pill is-accent wg-mono">{form.name}</span>
          ) : (
            <span className="wg-infra-pill">{t("chains.builderNewBadge")}</span>
          )}
        </div>

        <div className="wg-btn-group">
          <button type="button" className="wg-btn wg-btn-sm" onClick={onClose}>
            {t("chains.builderDiscard")}
          </button>
          {!isCreate && onRunProbe ? (
            <button
              id="wg-chain-builder-probe"
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={probing}
              onClick={onRunProbe}
            >
              <ActivityIcon size={13} />
              {probing ? t("chains.probingButton") : t("chains.builderRunProbe")}
            </button>
          ) : null}
          <button
            id="wg-chain-builder-save"
            type="submit"
            className="wg-btn wg-btn-primary wg-infra-cta-primary wg-btn-sm"
            disabled={saveDisabled}
          >
            {saving ? t("common.saving") : t("chains.builderSaveSync")}
          </button>
        </div>
      </header>

      {modalError ? (
        <div className="wg-banner wg-banner-error" role="alert">
          <span>{modalError}</span>
        </div>
      ) : null}

      {l4ErrorMsg && l4ErrorMsg !== modalError ? (
        <div
          className="wg-banner wg-banner-error"
          role="alert"
          data-l4-validation-error={l4Analysis.error?.code}
        >
          <span>{l4ErrorMsg}</span>
        </div>
      ) : null}

      <ChainPuzzleBuilder
        form={form}
        nodes={nodes}
        gateways={gateways}
        cores={cores}
        probing={probing}
        probeResult={probeResult}
        onChange={onChange}
        topSlot={<ChainMetadataStrip form={form} gateways={gateways} onChange={onChange} />}
        bottomSlot={
          <ChainProbeDiagnosticsSection
            form={form}
            probing={probing}
            probeResult={probeResult}
            onRunProbe={onRunProbe}
          />
        }
      />
    </form>
  );
}

/** Backwards-compatible modal wrapper retained for isolated unit tests. */
export function ChainFormModal({
  open,
  form,
  nodes,
  gateways,
  cores,
  saving,
  modalError,
  onChange,
  onClose,
  onSubmit
}: {
  open: boolean;
  form: ChainFormState;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  cores?: CoreSpecDTO[];
  saving: boolean;
  modalError: string | null;
  onChange: (next: ChainFormState) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  const { lang } = useChainsL4I18n();
  const isCreate = form.id === null;
  const l4Analysis = useMemo(
    () => analyzeChainL4Topology(form.hops, nodes, cores, lang),
    [form.hops, nodes, cores, lang]
  );
  const l4ErrorMsg = l4Analysis.error?.message ?? null;
  const saveDisabled = saving || Boolean(l4ErrorMsg);

  return (
    <Modal
      open={open}
      extraWide={true}
      title={isCreate ? t("chains.modalCreate") : t("chains.modalEdit", { name: form.name })}
      onClose={onClose}
    >
      <form className="wg-form wg-infra-builder" onSubmit={onSubmit}>
        {modalError ? (
          <div className="wg-banner wg-banner-error" role="alert">
            <span>{modalError}</span>
          </div>
        ) : null}

        {l4ErrorMsg && l4ErrorMsg !== modalError ? (
          <div
            className="wg-banner wg-banner-error"
            role="alert"
            data-l4-validation-error={l4Analysis.error?.code}
          >
            <span>{l4ErrorMsg}</span>
          </div>
        ) : null}

        <ChainPuzzleBuilder
          form={form}
          nodes={nodes}
          gateways={gateways}
          cores={cores}
          onChange={onChange}
          topSlot={<ChainMetadataStrip form={form} gateways={gateways} onChange={onChange} />}
        />

        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            {t("common.cancel")}
          </button>
          <button
            type="submit"
            className="wg-btn wg-btn-primary wg-infra-cta-primary"
            disabled={saveDisabled}
          >
            {saving ? t("common.saving") : t("chains.saveChain")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
