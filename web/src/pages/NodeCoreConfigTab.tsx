import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import "../styles-cores.css";
import { defaultApiClient, type WaygateApiClient } from "../api/client";
import type {
  ChainDTO,
  CoreSpecDTO,
  NodeConfigMode,
  NodeConfigPreviewDTO,
  NodeConfigSnapshotDTO,
  NodeConfigUpdateResponse,
  NodeConfigValidationDTO,
  NodeDTO
} from "../api/types";
import { ConfirmModal } from "../components/ConfirmModal";
import { AlertIcon, CheckIcon, RefreshIcon, UndoIcon } from "../components/Icons";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import { shortHash } from "../utils/format";
import { NodeCoreForm } from "./NodeCoreForm";
import { NodeCoreJsonEditor } from "./NodeCoreJsonEditor";
import {
  buildInitialXrayCoreConfig,
  buildNodeConfigPayload,
  cloneConfigObject,
  formatJsonText,
  isJsonEditorMode,
  parseCoreConfigJsonText,
  resolveCoreDisplayName,
  resolveCoreSpec,
  stringifyCoreConfig,
  type CorePreviewMode,
  type CoreSubTab
} from "./nodeCoreHelpers";
import { getNodeCoreMessages, type NodeCoreMessages } from "./nodeCoreI18n";

export interface NodeCoreConfigTabProps {
  node: NodeDTO;
  cores?: CoreSpecDTO[];
  chains?: ChainDTO[];
  onApplied?: (res: NodeConfigUpdateResponse) => void;
  api?: WaygateApiClient;
  initialSnapshot?: NodeConfigSnapshotDTO | null;
  initialPreview?: NodeConfigPreviewDTO | null;
  initialSubTab?: CoreSubTab;
  initialPreviewMode?: CorePreviewMode;
}

const CONFIG_MODES: NodeConfigMode[] = ["managed", "template", "raw"];

function buildDefaultConfigForNode(
  node: NodeDTO,
  coreType: string,
  rawCoreConfig?: Record<string, unknown> | null
): Record<string, unknown> {
  if (coreType === "xray") {
    return buildInitialXrayCoreConfig(node, rawCoreConfig);
  }
  return cloneConfigObject(rawCoreConfig ?? node.core_config);
}

function CoreStatusActions({
  busyAction,
  loading,
  hasJsonError,
  msg,
  onValidate,
  onOpenDiff,
  onSaveApply,
  onOpenReset,
  onRefresh
}: {
  busyAction: string | null;
  loading: boolean;
  hasJsonError: boolean;
  msg: NodeCoreMessages;
  onValidate: () => void;
  onOpenDiff: () => void;
  onSaveApply: () => void;
  onOpenReset: () => void;
  onRefresh: () => void;
}) {
  return (
    <div className="wg-core-actions">
      <button
        id="wg-core-refresh-btn"
        type="button"
        className="wg-btn wg-btn-sm"
        disabled={loading || busyAction !== null}
        onClick={onRefresh}
        title={msg.status.refreshSnapshot}
      >
        <RefreshIcon size={13} />
        {msg.status.refreshSnapshot}
      </button>
      <button
        id="wg-core-validate-btn"
        type="button"
        className="wg-btn wg-btn-sm"
        disabled={loading || busyAction !== null || hasJsonError}
        onClick={onValidate}
      >
        {busyAction === "validate" ? msg.status.validating : msg.status.dryRunValidate}
      </button>
      <button
        id="wg-core-diff-btn"
        type="button"
        className="wg-btn wg-btn-sm"
        disabled={loading}
        onClick={onOpenDiff}
      >
        {msg.status.diffAction}
      </button>
      <button
        id="wg-core-reset-btn"
        type="button"
        className="wg-btn wg-btn-sm"
        disabled={loading || busyAction !== null}
        onClick={onOpenReset}
      >
        <UndoIcon size={13} />
        {busyAction === "reset" ? msg.status.resetting : msg.status.resetAction}
      </button>
      <button
        id="wg-core-save-apply-btn"
        type="button"
        className="wg-btn wg-btn-primary wg-infra-cta-primary wg-btn-sm"
        disabled={loading || busyAction !== null || hasJsonError}
        onClick={onSaveApply}
      >
        {busyAction === "save" ? msg.status.saving : msg.status.saveApply}
      </button>
    </div>
  );
}

