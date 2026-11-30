import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type FormEvent,
  type KeyboardEvent as ReactKeyboardEvent
} from "react";
import "../styles-infra.css";
import type { WaygateApiClient } from "../api/client";
import type {
  ChainDTO,
  CoreSettingsDTO,
  CoreSpecDTO,
  MetricsTimeseriesDTO,
  NodeDTO,
  NodeDetailDTO,
  NodeHostInfoDTO,
  NodePatchInput,
  NodeSummaryMetric,
  ProviderDTO,
  SSENodeStatusEvent
} from "../api/types";
import { ConfirmModal } from "../components/ConfirmModal";
import { executeConfirmedDelete } from "../components/confirmHelpers";
import { useToast } from "../components/toastContext";
import { useEventStreamContext } from "../hooks/eventStreamContext";
import { useSyncWarningToast } from "../hooks/useSyncWarningToast";
import { useI18n } from "../i18n";
import { shortHash } from "../utils/format";
import { resolveNodeCoreType } from "./chainsHelpers";
import { resolveCoreDisplayName } from "./nodeCoreHelpers";
import { checkCoreSwitchCompatibility, resolveEffectiveCoresList } from "./nodeDetailHelpers";
import { NodeDetailModal, type NodeDetailTab } from "./NodeDetailModal";
import {
  buildNodePayload,
  createNodeModalController,
  emptyNodeForm,
  nodeToFormState,
  parseOptionalNodePort,
  type NodeFormState
} from "./nodesAuditHelpers";
import { CoresTemplatesSection, NodeFormModal, NodesTableSection } from "./NodesSections";

type NodesPageTab = "nodes" | "cores";

interface NodesPageProps {
  api: WaygateApiClient;
  initialNodes?: NodeDTO[];
  initialProviders?: ProviderDTO[];
  initialMetrics?: NodeSummaryMetric[];
  initialCores?: CoreSpecDTO[];
  initialChains?: ChainDTO[];
  initialCoreSettings?: CoreSettingsDTO | null;
  initialPageTab?: NodesPageTab;
  initialEditingNode?: NodeDTO | null;
  initialModalOpen?: boolean;
  initialDetailNode?: NodeDTO | null;
  initialDetailTab?: NodeDetailTab;
  initialDetailData?: NodeDetailDTO | null;
  initialHostInfo?: NodeHostInfoDTO | null;
  initialHostInfoError?: string | null;
  initialDetailTimeseries?: MetricsTimeseriesDTO | null;
}

function applyNodeStatusUpdate(prev: NodeDTO[], ev: SSENodeStatusEvent): NodeDTO[] {
  if (ev.action === "deleted") {
    return prev.filter((n) => n.id !== ev.node_id);
  }
  return prev.map((n) =>
    n.id === ev.node_id
      ? {
          ...n,
          name: ev.name || n.name,
          enabled: ev.enabled,
          last_seen_at: ev.last_seen_at,
          last_xray_version: ev.last_xray_version,
          last_error: ev.last_error
        }
      : n
  );
}

async function fetchNodesDataSnapshot(api: WaygateApiClient) {
  const safeListCores =
    typeof api.listCores === "function"
      ? api.listCores()
      : Promise.resolve({ items: [] as CoreSpecDTO[] });
  const safeListChains =
    typeof api.listChains === "function"
      ? api.listChains()
      : Promise.resolve({ items: [] as ChainDTO[] });
  const safeCoreSettings =
    typeof api.getCoreSettings === "function" ? api.getCoreSettings() : Promise.resolve(null);

  const [nodesRes, providersRes, metricsRes, coresRes, chainsRes, coreSettingsRes] =
    await Promise.allSettled([
      api.listNodes(),
      api.listProviders(),
      api.getMetricsSummary(),
      safeListCores,
      safeListChains,
      safeCoreSettings
    ]);

  if (nodesRes.status !== "fulfilled") {
    throw nodesRes.reason;
  }
  return {
    nodes: nodesRes.value.items,
    providers: providersRes.status === "fulfilled" ? providersRes.value.items : null,
    metrics: metricsRes.status === "fulfilled" ? metricsRes.value.nodes : null,
    cores:
      coresRes.status === "fulfilled" && Array.isArray(coresRes.value?.items)
        ? coresRes.value.items
        : null,
    chains:
      chainsRes.status === "fulfilled" && Array.isArray(chainsRes.value?.items)
        ? chainsRes.value.items
        : null,
    coreSettings:
      coreSettingsRes.status === "fulfilled" && coreSettingsRes.value
        ? coreSettingsRes.value
        : null
  };
}

