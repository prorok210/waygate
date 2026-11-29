import {
  Fragment,
  useMemo,
  useRef,
  useState,
  type DragEvent,
  type KeyboardEvent,
  type ReactNode
} from "react";
import type {
  ChainHopKind,
  ChainHopProbeResultDTO,
  ChainHopTransitFamily,
  ChainProbeResultDTO,
  GatewayDTO,
  NodeDTO
} from "../api/types";
import {
  AlertIcon,
  ArrowDownIcon,
  ArrowUpIcon,
  CheckIcon,
  CloseIcon,
  GlobeIcon,
  GripVerticalIcon,
  PlusIcon,
  SearchIcon,
  ServerIcon
} from "../components/Icons";
import { Select } from "../components/Select";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import { formatRtt } from "../utils/format";
import { ChainInlineEdge } from "./ChainInlineProbe";
import {
  CHAIN_HIGH_LATENCY_MS,
  filterCatalogGateways,
  filterCatalogNodes,
  getUsedGatewayIds,
  getUsedNodeIds,
  isDropInvalidForIndex,
  isWg0ForbiddenAt,
  MAX_CHAIN_HOPS,
  missingSenderIpv6NodeName,
  missingTransitIpField,
  tryAddEmptyNodeHop,
  tryAddPaletteBlock,
  tryMoveHop,
  tryRemoveHop,
  tryUpdateHop,
  type CatalogQuickFilter,
  type ChainFormState,
  type ChainHopFormItem,
  type PuzzleDragPayload,
  type PuzzleMutationResult
} from "./chainsHelpers";

type DragPayload = PuzzleDragPayload;

function formatEgressCapLabel(
  form: ChainFormState,
  gateways: GatewayDTO[],
  t: ReturnType<typeof useI18n>["t"]
): string {
  if (form.egress_mode === "blackhole") {
    return t("chains.egressBlackhole");
  }
  if (form.egress_mode === "gateway") {
    const gw = gateways.find((g) => String(g.id) === form.gateway_id);
    return gw ? `${t("chains.egressGateway")}: ${gw.name}` : t("chains.egressGateway");
  }
  return t("chains.egressDirect");
}

function resolveHopDisplayName(
  hop: ChainHopFormItem,
  nodeMap: Map<string, NodeDTO>,
  gatewayMap: Map<string, GatewayDTO>
): string | null {
  if (hop.kind === "gateway") {
    if (!hop.gateway_id.trim()) {
      return null;
    }
    return gatewayMap.get(hop.gateway_id)?.name ?? `#${hop.gateway_id}`;
  }
  if (!hop.node_id.trim()) {
    return null;
  }
  return nodeMap.get(hop.node_id)?.name ?? `#${hop.node_id}`;
}

function resolveHopTileProbeClass(
  idx: number,
  probing: boolean,
  probeResult?: ChainProbeResultDTO,
  hopProbe?: ChainHopProbeResultDTO
): string {
  if (probing || !probeResult) {
    return "";
  }
  if (idx === 0) {
    return probeResult.ok ? "is-probe-ok" : "";
  }
  if (!hopProbe || hopProbe.skipped) {
    return "";
  }
  if (!hopProbe.ok) {
    return "is-probe-fail";
  }
  return hopProbe.rtt_ms >= CHAIN_HIGH_LATENCY_MS ? "is-probe-degraded" : "is-probe-ok";
}

function PuzzleSummaryRibbon({
  form,
  nodes,
  gateways
}: {
  form: ChainFormState;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
}) {
  const { t } = useI18n();
  const parsedPort = Number(form.entry_port);
  const displayPort = Number.isInteger(parsedPort) && parsedPort > 0 ? parsedPort : 443;
  const nodeMap = useMemo(() => new Map(nodes.map((n) => [String(n.id), n])), [nodes]);
  const gatewayMap = useMemo(
    () => new Map(gateways.map((g) => [String(g.id), g])),
    [gateways]
  );

  return (
    <div className="wg-puzzle-summary" aria-label={t("chains.puzzleSummaryAria")}>
      <span className="wg-puzzle-crumb is-terminal wg-mono">
        {t("chains.puzzleClientLabel")} :{displayPort}
      </span>
      {form.hops.map((hop, idx) => {
        const name = resolveHopDisplayName(hop, nodeMap, gatewayMap);
        return (
          <Fragment key={`crumb-${hop.uid ?? idx}`}>
            <span className="wg-puzzle-crumb-sep" aria-hidden="true">
              ▸
            </span>
            <span
              className={`wg-puzzle-crumb ${hop.kind === "gateway" ? "is-gateway" : "is-node"} ${name ? "" : "is-unset"}`.trim()}
            >
              <span className="wg-puzzle-crumb-dot" aria-hidden="true" />
              <span className="wg-mono">{name ?? `#${idx + 1}`}</span>
            </span>
          </Fragment>
        );
      })}
      <span className="wg-puzzle-crumb-sep" aria-hidden="true">
        ▸
      </span>
      <span className={`wg-puzzle-crumb is-egress is-egress-${form.egress_mode} wg-mono`}>
        {formatEgressCapLabel(form, gateways, t)}
      </span>
    </div>
  );
}