function CoreStatusHeader({
  coreType,
  coreDisplayName,
  configMode,
  supportsRawTemplate,
  inSync,
  dirty,
  renderedHash,
  deployedHash,
  busyAction,
  loading,
  hasJsonError,
  msg,
  onConfigModeChange,
  onValidate,
  onOpenDiff,
  onSaveApply,
  onOpenReset,
  onRefresh
}: {
  coreType: string;
  coreDisplayName: string;
  configMode: NodeConfigMode;
  supportsRawTemplate: boolean;
  inSync: boolean;
  dirty: boolean;
  renderedHash: string;
  deployedHash: string;
  busyAction: string | null;
  loading: boolean;
  hasJsonError: boolean;
  msg: NodeCoreMessages;
  onConfigModeChange: (mode: NodeConfigMode) => void;
  onValidate: () => void;
  onOpenDiff: () => void;
  onSaveApply: () => void;
  onOpenReset: () => void;
  onRefresh: () => void;
}) {
  const modeLabels: Record<NodeConfigMode, string> = {
    managed: msg.status.modeManaged,
    template: msg.status.modeTemplate,
    raw: msg.status.modeRaw
  };
  const syncTone = inSync && !dirty ? "is-healthy" : "is-warn";
  const syncDot = inSync && !dirty ? "is-ok" : "is-warn";
  const syncLabel = inSync && !dirty ? msg.status.inSync : msg.status.outOfSync;

  return (
    <div className="wg-core-header">
      <div className="wg-core-header-top">
        <div className="wg-core-header-badges">
          <span
            className={`wg-core-type-badge ${coreType === "haproxy" ? "is-haproxy" : ""}`.trim()}
            data-testid="wg-core-type-badge"
          >
            {coreDisplayName}
          </span>
          <span className={`wg-infra-pill ${syncTone}`.trim()} data-testid="wg-core-sync-pill">
            <span className={`wg-infra-dot ${syncDot}`} aria-hidden="true" />
            {syncLabel}
          </span>
          {dirty ? (
            <span className="wg-infra-pill is-info">{msg.status.modifiedDraft}</span>
          ) : null}
        </div>

        <div className="wg-core-hashes wg-mono">
          <span className="wg-core-hash-item">
            <span className="wg-core-hash-label">{msg.status.renderedHash}:</span>
            <code>{shortHash(renderedHash, 12)}</code>
          </span>
          <span className="wg-core-hash-item">
            <span className="wg-core-hash-label">{msg.status.deployedHash}:</span>
            <code>{shortHash(deployedHash, 12)}</code>
          </span>
        </div>
      </div>

      <div className="wg-core-header-controls">
        <div className="wg-core-mode-wrap">
          <span className="wg-core-mode-label">{msg.status.configModeLabel}</span>
          <div className="wg-infra-seg" role="group" aria-label={msg.status.configModeLabel}>
            {CONFIG_MODES.map((mode) => {
              const active = configMode === mode;
              const disabled = mode !== "managed" && !supportsRawTemplate;
              return (
                <button
                  key={mode}
                  id={`wg-core-mode-${mode}`}
                  type="button"
                  disabled={disabled || busyAction !== null}
                  className={`wg-infra-seg-btn ${active ? "is-active" : ""}`.trim()}
                  onClick={() => onConfigModeChange(mode)}
                >
                  {modeLabels[mode]}
                </button>
              );
            })}
          </div>
        </div>

        <CoreStatusActions
          busyAction={busyAction}
          loading={loading}
          hasJsonError={hasJsonError}
          msg={msg}
          onValidate={onValidate}
          onOpenDiff={onOpenDiff}
          onSaveApply={onSaveApply}
          onOpenReset={onOpenReset}
          onRefresh={onRefresh}
        />
      </div>
    </div>
  );
}

