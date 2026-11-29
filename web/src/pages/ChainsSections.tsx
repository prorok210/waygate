import { Fragment, useMemo, useState, type FormEvent } from "react";
import type {
  ChainDTO,
  ChainEgressMode,
  ChainProbeResultDTO,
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
import { useI18n } from "../i18n";
import { formatRtt } from "../utils/format";
import {
  ChainInlineEdge,
  ChainInlineEgressCell,
  ChainLinkLegend,
  ChainRowProbeFooter
} from "./ChainInlineProbe";
import { ChainPuzzleBuilder } from "./ChainPuzzleBuilder";
import {
  CHAIN_HIGH_LATENCY_MS,
  computeChainsKpiSummary,
  countChainsByStatus,
  filterChainsList,
  formatChainHopLabel,
  formatProbeEndpointLabel,
  getHopPillProbeClass,
  getUsedGatewayIds,
  type ChainFormState,
  type ChainStatusFilter
} from "./chainsHelpers";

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
  isRu: boolean
): { dotClass: string; label: string; value: string | number; sub: string } {
  const hasLinks = kpi.probedLinksTotal > 0;
  return {
    dotClass: resolveHealthDotClass(
      kpi.probedLinksTotal,
      kpi.probedLinksFailed,
      kpi.probedLinksDegraded
    ),
    label: isRu ? "Здоровье линков" : "Link Health",
    value: hasLinks
      ? `${kpi.probedLinksOk} / ${kpi.probedLinksTotal}`
      : `${kpi.enabledChains} / ${kpi.totalChains}`,
    sub: hasLinks
      ? isRu
        ? `${kpi.probedLinksDegraded} медл. · ${kpi.probedLinksFailed} сбоев`
        : `${kpi.probedLinksDegraded} slow · ${kpi.probedLinksFailed} failed`
      : isRu
        ? "Нажмите «Проверить все»"
        : "Run Probe All to verify"
  };
}

function buildBoundKpiItem(
  kpi: ReturnType<typeof computeChainsKpiSummary>,
  isRu: boolean
): { dotClass: string; label: string; value: string | number; sub: string } {
  const hasSubs = kpi.boundSubscriptionsCount !== null;
  if (hasSubs) {
    return {
      dotClass: "is-online",
      label: isRu ? "Привязано подписок" : "Bound Subscriptions",
      value: kpi.boundSubscriptionsCount ?? 0,
      sub: isRu
        ? `${kpi.enabledChains} из ${kpi.totalChains} цепочек активны`
        : `${kpi.enabledChains} of ${kpi.totalChains} chains enabled`
    };
  }
  return {
    dotClass: "is-online",
    label: isRu ? "Активные цепочки" : "Enabled Chains",
    value: kpi.enabledChains,
    sub: isRu ? `${kpi.disabledChains} отключено` : `${kpi.disabledChains} disabled`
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
  const { lang } = useI18n();
  const isRu = lang === "ru";
  const kpi = useMemo(
    () => computeChainsKpiSummary(chains, probeResults, boundSubscriptionsCount),
    [chains, probeResults, boundSubscriptionsCount]
  );

  const items = [
    {
      dotClass: "is-info",
      label: isRu ? "Всего цепочек" : "Total Chains",
      value: kpi.totalChains,
      sub: isRu
        ? `${kpi.enabledChains} активн. · средн. ${kpi.avgHops} хоп.`
        : `${kpi.enabledChains} enabled · avg ${kpi.avgHops} hops`
    },
    buildHealthKpiItem(kpi, isRu),
    {
      dotClass:
        kpi.avgProbeRttMs !== null && kpi.avgProbeRttMs >= CHAIN_HIGH_LATENCY_MS
          ? "is-degraded"
          : "is-online",
      label: isRu ? "Средний RTT" : "Avg Probe RTT",
      value: kpi.avgProbeRttMs !== null ? formatRtt(kpi.avgProbeRttMs) : "—",
      sub:
        kpi.probedChains > 0
          ? isRu
            ? `Проверено цепочек: ${kpi.probedChains}`
            : `${kpi.probedChains} chain(s) probed`
          : isRu
            ? "Нет данных замеров"
            : "No probe samples yet"
    },
    buildBoundKpiItem(kpi, isRu)
  ];

  return (
    <div
      className="wg-infra-kpi-strip"
      aria-label={isRu ? "Сводка цепочек" : "Chains summary"}
    >
      {items.map((item) => (
        <KpiCard key={item.label} {...item} />
      ))}
    </div>
  );
}

function ChainRow({
  chain,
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
  const sortedHops = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  const probeByOrder = new Map(probeResult?.hops.map((h) => [h.hop_order, h]) ?? []);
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
            ) : null}
          </div>
          {chain.label ? (
            <div className="wg-infra-chain-meta-row">
              <span>{chain.label}</span>
            </div>
          ) : null}
        </div>
      </td>
      <td className="wg-small">
        <div className="wg-chain-route-line">
          {sortedHops.map((hop, idx) => {
            const hopProbe = probeByOrder.get(hop.hop_order);
            const pillProbeClass = getHopPillProbeClass(idx, probing, probeResult, hopProbe);
            return (
              <Fragment key={`${chain.id}-hop-${hop.hop_order}`}>
                {idx > 0 ? (
                  <ChainInlineEdge
                    hop={hop}
                    hopIndex={idx}
                    probing={probing}
                    hopProbe={hopProbe}
                  />
                ) : null}
                <span
                  className={`wg-chain-hop-pill ${hop.kind === "gateway" ? "is-gateway" : "is-node"} ${pillProbeClass}`.trim()}
                >
                  {hop.kind === "gateway" ? <GlobeIcon size={12} /> : <ServerIcon size={12} />}
                  <strong className="wg-mono">{formatChainHopLabel(hop)}</strong>
                </span>
              </Fragment>
            );
          })}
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
  const { t, lang } = useI18n();
  const filterOptions: Array<{ value: ChainStatusFilter; label: string }> = [
    { value: "all", label: lang === "ru" ? "Все" : "All" },
    { value: "enabled", label: t("common.enabled") },
    { value: "disabled", label: t("common.disabled") },
    { value: "issues", label: lang === "ru" ? "Сбои / медл." : "Issues" }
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
            placeholder={
              lang === "ru"
                ? "Поиск цепочек, узлов, шлюзов…"
                : "Filter chains, hops, gateways…"
            }
            aria-label={lang === "ru" ? "Поиск цепочек" : "Filter chains"}
          />
        </div>
        <div
          className="wg-infra-seg"
          role="group"
          aria-label={lang === "ru" ? "Фильтр статуса цепочек" : "Chain status filter"}
        >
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
  const { t, lang } = useI18n();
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
            {probingAll
              ? t("chains.probingButton")
              : lang === "ru"
                ? "Проверить все"
                : "Probe All"}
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
  const { t, lang } = useI18n();
  const [searchQuery, setSearchQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState<ChainStatusFilter>("all");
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
              <div className="wg-empty">
                {lang === "ru"
                  ? "Нет цепочек, подходящих под текущий фильтр."
                  : "No chains match the current filter."}
              </div>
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
  t: ReturnType<typeof useI18n>["t"],
  lang: string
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
      statusText: lang === "ru" ? "Медленно" : "Slow"
    };
  }
  return {
    cardState: "is-ok",
    pillClass: "is-ok",
    statusText: t("chains.probeOverallOk")
  };
}