function CatalogNodeCard({
  node,
  inUse,
  onClick,
  onDragStart,
  onDragEnd
}: {
  node: NodeDTO;
  inUse: boolean;
  onClick: () => void;
  onDragStart: (e: DragEvent<HTMLButtonElement>) => void;
  onDragEnd: () => void;
}) {
  const { lang } = useI18n();
  const dotClass = !node.enabled
    ? "is-disabled"
    : node.last_error.trim()
      ? "is-degraded"
      : "is-online";
  const metaParts = [
    node.wg_ip
      ? `wg0 ${node.wg_ip}`
      : node.public_ipv4 || node.public_domain || node.agent_addr,
    node.client_transport ?? "xhttp"
  ].filter(Boolean);

  return (
    <button
      id={`wg-chain-palette-node-${node.id}`}
      type="button"
      draggable={!inUse}
      data-in-use={inUse ? "true" : "false"}
      className={`wg-puzzle-chip wg-infra-catalog-card is-node ${inUse ? "is-in-use" : ""}`.trim()}
      onDragStart={onDragStart}
      onDragEnd={onDragEnd}
      onClick={onClick}
    >
      <span className="wg-infra-catalog-card-info">
        <span className="wg-infra-catalog-card-top">
          <span className={`wg-infra-dot ${dotClass}`} aria-hidden="true" />
          <span className="wg-mono wg-infra-catalog-card-name">{node.name}</span>
        </span>
        <span className="wg-mono wg-infra-catalog-card-sub">{metaParts.join(" · ")}</span>
      </span>
      {inUse ? (
        <span className="wg-infra-pill is-accent">
          <CheckIcon size={11} />
          {lang === "ru" ? "Добавлен" : "Added"}
        </span>
      ) : (
        <span className="wg-infra-catalog-add-btn" aria-hidden="true">
          <PlusIcon size={12} />
        </span>
      )}
    </button>
  );
}

function CatalogGatewayCard({
  gateway,
  inHops,
  isEgress,
  onClick,
  onDragStart,
  onDragEnd
}: {
  gateway: GatewayDTO;
  inHops: boolean;
  isEgress: boolean;
  onClick: () => void;
  onDragStart: (e: DragEvent<HTMLButtonElement>) => void;
  onDragEnd: () => void;
}) {
  const { t, lang } = useI18n();
  const inUse = inHops || isEgress;
  const dotClass =
    gateway.last_probe_ok === true
      ? "is-online"
      : gateway.last_probe_ok === false
        ? "is-fail"
        : "is-disabled";
  const host = typeof gateway.summary?.host === "string" ? gateway.summary.host : "";
  const rtt = gateway.last_probe_ok === true ? formatRtt(gateway.last_probe_rtt_ms) : "";
  const subParts = [gateway.protocol, host || gateway.last_probe_egress_ip, rtt].filter(
    Boolean
  );

  return (
    <button
      id={`wg-chain-palette-gw-${gateway.id}`}
      type="button"
      draggable={!inUse}
      data-in-use={inUse ? "true" : "false"}
      className={`wg-puzzle-chip wg-infra-catalog-card is-gateway ${inUse ? "is-in-use" : ""}`.trim()}
      onDragStart={onDragStart}
      onDragEnd={onDragEnd}
      onClick={onClick}
    >
      <span className="wg-infra-catalog-card-info">
        <span className="wg-infra-catalog-card-top">
          <span className={`wg-infra-dot ${dotClass}`} aria-hidden="true" />
          <span className="wg-mono wg-infra-catalog-card-name">{gateway.name}</span>
        </span>
        <span className="wg-mono wg-infra-catalog-card-sub">{subParts.join(" · ")}</span>
      </span>
      {inHops ? (
        <span className="wg-infra-pill is-purple">
          <CheckIcon size={11} />
          {lang === "ru" ? "Добавлен" : "Added"}
        </span>
      ) : isEgress ? (
        <span className="wg-infra-pill is-warn">{t("chains.badgeEgress")}</span>
      ) : (
        <span className="wg-infra-catalog-add-btn" aria-hidden="true">
          <PlusIcon size={12} />
        </span>
      )}
    </button>
  );
}