function CoreValidationBanner({
  result,
  msg
}: {
  result: NodeConfigValidationDTO;
  msg: NodeCoreMessages;
}) {
  const toneClass = result.valid ? "wg-banner-ok" : "wg-banner-error";
  const errors = result.errors ?? [];
  const warnings = result.warnings ?? [];
  const headline = result.valid
    ? result.agent_checked && result.agent_valid
      ? msg.status.validateOkWithAgent
      : msg.status.validateOk
    : msg.status.validateFailed;

  return (
    <div
      id="wg-core-validation-banner"
      className={`wg-banner ${toneClass}`}
      role={result.valid ? "status" : "alert"}
    >
      <div className="wg-banner-content" style={{ alignItems: "flex-start" }}>
        {result.valid ? <CheckIcon size={16} /> : <AlertIcon size={16} />}
        <div>
          <strong>{headline}</strong>
          {result.rendered_hash ? (
            <span className="wg-mono wg-small" style={{ marginLeft: 8 }}>
              ({shortHash(result.rendered_hash, 12)})
            </span>
          ) : null}
          {errors.length > 0 ? (
            <ul className="wg-core-validation-list">
              {errors.map((err, i) => (
                <li key={i} className="wg-mono">
                  {err}
                </li>
              ))}
            </ul>
          ) : null}
          {warnings.length > 0 ? (
            <div style={{ marginTop: 4 }}>
              <span className="wg-small">{msg.status.validateWarnings}:</span>
              <ul className="wg-core-validation-list">
                {warnings.map((w, i) => (
                  <li key={i}>{w}</li>
                ))}
              </ul>
            </div>
          ) : null}
        </div>
      </div>
    </div>
  );
}

function CoreSubTabsBar({
  subTab,
  msg,
  onSelectSubTab
}: {
  subTab: CoreSubTab;
  msg: NodeCoreMessages;
  onSelectSubTab: (tab: CoreSubTab) => void;
}) {
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);
  const tabs: Array<{ id: CoreSubTab; label: string }> = [
    { id: "form", label: msg.tabs.formTab },
    { id: "editor", label: msg.tabs.editorTab }
  ];

  function handleKeyDown(event: KeyboardEvent<HTMLButtonElement>, idx: number) {
    if (event.key === "ArrowRight" || event.key === "ArrowLeft") {
      event.preventDefault();
      const nextIdx = (idx + 1) % tabs.length;
      onSelectSubTab(tabs[nextIdx].id);
      tabRefs.current[nextIdx]?.focus();
    }
  }

  return (
    <div className="wg-core-subtabs">
      <div className="wg-core-subtabs-list" role="tablist" aria-label={msg.tabs.ariaLabel}>
        {tabs.map((tab, idx) => {
          const active = subTab === tab.id;
          return (
            <button
              key={tab.id}
              ref={(el) => {
                tabRefs.current[idx] = el;
              }}
              id={`wg-core-subtab-${tab.id}`}
              type="button"
              role="tab"
              aria-selected={active}
              tabIndex={active ? 0 : -1}
              className={`wg-tab-btn ${active ? "is-active" : ""}`.trim()}
              onClick={() => onSelectSubTab(tab.id)}
              onKeyDown={(e) => handleKeyDown(e, idx)}
            >
              {tab.label}
            </button>
          );
        })}
      </div>
    </div>
  );
}

