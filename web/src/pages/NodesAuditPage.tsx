import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError, type WaygateApiClient } from "../api/client";
import type { AuditLogDTO, NodeDTO, NodePatchInput } from "../api/types";
import { StatusBanners } from "../components/StatusBanners";
import { shortHash } from "../utils/format";
import {
  buildNodePayload,
  createNodeModalController,
  downloadAndSaveBackup,
  emptyNodeForm,
  nodeToFormState,
  parseRelaySlotPortsInput,
  sendTelegramTestNotification,
  type NodeFormState
} from "./nodesAuditHelpers";
import { AuditLogSection, NodeFormModal, NodesTableSection } from "./NodesAuditSections";

interface NodesAuditPageProps {
  api: WaygateApiClient;
  initialNodes?: NodeDTO[];
  initialAudit?: AuditLogDTO[];
  initialEditingNode?: NodeDTO | null;
  initialModalOpen?: boolean;
}

function useNodesAuditData(
  api: WaygateApiClient,
  initialNodes?: NodeDTO[],
  initialAudit?: AuditLogDTO[]
) {
  const [nodes, setNodes] = useState<NodeDTO[]>(initialNodes ?? []);
  const [audit, setAudit] = useState<AuditLogDTO[]>(initialAudit ?? []);
  const [actorFilter, setActorFilter] = useState("");
  const [actionFilter, setActionFilter] = useState("");
  const [targetKindFilter, setTargetKindFilter] = useState("");
  const [targetIdFilter, setTargetIdFilter] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const fetchSnapshot = useCallback(async () => {
    return Promise.all([
      api.listNodes(),
      api.listAudit({
        actor: actorFilter.trim() || undefined,
        action: actionFilter.trim() || undefined,
        target_kind: targetKindFilter.trim() || undefined,
        target_id: targetIdFilter.trim() || undefined,
        limit: 100
      })
    ]);
  }, [actionFilter, actorFilter, api, targetIdFilter, targetKindFilter]);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [nodesRes, auditRes] = await fetchSnapshot();
      setNodes(nodesRes.items);
      setAudit(auditRes.items);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось загрузить узлы и аудит");
    } finally {
      setLoading(false);
    }
  }, [fetchSnapshot]);

  useEffect(() => {
    if (initialNodes || initialAudit) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const [nodesRes, auditRes] = await fetchSnapshot();
        if (!cancelled) {
          setError(null);
          setNodes(nodesRes.items);
          setAudit(auditRes.items);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : "Не удалось загрузить узлы и аудит");
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [fetchSnapshot, initialAudit, initialNodes]);

  return {
    nodes,
    audit,
    actorFilter,
    setActorFilter,
    actionFilter,
    setActionFilter,
    targetKindFilter,
    setTargetKindFilter,
    targetIdFilter,
    setTargetIdFilter,
    loading,
    error,
    setError,
    loadAll
  };
}

function useNodeModalState(
  api: WaygateApiClient,
  nodes: NodeDTO[],
  loadAll: () => Promise<void>,
  setError: (msg: string | null) => void,
  setNotice: (msg: string | null) => void,
  setBusyKey: React.Dispatch<React.SetStateAction<string | null>>,
  initialEditingNode: NodeDTO | null,
  initialModalOpen?: boolean
) {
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
      setModalNotice
    });
  }

  async function handleSaveNode(event: FormEvent) {
    event.preventDefault();
    setError(null);
    setModalError(null);
    const parsed = parseRelaySlotPortsInput(nodeForm.relay_slot_ports);
    if (parsed.error) {
      setModalError(parsed.error);
      return;
    }

    const previousNode =
      editingOriginalNode ??
      (nodeForm.id !== null ? (nodes.find((n) => n.id === nodeForm.id) ?? null) : null);
    const payload = buildNodePayload(nodeForm, parsed.ports, previousNode);
    const session = modalSessionRef.current;
    setBusyKey("save-node");
    try {
      if (nodeForm.id === null) {
        await api.createNode(payload);
        setNotice(`Узел «${payload.name}» создан.`);
      } else {
        const patchPayload: NodePatchInput = payload;
        await api.updateNode(nodeForm.id, patchPayload);
        setNotice(`Узел «${payload.name}» обновлён.`);
      }
      if (modalSessionRef.current === session) {
        getController().closeNodeModal();
      }
      await loadAll();
    } catch (err) {
      const msg = err instanceof Error ? err.message : "Не удалось сохранить узел";
      if (modalSessionRef.current === session) {
        setModalError(msg);
      } else {
        setError(msg);
      }
    } finally {
      setBusyKey((prev) => (prev === "save-node" ? null : prev));
    }
  }

  return {
    modalOpen,
    nodeForm,
    setNodeForm,
    keygenBusy,
    modalError,
    modalNotice,
    getController,
    handleSaveNode
  };
}