function CatalogTabsAndFilters({
  activeTab,
  nodesCount,
  gatewaysCount,
  filterText,
  quickFilter,
  onTabChange,
  onFilterTextChange,
  onQuickFilterChange
}: {
  activeTab: "nodes" | "gateways";
  nodesCount: number;
  gatewaysCount: number;
  filterText: string;
  quickFilter: CatalogQuickFilter;
  onTabChange: (tab: "nodes" | "gateways") => void;
  onFilterTextChange: (val: string) => void;
  onQuickFilterChange: (val: CatalogQuickFilter) => void;
}) {
  const { t, lang } = useI18n();
  const quickPills: Array<{ value: CatalogQuickFilter; label: string }> = [
    { value: "all", label: lang === "ru" ? "Все" : "All" },
    { value: "online", label: lang === "ru" ? "Онлайн" : "Online" },
    { value: "wg0", label: "wg0" }
  ];

  return (
    <>
      <div
        className="wg-infra-catalog-tabs"
        role="tablist"
        aria-label={lang === "ru" ? "Тип ресурса" : "Resource type"}
      >
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === "nodes"}
          className={`wg-infra-catalog-tab ${activeTab === "nodes" ? "is-active" : ""}`.trim()}
          onClick={() => onTabChange("nodes")}
        >
          <ServerIcon size={12} />
          <span>{lang === "ru" ? `Узлы (${nodesCount})` : `Nodes (${nodesCount})`}</span>
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === "gateways"}
          className={`wg-infra-catalog-tab ${activeTab === "gateways" ? "is-active" : ""}`.trim()}
          onClick={() => onTabChange("gateways")}
        >
          <GlobeIcon size={12} />
          <span>
            {lang === "ru" ? `Шлюзы (${gatewaysCount})` : `Gateways (${gatewaysCount})`}
          </span>
        </button>
      </div>

      <div className="wg-infra-search-wrap" style={{ maxWidth: "none" }}>
        <SearchIcon size={13} className="wg-infra-search-icon" />
        <input
          id="wg-chain-catalog-search"
          type="search"
          className="wg-infra-search-input"
          value={filterText}
          onChange={(e) => onFilterTextChange(e.target.value)}
          placeholder={t("chains.paletteFilterPlaceholder")}
          aria-label={t("chains.paletteFilterPlaceholder")}
        />
      </div>

      <div
        className="wg-infra-catalog-filters"
        role="group"
        aria-label={lang === "ru" ? "Быстрый фильтр" : "Quick filter"}
      >
        {quickPills.map((pill) => (
          <button
            key={pill.value}
            type="button"
            aria-pressed={quickFilter === pill.value}
            className={`wg-infra-filter-pill ${quickFilter === pill.value ? "is-active" : ""}`.trim()}
            onClick={() => onQuickFilterChange(pill.value)}
          >
            {pill.label}
          </button>
        ))}
      </div>
    </>
  );
}

function ResourceCatalogPanel({
  form,
  nodes,
  gateways,
  onClickBlock,
  onDragStartBlock,
  onDragEnd
}: {
  form: ChainFormState;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  onClickBlock: (kind: ChainHopKind, id: string) => void;
  onDragStartBlock: (e: DragEvent<HTMLButtonElement>, kind: ChainHopKind, id: string) => void;
  onDragEnd: () => void;
}) {
  const { t, lang } = useI18n();
  const [activeTab, setActiveTab] = useState<"nodes" | "gateways">("nodes");
  const [filterText, setFilterText] = useState("");
  const [quickFilter, setQuickFilter] = useState<CatalogQuickFilter>("all");

  const usedNodes = getUsedNodeIds(form.hops);
  const usedGateways = getUsedGatewayIds(form.hops, form.egress_mode, form.gateway_id);
  const visibleNodes = useMemo(
    () => filterCatalogNodes(nodes, filterText, quickFilter),
    [nodes, filterText, quickFilter]
  );
  const visibleGateways = useMemo(
    () => filterCatalogGateways(gateways, filterText, quickFilter),
    [gateways, filterText, quickFilter]
  );

  const activeShown = activeTab === "nodes" ? visibleNodes.length : visibleGateways.length;
  const activeTotal = activeTab === "nodes" ? nodes.length : gateways.length;

  return (
    <aside className="wg-infra-catalog" aria-label={t("chains.paletteTitle")}>
      <div className="wg-infra-catalog-head">
        <span className="wg-infra-catalog-title">
          {lang === "ru" ? "Каталог ресурсов" : "Resource Catalog"}
        </span>
        <span className="wg-infra-pill wg-tabular">{nodes.length + gateways.length}</span>
      </div>

      <CatalogTabsAndFilters
        activeTab={activeTab}
        nodesCount={nodes.length}
        gatewaysCount={gateways.length}
        filterText={filterText}
        quickFilter={quickFilter}
        onTabChange={setActiveTab}
        onFilterTextChange={setFilterText}
        onQuickFilterChange={setQuickFilter}
      />

      <div
        role="tabpanel"
        hidden={activeTab !== "nodes"}
        className="wg-infra-catalog-panel"
        aria-label={t("chains.paletteNodesTitle")}
      >
        <div className="wg-infra-catalog-list">
          {visibleNodes.length === 0 ? (
            <span className="wg-small wg-muted">{t("chains.paletteEmptyNodes")}</span>
          ) : (
            visibleNodes.map((n) => {
              const idStr = String(n.id);
              return (
                <CatalogNodeCard
                  key={n.id}
                  node={n}
                  inUse={usedNodes.has(idStr)}
                  onClick={() => onClickBlock("node", idStr)}
                  onDragStart={(e) => onDragStartBlock(e, "node", idStr)}
                  onDragEnd={onDragEnd}
                />
              );
            })
          )}
        </div>
      </div>

      <div
        role="tabpanel"
        hidden={activeTab !== "gateways"}
        className="wg-infra-catalog-panel"
        aria-label={t("chains.paletteGatewaysTitle")}
      >
        <div className="wg-infra-catalog-list">
          {visibleGateways.length === 0 ? (
            <span className="wg-small wg-muted">{t("chains.paletteEmptyGateways")}</span>
          ) : (
            visibleGateways.map((gw) => {
              const idStr = String(gw.id);
              return (
                <CatalogGatewayCard
                  key={gw.id}
                  gateway={gw}
                  inHops={usedGateways.hopIds.has(idStr)}
                  isEgress={usedGateways.egressId === idStr}
                  onClick={() => onClickBlock("gateway", idStr)}
                  onDragStart={(e) => onDragStartBlock(e, "gateway", idStr)}
                  onDragEnd={onDragEnd}
                />
              );
            })
          )}
        </div>
      </div>

      <div className="wg-infra-catalog-foot wg-tabular">
        <span>
          {lang === "ru"
            ? `Показано ${activeShown} из ${activeTotal} · Перетащите или +`
            : `Showing ${activeShown} of ${activeTotal} · Drag or click +`}
        </span>
      </div>
    </aside>
  );
}