function useNodeCoreBootstrap(params: {
  api: WaygateApiClient;
  node: NodeDTO;
  coresProp?: CoreSpecDTO[];
  chainsProp?: ChainDTO[];
  initialSnapshot?: NodeConfigSnapshotDTO | null;
  msg: NodeCoreMessages;
  onSnapshotLoaded: (snap: NodeConfigSnapshotDTO) => void;
}) {
  const { api, node, coresProp, chainsProp, initialSnapshot, msg, onSnapshotLoaded } = params;
  const toast = useToast();
  const [fetchedCores, setFetchedCores] = useState<CoreSpecDTO[]>([]);
  const [fetchedChains, setFetchedChains] = useState<ChainDTO[]>([]);
  const [fetchedNodes, setFetchedNodes] = useState<NodeDTO[]>([]);
  const [loading, setLoading] = useState(initialSnapshot === undefined);
  const [loadError, setLoadError] = useState<string | null>(null);
  const onLoadedRef = useRef(onSnapshotLoaded);

  useEffect(() => {
    onLoadedRef.current = onSnapshotLoaded;
  }, [onSnapshotLoaded]);

  useEffect(() => {
    if (coresProp !== undefined) {
      return;
    }
    let cancelled = false;
    void api
      .listCores()
      .then((res) => {
        if (!cancelled) {
          setFetchedCores(res.items ?? []);
        }
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [api, coresProp]);

  const loadSnapshot = useCallback(
    async (reveal: boolean) => {
      setLoading(true);
      setLoadError(null);
      try {
        const snap = await api.getNodeConfig(node.id, { reveal_secrets: reveal });
        onLoadedRef.current(snap);
      } catch (err) {
        const errMsg = err instanceof Error ? err.message : msg.status.loadError;
        setLoadError(errMsg);
        toast.error(errMsg, { id: `node-core-load-${node.id}` });
      } finally {
        setLoading(false);
      }
    },
    [api, msg.status.loadError, node.id, toast]
  );

  useEffect(() => {
    if (initialSnapshot !== undefined) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const snap = await api.getNodeConfig(node.id, { reveal_secrets: false });
        if (!cancelled) {
          onLoadedRef.current(snap);
          setLoadError(null);
        }
      } catch (err) {
        if (!cancelled) {
          const errMsg = err instanceof Error ? err.message : msg.status.loadError;
          setLoadError(errMsg);
          toast.error(errMsg, { id: `node-core-load-${node.id}` });
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, initialSnapshot, msg.status.loadError, node.id, toast]);

  useEffect(() => {
    if (node.core_type !== "haproxy" || chainsProp !== undefined) {
      return;
    }
    let cancelled = false;
    void Promise.allSettled([api.listChains(), api.listNodes()]).then(([cRes, nRes]) => {
      if (cancelled) {
        return;
      }
      if (cRes.status === "fulfilled") {
        setFetchedChains(cRes.value.items ?? []);
      }
      if (nRes.status === "fulfilled") {
        setFetchedNodes(nRes.value.items ?? []);
      }
    });
    return () => {
      cancelled = true;
    };
  }, [api, chainsProp, node.core_type, node.id]);

  return {
    effectiveCores: coresProp ?? fetchedCores,
    effectiveChains: chainsProp ?? fetchedChains,
    effectiveNodes: fetchedNodes,
    loading,
    loadError,
    loadSnapshot
  };
}

function useNodeCorePreview(params: {
  api: WaygateApiClient;
  nodeId: number;
  coreType: string;
  configMode: NodeConfigMode;
  coreConfig: Record<string, unknown>;
  configTemplateText: string;
  revealSecrets: boolean;
  initialPreview: NodeConfigPreviewDTO | null;
}) {
  const {
    api,
    nodeId,
    coreType,
    configMode,
    coreConfig,
    configTemplateText,
    revealSecrets,
    initialPreview
  } = params;
  const [preview, setPreview] = useState<NodeConfigPreviewDTO | null>(initialPreview);
  const [previewLoading, setPreviewLoading] = useState(false);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (timerRef.current) {
        clearTimeout(timerRef.current);
      }
    };
  }, []);

  const runPreview = useCallback(
    async (opts?: {
      nextCoreConfig?: Record<string, unknown>;
      nextMode?: NodeConfigMode;
      nextTemplate?: string;
      nextReveal?: boolean;
    }) => {
      setPreviewLoading(true);
      try {
        const modeToUse = opts?.nextMode ?? configMode;
        const tmplToUse = opts?.nextTemplate ?? configTemplateText;
        const cfgToUse = opts?.nextCoreConfig ?? coreConfig;
        const res = await api.previewNodeConfig(nodeId, {
          core_type: coreType,
          core_config: cfgToUse,
          config_mode: modeToUse,
          config_template: modeToUse !== "managed" ? tmplToUse : undefined,
          reveal_secrets: opts?.nextReveal ?? revealSecrets
        });
        setPreview(res);
      } catch {
        // Preview failures on transient drafts are surfaced via Validate / Save.
      } finally {
        setPreviewLoading(false);
      }
    },
    [api, configMode, configTemplateText, coreConfig, coreType, nodeId, revealSecrets]
  );

  const schedulePreview = useCallback(
    (opts: {
      nextCoreConfig?: Record<string, unknown>;
      nextMode?: NodeConfigMode;
      nextTemplate?: string;
    }) => {
      if (timerRef.current) {
        clearTimeout(timerRef.current);
      }
      timerRef.current = setTimeout(() => {
        void runPreview(opts);
      }, 280);
    },
    [runPreview]
  );

  return { preview, setPreview, previewLoading, runPreview, schedulePreview };
}

function useNodeCoreDraftState(node: NodeDTO, initialSnapshot?: NodeConfigSnapshotDTO | null) {
  const startCoreType = initialSnapshot?.core_type ?? node.core_type ?? "xray";
  const startCfg = buildDefaultConfigForNode(
    node,
    startCoreType,
    initialSnapshot?.core_config ?? node.core_config
  );

  const [snapshot, setSnapshot] = useState<NodeConfigSnapshotDTO | null>(
    initialSnapshot ?? null
  );
  const [coreType, setCoreType] = useState<string>(startCoreType);
  const [configMode, setConfigMode] = useState<NodeConfigMode>(
    initialSnapshot?.config_mode ?? node.config_mode ?? "managed"
  );
  const [coreConfig, setCoreConfig] = useState<Record<string, unknown>>(startCfg);
  const [coreConfigText, setCoreConfigText] = useState<string>(() =>
    stringifyCoreConfig(startCfg)
  );
  const [configTemplateText, setConfigTemplateText] = useState<string>(
    initialSnapshot?.config_template ?? ""
  );
  const [jsonError, setJsonError] = useState<string | null>(null);
  const [dirty, setDirty] = useState(false);
  const [revealSecrets, setRevealSecrets] = useState<boolean>(
    initialSnapshot ? !initialSnapshot.secrets_masked : false
  );

  const applySnapshotState = useCallback(
    (snap: NodeConfigSnapshotDTO, preserveDraft: boolean) => {
      setSnapshot(snap);
      setCoreType(snap.core_type);
      if (!preserveDraft) {
        const nextCfg = buildDefaultConfigForNode(node, snap.core_type, snap.core_config);
        setConfigMode(snap.config_mode);
        setCoreConfig(nextCfg);
        setCoreConfigText(stringifyCoreConfig(nextCfg));
        setConfigTemplateText(snap.config_template ?? "");
        setJsonError(null);
        setDirty(false);
      }
      setRevealSecrets(!snap.secrets_masked);
    },
    [node]
  );

  return {
    snapshot,
    coreType,
    configMode,
    setConfigMode,
    coreConfig,
    setCoreConfig,
    coreConfigText,
    setCoreConfigText,
    configTemplateText,
    setConfigTemplateText,
    jsonError,
    setJsonError,
    dirty,
    setDirty,
    revealSecrets,
    applySnapshotState
  };
}

function useNodeCoreActions(params: {
  api: WaygateApiClient;
  nodeId: number;
  msg: NodeCoreMessages;
  draft: ReturnType<typeof useNodeCoreDraftState>;
  previewCtrl: ReturnType<typeof useNodeCorePreview>;
  loadSnapshot: (reveal: boolean) => Promise<void>;
  onApplied?: (res: NodeConfigUpdateResponse) => void;
}) {
  const { api, nodeId, msg, draft, previewCtrl, loadSnapshot, onApplied } = params;
  const toast = useToast();
  const [revealBusy, setRevealBusy] = useState(false);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [validationResult, setValidationResult] = useState<NodeConfigValidationDTO | null>(
    null
  );
  const [resetModalOpen, setResetModalOpen] = useState(false);

  async function handleToggleRevealSecrets() {
    const nextReveal = !draft.revealSecrets;
    setRevealBusy(true);
    try {
      const snap = await api.getNodeConfig(nodeId, { reveal_secrets: nextReveal });
      draft.applySnapshotState(snap, draft.dirty);
      await previewCtrl.runPreview({ nextReveal });
    } catch (err) {
      toast.error(err instanceof Error ? err.message : msg.status.loadError);
    } finally {
      setRevealBusy(false);
    }
  }

  async function handleDryRunValidate() {
    if (draft.jsonError) {
      toast.error(msg.status.invalidJsonBeforeSave);
      return;
    }
    setBusyAction("validate");
    try {
      const res = await api.validateNodeConfig(nodeId, {
        ...buildNodeConfigPayload({
          coreType: draft.coreType,
          configMode: draft.configMode,
          coreConfig: draft.coreConfig,
          configTemplate: draft.configTemplateText
        }),
        dry_run_agent: true
      });
      setValidationResult(res);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : msg.status.validateErrorReq);
    } finally {
      setBusyAction(null);
    }
  }

  async function handleSaveApply() {
    if (draft.jsonError) {
      toast.error(msg.status.invalidJsonBeforeSave);
      return;
    }
    setBusyAction("save");
    try {
      const res = await api.updateNodeConfig(
        nodeId,
        buildNodeConfigPayload({
          coreType: draft.coreType,
          configMode: draft.configMode,
          coreConfig: draft.coreConfig,
          configTemplate: draft.configTemplateText,
          apply: true
        })
      );
      if (res.apply_error) {
        toast.warning(`${msg.status.saveApplyWarning}: ${res.apply_error}`);
      } else {
        toast.success(msg.status.saveSuccess);
      }
      previewCtrl.setPreview(null);
      setValidationResult(null);
      await loadSnapshot(draft.revealSecrets);
      onApplied?.(res);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : msg.status.saveError);
    } finally {
      setBusyAction(null);
    }
  }

  async function handleConfirmReset() {
    setBusyAction("reset");
    try {
      const res = await api.resetNodeConfig(nodeId, { apply: true });
      setResetModalOpen(false);
      previewCtrl.setPreview(null);
      setValidationResult(null);
      if (res.apply_error) {
        toast.warning(`${msg.status.saveApplyWarning}: ${res.apply_error}`);
      } else {
        toast.success(msg.status.resetSuccess);
      }
      await loadSnapshot(draft.revealSecrets);
      onApplied?.(res);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : msg.status.resetError);
    } finally {
      setBusyAction(null);
    }
  }

  return {
    revealBusy,
    busyAction,
    validationResult,
    setValidationResult,
    resetModalOpen,
    setResetModalOpen,
    handleToggleRevealSecrets,
    handleDryRunValidate,
    handleSaveApply,
    handleConfirmReset
  };
}

