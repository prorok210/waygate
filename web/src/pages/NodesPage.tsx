import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { NodeDTO, NodePatchInput } from "../api/types";
import { ConfirmModal } from "../components/ConfirmModal";
import { executeConfirmedDelete } from "../components/confirmHelpers";
import { StatusBanners } from "../components/StatusBanners";
import { useI18n } from "../i18n";
import { shortHash } from "../utils/format";
import {
  buildNodePayload,
  createNodeModalController,
  emptyNodeForm,
  nodeToFormState,
  parseOptionalNodePort,
  parseRelaySlotPortsInput,
  type NodeFormState
} from "./nodesAuditHelpers";
import { NodeFormModal, NodesTableSection } from "./NodesSections";

interface NodesPageProps {
  api: WaygateApiClient;
  initialNodes?: NodeDTO[];
  initialEditingNode?: NodeDTO | null;
  initialModalOpen?: boolean;
}

function useNodesData(api: WaygateApiClient, initialNodes?: NodeDTO[]) {
  const { t } = useI18n();
  const [nodes, setNodes] = useState<NodeDTO[]>(initialNodes ?? []);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadNodes = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      setNodes((await api.listNodes()).items);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("nodes.loadError"));
    } finally {
      setLoading(false);
    }
  }, [api, t]);

  useEffect(() => {
    if (initialNodes) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const res = await api.listNodes();
        if (!cancelled) {
          setNodes(res.items);
          setError(null);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : t("nodes.loadError"));
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, initialNodes, t]);

  return { nodes, loading, error, setError, loadNodes };
}

function useNodeModalAndActions(
  api: WaygateApiClient,
  data: ReturnType<typeof useNodesData>,
  initialEditingNode: NodeDTO | null,
  initialModalOpen?: boolean
) {
  const { t } = useI18n();
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [modalOpen, setModalOpen] = useState(initialModalOpen ?? initialEditingNode !== null);
  const [editingOriginalNode, setEditingOriginalNode] = useState<NodeDTO | null>(
    initialEditingNode
  );
  const [nodeForm, setNodeForm] = useState<NodeFormState>(
    initialEditingNode ? nodeToFormState(initialEditingNode) : emptyNodeForm()
  );
  const [keygenBusy, setKeygenBusy] = useState(false);
  const [modalError, setModalError] = useState<string | null>(null);
  const [modalNotice, setModalNotice] = useState<string | null>(null);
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
      setModalNotice,
      t
    });
  }

  async function runNodeAction(
    key: string,
    action: () => Promise<string>,
    fallbackErr: string
  ) {
    setBusyKey(key);
    data.setError(null);
    setNotice(null);
    try {
      setNotice(await action());
      await data.loadNodes();
    } catch (err) {
      data.setError(err instanceof Error ? err.message : fallbackErr);
    } finally {
      setBusyKey(null);
    }
  }

  async function handleSaveNode(event: FormEvent) {
    event.preventDefault();
    data.setError(null);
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
    const parsed = parseRelaySlotPortsInput(nodeForm.relay_slot_ports, t);
    if (parsed.error) {
      setModalError(t("nodes.slotPortsInvalid", { detail: parsed.error }));
      return;
    }
    const previousNode =
      editingOriginalNode ??
      (nodeForm.id !== null ? (data.nodes.find((n) => n.id === nodeForm.id) ?? null) : null);
    const payload = buildNodePayload(nodeForm, parsed.ports, previousNode);
    const session = modalSessionRef.current;
    setBusyKey("save-node");
    try {
      if (nodeForm.id === null) {
        await api.createNode(payload);
        setNotice(t("nodes.createSuccess", { name: payload.name }));
      } else {
        const patchPayload: NodePatchInput = payload;
        await api.updateNode(nodeForm.id, patchPayload);
        setNotice(t("nodes.updateSuccess", { name: payload.name }));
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
        data.setError(msg);
      }
    } finally {
      setBusyKey((prev) => (prev === "save-node" ? null : prev));
    }
  }

  return {
    busyKey,
    notice,
    setNotice,
    modalOpen,
    nodeForm,
    setNodeForm,
    keygenBusy,
    modalError,
    modalNotice,
    getController,
    runNodeAction,
    handleSaveNode
  };
}

export function NodesPage({
  api,
  initialNodes,
  initialEditingNode = null,
  initialModalOpen
}: NodesPageProps) {
  const { t } = useI18n();
  const data = useNodesData(api, initialNodes);
  const actions = useNodeModalAndActions(api, data, initialEditingNode, initialModalOpen);
  const [pendingDeleteNode, setPendingDeleteNode] = useState<NodeDTO | null>(null);

  return (
    <>
      <StatusBanners
        error={data.error}
        notice={actions.notice}
        onDismissError={() => data.setError(null)}
        onDismissNotice={() => actions.setNotice(null)}
      />

      <NodesTableSection
        nodes={data.nodes}
        loading={data.loading}
        busyKey={actions.busyKey}
        onRefresh={() => void data.loadNodes()}
        onCreateNode={() => actions.getController().openCreateNode()}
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
        nodes={data.nodes}
        keygenBusy={actions.keygenBusy}
        saving={actions.busyKey === "save-node"}
        modalError={actions.modalError}
        modalNotice={actions.modalNotice}
        setNodeForm={actions.setNodeForm}
        onGenerateKeys={() => void actions.getController().handleGenerateRealityKeys()}
        onClose={() => actions.getController().closeNodeModal()}
        onSubmit={(event) => void actions.handleSaveNode(event)}
      />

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