function VerticalSpineChevron({
  tone = "neutral"
}: {
  tone?: "neutral" | "info" | "purple" | "ok" | "degraded" | "fail";
}) {
  const strokeColor =
    tone === "ok"
      ? "var(--infra-healthy)"
      : tone === "degraded"
        ? "var(--infra-warn)"
        : tone === "fail"
          ? "var(--infra-danger)"
          : undefined;
  return (
    <svg
      className={`wg-puzzle-spine-svg is-${tone}`}
      style={strokeColor ? { stroke: strokeColor } : undefined}
      viewBox="0 0 12 20"
      aria-hidden="true"
    >
      <line x1="6" y1="0" x2="6" y2="14" />
      <polyline points="2.5,10.5 6,15 9.5,10.5" />
    </svg>
  );
}

function ChainHopConnector({
  idx,
  hop,
  wg0Blocked,
  probing,
  hopProbe,
  onFamilyChange
}: {
  idx: number;
  hop: ChainHopFormItem;
  wg0Blocked: boolean;
  probing: boolean;
  hopProbe?: ChainHopProbeResultDTO;
  onFamilyChange: (family: ChainHopTransitFamily) => void;
}) {
  const { t } = useI18n();
  if (idx === 0) {
    return (
      <div className="wg-puzzle-connector is-entry" aria-hidden="true">
        <VerticalSpineChevron tone="info" />
      </div>
    );
  }
  const spineTone: "neutral" | "purple" | "ok" | "degraded" | "fail" =
    hopProbe && !hopProbe.skipped
      ? !hopProbe.ok
        ? "fail"
        : hopProbe.rtt_ms >= CHAIN_HIGH_LATENCY_MS
          ? "degraded"
          : "ok"
      : hop.kind === "gateway"
        ? "purple"
        : "neutral";

  const probeEdge =
    probing || hopProbe ? (
      <div className="wg-infra-connector-probe">
        <ChainInlineEdge
          hop={{ hop_order: idx, transit_family: hop.transit_family }}
          hopIndex={idx}
          probing={probing}
          hopProbe={hopProbe}
          compact
        />
      </div>
    ) : null;

  if (hop.kind === "gateway") {
    return (
      <div className="wg-puzzle-connector is-gateway-link">
        <VerticalSpineChevron tone={spineTone} />
        <span className="wg-infra-pill is-purple" data-hop-family="auto">
          auto · dialerProxy
        </span>
        {probeEdge}
      </div>
    );
  }
  return (
    <div className="wg-puzzle-connector">
      <VerticalSpineChevron tone={spineTone} />
      <div className="wg-puzzle-family-select">
        <Select
          id={`wg-chain-hop-${idx}-family`}
          ariaLabel={`${t("chains.hopFieldFamily")} #${idx + 1}`}
          autoWidth
          value={hop.transit_family}
          options={[
            { value: "ipv4", label: t("chains.familyIpv4") },
            { value: "ipv6", label: t("chains.familyIpv6") },
            {
              value: "wg0",
              label: wg0Blocked ? t("chains.wg0BlockedAfterGateway") : t("chains.familyWg0"),
              disabled: wg0Blocked
            }
          ]}
          onChange={(val) => onFamilyChange(val as ChainHopTransitFamily)}
        />
        {wg0Blocked ? (
          <span className="wg-small wg-muted wg-puzzle-wg0-note">
            {t("chains.wg0BlockedHint")}
          </span>
        ) : null}
      </div>
      {probeEdge}
    </div>
  );
}