export function NodesAuditPage({
  api,
  initialNodes,
  initialAudit,
  initialEditingNode = null,
  initialModalOpen
}: NodesAuditPageProps) {
  const data = useNodesAuditData(api, initialNodes, initialAudit);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const modal = useNodeModalState(
    api,
    data.nodes,
    data.loadAll,
    data.setError,
    setNotice,
    setBusyKey,
    initialEditingNode,
    initialModalOpen
  );

  async function runNodeBusyAction(
    key: string,
    action: () => Promise<string>,
    fallbackErr: string,
    reload = true
  ) {
    setBusyKey(key);
    data.setError(null);
    setNotice(null);
    try {
      setNotice(await action());
      if (reload) {
        await data.loadAll();
      }
    } catch (err) {
      if (
        key === "notify-test" &&
        err instanceof ApiError &&
        err.status === 503 &&
        err.message === "HTTP 503"
      ) {
        data.setError("Telegram-уведомления отключены.");
      } else {
        data.setError(err instanceof Error ? err.message : fallbackErr);
      }
    } finally {
      setBusyKey(null);
    }
  }

  return (
    <>
      <StatusBanners
        error={data.error}
        notice={notice}
        onDismissError={() => data.setError(null)}
        onDismissNotice={() => setNotice(null)}
      />

      <NodesTableSection
        nodes={data.nodes}
        loading={data.loading}
        busyKey={busyKey}
        onTestTelegram={() =>
          void runNodeBusyAction(
            "notify-test",
            () => sendTelegramTestNotification(api),
            "Не удалось отправить тестовое уведомление",
            false
          )
        }
        onDownloadBackup={() =>
          void runNodeBusyAction(
            "system-backup",
            async () => `Бэкап БД сохранён (${await downloadAndSaveBackup(api)}).`,
            "Не удалось скачать бэкап БД",
            false
          )
        }
        onRefresh={() => void data.loadAll()}
        onCreateNode={() => modal.getController().openCreateNode()}
        onSync={(node) =>
          void runNodeBusyAction(
            `sync-${node.id}`,
            async () => {
              const res = await api.syncNode(node.id);
              return `Узел «${node.name}» синхронизирован${res.config_hash ? ` (hash ${shortHash(res.config_hash)})` : ""}.`;
            },
            "Ошибка синхронизации узла"
          )
        }
        onRestart={(node) =>
          void runNodeBusyAction(
            `restart-${node.id}`,
            async () => {
              const res = await api.restartNode(node.id);
              return `Xray на «${node.name}» перезапущен${res.xray_version ? ` (${res.xray_version})` : ""}.`;
            },
            "Ошибка перезапуска Xray"
          )
        }
        onEdit={(node) => modal.getController().openEditNode(node)}
        onDelete={(node) =>
          void runNodeBusyAction(
            `del-${node.id}`,
            async () => {
              await api.deleteNode(node.id);
              return `Узел «${node.name}» удалён.`;
            },
            "Не удалось удалить узел"
          )
        }
      />

      <AuditLogSection
        audit={data.audit}
        actorFilter={data.actorFilter}
        actionFilter={data.actionFilter}
        targetKindFilter={data.targetKindFilter}
        targetIdFilter={data.targetIdFilter}
        onActorFilterChange={data.setActorFilter}
        onActionFilterChange={data.setActionFilter}
        onTargetKindFilterChange={data.setTargetKindFilter}
        onTargetIdFilterChange={data.setTargetIdFilter}
        onApplyFilters={() => void data.loadAll()}
      />

      <NodeFormModal
        open={modal.modalOpen}
        nodeForm={modal.nodeForm}
        nodes={data.nodes}
        keygenBusy={modal.keygenBusy}
        saving={busyKey === "save-node"}
        modalError={modal.modalError}
        modalNotice={modal.modalNotice}
        setNodeForm={modal.setNodeForm}
        onGenerateKeys={() => void modal.getController().handleGenerateRealityKeys()}
        onClose={() => modal.getController().closeNodeModal()}
        onSubmit={(event) => void modal.handleSaveNode(event)}
      />
    </>
  );
}