function useNodeCoreController(props: NodeCoreConfigTabProps) {
  const { node, cores, chains, onApplied, api = defaultApiClient, initialSnapshot } = props;
  const { lang } = useI18n();
  const msg = getNodeCoreMessages(lang);
  const draft = useNodeCoreDraftState(node, initialSnapshot);

  const bootstrap = useNodeCoreBootstrap({
    api,
    node,
    coresProp: cores,
    chainsProp: chains,
    initialSnapshot,
    msg,
    onSnapshotLoaded: (snap) => draft.applySnapshotState(snap, false)
  });

  const previewCtrl = useNodeCorePreview({
    api,
    nodeId: node.id,
    coreType: draft.coreType,
    configMode: draft.configMode,
    coreConfig: draft.coreConfig,
    configTemplateText: draft.configTemplateText,
    revealSecrets: draft.revealSecrets,
    initialPreview: props.initialPreview ?? null
  });

  const actions = useNodeCoreActions({
    api,
    nodeId: node.id,
    msg,
    draft,
    previewCtrl,
    loadSnapshot: bootstrap.loadSnapshot,
    onApplied
  });

  function handleFormConfigChange(nextCfg: Record<string, unknown>) {
    draft.setCoreConfig(nextCfg);
    draft.setCoreConfigText(stringifyCoreConfig(nextCfg));
    draft.setJsonError(null);
    draft.setDirty(true);
    actions.setValidationResult(null);
    previewCtrl.schedulePreview({ nextCoreConfig: nextCfg });
  }

  function handleEditorTextChange(nextText: string) {
    draft.setDirty(true);
    actions.setValidationResult(null);
    if (draft.configMode === "managed") {
      draft.setCoreConfigText(nextText);
      const parsed = parseCoreConfigJsonText(nextText);
      if (parsed.ok && parsed.value) {
        draft.setJsonError(null);
        draft.setCoreConfig(parsed.value);
        previewCtrl.schedulePreview({ nextCoreConfig: parsed.value });
      } else {
        draft.setJsonError(parsed.error ?? msg.editor.jsonInvalid);
      }
      return;
    }

    draft.setConfigTemplateText(nextText);
    if (!isJsonEditorMode(draft.coreType, draft.configMode, bootstrap.effectiveCores)) {
      draft.setJsonError(null);
      previewCtrl.schedulePreview({ nextTemplate: nextText });
      return;
    }
    const parsed = parseCoreConfigJsonText(nextText);
    draft.setJsonError(parsed.ok ? null : (parsed.error ?? msg.editor.jsonInvalid));
    if (parsed.ok) {
      previewCtrl.schedulePreview({ nextTemplate: nextText });
    }
  }

  function handleConfigModeChange(nextMode: NodeConfigMode) {
    draft.setConfigMode(nextMode);
    draft.setDirty(true);
    actions.setValidationResult(null);
    if (nextMode === "managed") {
      const parsed = parseCoreConfigJsonText(draft.coreConfigText);
      draft.setJsonError(parsed.ok ? null : (parsed.error ?? msg.editor.jsonInvalid));
      if (parsed.ok) {
        void previewCtrl.runPreview({ nextMode, nextCoreConfig: parsed.value });
      }
      return;
    }
    if (
      !draft.configTemplateText.trim() ||
      !isJsonEditorMode(draft.coreType, nextMode, bootstrap.effectiveCores)
    ) {
      draft.setJsonError(null);
      if (draft.configTemplateText.trim()) {
        void previewCtrl.runPreview({ nextMode, nextTemplate: draft.configTemplateText });
      }
      return;
    }
    const parsed = parseCoreConfigJsonText(draft.configTemplateText);
    draft.setJsonError(parsed.ok ? null : (parsed.error ?? msg.editor.jsonInvalid));
    if (parsed.ok) {
      void previewCtrl.runPreview({ nextMode, nextTemplate: draft.configTemplateText });
    }
  }

  function handleFormatJson() {
    const active =
      draft.configMode === "managed" ? draft.coreConfigText : draft.configTemplateText;
    const res = formatJsonText(active);
    if (!res.ok || !res.formatted) {
      draft.setJsonError(res.error ?? msg.editor.jsonInvalid);
      return;
    }
    draft.setJsonError(null);
    if (draft.configMode === "managed") {
      draft.setCoreConfigText(res.formatted);
    } else {
      draft.setConfigTemplateText(res.formatted);
    }
  }

  function handleLoadFromRendered() {
    const rendered =
      previewCtrl.preview?.rendered_config ?? draft.snapshot?.rendered_config ?? "";
    if (!rendered) {
      return;
    }
    draft.setConfigTemplateText(rendered);
    draft.setDirty(true);
    draft.setJsonError(null);
    void previewCtrl.runPreview({ nextTemplate: rendered });
  }

  return {
    api,
    ...draft,
    ...actions,
    preview: previewCtrl.preview,
    previewLoading: previewCtrl.previewLoading,
    runPreview: previewCtrl.runPreview,
    bootstrap,
    handleFormConfigChange,
    handleEditorTextChange,
    handleConfigModeChange,
    handleFormatJson,
    handleLoadFromRendered
  };
}

