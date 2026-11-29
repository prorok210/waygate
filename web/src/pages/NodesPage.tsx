import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import "../styles-infra.css";
import type { WaygateApiClient } from "../api/client";
import type {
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
import { NodeDetailModal } from "./NodeDetailModal";
import {
  buildNodePayload,
  createNodeModalController,
  emptyNodeForm,
  nodeToFormState,
  parseOptionalNodePort,
  type NodeFormState
} from "./nodesAuditHelpers";
import { NodeFormModal, NodesTableSection } from "./NodesSections";

interface NodesPageProps {
  api: WaygateApiClient;
  initialNodes?: NodeDTO[];
  initialProviders?: ProviderDTO[];
  initialMetrics?: NodeSummaryMetric[];
  initialEditingNode?: NodeDTO | null;
  initialModalOpen?: boolean;
  initialDetailNode?: NodeDTO | null;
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

function useNodesData(
  api: WaygateApiClient,
  initialNodes?: NodeDTO[],
  initialProviders?: ProviderDTO[],
  initialMetrics?: NodeSummaryMetric[]
) {
  const { t } = useI18n();
  const toast = useToast();
  const eventStream = useEventStreamContext();
  const [nodes, setNodes] = useState<NodeDTO[]>(initialNodes ?? []);
  const [providers, setProviders] = useState<ProviderDTO[]>(initialProviders ?? []);
  const [metrics, setMetrics] = useState<NodeSummaryMetric[]>(initialMetrics ?? []);
  const [loading, setLoading] = useState(false);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const loadNodes = useCallback(async () => {
    setLoading(true);
    toast.dismiss("nodes-load");
    try {
      const [nodesRes, providersRes, metricsRes] = await Promise.allSettled([
        api.listNodes(),
        api.listProviders(),
        api.getMetricsSummary()
      ]);
      if (nodesRes.status === "fulfilled") {
        setNodes(nodesRes.value.items);
      } else {
        throw nodesRes.reason;
      }
      if (providersRes.status === "fulfilled") {
        setProviders(providersRes.value.items);
      }
      if (metricsRes.status === "fulfilled") {
        setMetrics(metricsRes.value.nodes);
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("nodes.loadError"), {
        id: "nodes-load"
      });
    } finally {
      setLoading(false);
    }
  }, [api, t, toast]);

  useEffect(() => {
    if (initialNodes && initialProviders) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const [nodesRes, providersRes, metricsRes] = await Promise.allSettled([
          initialNodes ? Promise.resolve({ items: initialNodes }) : api.listNodes(),
          initialProviders
            ? Promise.resolve({ items: initialProviders })
            : api.listProviders(),
          initialMetrics ? Promise.resolve({ nodes: initialMetrics }) : api.getMetricsSummary()
        ]);
        if (cancelled) {
          return;
        }
        if (nodesRes.status === "fulfilled") {
          setNodes(nodesRes.value.items);
          toast.dismiss("nodes-load");
        } else if (!initialNodes) {
          throw nodesRes.reason;
        }
        if (providersRes.status === "fulfilled") {
          setProviders(providersRes.value.items);
        }
        if (metricsRes.status === "fulfilled") {
          setMetrics(metricsRes.value.nodes);
        }
      } catch (err) {
        if (!cancelled) {
          toast.error(err instanceof Error ? err.message : t("nodes.loadError"), {
            id: "nodes-load"
          });
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, initialMetrics, initialNodes, initialProviders, t, toast]);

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

  return { nodes, providers, metricsById, loading, loadNodes };
}

function useNodeModalAndActions(
  api: WaygateApiClient,
  data: ReturnType<typeof useNodesData>,
  initialEditingNode: NodeDTO | null,
  initialModalOpen?: boolean
) {
  const { t } = useI18n();
  const toast = useToast();
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [modalOpen, setModalOpen] = useState(initialModalOpen ?? initialEditingNode !== null);
  const [, setEditingOriginalNode] = useState<NodeDTO | null>(initialEditingNode);
  const [nodeForm, setNodeForm] = useState<NodeFormState>(
    initialEditingNode ? nodeToFormState(initialEditingNode) : emptyNodeForm()
  );
  const [keygenBusy, setKeygenBusy] = useState(false);
  const [modalError, setModalError] = useState<string | null>(null);
  const modalSessionRef = useRef(0);

  useEffect(() => {
    return () => {
      modalSessionRef.current += 1;
    };
  }, []);

  function getController() {
    return createNodeModalController(api, {
      sessionRef: modalSessionRef,
      setModalOpen,
      setEditingOriginalNode,
      setNodeForm,
      setKeygenBusy,
      setModalError,
      onNotice: (msg) => toast.success(msg),
      t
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

  async function handleSaveNode(event: FormEvent) {
    event.preventDefault();
    setModalError(null);
    const portChecks: Array<{ label: string; raw: string }> = [
      { label: t("nodes.fieldDirectPort"), raw: nodeForm.direct_port },
      { label: t("nodes.fieldTransitPort"), raw: nodeForm.transit_port }
    ];
    if (nodeForm.reality_mode !== "external") {
      portChecks.unshift({ label: t("nodes.fieldCoverPort"), raw: nodeForm.cover_tls_port });
    }
    for (const check of portChecks) {
      const parsedPort = parseOptionalNodePort(check.raw);
      if (
        parsedPort !== undefined &&
        (!Number.isInteger(parsedPort) || parsedPort < 1 || parsedPort > 65535)
      ) {
        setModalError(t("nodes.portRangeError", { field: check.label }));
        return;
      }
    }
    const payload = buildNodePayload(nodeForm);
    const session = modalSessionRef.current;
    setBusyKey("save-node");
    try {
      if (nodeForm.id === null) {
        await api.createNode(payload);
        toast.success(t("nodes.createSuccess", { name: payload.name }));
      } else {
        const patchPayload: NodePatchInput = payload;
        await api.updateNode(nodeForm.id, patchPayload);
        toast.success(t("nodes.updateSuccess", { name: payload.name }));
      }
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
    nodeForm,
    setNodeForm,
    keygenBusy,
    modalError,
    getController,
    runNodeAction,
    handleSaveNode
  };
}

export function NodesPage({
  api,
  initialNodes,
  initialProviders,
  initialMetrics,
  initialEditingNode = null,
  initialModalOpen,
  initialDetailNode = null,
  initialDetailData,
  initialHostInfo,
  initialHostInfoError = null,
  initialDetailTimeseries
}: NodesPageProps) {
  const { t } = useI18n();
  useSyncWarningToast(api);
  const data = useNodesData(api, initialNodes, initialProviders, initialMetrics);
  const actions = useNodeModalAndActions(api, data, initialEditingNode, initialModalOpen);
  const [pendingDeleteNode, setPendingDeleteNode] = useState<NodeDTO | null>(null);
  const [detailNodeId, setDetailNodeId] = useState<number | null>(
    initialDetailNode?.id ?? null
  );

  const activeDetailNode =
    detailNodeId !== null
      ? (data.nodes.find((n) => n.id === detailNodeId) ??
        (initialDetailNode?.id === detailNodeId ? initialDetailNode : null))
      : null;

  return (
    <>
      <NodesTableSection
        nodes={data.nodes}
        providers={data.providers}
        metricsById={data.metricsById}
        selectedNodeId={activeDetailNode?.id ?? null}
        loading={data.loading}
        busyKey={actions.busyKey}
        onRefresh={() => void data.loadNodes()}
        onCreateNode={() => actions.getController().openCreateNode()}
        onOpenDetail={(node) => setDetailNodeId(node.id)}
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

      <NodeFormModal
        open={actions.modalOpen}
        nodeForm={actions.nodeForm}
        providers={data.providers}
        keygenBusy={actions.keygenBusy}
        saving={actions.busyKey === "save-node"}
        modalError={actions.modalError}
        setNodeForm={actions.setNodeForm}
        onGenerateKeys={() => void actions.getController().handleGenerateRealityKeys()}
        onClose={() => actions.getController().closeNodeModal()}
        onSubmit={(event) => void actions.handleSaveNode(event)}
      />

      {activeDetailNode !== null ? (
        <NodeDetailModal
          key={activeDetailNode.id}
          api={api}
          node={activeDetailNode}
          onClose={() => setDetailNodeId(null)}
          onNodeMutated={data.loadNodes}
          onEditNode={(node) => actions.getController().openEditNode(node)}
          initialDetail={initialDetailData}
          initialHostInfo={initialHostInfo}
          initialHostInfoError={initialHostInfoError}
          initialTimeseries={initialDetailTimeseries}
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
        onClose={() => setPendingDeleteNode(null)}
        onConfirm={() =>
          void executeConfirmedDelete(
            pendingDeleteNode,
            () => setPendingDeleteNode(null),
            (node) =>
              actions.runNodeAction(
                `del-${node.id}`,
                async () => {
                  await api.deleteNode(node.id);
                  if (detailNodeId === node.id) {
                    setDetailNodeId(null);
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