function useNodesData(
  api: WaygateApiClient,
  props: Pick<
    NodesPageProps,
    | "initialNodes"
    | "initialProviders"
    | "initialMetrics"
    | "initialCores"
    | "initialChains"
    | "initialCoreSettings"
  >
) {
  const { t } = useI18n();
  const toast = useToast();
  const eventStream = useEventStreamContext();
  const { initialNodes, initialProviders } = props;
  const [nodes, setNodes] = useState<NodeDTO[]>(initialNodes ?? []);
  const [providers, setProviders] = useState<ProviderDTO[]>(initialProviders ?? []);
  const [metrics, setMetrics] = useState<NodeSummaryMetric[]>(props.initialMetrics ?? []);
  const [cores, setCores] = useState<CoreSpecDTO[]>(props.initialCores ?? []);
  const [chains, setChains] = useState<ChainDTO[]>(props.initialChains ?? []);
  const [coreSettings, setCoreSettings] = useState<CoreSettingsDTO | null>(
    props.initialCoreSettings ?? null
  );
  const [loading, setLoading] = useState(false);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const applySnapshot = useCallback(
    (snap: Awaited<ReturnType<typeof fetchNodesDataSnapshot>>) => {
      setNodes(snap.nodes);
      if (snap.providers) {
        setProviders(snap.providers);
      }
      if (snap.metrics) {
        setMetrics(snap.metrics);
      }
      if (snap.cores) {
        setCores(snap.cores);
      }
      if (snap.chains) {
        setChains(snap.chains);
      }
      if (snap.coreSettings) {
        setCoreSettings(snap.coreSettings);
      }
    },
    []
  );

  const loadNodes = useCallback(async () => {
    setLoading(true);
    toast.dismiss("nodes-load");
    try {
      applySnapshot(await fetchNodesDataSnapshot(api));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("nodes.loadError"), {
        id: "nodes-load"
      });
    } finally {
      setLoading(false);
    }
  }, [api, applySnapshot, t, toast]);

  useEffect(() => {
    if (initialNodes && initialProviders) {
      return;
    }
    let cancelled = false;
    void fetchNodesDataSnapshot(api)
      .then((snap) => {
        if (!cancelled) {
          applySnapshot(snap);
          toast.dismiss("nodes-load");
        }
      })
      .catch((err) => {
        if (!cancelled) {
          toast.error(err instanceof Error ? err.message : t("nodes.loadError"), {
            id: "nodes-load"
          });
        }
      });
    return () => {
      cancelled = true;
    };
  }, [api, applySnapshot, initialNodes, initialProviders, t, toast]);

  useEffect(() => {
    if (initialNodes && initialProviders) {
      return;
    }
    return eventStream.subscribe({
      onMetricTick: (ev) => {
        if (mountedRef.current) {
          setMetrics(ev.nodes);
        }
      },
      onNodeStatus: (ev) => {
        if (!mountedRef.current) {
          return;
        }
        if (ev.action === "created") {
          void api
            .listNodes()
            .then((res) => {
              if (mountedRef.current) {
                setNodes(res.items);
              }
            })
            .catch(() => undefined);
          return;
        }
        setNodes((prev) => applyNodeStatusUpdate(prev, ev));
      }
    });
  }, [api, eventStream, initialNodes, initialProviders]);

  const metricsById = useMemo(
    () => new Map<number, NodeSummaryMetric>(metrics.map((m) => [m.node_id, m])),
    [metrics]
  );

  return { nodes, providers, metricsById, cores, chains, coreSettings, loading, loadNodes };
}

function validateNodePortsForSave(
  nodeForm: NodeFormState,
  coreType: string,
  t: ReturnType<typeof useI18n>["t"]
): string | null {
  if (coreType !== "xray") {
    return null;
  }
  const checks: Array<{ label: string; raw: string }> = [
    { label: t("nodes.fieldDirectPort"), raw: nodeForm.direct_port },
    { label: t("nodes.fieldTransitPort"), raw: nodeForm.transit_port }
  ];
  if (nodeForm.reality_mode !== "external") {
    checks.unshift({ label: t("nodes.fieldCoverPort"), raw: nodeForm.cover_tls_port });
  }
  for (const check of checks) {
    const parsedPort = parseOptionalNodePort(check.raw);
    if (
      parsedPort !== undefined &&
      (!Number.isInteger(parsedPort) || parsedPort < 1 || parsedPort > 65535)
    ) {
      return t("nodes.portRangeError", { field: check.label });
    }
  }
  return null;
}

