import {
  Fragment,
  useMemo,
  useRef,
  useState,
  type DragEvent,
  type KeyboardEvent
} from "react";
import type { ChainHopKind, ChainHopTransitFamily, GatewayDTO, NodeDTO } from "../api/types";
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
import {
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

function PaletteNodeChip({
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
  const { t } = useI18n();
  return (
    <button
      id={`wg-chain-palette-node-${node.id}`}
      type="button"
      draggable
      data-in-use={inUse ? "true" : "false"}
      className={`wg-puzzle-chip is-node ${inUse ? "is-in-use" : ""}`.trim()}
      onDragStart={onDragStart}
      onDragEnd={onDragEnd}
      onClick={onClick}
    >
      <span className="wg-puzzle-chip-main">
        <ServerIcon size={13} />
        <span className="wg-mono wg-puzzle-chip-name">{node.name}</span>
        {!node.enabled ? (
          <span className="wg-badge wg-badge-warn">{t("common.disabled")}</span>
        ) : null}
      </span>
      <span className="wg-puzzle-chip-state">
        {inUse ? (
          <>
            <CheckIcon size={12} />
            <span>{t("chains.badgeInChain")}</span>
          </>
        ) : (
          <PlusIcon size={12} />
        )}
      </span>
    </button>
  );
}

function PaletteGatewayChip({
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
  const { t } = useI18n();
  const inUse = inHops || isEgress;
  return (
    <button
      id={`wg-chain-palette-gw-${gateway.id}`}
      type="button"
      draggable
      data-in-use={inUse ? "true" : "false"}
      className={`wg-puzzle-chip is-gateway ${inUse ? "is-in-use" : ""}`.trim()}
      onDragStart={onDragStart}
      onDragEnd={onDragEnd}
      onClick={onClick}
    >
      <span className="wg-puzzle-chip-main">
        <GlobeIcon size={13} />
        <span className="wg-mono wg-puzzle-chip-name">{gateway.name}</span>
        <span className="wg-puzzle-chip-proto wg-mono">{gateway.protocol}</span>
      </span>
      <span className="wg-puzzle-chip-state">
        {inHops ? (
          <>
            <CheckIcon size={12} />
            <span>{t("chains.badgeInChain")}</span>
          </>
        ) : isEgress ? (
          <span className="wg-badge wg-badge-warn">{t("chains.badgeEgress")}</span>
        ) : (
          <PlusIcon size={12} />
        )}
      </span>
    </button>
  );
}

function ChainPaletteSection({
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
  const { t } = useI18n();
  const [filterText, setFilterText] = useState("");
  const usedNodes = getUsedNodeIds(form.hops);
  const usedGateways = getUsedGatewayIds(form.hops, form.egress_mode, form.gateway_id);
  const showFilter = nodes.length + gateways.length > 8;
  const query = filterText.trim().toLowerCase();

  const visibleNodes = query
    ? nodes.filter((n) => n.name.toLowerCase().includes(query))
    : nodes;
  const visibleGateways = query
    ? gateways.filter(
        (gw) =>
          gw.name.toLowerCase().includes(query) || gw.protocol.toLowerCase().includes(query)
      )
    : gateways;

  return (
    <aside className="wg-puzzle-palette" aria-label={t("chains.paletteTitle")}>
      <div className="wg-puzzle-palette-head">
        <span className="wg-puzzle-palette-title">{t("chains.paletteTitle")}</span>
        <span className="wg-badge wg-tabular">{nodes.length + gateways.length}</span>
      </div>

      {showFilter ? (
        <div className="wg-puzzle-search">
          <SearchIcon size={13} className="wg-puzzle-search-icon" />
          <input
            type="search"
            className="wg-input wg-puzzle-search-input"
            value={filterText}
            onChange={(e) => setFilterText(e.target.value)}
            placeholder={t("chains.paletteFilterPlaceholder")}
            aria-label={t("chains.paletteFilterPlaceholder")}
          />
        </div>
      ) : null}

      <div className="wg-puzzle-palette-groups">
        <div className="wg-puzzle-group">
          <div className="wg-puzzle-group-label">
            <ServerIcon size={12} />
            <span>{t("chains.paletteNodesTitle")}</span>
            <span className="wg-puzzle-group-count wg-tabular">{visibleNodes.length}</span>
          </div>
          <div className="wg-puzzle-chips">
            {visibleNodes.length === 0 ? (
              <span className="wg-small wg-muted">{t("chains.paletteEmptyNodes")}</span>
            ) : (
              visibleNodes.map((n) => {
                const idStr = String(n.id);
                return (
                  <PaletteNodeChip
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

        <div className="wg-puzzle-group">
          <div className="wg-puzzle-group-label">
            <GlobeIcon size={12} />
            <span>{t("chains.paletteGatewaysTitle")}</span>
            <span className="wg-puzzle-group-count wg-tabular">{visibleGateways.length}</span>
          </div>
          <div className="wg-puzzle-chips">
            {visibleGateways.length === 0 ? (
              <span className="wg-small wg-muted">{t("chains.paletteEmptyGateways")}</span>
            ) : (
              visibleGateways.map((gw) => {
                const idStr = String(gw.id);
                return (
                  <PaletteGatewayChip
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
      </div>

      <p className="wg-puzzle-palette-foot">{t("chains.paletteHint")}</p>
    </aside>
  );
}

function VerticalSpineChevron({ tone = "neutral" }: { tone?: "neutral" | "info" | "purple" }) {
  return (
    <svg className={`wg-puzzle-spine-svg is-${tone}`} viewBox="0 0 12 20" aria-hidden="true">
      <line x1="6" y1="0" x2="6" y2="14" />
      <polyline points="2.5,10.5 6,15 9.5,10.5" />
    </svg>
  );
}

function ChainHopConnector({
  idx,
  hop,
  wg0Blocked,
  onFamilyChange
}: {
  idx: number;
  hop: ChainHopFormItem;
  wg0Blocked: boolean;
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
  if (hop.kind === "gateway") {
    return (
      <div className="wg-puzzle-connector is-gateway-link">
        <VerticalSpineChevron tone="purple" />
        <span className="wg-badge wg-badge-purple" data-hop-family="auto">
          auto · dialerProxy
        </span>
      </div>
    );
  }
  return (
    <div className="wg-puzzle-connector">
      <VerticalSpineChevron tone="neutral" />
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

function ChainPuzzleHopTile({
  idx,
  hops,
  nodes,
  gateways,
  dropState,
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
      className={`wg-puzzle-tile ${hop.kind === "gateway" ? "is-gateway" : "is-node"} ${dropClass}`.trim()}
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

        {idx === 0 ? (
          <span className="wg-badge wg-badge-info wg-puzzle-role-badge">
            {t("chains.hopEntryBadge")}
          </span>
        ) : hop.kind === "gateway" ? (
          <span className="wg-badge wg-badge-purple wg-puzzle-role-badge">
            {t("chains.hopKindGateway")}
          </span>
        ) : null}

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

      {missingIp || missingSenderIpv6 ? (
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
      ) : null}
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
          <span className="wg-badge wg-mono">:{displayPort}</span>
        </div>

        {form.hops.map((hop, idx) => (
          <Fragment key={hop.uid ?? `hop-slot-${idx}`}>
            <ChainHopConnector
              idx={idx}
              hop={hop}
              wg0Blocked={isWg0ForbiddenAt(form.hops, idx)}
              onFamilyChange={(family) => onUpdateHop(idx, { ...hop, transit_family: family })}
            />
            <ChainPuzzleHopTile
              idx={idx}
              hops={form.hops}
              nodes={nodes}
              gateways={gateways}
              dropState={dropIndicator?.idx === idx ? dropIndicator.state : "none"}
              onUpdateHop={onUpdateHop}
              onMoveHop={onMoveHop}
              onRemoveHop={onRemoveHop}
              onDragStartTile={onDragStartTile}
              onDragOverTile={onDragOverTile}
              onDropOnTile={onDropOnTile}
              onDragEnd={onDragEnd}
            />
          </Fragment>
        ))}

        <div
          className="wg-puzzle-connector is-egress"
          onDragOver={onDragOverTrackEnd}
          onDragLeave={onDragLeaveTrackEnd}
          onDrop={onDropOnTrackEnd}
        >
          <VerticalSpineChevron tone="neutral" />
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
          <span className="wg-puzzle-drop-hint">{t("chains.dropToAppendHint")}</span>
        </div>
      </div>
    </div>
  );
}

export function ChainPuzzleBuilder({
  form,
  nodes,
  gateways,
  onChange
}: {
  form: ChainFormState;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  onChange: (next: ChainFormState) => void;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const activeDragRef = useRef<DragPayload | null>(null);
  const [dropIndicator, setDropIndicator] = useState<{
    idx: number;
    state: "valid" | "invalid";
  } | null>(null);
  const [endDropActive, setEndDropActive] = useState(false);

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

  return (
    <div className="wg-puzzle-builder">
      <div className="wg-puzzle-topbar">
        <div className="wg-puzzle-topbar-head">
          <div className="wg-kv">
            <strong>{t("chains.hopsTitle")}</strong>
            <span className="wg-badge wg-tabular">
              {t("chains.hopsCountBadge", { count: form.hops.length, max: MAX_CHAIN_HOPS })}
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

      <div className="wg-puzzle-workspace">
        <ChainPuzzleTrack
          form={form}
          nodes={nodes}
          gateways={gateways}
          dropIndicator={dropIndicator}
          endDropActive={endDropActive}
          onUpdateHop={(targetIdx, nextHop) =>
            applyMutation(tryUpdateHop(form, targetIdx, nextHop))
          }
          onMoveHop={(fromIdx, toIdx) => applyMutation(tryMoveHop(form, fromIdx, toIdx))}
          onRemoveHop={(targetIdx) => applyMutation(tryRemoveHop(form, targetIdx))}
          onDragStartTile={(e, dragIdx) => startDrag(e, { source: "track", index: dragIdx })}
          onDragOverTile={(e, targetIdx) => {
            e.preventDefault();
            setEndDropActive(false);
            const invalid = isDropInvalidForIndex(activeDragRef.current, targetIdx, form.hops);
            setDropIndicator({ idx: targetIdx, state: invalid ? "invalid" : "valid" });
          }}
          onDropOnTile={handleTileDrop}
          onDragOverTrackEnd={(e) => {
            e.preventDefault();
            setDropIndicator(null);
            setEndDropActive(true);
          }}
          onDragLeaveTrackEnd={() => setEndDropActive(false)}
          onDropOnTrackEnd={handleTrackEndDrop}
          onDragEnd={clearDrag}
        />

        <ChainPaletteSection
          form={form}
          nodes={nodes}
          gateways={gateways}
          onClickBlock={(kind, id) => applyMutation(tryAddPaletteBlock(form, kind, id))}
          onDragStartBlock={(e, kind, id) => startDrag(e, { source: "palette", kind, id })}
          onDragEnd={clearDrag}
        />
      </div>
    </div>
  );
}
