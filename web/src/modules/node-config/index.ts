export {
  buildSideBySideRows,
  computeLineDiff,
  countDiffChanges,
  formatByteBudget,
  formatConfigForDisplay,
  stableJson,
  tokenizeConfigLine,
  tokenizeHaproxyLine,
  tokenizeJsonLine,
} from './model/configSyntax';
export type { DiffLine, SideBySideRow, SyntaxToken, SyntaxTokenKind } from './model/configSyntax';

export {
  cloneConfigObject,
  computeActiveHAProxyRoutes,
  formatJsonText,
  hasRedactedSecrets,
  isJsonEditorMode,
  isRecord,
  parseCoreConfigJsonText,
  parseOptionalInt,
  parseShortIdsInput,
  parseSniMapFromHAProxyRendered,
  resolveCoreSpec,
  resolveHAProxyFormValues,
  resolveRenderedFilename,
  resolveXrayFormValues,
  setNestedConfigField,
  stringifyCoreConfig,
  updateTopConfigField,
} from './model/nodeCoreModel';
export type {
  ActiveHAProxyRoute,
  HAProxyResolvedConfig,
  JsonFormatResult,
  JsonParseResult,
  XrayResolvedConfig,
} from './model/nodeCoreModel';

export {
  createDefaultSingboxInbound,
  isSingboxInboundUDP,
  parseSingboxClientInbounds,
  resolveSingboxGlobalValues,
  updateSingboxClientInbounds,
  validateSingboxConfig,
} from './model/singboxModel';
export type { SingboxProtocol, SingboxResolvedGlobal } from './model/singboxModel';

export {
  CORE_QUICK_PRESETS,
  buildCoreQuickPresetConfig,
  resolveCoreQuickPreset,
} from './model/coreQuickPresets';
export type { CoreQuickPresetId, CoreQuickPresetSpec } from './model/coreQuickPresets';

export { buildQuickCompatibleTransitInbound } from './model/quickTransitInbound';
export type {
  QuickCompatibleTransitResult,
  QuickCompatibleTransitTransport,
} from './model/quickTransitInbound';

export { useNodeConfigWorkbench } from './hooks/useNodeConfigWorkbench';
export { useNodeCoreInstall } from './hooks/useNodeCoreInstall';
export { useNodeCoreReleases } from './hooks/useNodeCoreReleases';
export { useQuickCreateTransitInbound } from './hooks/useQuickCreateTransitInbound';
export type {
  QuickCreateTransitInput,
  UseQuickCreateTransitInboundParams,
} from './hooks/useQuickCreateTransitInbound';

export { CoreInstallProgressBanner } from './ui/CoreInstallProgressBanner';
export type { CoreInstallProgressBannerProps } from './ui/CoreInstallProgressBanner';
export { NodeCoreSetupView } from './ui/NodeCoreSetupView';
export type { NodeCoreSetupViewProps } from './ui/NodeCoreSetupView';
export { NodeCoreStatusMeta } from './ui/NodeCoreStatusMeta';
export type { NodeCoreStatusMetaProps } from './ui/NodeCoreStatusMeta';
export { NodeCoreTab } from './ui/NodeCoreTab';
export type { NodeCoreTabProps } from './ui/NodeCoreTab';
export { NodeCoreTabActions } from './ui/NodeCoreTabActions';
export type { NodeCoreTabActionsProps } from './ui/NodeCoreTabActions';
export { NodeCoreUninstalledGuard } from './ui/NodeCoreUninstalledGuard';
export type { NodeCoreUninstalledGuardProps } from './ui/NodeCoreUninstalledGuard';
export { NodeSingboxSpecView } from './ui/NodeSingboxSpecView';
export type { NodeSingboxSpecViewProps } from './ui/NodeSingboxSpecView';
export { NodeTlsCertsCard } from './ui/NodeTlsCertsCard';
export type { NodeTlsCertsCardProps } from './ui/NodeTlsCertsCard';
export { NodeTlsCertsCompactRow } from './ui/NodeTlsCertsCompactRow';
export type { NodeTlsCertsCompactRowProps } from './ui/NodeTlsCertsCompactRow';
export { NodeTlsCertsDrawer } from './ui/NodeTlsCertsDrawer';
export type { NodeTlsCertsDrawerProps } from './ui/NodeTlsCertsDrawer';
export { XrayInstallDialog, XrayInstallDialog as CoreInstallDialog } from './ui/XrayInstallDialog';
export type { XrayInstallDialogProps } from './ui/XrayInstallDialog';

export {
  ConfigCodeEditor,
  HAProxyActiveRoutesTable,
  NodeConfigDiffView,
  NodeConfigWorkbench,
  NodeCoreForm,
  NodeCoreJsonEditor,
} from './ui/NodeConfigWorkbench';
export type {
  ConfigCodeEditorProps,
  NodeConfigDiffViewProps,
  NodeConfigWorkbenchProps,
  NodeCoreFormProps,
  NodeCoreJsonEditorProps,
} from './ui/NodeConfigWorkbench';
