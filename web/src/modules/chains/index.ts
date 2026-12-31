export { chainsMutations } from './api/chains.mutations';
export { chainsApi, chainsKeys, chainsQueries } from './api/chains.queries';

export { CanvasScaleContext, useCanvasScale } from './hooks/useCanvasScale';
export { useCanvasZoom } from './hooks/useCanvasZoom';
export type { UseCanvasZoomParams, UseCanvasZoomResult } from './hooks/useCanvasZoom';
export { computeSlotReorderTarget, useChainBuilder } from './hooks/useChainBuilder';
export type { SubmitErrorState, UseChainBuilderParams } from './hooks/useChainBuilder';
export {
  ChainPointerSensor,
  INTERACTIVE_DESCENDANT_SELECTOR,
  chainCollisionDetection,
  isInteractiveDragDescendant,
  useChainDnd,
} from './hooks/useChainDnd';
export type { UseChainDndParams } from './hooks/useChainDnd';
export { useChainDelete } from './hooks/useChainDelete';
export type { ChainDeleteError } from './hooks/useChainDelete';
export { useChainDetail } from './hooks/useChainDetail';
export { useChainProbes } from './hooks/useChainProbes';
export type { ChainProbeError, ProbeAllProgress, RunProbeOutcome } from './hooks/useChainProbes';
export { useContainerWidth } from './hooks/useContainerWidth';

export {
  CANVAS_DEFAULT_HEIGHT,
  CANVAS_EDGE_WIDTH,
  CANVAS_EGRESS_WIDTH,
  CANVAS_ENTRY_WIDTH,
  CANVAS_HOP_WIDTH,
  CANVAS_MAX_SCALE,
  CANVAS_MIN_SCALE,
  CANVAS_PADDING_X,
  CANVAS_VIEWPORT_INSET_X,
  CANVAS_ZOOM_STEP,
  clampManualScale,
  computeAutoFitScale,
  computeNaturalCanvasWidth,
  formatZoomPercent,
  stepZoomScale,
} from './model/canvasLayout';

export {
  resolveCanvasEdgeView,
  resolveCanvasEgressNodeState,
  resolveCanvasHopProbeState,
  summarizeProbeFailure,
} from './model/canvasProbeView';
export type { CanvasEdgeLabels, CanvasEdgeView, ProbeFailureSummary } from './model/canvasProbeView';

export {
  formatChainEntryPortSummary,
  resolveChainEntryPort,
  resolveHopDisplayPort,
} from './model/chainEntryPort';
export type {
  ChainEntryPortInfo,
  ChainEntryPortSource,
  EntryHopLike,
  HopDisplayPortInfo,
  ResolveChainEntryPortInput,
  ResolveHopDisplayPortInput,
} from './model/chainEntryPort';

export {
  CHAIN_QUICK_PRESETS,
  buildChainQuickPresetDraft,
  resolveChainQuickPreset,
} from './model/chainQuickPresets';
export type { ChainQuickPresetId, ChainQuickPresetSpec } from './model/chainQuickPresets';

export {
  formatChainRouteParts,
  formatChainSearchableTokens,
  getChainProtocolBadges,
} from './model/chainProtocols';
export type { ChainProtocolBadgeItem, ChainRouteParts } from './model/chainProtocols';

export {
  MAX_CHAIN_HOPS,
  buildCreateChainPayload,
  buildPatchChainPayload,
  draftFromChain,
  filterCatalogGateways,
  filterCatalogNodes,
  formatEgressLabel,
  formatLocalizedEgressLabel,
  formatNodeCoreLabel,
  getChainCoreBadges,
  getEffectiveNodeSNI,
  getNodeCoreType,
  getXrayAcceptProxyProtocol,
  isClientTerminatingCore,
  isDraftDirty,
  isDropInvalidForIndex,
  isHAProxySourceHop,
  isWg0ForbiddenAt,
  parseHAProxyCoreConfig,
} from './model/chainDraft';
export type {
  CatalogQuickFilter,
  ChainDraft,
  ChainHopDraft,
  ChainHopRole,
  GraphAnalysis,
  GraphValidationIssue,
  HAProxyCoreConfigView,
  HopTargetOption,
  PuzzleDragPayload,
} from './model/chainDraft';

export {
  getEffectiveInboundSNI,
  getInboundAcceptProxyProtocol,
  getNodeClientInbounds,
  resolveNodeClientInbound,
  synthesizePrimaryInboundDescriptor,
  validateChainClientInbound,
} from './model/clientInboundValidation';
export {
  autoSelectCompatibleTransitInbounds,
  findFirstCompatibleTransitInboundTag,
  getNodeTransitInbounds,
  getSingboxToXrayTransitPriority,
  isCompatibleSingboxToXrayTransport,
  resolveEffectiveNodeTransitInbound,
  resolveNodeTransitInbound,
  selectBestCompatibleTransitInbound,
  synthesizePrimaryTransitInbound,
  validateHopTransitInbounds,
} from './model/transitInboundValidation';
export type {
  AutoSelectedTransitInbound,
  EffectiveTransitInboundResult,
} from './model/transitInboundValidation';