function HopDiagnosticTile({ hop }: { hop: ChainProbeResultDTO["hops"][number] }) {
  const { t, lang } = useI18n();
  const { cardState, pillClass, statusText } = resolveDiagHopStyle(hop, t, lang);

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
  const { t, lang } = useI18n();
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
            {lang === "ru" ? "Выходной IP:" : "Exit IP:"} {gatewayProbe.egress_ip}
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
  const { t, lang } = useI18n();
  const exitIp = probeResult?.gateway_probe?.egress_ip;

  return (
    <div className="wg-infra-diag-head">
      <div className="wg-kv">
        <strong>
          {lang === "ru" ? "Похоповая диагностика пробы" : "Hop-by-Hop Probe Diagnostics"}
        </strong>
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
            {lang === "ru" ? "Выходной IP:" : "Exit IP:"} {exitIp}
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
          {probing
            ? t("chains.probingButton")
            : lang === "ru"
              ? "Запустить пробу"
              : "Run Probe"}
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
  const { lang } = useI18n();
  const canProbe = form.id !== null && Boolean(onRunProbe);
  const emptyPrompt = canProbe
    ? lang === "ru"
      ? "Нажмите «Запустить пробу», чтобы проверить связность каждого перехода, RTT и выходной IP."
      : "Click Run Probe to measure hop-by-hop RTT, transit health, and Exit IP."
    : lang === "ru"
      ? "Сохраните новую цепочку, чтобы запустить похоповую диагностику."
      : "Save this new chain first to run live hop-by-hop probe diagnostics.";

  return (
    <section
      className="wg-infra-diag-card"
      aria-label={
        lang === "ru" ? "Похоповая диагностика пробы" : "Hop-by-Hop Probe Diagnostics"
      }
    >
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
  saving: boolean;
  probing?: boolean;
  probeResult?: ChainProbeResultDTO;
  modalError: string | null;
  onChange: (next: ChainFormState) => void;
  onRunProbe?: () => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t, lang } = useI18n();
  const isCreate = form.id === null;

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
          <h2 className="wg-infra-builder-title">
            {lang === "ru" ? "Конструктор маршрута" : "Route Builder"}
          </h2>
          {!isCreate && form.name ? (
            <span className="wg-infra-pill is-accent wg-mono">{form.name}</span>
          ) : (
            <span className="wg-infra-pill">
              {lang === "ru" ? "Новая цепочка" : "New Chain"}
            </span>
          )}
        </div>

        <div className="wg-btn-group">
          <button type="button" className="wg-btn wg-btn-sm" onClick={onClose}>
            {lang === "ru" ? "Отменить" : "Discard"}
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
              {probing
                ? t("chains.probingButton")
                : lang === "ru"
                  ? "Запустить пробу"
                  : "Run Probe"}
            </button>
          ) : null}
          <button
            id="wg-chain-builder-save"
            type="submit"
            className="wg-btn wg-btn-primary wg-infra-cta-primary wg-btn-sm"
            disabled={saving}
          >
            {saving
              ? t("common.saving")
              : lang === "ru"
                ? "Сохранить и синхронизировать"
                : "Save & Sync"}
          </button>
        </div>
      </header>

      {modalError ? (
        <div className="wg-banner wg-banner-error" role="alert">
          <span>{modalError}</span>
        </div>
      ) : null}

      <ChainPuzzleBuilder
        form={form}
        nodes={nodes}
        gateways={gateways}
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
  saving: boolean;
  modalError: string | null;
  onChange: (next: ChainFormState) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  const isCreate = form.id === null;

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

        <ChainPuzzleBuilder
          form={form}
          nodes={nodes}
          gateways={gateways}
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
            disabled={saving}
          >
            {saving ? t("common.saving") : t("chains.saveChain")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