function CoreAlertBanners({
  loadError,
  deployedFetchError,
  validationResult,
  msg
}: {
  loadError: string | null;
  deployedFetchError?: string;
  validationResult: NodeConfigValidationDTO | null;
  msg: NodeCoreMessages;
}) {
  return (
    <>
      {loadError ? (
        <div className="wg-banner wg-banner-error" role="alert">
          <div className="wg-banner-content">
            <AlertIcon size={15} />
            <span>{loadError}</span>
          </div>
        </div>
      ) : null}

      {deployedFetchError ? (
        <div className="wg-banner wg-banner-warn" role="status">
          <div className="wg-banner-content">
            <AlertIcon size={15} />
            <span>
              {msg.status.deployedFetchNote}: {deployedFetchError}
            </span>
          </div>
        </div>
      ) : null}

      {validationResult ? <CoreValidationBanner result={validationResult} msg={msg} /> : null}
    </>
  );
}

function resolveSyncAndHashState(
  preview: NodeConfigPreviewDTO | null,
  snapshot: NodeConfigSnapshotDTO | null,
  node: NodeDTO,
  revealSecrets: boolean
) {
  const renderedConfig = preview ? preview.rendered_config : (snapshot?.rendered_config ?? "");
  const renderedHash = preview ? preview.rendered_hash : (snapshot?.rendered_hash ?? "");
  const deployedConfig = snapshot ? snapshot.deployed_config : "";
  const deployedHash = snapshot ? snapshot.deployed_hash : node.last_config_hash;
  const inSync = preview
    ? Boolean(renderedHash && deployedHash && renderedHash === deployedHash)
    : Boolean(snapshot?.in_sync);
  const secretsMasked = revealSecrets ? false : snapshot ? snapshot.secrets_masked : true;

  return {
    renderedConfig,
    renderedHash,
    deployedConfig,
    deployedHash,
    inSync,
    secretsMasked
  };
}