async function persistNodeFormPayload(
  api: WaygateApiClient,
  nodeId: number | null,
  nodeForm: NodeFormState,
  coreType: string,
  t: ReturnType<typeof useI18n>["t"]
): Promise<string> {
  const payload = { ...buildNodePayload(nodeForm), core_type: coreType || "xray" };
  if (nodeId === null) {
    await api.createNode(payload);
    return t("nodes.createSuccess", { name: payload.name });
  }
  const patchPayload: NodePatchInput = payload;
  await api.updateNode(nodeId, patchPayload);
  return t("nodes.updateSuccess", { name: payload.name });
}

function resolveCoreSwitchSaveGate(
  nodeId: number | null,
  coreType: string,
  cores: CoreSpecDTO[],
  compat: ReturnType<typeof checkCoreSwitchCompatibility> | null,
  confirmedCoreSwitch: boolean,
  t: ReturnType<typeof useI18n>["t"]
): { status: "proceed" } | { status: "confirm" } | { status: "error"; message: string } {
  if (nodeId === null || !compat?.changed) {
    return { status: "proceed" };
  }
  if (!compat.compatible) {
    return {
      status: "error",
      message: t("nodes.coreSwitchChainConflict", {
        to: resolveCoreDisplayName(coreType, cores),
        chains: compat.conflictingChains.map((c) => c.chainName).join(", ")
      })
    };
  }
  return confirmedCoreSwitch ? { status: "proceed" } : { status: "confirm" };
}

function createExtendedNodeModalController(
  api: WaygateApiClient,
  opts: Parameters<typeof createNodeModalController>[1] & {
    setCoreType: (coreType: string) => void;
    setConfirmCoreSwitchOpen: (open: boolean) => void;
  }
) {
  const base = createNodeModalController(api, opts);
  return {
    ...base,
    openCreateNode: () => {
      base.openCreateNode();
      opts.setCoreType("xray");
      opts.setConfirmCoreSwitchOpen(false);
    },
    openEditNode: (node: NodeDTO) => {
      base.openEditNode(node);
      opts.setCoreType(resolveNodeCoreType(node));
      opts.setConfirmCoreSwitchOpen(false);
    },
    closeNodeModal: () => {
      base.closeNodeModal();
      opts.setCoreType("xray");
      opts.setConfirmCoreSwitchOpen(false);
    }
  };
}