function ChainPuzzleHopSelector({
  idx,
  hop,
  nodes,
  gateways,
  onUpdateHop
}: {
  idx: number;
  hop: ChainHopFormItem;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  onUpdateHop: (idx: number, next: ChainHopFormItem) => void;
}) {
  const { t } = useI18n();
  if (hop.kind === "gateway") {
    return (
      <div className="wg-puzzle-tile-select">
        <Select
          id={`wg-chain-hop-${idx}-gateway`}
          ariaLabel={`${t("chains.hopFieldGateway")} #${idx + 1}`}
          required
          placeholder={t("chains.selectGatewayHop")}
          value={hop.gateway_id}
          options={[
            { value: "", label: t("chains.selectGatewayHop") },
            ...gateways.map((gw) => ({
              value: String(gw.id),
              label: gw.name,
              badge: gw.protocol
            }))
          ]}
          onChange={(val) => onUpdateHop(idx, { ...hop, gateway_id: val })}
        />
      </div>
    );
  }
  return (
    <div className="wg-puzzle-tile-select">
      <Select
        id={`wg-chain-hop-${idx}-node`}
        ariaLabel={`${t("chains.hopFieldNode")} #${idx + 1}`}
        required
        placeholder={t("chains.selectNode")}
        value={hop.node_id}
        options={[
          { value: "", label: t("chains.selectNode") },
          ...nodes.map((n) => ({
            value: String(n.id),
            label: n.name,
            badge: n.enabled ? undefined : t("common.disabled")
          }))
        ]}
        onChange={(val) =>
          onUpdateHop(idx, {
            ...hop,
            node_id: val,
            transit_uuid: val === hop.node_id ? hop.transit_uuid : ""
          })
        }
      />
    </div>
  );
}

function HopTileActions({
  idx,
  totalHops,
  onMoveHop,
  onRemoveHop
}: {
  idx: number;
  totalHops: number;
  onMoveHop: (fromIdx: number, toIdx: number) => void;
  onRemoveHop: (idx: number) => void;
}) {
  const { t } = useI18n();
  return (
    <div className="wg-puzzle-tile-actions">
      <button
        id={`wg-chain-hop-${idx}-move-left`}
        type="button"
        className="wg-puzzle-action-btn"
        aria-label={t("chains.moveUp")}
        title={t("chains.moveUp")}
        disabled={idx === 0}
        onClick={() => onMoveHop(idx, idx - 1)}
      >
        <ArrowUpIcon size={13} />
      </button>
      <button
        id={`wg-chain-hop-${idx}-move-right`}
        type="button"
        className="wg-puzzle-action-btn"
        aria-label={t("chains.moveDown")}
        title={t("chains.moveDown")}
        disabled={idx === totalHops - 1}
        onClick={() => onMoveHop(idx, idx + 1)}
      >
        <ArrowDownIcon size={13} />
      </button>
      <button
        id={`wg-chain-hop-${idx}-remove`}
        type="button"
        className="wg-puzzle-action-btn is-danger"
        aria-label={t("chains.removeHop")}
        title={t("chains.removeHop")}
        disabled={totalHops <= 1}
        onClick={() => onRemoveHop(idx)}
      >
        <CloseIcon size={13} />
      </button>
    </div>
  );
}

function HopTileRoleBadge({ idx, kind }: { idx: number; kind: ChainHopKind }) {
  const { t, lang } = useI18n();
  if (idx === 0) {
    return (
      <span className="wg-infra-pill is-info wg-puzzle-role-badge">
        {t("chains.hopEntryBadge")}
      </span>
    );
  }
  if (kind === "gateway") {
    return (
      <span className="wg-infra-pill is-purple wg-puzzle-role-badge">
        {t("chains.hopKindGateway")}
      </span>
    );
  }
  return (
    <span className="wg-infra-pill wg-puzzle-role-badge">
      {lang === "ru" ? "Релей" : "Relay"}
    </span>
  );
}

function HopTileSubmeta({
  selectedNode,
  selectedGw
}: {
  selectedNode?: NodeDTO;
  selectedGw?: GatewayDTO;
}) {
  if (selectedNode) {
    return (
      <div className="wg-infra-hop-submeta wg-mono">
        {selectedNode.public_ipv4 ? <span>v4: {selectedNode.public_ipv4}</span> : null}
        {selectedNode.wg_ip ? <span>wg0: {selectedNode.wg_ip}</span> : null}
        <span>{selectedNode.client_transport ?? "xhttp"}</span>
      </div>
    );
  }
  if (selectedGw) {
    return (
      <div className="wg-infra-hop-submeta wg-mono">
        <span>{selectedGw.protocol}</span>
        {selectedGw.last_probe_egress_ip ? (
          <span>{selectedGw.last_probe_egress_ip}</span>
        ) : null}
      </div>
    );
  }
  return null;
}

function HopTileWarnings({
  missingIp,
  missingSenderIpv6
}: {
  missingIp: string | null;
  missingSenderIpv6: string | null;
}) {
  const { t } = useI18n();
  if (!missingIp && !missingSenderIpv6) {
    return null;
  }
  return (
    <div className="wg-banner wg-banner-warn wg-puzzle-tile-warn" role="status">
      <AlertIcon size={13} />
      <div className="wg-puzzle-tile-warn-lines">
        {missingIp ? (
          <span>{t("chains.missingTransitIpWarn", { field: missingIp })}</span>
        ) : null}
        {missingSenderIpv6 ? (
          <span>{t("chains.missingSenderIpv6Warn", { node: missingSenderIpv6 })}</span>
        ) : null}
      </div>
    </div>
  );
}

