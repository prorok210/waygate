import { Fragment, useRef, useState, type DragEvent, type KeyboardEvent } from "react";
import type { ChainHopKind, ChainHopTransitFamily, GatewayDTO, NodeDTO } from "../api/types";
import {
  AlertIcon,
  ArrowLeftIcon,
  ArrowRightIcon,
  CloseIcon,
  GlobeIcon,
  GripVerticalIcon,
  PlusIcon,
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
  const usedNodes = getUsedNodeIds(form.hops);
  const usedGateways = getUsedGatewayIds(form.hops, form.egress_mode, form.gateway_id);

  return (
    <div className="wg-puzzle-palette">
      <div className="wg-puzzle-palette-head">
        <span className="wg-small" style={{ fontWeight: 600 }}>
          {t("chains.paletteTitle")}
        </span>
        <span className="wg-small wg-muted">{t("chains.paletteHint")}</span>
      </div>

      <div className="wg-puzzle-palette-groups">
        <div className="wg-puzzle-group">
          <div className="wg-puzzle-group-label">
            <ServerIcon size={13} />
            <span>{t("chains.paletteNodesTitle")}</span>
          </div>
          <div className="wg-puzzle-chips">
            {nodes.length === 0 ? (
              <span className="wg-small wg-muted">{t("chains.paletteEmptyNodes")}</span>
            ) : (
              nodes.map((n) => {
                const idStr = String(n.id);
                const inUse = usedNodes.has(idStr);
                return (
                  <button
                    key={n.id}
                    id={`wg-chain-palette-node-${n.id}`}
                    type="button"
                    draggable
                    data-in-use={inUse ? "true" : "false"}
                    className={`wg-puzzle-chip is-node ${inUse ? "is-in-use" : ""}`}
                    onDragStart={(e) => onDragStartBlock(e, "node", idStr)}
                    onDragEnd={onDragEnd}
                    onClick={() => onClickBlock("node", idStr)}
                  >
                    <ServerIcon size={13} />
                    <span className="wg-mono">{n.name}</span>
                    {inUse ? (
                      <span className="wg-badge wg-badge-info">
                        {t("chains.badgeInChain")}
                      </span>
                    ) : !n.enabled ? (
                      <span className="wg-badge wg-badge-warn">{t("common.disabled")}</span>
                    ) : null}
                  </button>
                );
              })
            )}
          </div>
        </div>

        <div className="wg-puzzle-group">
          <div className="wg-puzzle-group-label">
            <GlobeIcon size={13} />
            <span>{t("chains.paletteGatewaysTitle")}</span>
          </div>
          <div className="wg-puzzle-chips">
            {gateways.length === 0 ? (
              <span className="wg-small wg-muted">{t("chains.paletteEmptyGateways")}</span>
            ) : (
              gateways.map((gw) => {
                const idStr = String(gw.id);
                const inHops = usedGateways.hopIds.has(idStr);
                const isEgress = usedGateways.egressId === idStr;
                const inUse = inHops || isEgress;
                return (
                  <button
                    key={gw.id}
                    id={`wg-chain-palette-gw-${gw.id}`}
                    type="button"
                    draggable
                    data-in-use={inUse ? "true" : "false"}
                    className={`wg-puzzle-chip is-gateway ${inUse ? "is-in-use" : ""}`}
                    onDragStart={(e) => onDragStartBlock(e, "gateway", idStr)}
                    onDragEnd={onDragEnd}
                    onClick={() => onClickBlock("gateway", idStr)}
                  >
                    <GlobeIcon size={13} />
                    <span className="wg-mono">{gw.name}</span>
                    <span className="wg-badge wg-badge-purple">{gw.protocol}</span>
                    {inHops ? (
                      <span className="wg-badge">{t("chains.badgeInChain")}</span>
                    ) : isEgress ? (
                      <span className="wg-badge wg-badge-warn">{t("chains.badgeEgress")}</span>
                    ) : null}
                  </button>
                );
              })
            )}
          </div>
        </div>
      </div>
    </div>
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
        <span className="wg-puzzle-connector-line" />
        <span className="wg-puzzle-connector-arrow">→</span>
      </div>
    );
  }
  if (hop.kind === "gateway") {
    return (
      <div className="wg-puzzle-connector is-gateway-link">
        <span className="wg-puzzle-connector-line" />
        <span className="wg-badge wg-badge-purple" data-hop-family="auto">
          auto
        </span>
        <span className="wg-puzzle-connector-arrow">→</span>
      </div>
    );
  }
  return (
    <div className="wg-puzzle-connector">
      <span className="wg-puzzle-connector-line" />
      <div className="wg-puzzle-family-select">
        <Select
          id={`wg-chain-hop-${idx}-family`}
          aria-label={`${t("chains.hopFieldFamily")} #${idx + 1}`}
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
      <span className="wg-puzzle-connector-arrow">→</span>
    </div>
  );
}