function useDerivedCoreView(ctrl: ReturnType<typeof useNodeCoreController>, node: NodeDTO) {
  const coreSpec = useMemo(
    () => resolveCoreSpec(ctrl.coreType, ctrl.bootstrap.effectiveCores),
    [ctrl.bootstrap.effectiveCores, ctrl.coreType]
  );
  const coreDisplayName = resolveCoreDisplayName(ctrl.coreType, ctrl.bootstrap.effectiveCores);
  const supportsRawTemplate = coreSpec?.capabilities.supports_raw_template ?? true;
  const hashes = resolveSyncAndHashState(
    ctrl.preview,
    ctrl.snapshot,
    node,
    ctrl.revealSecrets
  );

  return {
    coreSpec,
    coreDisplayName,
    supportsRawTemplate,
    ...hashes
  };
}

export function NodeCoreConfigTab(props: NodeCoreConfigTabProps) {
  const { lang } = useI18n();
  const msg = getNodeCoreMessages(lang);
  const [subTab, setSubTab] = useState<CoreSubTab>(props.initialSubTab ?? "form");
  const [previewMode, setPreviewMode] = useState<CorePreviewMode>(
    props.initialPreviewMode ?? "editor"
  );
  const ctrl = useNodeCoreController(props);
  const view = useDerivedCoreView(ctrl, props.node);

  return (
    <div className="wg-core-editor" data-testid="wg-node-core-config-tab">
      <CoreStatusHeader
        coreType={ctrl.coreType}
        coreDisplayName={view.coreDisplayName}
        configMode={ctrl.configMode}
        supportsRawTemplate={view.supportsRawTemplate}
        inSync={view.inSync}
        dirty={ctrl.dirty}
        renderedHash={view.renderedHash}
        deployedHash={view.deployedHash}
        busyAction={ctrl.busyAction}
        loading={ctrl.bootstrap.loading}
        hasJsonError={Boolean(ctrl.jsonError)}
        msg={msg}
        onConfigModeChange={ctrl.handleConfigModeChange}
        onValidate={() => void ctrl.handleDryRunValidate()}
        onOpenDiff={() => {
          setSubTab("editor");
          setPreviewMode("diff");
        }}
        onSaveApply={() => void ctrl.handleSaveApply()}
        onOpenReset={() => ctrl.setResetModalOpen(true)}
        onRefresh={() => void ctrl.bootstrap.loadSnapshot(ctrl.revealSecrets)}
      />

      <CoreAlertBanners
        loadError={ctrl.bootstrap.loadError}
        deployedFetchError={ctrl.snapshot?.deployed_fetch_error}
        validationResult={ctrl.validationResult}
        msg={msg}
      />

      <CoreSubTabsBar subTab={subTab} msg={msg} onSelectSubTab={setSubTab} />

      <div role="tabpanel" hidden={subTab !== "form"}>
        {subTab === "form" ? (
          <NodeCoreForm
            node={props.node}
            coreType={ctrl.coreType}
            coreConfig={ctrl.coreConfig}
            coreSpec={view.coreSpec}
            chains={ctrl.bootstrap.effectiveChains}
            nodes={ctrl.bootstrap.effectiveNodes}
            renderedConfig={view.renderedConfig}
            api={ctrl.api}
            hasJsonError={Boolean(ctrl.jsonError)}
            onChangeConfig={ctrl.handleFormConfigChange}
          />
        ) : null}
      </div>

      <div role="tabpanel" hidden={subTab !== "editor"}>
        {subTab === "editor" ? (
          <NodeCoreJsonEditor
            coreType={ctrl.coreType}
            configMode={ctrl.configMode}
            cores={ctrl.bootstrap.effectiveCores}
            coreConfigText={ctrl.coreConfigText}
            configTemplateText={ctrl.configTemplateText}
            jsonError={ctrl.jsonError}
            renderedConfig={view.renderedConfig}
            renderedHash={view.renderedHash}
            deployedConfig={view.deployedConfig}
            deployedHash={view.deployedHash}
            deployedFetchError={ctrl.snapshot?.deployed_fetch_error}
            previewMode={previewMode}
            onPreviewModeChange={setPreviewMode}
            onEditorTextChange={ctrl.handleEditorTextChange}
            onFormatJson={ctrl.handleFormatJson}
            onLoadFromRendered={ctrl.handleLoadFromRendered}
            onRefreshPreview={() => void ctrl.runPreview()}
            previewLoading={ctrl.previewLoading}
            secretsMasked={view.secretsMasked}
            revealBusy={ctrl.revealBusy}
            onToggleRevealSecrets={() => void ctrl.handleToggleRevealSecrets()}
          />
        ) : null}
      </div>

      <ConfirmModal
        open={ctrl.resetModalOpen}
        title={msg.status.resetConfirmTitle}
        message={msg.status.resetConfirmMessage}
        confirmLabel={msg.status.resetConfirmButton}
        busy={ctrl.busyAction === "reset"}
        danger
        onConfirm={() => void ctrl.handleConfirmReset()}
        onClose={() => ctrl.setResetModalOpen(false)}
      />
    </div>
  );
}