function ChainPuzzleHopTile({
  idx,
  hops,
  nodes,
  gateways,
  dropState,
  probeClass,
  onUpdateHop,
  onMoveHop,
  onRemoveHop,
  onDragStartTile,
  onDragOverTile,
  onDropOnTile,
  onDragEnd
}: {
  idx: number;
  hops: ChainHopFormItem[];
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  dropState: "none" | "valid" | "invalid";
  probeClass: string;
  onUpdateHop: (idx: number, next: ChainHopFormItem) => void;
  onMoveHop: (fromIdx: number, toIdx: number) => void;
  onRemoveHop: (idx: number) => void;
  onDragStartTile: (e: DragEvent<HTMLElement>, idx: number) => void;
  onDragOverTile: (e: DragEvent<HTMLElement>, idx: number) => void;
  onDropOnTile: (e: DragEvent<HTMLElement>, idx: number) => void;
  onDragEnd: () => void;
}) {
  const { t } = useI18n();
  const hop = hops[idx];
  const totalHops = hops.length;
  const selectedNode =
    hop.kind === "node" ? nodes.find((n) => String(n.id) === hop.node_id) : undefined;
  const selectedGw =
    hop.kind === "gateway" ? gateways.find((g) => String(g.id) === hop.gateway_id) : undefined;
  const missingIp =
    idx > 0 && hop.kind === "node"
      ? missingTransitIpField(selectedNode, hop.transit_family)
      : null;
  const missingSenderIpv6 = missingSenderIpv6NodeName(hops, idx, nodes);

  function handleReorderKeyDown(e: KeyboardEvent<HTMLElement>) {
    if ((e.key === "ArrowUp" || e.key === "ArrowLeft") && idx > 0) {
      e.preventDefault();
      onMoveHop(idx, idx - 1);
    } else if ((e.key === "ArrowDown" || e.key === "ArrowRight") && idx < totalHops - 1) {
      e.preventDefault();
      onMoveHop(idx, idx + 1);
    }
  }

  const dropClass =
    dropState === "valid"
      ? "is-drop-target"
      : dropState === "invalid"
        ? "is-drop-invalid"
        : "";

  return (
    <div
      id={`wg-chain-hop-${idx}`}
      data-hop-index={idx}
      data-hop-kind={hop.kind}
      draggable={totalHops > 1}
      className={`wg-puzzle-tile ${hop.kind === "gateway" ? "is-gateway" : "is-node"} ${dropClass} ${probeClass}`.trim()}
      onDragStart={(e) => onDragStartTile(e, idx)}
      onDragOver={(e) => onDragOverTile(e, idx)}
      onDrop={(e) => onDropOnTile(e, idx)}
      onDragEnd={onDragEnd}
    >
      <div className="wg-puzzle-tile-row">
        <button
          id={`wg-chain-hop-${idx}-handle`}
          type="button"
          className="wg-puzzle-drag-handle"
          aria-label={t("chains.dragHandleLabel", { index: idx + 1 })}
          title={t("chains.dragHandleLabel", { index: idx + 1 })}
          onKeyDown={handleReorderKeyDown}
        >
          <GripVerticalIcon size={13} />
          <span className="wg-puzzle-step-num wg-tabular">{idx + 1}</span>
        </button>

        <span
          className={`wg-puzzle-kind-icon ${hop.kind === "gateway" ? "is-gateway" : "is-node"}`}
          aria-hidden="true"
        >
          {hop.kind === "gateway" ? <GlobeIcon size={14} /> : <ServerIcon size={14} />}
        </span>

        <HopTileRoleBadge idx={idx} kind={hop.kind} />

        <ChainPuzzleHopSelector
          idx={idx}
          hop={hop}
          nodes={nodes}
          gateways={gateways}
          onUpdateHop={onUpdateHop}
        />

        <HopTileActions
          idx={idx}
          totalHops={totalHops}
          onMoveHop={onMoveHop}
          onRemoveHop={onRemoveHop}
        />
      </div>

      <HopTileSubmeta selectedNode={selectedNode} selectedGw={selectedGw} />
      <HopTileWarnings missingIp={missingIp} missingSenderIpv6={missingSenderIpv6} />
    </div>
  );
}

function readDragPayload(
  e: DragEvent<HTMLElement>,
  fallback: DragPayload | null
): DragPayload | null {
  try {
    const raw = e.dataTransfer?.getData("application/x-waygate-puzzle");
    if (raw) {
      return JSON.parse(raw) as DragPayload;
    }
  } catch {
    // Ignore malformed drag data and use active drag ref fallback
  }
  return fallback;
}