function ChainPuzzleHopBody({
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
  const selectedNode =
    hop.kind === "node" ? nodes.find((n) => String(n.id) === hop.node_id) : undefined;
  const missingIp =
    idx > 0 && hop.kind === "node"
      ? missingTransitIpField(selectedNode, hop.transit_family)
      : null;

  return (
    <div className="wg-puzzle-tile-body">
      {hop.kind === "gateway" ? (
        <div className="wg-field">
          <label htmlFor={`wg-chain-hop-${idx}-gateway`}>{t("chains.hopFieldGateway")}</label>
          <Select
            id={`wg-chain-hop-${idx}-gateway`}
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
      ) : (
        <div className="wg-field">
          <label htmlFor={`wg-chain-hop-${idx}-node`}>{t("chains.hopFieldNode")}</label>
          <Select
            id={`wg-chain-hop-${idx}-node`}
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
      )}

      {missingIp ? (
        <div className="wg-banner wg-banner-warn wg-puzzle-tile-warn" role="status">
          <span>{t("chains.missingTransitIpWarn", { field: missingIp })}</span>
        </div>
      ) : null}
    </div>
  );
}

function ChainPuzzleHopTile({
  idx,
  totalHops,
  hop,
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
  totalHops: number;
  hop: ChainHopFormItem;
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

  function handleReorderKeyDown(e: KeyboardEvent<HTMLElement>) {
    if (e.key === "ArrowLeft" && idx > 0) {
      e.preventDefault();
      onMoveHop(idx, idx - 1);
    } else if (e.key === "ArrowRight" && idx < totalHops - 1) {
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
      className={`wg-puzzle-tile ${hop.kind === "gateway" ? "is-gateway" : "is-node"} ${dropClass}`}
      onDragStart={(e) => onDragStartTile(e, idx)}
      onDragOver={(e) => onDragOverTile(e, idx)}
      onDrop={(e) => onDropOnTile(e, idx)}
      onDragEnd={onDragEnd}
    >
      <div className="wg-puzzle-tile-head">
        <button
          id={`wg-chain-hop-${idx}-handle`}
          type="button"
          className="wg-puzzle-drag-handle"
          aria-label={t("chains.dragHandleLabel", { index: idx + 1 })}
          title={t("chains.dragHandleLabel", { index: idx + 1 })}
          onKeyDown={handleReorderKeyDown}
        >
          <GripVerticalIcon size={13} />
          <span>{t("chains.hopOrderLabel", { index: idx + 1 })}</span>
        </button>

        <div className="wg-puzzle-tile-badges">
          {idx === 0 ? (
            <span className="wg-badge wg-badge-info">{t("chains.hopEntryBadge")}</span>
          ) : hop.kind === "gateway" ? (
            <span className="wg-badge wg-badge-purple">{t("chains.hopKindGateway")}</span>
          ) : (
            <span className="wg-badge wg-badge-info">{t("chains.hopKindNode")}</span>
          )}
        </div>
      </div>

      <ChainPuzzleHopBody
        idx={idx}
        hop={hop}
        nodes={nodes}
        gateways={gateways}
        onUpdateHop={onUpdateHop}
      />

      <div className="wg-puzzle-tile-actions">
        <div className="wg-btn-group">
          <button
            id={`wg-chain-hop-${idx}-move-left`}
            type="button"
            className="wg-btn wg-btn-sm wg-btn-icon"
            aria-label={t("chains.moveLeft")}
            title={t("chains.moveLeft")}
            disabled={idx === 0}
            onClick={() => onMoveHop(idx, idx - 1)}
          >
            <ArrowLeftIcon size={13} />
          </button>
          <button
            id={`wg-chain-hop-${idx}-move-right`}
            type="button"
            className="wg-btn wg-btn-sm wg-btn-icon"
            aria-label={t("chains.moveRight")}
            title={t("chains.moveRight")}
            disabled={idx === totalHops - 1}
            onClick={() => onMoveHop(idx, idx + 1)}
          >
            <ArrowRightIcon size={13} />
          </button>
        </div>

        <button
          id={`wg-chain-hop-${idx}-remove`}
          type="button"
          className="wg-btn wg-btn-danger wg-btn-sm"
          disabled={totalHops <= 1}
          onClick={() => onRemoveHop(idx)}
        >
          <CloseIcon size={12} />
          {t("chains.removeHop")}
        </button>
      </div>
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
  onUpdateHop,
  onMoveHop,
  onRemoveHop,
  onDragStartTile,
  onDragOverTile,
  onDropOnTile,
  onDropOnTrackEnd,
  onDragEnd
}: {
  form: ChainFormState;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  dropIndicator: { idx: number; state: "valid" | "invalid" } | null;
  onUpdateHop: (idx: number, next: ChainHopFormItem) => void;
  onMoveHop: (fromIdx: number, toIdx: number) => void;
  onRemoveHop: (idx: number) => void;
  onDragStartTile: (e: DragEvent<HTMLElement>, idx: number) => void;
  onDragOverTile: (e: DragEvent<HTMLElement>, idx: number) => void;
  onDropOnTile: (e: DragEvent<HTMLElement>, idx: number) => void;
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
          <span className="wg-puzzle-cap-title">{t("chains.puzzleClientLabel")}</span>
          <span className="wg-small wg-mono">:{displayPort}</span>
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
              totalHops={form.hops.length}
              hop={hop}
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
          onDragOver={(e) => e.preventDefault()}
          onDrop={onDropOnTrackEnd}
        >
          <span className="wg-puzzle-connector-line" />
          <span className="wg-puzzle-connector-arrow">→</span>
        </div>

        <div
          className={`wg-puzzle-cap is-egress is-egress-${form.egress_mode}`}
          onDragOver={(e) => e.preventDefault()}
          onDrop={onDropOnTrackEnd}
        >
          <span className="wg-puzzle-cap-title">{t("chains.puzzleEgressLabel")}</span>
          <span className="wg-small wg-mono">{formatEgressCapLabel(form, gateways, t)}</span>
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
  const [builderHint, setBuilderHint] = useState<{
    tone: "warn" | "info";
    text: string;
  } | null>(null);

  function applyMutation(res: PuzzleMutationResult) {
    if (!res.ok && res.errorKey) {
      const msg = t(res.errorKey);
      toast.warning(msg);
      setBuilderHint({ tone: "warn", text: msg });
      return;
    }
    onChange(res.form);
    if (res.noticeKey) {
      const notice = t(res.noticeKey);
      toast.info(notice);
      setBuilderHint({ tone: "info", text: notice });
    } else {
      setBuilderHint(null);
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
      <div className="wg-card-header" style={{ marginBottom: 0 }}>
        <strong>{t("chains.hopsTitle")}</strong>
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

      <ChainPaletteSection
        form={form}
        nodes={nodes}
        gateways={gateways}
        onClickBlock={(kind, id) => applyMutation(tryAddPaletteBlock(form, kind, id))}
        onDragStartBlock={(e, kind, id) => startDrag(e, { source: "palette", kind, id })}
        onDragEnd={clearDrag}
      />

      {builderHint ? (
        <div
          id="wg-chain-builder-hint"
          className={`wg-banner ${builderHint.tone === "warn" ? "wg-banner-warn" : "wg-banner-info"}`}
          role="status"
        >
          <span className="wg-banner-content">
            <AlertIcon size={15} />
            <span>{builderHint.text}</span>
          </span>
        </div>
      ) : null}

      <ChainPuzzleTrack
        form={form}
        nodes={nodes}
        gateways={gateways}
        dropIndicator={dropIndicator}
        onUpdateHop={(targetIdx, nextHop) =>
          applyMutation(tryUpdateHop(form, targetIdx, nextHop))
        }
        onMoveHop={(fromIdx, toIdx) => applyMutation(tryMoveHop(form, fromIdx, toIdx))}
        onRemoveHop={(targetIdx) => applyMutation(tryRemoveHop(form, targetIdx))}
        onDragStartTile={(e, dragIdx) => startDrag(e, { source: "track", index: dragIdx })}
        onDragOverTile={(e, targetIdx) => {
          e.preventDefault();
          const invalid = isDropInvalidForIndex(activeDragRef.current, targetIdx, form.hops);
          setDropIndicator({ idx: targetIdx, state: invalid ? "invalid" : "valid" });
        }}
        onDropOnTile={handleTileDrop}
        onDropOnTrackEnd={handleTrackEndDrop}
        onDragEnd={clearDrag}
      />
    </div>
  );
}