function useNodeModalAndActions(
  api: WaygateApiClient,
  data: ReturnType<typeof useNodesData>,
  initialEditingNode: NodeDTO | null,
  initialModalOpen?: boolean
) {
  const { t, lang } = useI18n();
  const toast = useToast();
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [modalOpen, setModalOpen] = useState(initialModalOpen ?? initialEditingNode !== null);
  const [editingOriginalNode, setEditingOriginalNode] = useState<NodeDTO | null>(
    initialEditingNode
  );
  const [nodeForm, setNodeForm] = useState<NodeFormState>(
    initialEditingNode ? nodeToFormState(initialEditingNode) : emptyNodeForm()
  );
  const [coreType, setCoreType] = useState<string>(
    initialEditingNode ? resolveNodeCoreType(initialEditingNode) : "xray"
  );
  const [confirmCoreSwitchOpen, setConfirmCoreSwitchOpen] = useState(false);
  const [keygenBusy, setKeygenBusy] = useState(false);
  const [modalError, setModalError] = useState<string | null>(null);
  const modalSessionRef = useRef(0);

  useEffect(
    () => () => {
      modalSessionRef.current += 1;
    },
    []
  );

  const coreSwitchCompat = useMemo(() => {
    if (nodeForm.id === null || !editingOriginalNode) {
      return null;
    }
    return checkCoreSwitchCompatibility({
      nodeId: nodeForm.id,
      currentCoreType: resolveNodeCoreType(editingOriginalNode),
      nextCoreType: coreType,
      chains: data.chains,
      nodes: data.nodes,
      cores: data.cores,
      lang
    });
  }, [coreType, data.chains, data.cores, data.nodes, editingOriginalNode, lang, nodeForm.id]);

  function getController() {
    return createExtendedNodeModalController(api, {
      sessionRef: modalSessionRef,
      setModalOpen,
      setEditingOriginalNode,
      setNodeForm,
      setKeygenBusy,
      setModalError,
      onNotice: (msg) => toast.success(msg),
      t,
      setCoreType,
      setConfirmCoreSwitchOpen
    });
  }

  async function runNodeAction(
    key: string,
    action: () => Promise<string>,
    fallbackErr: string
  ) {
    setBusyKey(key);
    try {
      toast.success(await action());
      await data.loadNodes();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : fallbackErr);
    } finally {
      setBusyKey(null);
    }
  }

  async function submitNodeForm(confirmedCoreSwitch = false) {
    setModalError(null);
    const portErr = validateNodePortsForSave(nodeForm, coreType, t);
    if (portErr) {
      setModalError(portErr);
      return;
    }
    const gate = resolveCoreSwitchSaveGate(
      nodeForm.id,
      coreType,
      data.cores,
      coreSwitchCompat,
      confirmedCoreSwitch,
      t
    );
    if (gate.status === "confirm") {
      setConfirmCoreSwitchOpen(true);
      return;
    }
    if (gate.status === "error") {
      setModalError(gate.message);
      return;
    }

    setConfirmCoreSwitchOpen(false);
    const session = modalSessionRef.current;
    setBusyKey("save-node");
    try {
      toast.success(await persistNodeFormPayload(api, nodeForm.id, nodeForm, coreType, t));
      if (modalSessionRef.current === session) {
        getController().closeNodeModal();
      }
      await data.loadNodes();
    } catch (err) {
      const msg = err instanceof Error ? err.message : t("nodes.saveError");
      if (modalSessionRef.current === session) {
        setModalError(msg);
      } else {
        toast.error(msg);
      }
    } finally {
      setBusyKey((prev) => (prev === "save-node" ? null : prev));
    }
  }

  return {
    busyKey,
    modalOpen,
    editingOriginalNode,
    nodeForm,
    setNodeForm,
    coreType,
    setCoreType,
    coreSwitchCompat,
    confirmCoreSwitchOpen,
    setConfirmCoreSwitchOpen,
    keygenBusy,
    modalError,
    setModalError,
    getController,
    runNodeAction,
    submitNodeForm,
    handleSaveNode: (event: FormEvent) => {
      event.preventDefault();
      return submitNodeForm(false);
    }
  };
}

function NodesPageTablist({
  pageTab,
  nodesCount,
  coresCount,
  onSelectTab
}: {
  pageTab: NodesPageTab;
  nodesCount: number;
  coresCount: number;
  onSelectTab: (tab: NodesPageTab) => void;
}) {
  const { t } = useI18n();
  const handleKeyDown = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    const order: NodesPageTab[] = ["nodes", "cores"];
    const idx = order.indexOf(pageTab);
    let nextIdx = -1;
    if (event.key === "ArrowRight") {
      nextIdx = (idx + 1) % order.length;
    } else if (event.key === "ArrowLeft") {
      nextIdx = (idx - 1 + order.length) % order.length;
    } else if (event.key === "Home") {
      nextIdx = 0;
    } else if (event.key === "End") {
      nextIdx = order.length - 1;
    }
    if (nextIdx >= 0) {
      event.preventDefault();
      const next = order[nextIdx];
      onSelectTab(next);
      document.getElementById(`wg-nodes-tab-${next}`)?.focus();
    }
  };

  return (
    <div
      className="wg-tabs wg-infra-tabs-bar"
      role="tablist"
      aria-label={t("nodes.tabs.ariaLabel")}
      onKeyDown={handleKeyDown}
      style={{ marginBottom: 14 }}
    >
      <button
        id="wg-nodes-tab-nodes"
        role="tab"
        type="button"
        className={`wg-tab ${pageTab === "nodes" ? "is-active" : ""}`.trim()}
        aria-selected={pageTab === "nodes"}
        aria-controls="wg-nodes-panel-nodes"
        tabIndex={pageTab === "nodes" ? 0 : -1}
        onClick={() => onSelectTab("nodes")}
      >
        {t("nodes.tabs.nodes")}
        <span className="wg-tab-count wg-tabular">{nodesCount}</span>
      </button>
      <button
        id="wg-nodes-tab-cores"
        role="tab"
        type="button"
        className={`wg-tab ${pageTab === "cores" ? "is-active" : ""}`.trim()}
        aria-selected={pageTab === "cores"}
        aria-controls="wg-nodes-panel-cores"
        tabIndex={pageTab === "cores" ? 0 : -1}
        onClick={() => onSelectTab("cores")}
      >
        {t("nodes.tabs.coresTemplates")}
        <span className="wg-tab-count wg-tabular">{coresCount}</span>
      </button>
    </div>
  );
}