export {
  CANVAS_DROPZONE_ID,
  makeCatalogGatewayDragId,
  makeCatalogNodeDragId,
  makeDropSlotId,
  parseDropSlotId,
  resolveDropAction,
  resolveDropFeedback,
  scaleSortableTransform,
} from './model/dragHelpers';
export type {
  ChainDragItemData,
  ChainDropTargetData,
  DropHighlight,
  ResolvedDropAction,
  ResolvedDropFeedback,
  SortableTransformLike,
} from './model/dragHelpers';

export {
  analyzeChainDTO,
  analyzeChainDraft,
  computeHopRoles,
  createEmptyDraft,
  getHopGatewayOptions,
  getHopNodeOptions,
  resolveTerminatingHopIdx,
} from './model/graphValidation';
export type { AnalyzeChainOptions } from './model/graphValidation';

export { computePatchbayGeometry, resolvePatchbayMode } from './model/patchbayGeometry';
export type {
  ComputePatchbayGeometryInput,
  PatchbayConnector,
  PatchbayGeometry,
  PatchbayLayoutNode,
  PatchbayMode,
} from './model/patchbayGeometry';

export {
  CHAIN_HIGH_LATENCY_MS,
  buildProbeRows,
  computeTotalProbeRtt,
  formatTransitFamilyLabel,
  resolveEgressProbeState,
  resolveHopProbeState,
  stateToDataAttr,
} from './model/probeStates';
export type { InlineProbeState, ProbeRowItem, ProbeRowLabels } from './model/probeStates';

export { CanvasConnectorEdge } from './ui/CanvasConnectorEdge';
export type { CanvasConnectorEdgeProps } from './ui/CanvasConnectorEdge';
export { CanvasHopNode } from './ui/CanvasHopNode';
export type { CanvasHopNodeProps } from './ui/CanvasHopNode';
export { ChainCanvas } from './ui/ChainCanvas';
export type { ChainCanvasProps } from './ui/ChainCanvas';
export { ChainDetailDialogs, ChainDetailGuardView } from './ui/ChainDetailDialogs';
export type { ChainDetailDialogsProps, ChainDetailGuardViewProps } from './ui/ChainDetailDialogs';
export { ChainDetailDrawer } from './ui/ChainDetailDrawer';
export type { ChainDetailDrawerProps } from './ui/ChainDetailDrawer';
export { ChainDragOverlay } from './ui/ChainDragOverlay';
export type { ChainDragOverlayProps } from './ui/ChainDragOverlay';
export { ChainInlineEdge, ChainInlineProbeBar, ChainInlineProbeLegend } from './ui/ChainInlineProbe';
export type { ChainInlineEdgeProps, ChainInlineProbeBarProps } from './ui/ChainInlineProbe';
export { ChainMetadataForm } from './ui/ChainMetadataForm';
export type { ChainMetadataFormProps } from './ui/ChainMetadataForm';
export { ChainProbeSection } from './ui/ChainProbeSection';
export type { ChainProbeSectionProps } from './ui/ChainProbeSection';
export { ChainProbeTable } from './ui/ChainProbeTable';
export type { ChainProbeTableProps } from './ui/ChainProbeTable';
export { ChainQuickPresetsBar } from './ui/ChainQuickPresetsBar';
export type { ChainQuickPresetsBarProps } from './ui/ChainQuickPresetsBar';
export { ChainsTable } from './ui/ChainsTable';
export type { ChainStatusFilter, ChainsTableProps } from './ui/ChainsTable';
export { HopCapsule } from './ui/HopCapsule';
export type { HopCapsuleProps } from './ui/HopCapsule';
export { ResourceCatalogPanel } from './ui/ResourceCatalogPanel';
export type { ResourceCatalogPanelProps } from './ui/ResourceCatalogPanel';
export { TransitPatchbay } from './ui/TransitPatchbay';
export type { TransitPatchbayProps } from './ui/TransitPatchbay';
export { WrappingPatchbay } from './ui/WrappingPatchbay';
export type { PatchbayHopSpec, WrappingPatchbayProps } from './ui/WrappingPatchbay';
export { ZoomableCanvasViewport } from './ui/ZoomableCanvasViewport';
export type { ZoomableCanvasViewportProps } from './ui/ZoomableCanvasViewport';
