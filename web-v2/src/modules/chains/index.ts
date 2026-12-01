export { chainsMutations } from './api/chains.mutations';
export { chainsApi, chainsKeys, chainsQueries } from './api/chains.queries';

export { useChainBuilder } from './hooks/useChainBuilder';
export type { SubmitErrorState, UseChainBuilderParams } from './hooks/useChainBuilder';
export { useChainDelete } from './hooks/useChainDelete';
export type { ChainDeleteError } from './hooks/useChainDelete';
export { useChainProbes } from './hooks/useChainProbes';
export type { ChainProbeError } from './hooks/useChainProbes';
export { useChainSelection } from './hooks/useChainSelection';
export type { UseChainSelectionResult } from './hooks/useChainSelection';
export { useContainerWidth } from './hooks/useContainerWidth';

export {
  MAX_CHAIN_HOPS,
  buildCreateChainPayload,
  buildPatchChainPayload,
  draftFromChain,
  filterCatalogGateways,
  filterCatalogNodes,
  formatEgressLabel,
  getChainCoreBadges,
  getEffectiveNodeSNI,
  getNodeCoreType,
  getXrayAcceptProxyProtocol,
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
  resolveEgressProbeState,
  resolveHopProbeState,
  stateToDataAttr,
} from './model/probeStates';
export type { InlineProbeState, ProbeRowItem, ProbeRowLabels } from './model/probeStates';

export { ChainDetailPanel } from './ui/ChainDetailPanel';
export type { ChainDetailPanelProps } from './ui/ChainDetailPanel';
export { ChainInlineEdge, ChainInlineProbeBar, ChainInlineProbeLegend } from './ui/ChainInlineProbe';
export type { ChainInlineEdgeProps, ChainInlineProbeBarProps } from './ui/ChainInlineProbe';
export { ChainProbeTable } from './ui/ChainProbeTable';
export type { ChainProbeTableProps } from './ui/ChainProbeTable';
export { ChainPuzzleBuilder } from './ui/ChainPuzzleBuilder';
export type { ChainPuzzleBuilderProps } from './ui/ChainPuzzleBuilder';
export { ChainsTable } from './ui/ChainsTable';
export type { ChainStatusFilter, ChainsTableProps } from './ui/ChainsTable';
export { CreateChainDialog } from './ui/CreateChainDialog';
export type { CreateChainDialogProps } from './ui/CreateChainDialog';
export { HopBuilderRow } from './ui/HopBuilderRow';
export type { HopBuilderRowProps } from './ui/HopBuilderRow';
export { HopCapsule } from './ui/HopCapsule';
export type { HopCapsuleProps } from './ui/HopCapsule';
export { ResourceCatalogPanel } from './ui/ResourceCatalogPanel';
export type { ResourceCatalogPanelProps } from './ui/ResourceCatalogPanel';
export { TransitPatchbay } from './ui/TransitPatchbay';
export type { TransitPatchbayProps } from './ui/TransitPatchbay';
export { WrappingPatchbay } from './ui/WrappingPatchbay';
export type { PatchbayHopSpec, WrappingPatchbayProps } from './ui/WrappingPatchbay';