function NodesPageModals({
  api,
  data,
  actions,
  activeDetailNode,
  detailState,
  pendingDeleteNode,
  props,
  onSetDetailState,
  onSetPendingDeleteNode
}: {
  api: WaygateApiClient;
  data: ReturnType<typeof useNodesData>;
  actions: ReturnType<typeof useNodeModalAndActions>;
  activeDetailNode: NodeDTO | null;
  detailState: { nodeId: number; tab: NodeDetailTab } | null;
  pendingDeleteNode: NodeDTO | null;
  props: NodesPageProps;
  onSetDetailState: (next: { nodeId: number; tab: NodeDetailTab } | null) => void;
  onSetPendingDeleteNode: (node: NodeDTO | null) => void;
}) {
  const { t } = useI18n();
  const handleOpenCoreFromEditModal =
    actions.nodeForm.id !== null
      ? () => {
          const targetId = actions.nodeForm.id;
          if (targetId === null) {
            return;
          }
          actions.getController().closeNodeModal();
          onSetDetailState({ nodeId: targetId, tab: "core-config" });
        }
      : undefined;

  return (
    <>
      <NodeFormModal
        open={actions.modalOpen}
        nodeForm={actions.nodeForm}
        cores={data.cores}
        coreType={actions.coreType}
        onCoreTypeChange={(val) => {
          actions.setCoreType(val);
          actions.setModalError(null);
        }}
        coreSwitchCompat={actions.coreSwitchCompat}
        onOpenCoreConfig={handleOpenCoreFromEditModal}
        providers={data.providers}
        keygenBusy={actions.keygenBusy}
        saving={actions.busyKey === "save-node"}
        modalError={actions.modalError}
        setNodeForm={actions.setNodeForm}
        onGenerateKeys={() => void actions.getController().handleGenerateRealityKeys()}
        onClose={() =>
          actions.confirmCoreSwitchOpen ? undefined : actions.getController().closeNodeModal()
        }
        onSubmit={(event) => void actions.handleSaveNode(event)}
      />

      <ConfirmModal
        open={actions.confirmCoreSwitchOpen}
        title={t("nodes.coreSwitchConfirmTitle")}
        message={t("nodes.coreSwitchConfirmMessage", {
          name: actions.editingOriginalNode?.name || actions.nodeForm.name,
          from: resolveCoreDisplayName(
            actions.editingOriginalNode
              ? resolveNodeCoreType(actions.editingOriginalNode)
              : "xray",
            data.cores
          ),
          to: resolveCoreDisplayName(actions.coreType, data.cores)
        })}
        confirmLabel={t("nodes.coreSwitchConfirmBtn")}
        busy={actions.busyKey === "save-node"}
        danger
        onConfirm={() => void actions.submitNodeForm(true)}
        onClose={() => actions.setConfirmCoreSwitchOpen(false)}
      />

      {activeDetailNode !== null ? (
        <NodeDetailModal
          key={`${activeDetailNode.id}-${detailState?.tab ?? "overview"}`}
          api={api}
          node={activeDetailNode}
          cores={data.cores}
          chains={data.chains}
          nodes={data.nodes}
          providers={data.providers}
          initialTab={detailState?.tab ?? "overview"}
          onClose={() => onSetDetailState(null)}
          onNodeMutated={data.loadNodes}
          onEditNode={(node) => actions.getController().openEditNode(node)}
          initialDetail={props.initialDetailData}
          initialHostInfo={props.initialHostInfo}
          initialHostInfoError={props.initialHostInfoError}
          initialTimeseries={props.initialDetailTimeseries}
        />
      ) : null}

      <ConfirmModal
        open={pendingDeleteNode !== null}
        title={t("nodes.deleteConfirmTitle")}
        message={
          pendingDeleteNode
            ? t("nodes.deleteConfirmMessage", { name: pendingDeleteNode.name })
            : ""
        }
        busy={pendingDeleteNode !== null && actions.busyKey === `del-${pendingDeleteNode.id}`}
        onClose={() => onSetPendingDeleteNode(null)}
        onConfirm={() =>
          void executeConfirmedDelete(
            pendingDeleteNode,
            () => onSetPendingDeleteNode(null),
            (node) =>
              actions.runNodeAction(
                `del-${node.id}`,
                async () => {
                  await api.deleteNode(node.id);
                  if (detailState?.nodeId === node.id) {
                    onSetDetailState(null);
                  }
                  return t("nodes.deleteSuccess", { name: node.name });
                },
                t("nodes.deleteError")
              )
          )
        }
      />
    </>
  );
}