function ChainPuzzleTrack({
  form,
  nodes,
  gateways,
  probing,
  probeResult,
  dropIndicator,
  endDropActive,
  onUpdateHop,
  onMoveHop,
  onRemoveHop,
  onDragStartTile,
  onDragOverTile,
  onDropOnTile,
  onDragOverTrackEnd,
  onDragLeaveTrackEnd,
  onDropOnTrackEnd,
  onDragEnd
}: {
  form: ChainFormState;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  probing: boolean;
  probeResult?: ChainProbeResultDTO;
  dropIndicator: { idx: number; state: "valid" | "invalid" } | null;
  endDropActive: boolean;
  onUpdateHop: (idx: number, next: ChainHopFormItem) => void;
  onMoveHop: (fromIdx: number, toIdx: number) => void;
  onRemoveHop: (idx: number) => void;
  onDragStartTile: (e: DragEvent<HTMLElement>, idx: number) => void;
  onDragOverTile: (e: DragEvent<HTMLElement>, idx: number) => void;
  onDropOnTile: (e: DragEvent<HTMLElement>, idx: number) => void;
  onDragOverTrackEnd: (e: DragEvent<HTMLElement>) => void;
  onDragLeaveTrackEnd: () => void;
  onDropOnTrackEnd: (e: DragEvent<HTMLElement>) => void;
  onDragEnd: () => void;
}) {
  const { t } = useI18n();
  const parsedPort = Number(form.entry_port);
  const displayPort = Number.isInteger(parsedPort) && parsedPort > 0 ? parsedPort : 443;
  const probeByOrder = useMemo(
    () => new Map(probeResult?.hops.map((h) => [h.hop_order, h]) ?? []),
    [probeResult]
  );

  return (
    <div
      className="wg-puzzle-track-scroll"
      role="region"
      aria-label={t("chains.puzzleSchemaAria")}
    >
      <div className="wg-puzzle-track">
        <div className="wg-puzzle-cap is-client">
          <span className="wg-puzzle-cap-dot is-client" aria-hidden="true" />
          <span className="wg-puzzle-cap-title">{t("chains.puzzleClientLabel")}</span>
          <span className="wg-infra-pill is-info wg-mono">:{displayPort}</span>
        </div>

        {form.hops.map((hop, idx) => {
          const hopProbe = probeByOrder.get(idx);
          return (
            <Fragment key={hop.uid ?? `hop-slot-${idx}`}>
              <ChainHopConnector
                idx={idx}
                hop={hop}
                wg0Blocked={isWg0ForbiddenAt(form.hops, idx)}
                probing={probing}
                hopProbe={hopProbe}
                onFamilyChange={(family) =>
                  onUpdateHop(idx, { ...hop, transit_family: family })
                }
              />
              <ChainPuzzleHopTile
                idx={idx}
                hops={form.hops}
                nodes={nodes}
                gateways={gateways}
                dropState={dropIndicator?.idx === idx ? dropIndicator.state : "none"}
                probeClass={resolveHopTileProbeClass(idx, probing, probeResult, hopProbe)}
                onUpdateHop={onUpdateHop}
                onMoveHop={onMoveHop}
                onRemoveHop={onRemoveHop}
                onDragStartTile={onDragStartTile}
                onDragOverTile={onDragOverTile}
                onDropOnTile={onDropOnTile}
                onDragEnd={onDragEnd}
              />
            </Fragment>
          );
        })}

        <div
          className="wg-puzzle-connector is-egress"
          onDragOver={onDragOverTrackEnd}
          onDragLeave={onDragLeaveTrackEnd}
          onDrop={onDropOnTrackEnd}
        >
          <VerticalSpineChevron
            tone={
              probeResult?.gateway_probe
                ? !probeResult.gateway_probe.ok
                  ? "fail"
                  : probeResult.gateway_probe.rtt_ms >= CHAIN_HIGH_LATENCY_MS
                    ? "degraded"
                    : "ok"
                : "neutral"
            }
          />
        </div>

        <div
          className={`wg-puzzle-cap is-egress is-egress-${form.egress_mode} ${endDropActive ? "is-drop-target" : ""}`.trim()}
          onDragOver={onDragOverTrackEnd}
          onDragLeave={onDragLeaveTrackEnd}
          onDrop={onDropOnTrackEnd}
        >
          <span
            className={`wg-puzzle-cap-dot is-egress-${form.egress_mode}`}
            aria-hidden="true"
          />
          <span className="wg-puzzle-cap-title">{t("chains.puzzleEgressLabel")}</span>
          <span className="wg-small wg-mono">{formatEgressCapLabel(form, gateways, t)}</span>
          {probeResult?.gateway_probe?.egress_ip ? (
            <span className="wg-infra-pill is-healthy wg-mono">
              {probeResult.gateway_probe.egress_ip}
            </span>
          ) : null}
          <span className="wg-puzzle-drop-hint">{t("chains.dropToAppendHint")}</span>
        </div>
      </div>
    </div>
  );
}

function usePuzzleDragHandlers(
  form: ChainFormState,
  applyMutation: (res: PuzzleMutationResult) => void
) {
  const activeDragRef = useRef<DragPayload | null>(null);
  const [dropIndicator, setDropIndicator] = useState<{
    idx: number;
    state: "valid" | "invalid";
  } | null>(null);
  const [endDropActive, setEndDropActive] = useState(false);

  function startDrag(e: DragEvent<HTMLElement>, payload: DragPayload) {
    activeDragRef.current = payload;
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = payload.source === "palette" ? "copy" : "move";
      e.dataTransfer.setData("application/x-waygate-puzzle", JSON.stringify(payload));
      e.dataTransfer.setData("text/plain", JSON.stringify(payload));
    }
  }

  function clearDrag() {
    activeDragRef.current = null;
    setDropIndicator(null);
    setEndDropActive(false);
  }

  function handleTileDrop(e: DragEvent<HTMLElement>, targetIdx: number) {
    e.preventDefault();
    const payload = readDragPayload(e, activeDragRef.current);
    clearDrag();
    if (!payload) {
      return;
    }
    if (payload.source === "palette") {
      applyMutation(tryAddPaletteBlock(form, payload.kind, payload.id, targetIdx));
      return;
    }
    applyMutation(tryMoveHop(form, payload.index, targetIdx));
  }

  function handleTrackEndDrop(e: DragEvent<HTMLElement>) {
    e.preventDefault();
    const payload = readDragPayload(e, activeDragRef.current);
    clearDrag();
    if (!payload) {
      return;
    }
    if (payload.source === "palette") {
      applyMutation(tryAddPaletteBlock(form, payload.kind, payload.id));
      return;
    }
    applyMutation(tryMoveHop(form, payload.index, form.hops.length - 1));
  }

  function handleDragOverTile(e: DragEvent<HTMLElement>, targetIdx: number) {
    e.preventDefault();
    setEndDropActive(false);
    const invalid = isDropInvalidForIndex(activeDragRef.current, targetIdx, form.hops);
    setDropIndicator({ idx: targetIdx, state: invalid ? "invalid" : "valid" });
  }

  function handleDragOverTrackEnd(e: DragEvent<HTMLElement>) {
    e.preventDefault();
    setDropIndicator(null);
    setEndDropActive(true);
  }

  return {
    dropIndicator,
    endDropActive,
    setEndDropActive,
    startDrag,
    clearDrag,
    handleTileDrop,
    handleTrackEndDrop,
    handleDragOverTile,
    handleDragOverTrackEnd
  };
}

export function ChainPuzzleBuilder({
  form,
  nodes,
  gateways,
  probing = false,
  probeResult,
  topSlot,
  bottomSlot,
  onChange
}: {
  form: ChainFormState;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  probing?: boolean;
  probeResult?: ChainProbeResultDTO;
  topSlot?: ReactNode;
  bottomSlot?: ReactNode;
  onChange: (next: ChainFormState) => void;
}) {
  const { t } = useI18n();
  const toast = useToast();

  function applyMutation(res: PuzzleMutationResult) {
    if (!res.ok && res.errorKey) {
      toast.warning(t(res.errorKey));
      return;
    }
    onChange(res.form);
    if (res.noticeKey) {
      toast.info(t(res.noticeKey));
    }
  }

  const drag = usePuzzleDragHandlers(form, applyMutation);

  return (
    <div className="wg-infra-builder-shell">
      <ResourceCatalogPanel
        form={form}
        nodes={nodes}
        gateways={gateways}
        onClickBlock={(kind, id) => applyMutation(tryAddPaletteBlock(form, kind, id))}
        onDragStartBlock={(e, kind, id) => drag.startDrag(e, { source: "palette", kind, id })}
        onDragEnd={drag.clearDrag}
      />

      <div className="wg-infra-workspace">
        {topSlot}

        <div className="wg-infra-canvas-card">
          <div className="wg-puzzle-topbar">
            <div className="wg-puzzle-topbar-head">
              <div className="wg-kv">
                <strong>{t("chains.hopsTitle")}</strong>
                <span className="wg-infra-pill wg-tabular">
                  {t("chains.hopsCountBadge", {
                    count: form.hops.length,
                    max: MAX_CHAIN_HOPS
                  })}
                </span>
              </div>
              <button
                id="wg-chain-add-hop"
                type="button"
                className="wg-btn wg-btn-sm"
                disabled={form.hops.length >= MAX_CHAIN_HOPS}
                onClick={() => applyMutation(tryAddEmptyNodeHop(form))}
              >
                <PlusIcon size={14} />
                {t("chains.addHop")}
              </button>
            </div>
            <PuzzleSummaryRibbon form={form} nodes={nodes} gateways={gateways} />
          </div>

          <div className="wg-infra-canvas-surface">
            <ChainPuzzleTrack
              form={form}
              nodes={nodes}
              gateways={gateways}
              probing={probing}
              probeResult={probeResult}
              dropIndicator={drag.dropIndicator}
              endDropActive={drag.endDropActive}
              onUpdateHop={(targetIdx, nextHop) =>
                applyMutation(tryUpdateHop(form, targetIdx, nextHop))
              }
              onMoveHop={(fromIdx, toIdx) => applyMutation(tryMoveHop(form, fromIdx, toIdx))}
              onRemoveHop={(targetIdx) => applyMutation(tryRemoveHop(form, targetIdx))}
              onDragStartTile={(e, dragIdx) =>
                drag.startDrag(e, { source: "track", index: dragIdx })
              }
              onDragOverTile={drag.handleDragOverTile}
              onDropOnTile={drag.handleTileDrop}
              onDragOverTrackEnd={drag.handleDragOverTrackEnd}
              onDragLeaveTrackEnd={() => drag.setEndDropActive(false)}
              onDropOnTrackEnd={drag.handleTrackEndDrop}
              onDragEnd={drag.clearDrag}
            />
          </div>
        </div>

        {bottomSlot}
      </div>
    </div>
  );
}