export function NodesPage(props: NodesPageProps) {
  const { api, initialEditingNode = null, initialModalOpen, initialDetailNode = null } = props;
  const { t } = useI18n();
  useSyncWarningToast(api);
  const data = useNodesData(api, props);
  const actions = useNodeModalAndActions(api, data, initialEditingNode, initialModalOpen);
  const [pageTab, setPageTab] = useState<NodesPageTab>(props.initialPageTab ?? "nodes");
  const [pendingDeleteNode, setPendingDeleteNode] = useState<NodeDTO | null>(null);
  const [detailState, setDetailState] = useState<{
    nodeId: number;
    tab: NodeDetailTab;
  } | null>(
    initialDetailNode
      ? { nodeId: initialDetailNode.id, tab: props.initialDetailTab ?? "overview" }
      : null
  );

  const detailNodeId = detailState?.nodeId ?? null;
  const activeDetailNode =
    detailNodeId !== null
      ? (data.nodes.find((n) => n.id === detailNodeId) ??
        (initialDetailNode?.id === detailNodeId ? initialDetailNode : null))
      : null;
  const effectiveCoresCount = useMemo(
    () => resolveEffectiveCoresList(data.cores).length,
    [data.cores]
  );

  return (
    <>
      <NodesPageTablist
        pageTab={pageTab}
        nodesCount={data.nodes.length}
        coresCount={effectiveCoresCount}
        onSelectTab={setPageTab}
      />

      {pageTab === "nodes" ? (
        <div id="wg-nodes-panel-nodes" role="tabpanel" aria-labelledby="wg-nodes-tab-nodes">
          <NodesTableSection
            nodes={data.nodes}
            cores={data.cores}
            providers={data.providers}
            metricsById={data.metricsById}
            selectedNodeId={activeDetailNode?.id ?? null}
            loading={data.loading}
            busyKey={actions.busyKey}
            onRefresh={() => void data.loadNodes()}
            onCreateNode={() => actions.getController().openCreateNode()}
            onOpenDetail={(node) => setDetailState({ nodeId: node.id, tab: "overview" })}
            onOpenCoreConfig={(node) =>
              setDetailState({ nodeId: node.id, tab: "core-config" })
            }
            onSync={(node) =>
              void actions.runNodeAction(
                `sync-${node.id}`,
                async () => {
                  const res = await api.syncNode(node.id);
                  return t("nodes.syncSuccess", {
                    name: node.name,
                    hash: res.config_hash ? shortHash(res.config_hash) : "—"
                  });
                },
                t("nodes.syncError")
              )
            }
            onRestart={(node) =>
              void actions.runNodeAction(
                `restart-${node.id}`,
                async () => {
                  const res = await api.restartNode(node.id);
                  return t("nodes.restartSuccess", {
                    name: node.name,
                    version: res.xray_version || "—"
                  });
                },
                t("nodes.restartError")
              )
            }
            onEdit={(node) => actions.getController().openEditNode(node)}
            onDelete={setPendingDeleteNode}
          />
        </div>
      ) : (
        <div id="wg-nodes-panel-cores" role="tabpanel" aria-labelledby="wg-nodes-tab-cores">
          <CoresTemplatesSection
            nodes={data.nodes}
            cores={data.cores}
            coreSettings={data.coreSettings}
            loading={data.loading}
            onRefresh={() => void data.loadNodes()}
            onOpenCoreConfig={(node) =>
              setDetailState({ nodeId: node.id, tab: "core-config" })
            }
          />
        </div>
      )}

      <NodesPageModals
        api={api}
        data={data}
        actions={actions}
        activeDetailNode={activeDetailNode}
        detailState={detailState}
        pendingDeleteNode={pendingDeleteNode}
        props={props}
        onSetDetailState={setDetailState}
        onSetPendingDeleteNode={setPendingDeleteNode}
      />
    </>
  );
}
