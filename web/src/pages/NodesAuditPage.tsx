import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError, type WaygateApiClient } from "../api/client";
import type {
  AuditLogDTO,
  ClientTransport,
  NodeCreateInput,
  NodeDTO,
  NodePatchInput,
  NodeRole,
  RealityKeypairDTO,
  RealityMode
} from "../api/types";
import {
  DownloadIcon,
  KeyIcon,
  PlusIcon,
  RefreshIcon,
  SendIcon
} from "../components/Icons";
import { Modal } from "../components/Modal";
import { formatDateTime, shortHash } from "../utils/format";

interface NodesAuditPageProps {
  api: WaygateApiClient;
  initialNodes?: NodeDTO[];
  initialAudit?: AuditLogDTO[];
  initialEditingNode?: NodeDTO | null;
  initialModalOpen?: boolean;
}

export interface NodeFormState {
  id: number | null;
  name: string;
  role: NodeRole;
  agent_addr: string;
  public_ipv4: string;
  public_ipv6: string;
  reality_mode: RealityMode;
  reality_sni: string;
  reality_dest: string;
  cover_tls_port: string;
  exit_sni_mux: boolean;
  direct_port: string;
  transit_port: string;
  relay_slot_ports: string;
  reality_private_key: string;
  reality_public_key: string;
  reality_short_id: string;
  host_label_base: string;
  client_transport: ClientTransport;
  target_exit_node_id: string;
  enabled: boolean;
}

export function emptyNodeForm(): NodeFormState {
  return {
    id: null,
    name: "",
    role: "relay",
    agent_addr: "10.250.0.2:9223",
    public_ipv4: "",
    public_ipv6: "",
    reality_mode: "self_steal",
    reality_sni: "",
    reality_dest: "",
    cover_tls_port: "9443",
    exit_sni_mux: true,
    direct_port: "8443",
    transit_port: "8444",
    relay_slot_ports: "{}",
    reality_private_key: "",
    reality_public_key: "",
    reality_short_id: "",
    host_label_base: "",
    client_transport: "xhttp",
    target_exit_node_id: "",
    enabled: true
  };
}

export function nodeToFormState(node: NodeDTO): NodeFormState {
  return {
    id: node.id,
    name: node.name,
    role: node.role,
    agent_addr: node.agent_addr,
    public_ipv4: node.public_ipv4,
    public_ipv6: node.public_ipv6,
    reality_mode: node.reality_mode,
    reality_sni: node.reality_sni,
    reality_dest: node.reality_dest,
    cover_tls_port: String(node.cover_tls_port),
    exit_sni_mux: node.exit_sni_mux,
    direct_port: String(node.direct_port),
    transit_port: String(node.transit_port),
    relay_slot_ports: JSON.stringify(node.relay_slot_ports ?? {}),
    reality_private_key: "",
    reality_public_key: node.reality_public_key,
    reality_short_id: node.reality_short_id,
    host_label_base: node.host_label_base,
    client_transport: node.client_transport ?? "xhttp",
    target_exit_node_id:
      node.role === "relay" && node.target_exit_node_id != null
        ? String(node.target_exit_node_id)
        : "",
    enabled: node.enabled
  };
}

export function applyRealityKeypairToForm(
  form: NodeFormState,
  pair: RealityKeypairDTO
): NodeFormState {
  return {
    ...form,
    reality_private_key: pair.private_key,
    reality_public_key: pair.public_key,
    reality_short_id: pair.short_id
  };
}

export async function generateAndApplyRealityKeypair(
  api: WaygateApiClient,
  form: NodeFormState
): Promise<NodeFormState> {
  const pair = await api.generateRealityKeypair();
  return applyRealityKeypairToForm(form, pair);
}

export function triggerBlobDownload(blob: Blob, filename: string): void {
  if (
    typeof document === "undefined" ||
    typeof URL === "undefined" ||
    typeof URL.createObjectURL !== "function"
  ) {
    return;
  }
  const objectUrl = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = objectUrl;
  link.download = filename;
  link.rel = "noopener";
  link.style.display = "none";
  let appended = false;
  try {
    document.body.appendChild(link);
    appended = true;
    link.click();
  } finally {
    if (appended && link.parentNode) {
      link.parentNode.removeChild(link);
    }
    if (typeof URL.revokeObjectURL === "function") {
      URL.revokeObjectURL(objectUrl);
    }
  }
}

export async function downloadAndSaveBackup(
  api: WaygateApiClient,
  downloader: (blob: Blob, filename: string) => void = triggerBlobDownload
): Promise<string> {
  const { blob, filename } = await api.downloadSystemBackup();
  downloader(blob, filename);
  return filename;
}

export async function sendTelegramTestNotification(
  api: WaygateApiClient
): Promise<string> {
  const res = await api.sendTestNotification();
  return `Тестовое уведомление отправлено (чатов: ${res.sent_to})`;
}

export function buildNodePayload(
  nodeForm: NodeFormState,
  parsedRelayPorts?: Record<string, number>,
  previousNode?: Pick<NodeDTO, "role" | "target_exit_node_id"> | null
): NodeCreateInput {
  const isPatch = nodeForm.id !== null;
  const optStr = (val: string): string | undefined => {
    const trimmed = val.trim();
    return isPatch ? trimmed : trimmed || undefined;
  };

  const payload: NodeCreateInput = {
    name: nodeForm.name.trim(),
    role: nodeForm.role,
    agent_addr: nodeForm.agent_addr.trim(),
    public_ipv4: optStr(nodeForm.public_ipv4),
    public_ipv6: optStr(nodeForm.public_ipv6),
    reality_mode: nodeForm.reality_mode,
    reality_sni: nodeForm.reality_sni.trim(),
    reality_dest:
      nodeForm.reality_mode === "external"
        ? optStr(nodeForm.reality_dest)
        : isPatch
          ? ""
          : undefined,
    cover_tls_port: Number(nodeForm.cover_tls_port) || undefined,
    exit_sni_mux: nodeForm.exit_sni_mux,
    direct_port: Number(nodeForm.direct_port) || undefined,
    transit_port: Number(nodeForm.transit_port) || undefined,
    relay_slot_ports: parsedRelayPorts,
    reality_public_key: optStr(nodeForm.reality_public_key),
    reality_short_id: optStr(nodeForm.reality_short_id),
    host_label_base: optStr(nodeForm.host_label_base),
    client_transport: nodeForm.client_transport,
    enabled: nodeForm.enabled
  };
  if (nodeForm.role === "relay") {
    const trimmedExitId = nodeForm.target_exit_node_id.trim();
    const parsedExitId = trimmedExitId ? Number(trimmedExitId) : Number.NaN;
    payload.target_exit_node_id =
      Number.isInteger(parsedExitId) && parsedExitId > 0 ? parsedExitId : null;
  } else if (
    isPatch &&
    (previousNode?.role === "relay" ||
      (previousNode?.target_exit_node_id ?? null) !== null)
  ) {
    payload.target_exit_node_id = null;
  }
  if (nodeForm.reality_private_key.trim()) {
    payload.reality_private_key = nodeForm.reality_private_key.trim();
  }
  return payload;
}

export interface NodeModalControllerBindings {
  sessionRef: { current: number };
  setModalOpen: (open: boolean) => void;
  setEditingOriginalNode: (node: NodeDTO | null) => void;
  setNodeForm: (
    updater: NodeFormState | ((prev: NodeFormState) => NodeFormState)
  ) => void;
  setKeygenBusy: (busy: boolean) => void;
  setModalError: (msg: string | null) => void;
  setModalNotice: (msg: string | null) => void;
}

export function createNodeModalController(
  api: WaygateApiClient,
  bindings: NodeModalControllerBindings
) {
  return {
    openCreateNode() {
      bindings.sessionRef.current += 1;
      bindings.setKeygenBusy(false);
      bindings.setEditingOriginalNode(null);
      bindings.setNodeForm(emptyNodeForm());
      bindings.setModalError(null);
      bindings.setModalNotice(null);
      bindings.setModalOpen(true);
    },
    openEditNode(node: NodeDTO) {
      bindings.sessionRef.current += 1;
      bindings.setKeygenBusy(false);
      bindings.setEditingOriginalNode(node);
      bindings.setNodeForm(nodeToFormState(node));
      bindings.setModalError(null);
      bindings.setModalNotice(null);
      bindings.setModalOpen(true);
    },
    closeNodeModal() {
      bindings.sessionRef.current += 1;
      bindings.setModalOpen(false);
      bindings.setKeygenBusy(false);
      bindings.setEditingOriginalNode(null);
      bindings.setNodeForm(emptyNodeForm());
      bindings.setModalError(null);
      bindings.setModalNotice(null);
    },
    async handleGenerateRealityKeys() {
      const session = bindings.sessionRef.current;
      bindings.setKeygenBusy(true);
      bindings.setModalError(null);
      bindings.setModalNotice(null);
      try {
        const pair = await api.generateRealityKeypair();
        if (bindings.sessionRef.current !== session) {
          return;
        }
        bindings.setNodeForm((prev) => applyRealityKeypairToForm(prev, pair));
        bindings.setModalNotice(
          "Ключи REALITY сгенерированы. Нажмите «Сохранить», чтобы применить."
        );
      } catch (err) {
        if (bindings.sessionRef.current !== session) {
          return;
        }
        bindings.setModalError(
          err instanceof Error
            ? err.message
            : "Не удалось сгенерировать ключи REALITY"
        );
      } finally {
        if (bindings.sessionRef.current === session) {
          bindings.setKeygenBusy(false);
        }
      }
    }
  };
}

export function NodesAuditPage({
  api,
  initialNodes,
  initialAudit,
  initialEditingNode = null,
  initialModalOpen
}: NodesAuditPageProps) {
  const [nodes, setNodes] = useState<NodeDTO[]>(initialNodes ?? []);
  const [audit, setAudit] = useState<AuditLogDTO[]>(initialAudit ?? []);
  const [actorFilter, setActorFilter] = useState("");
  const [actionFilter, setActionFilter] = useState("");
  const [targetKindFilter, setTargetKindFilter] = useState("");
  const [targetIdFilter, setTargetIdFilter] = useState("");
  const [loading, setLoading] = useState(false);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [modalOpen, setModalOpen] = useState(
    initialModalOpen ?? initialEditingNode !== null
  );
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

  const modalController = createNodeModalController(api, {
    sessionRef: modalSessionRef,
    setModalOpen,
    setEditingOriginalNode,
    setNodeForm,
    setKeygenBusy,
    setModalError,
    setModalNotice
  });

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [nodesRes, auditRes] = await Promise.all([
        api.listNodes(),
        api.listAudit({
          actor: actorFilter.trim() || undefined,
          action: actionFilter.trim() || undefined,
          target_kind: targetKindFilter.trim() || undefined,
          target_id: targetIdFilter.trim() || undefined,
          limit: 100
        })
      ]);
      setNodes(nodesRes.items);
      setAudit(auditRes.items);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось загрузить узлы и аудит");
    } finally {
      setLoading(false);
    }
  }, [actionFilter, actorFilter, api, targetIdFilter, targetKindFilter]);

  useEffect(() => {
    if (!initialNodes && !initialAudit) {
      void loadAll();
    }
  }, [initialAudit, initialNodes, loadAll]);

  function openCreateNode() {
    modalController.openCreateNode();
  }

  function openEditNode(node: NodeDTO) {
    modalController.openEditNode(node);
  }

  function closeNodeModal() {
    modalController.closeNodeModal();
  }

  async function handleGenerateRealityKeys() {
    await modalController.handleGenerateRealityKeys();
  }

  async function handleTestTelegram() {
    setBusyKey("notify-test");
    setError(null);
    setNotice(null);
    try {
      const msg = await sendTelegramTestNotification(api);
      setNotice(msg);
    } catch (err) {
      if (err instanceof ApiError && err.status === 503 && err.message === "HTTP 503") {
        setError("Telegram-уведомления отключены.");
      } else {
        setError(
          err instanceof Error
            ? err.message
            : "Не удалось отправить тестовое уведомление"
        );
      }
    } finally {
      setBusyKey(null);
    }
  }

  async function handleDownloadBackup() {
    setBusyKey("system-backup");
    setError(null);
    setNotice(null);
    try {
      const filename = await downloadAndSaveBackup(api);
      setNotice(`Бэкап БД сохранён (${filename}).`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось скачать бэкап БД");
    } finally {
      setBusyKey(null);
    }
  }

  async function handleSaveNode(event: FormEvent) {
    event.preventDefault();
    setError(null);
    setModalError(null);

    let parsedRelayPorts: Record<string, number> | undefined;
    if (nodeForm.relay_slot_ports.trim()) {
      try {
        const raw = JSON.parse(nodeForm.relay_slot_ports) as Record<string, unknown>;
        parsedRelayPorts = {};
        for (const [k, v] of Object.entries(raw)) {
          const num = Number(v);
          if (!Number.isInteger(num) || num <= 0 || num > 65535) {
            throw new Error(`Некорректный порт для слота ${k}`);
          }
          parsedRelayPorts[k] = num;
        }
      } catch (err) {
        const msg =
          err instanceof Error
            ? `Ошибка в relay_slot_ports JSON: ${err.message}`
            : "Некорректный JSON в relay_slot_ports";
        setModalError(msg);
        return;
      }
    }

    const previousNode =
      editingOriginalNode ??
      (nodeForm.id !== null ? nodes.find((n) => n.id === nodeForm.id) ?? null : null);
    const payload = buildNodePayload(nodeForm, parsedRelayPorts, previousNode);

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
        closeNodeModal();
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

  async function handleSync(node: NodeDTO) {
    setBusyKey(`sync-${node.id}`);
    setError(null);
    try {
      const res = await api.syncNode(node.id);
      setNotice(
        `Узел «${node.name}» синхронизирован${
          res.config_hash ? ` (hash ${shortHash(res.config_hash)})` : ""
        }.`
      );
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ошибка синхронизации узла");
    } finally {
      setBusyKey(null);
    }
  }

  async function handleRestart(node: NodeDTO) {
    setBusyKey(`restart-${node.id}`);
    setError(null);
    try {
      const res = await api.restartNode(node.id);
      setNotice(
        `Xray на «${node.name}» перезапущен${
          res.xray_version ? ` (${res.xray_version})` : ""
        }.`
      );
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ошибка перезапуска Xray");
    } finally {
      setBusyKey(null);
    }
  }

  async function handleDelete(node: NodeDTO) {
    setBusyKey(`del-${node.id}`);
    setError(null);
    try {
      await api.deleteNode(node.id);
      setNotice(`Узел «${node.name}» удалён.`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось удалить узел");
    } finally {
      setBusyKey(null);
    }
  }

  const exitNodes = nodes.filter((n) => n.role === "exit");
  const exitNameById = new Map(exitNodes.map((n) => [n.id, n.name]));
  const selectableExitNodes = exitNodes.filter((n) => n.id !== nodeForm.id);
  const hasUnknownSelectedExit =
    nodeForm.role === "relay" &&
    nodeForm.target_exit_node_id !== "" &&
    !selectableExitNodes.some((n) => String(n.id) === nodeForm.target_exit_node_id);

  return (
    <>
      {error ? (
        <div className="wg-banner wg-banner-error" role="alert">
          <span>{error}</span>
          <button type="button" className="wg-btn wg-btn-sm" onClick={() => setError(null)}>
            Скрыть
          </button>
        </div>
      ) : null}

      {notice ? (
        <div className="wg-banner wg-banner-ok" role="status">
          <span>{notice}</span>
          <button type="button" className="wg-btn wg-btn-sm" onClick={() => setNotice(null)}>
            OK
          </button>
        </div>
      ) : null}

      {/* Nodes Management */}
      <section className="wg-card" aria-label="Узлы кластера">
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">Узлы (`relay` / `exit`)</h2>
            <p className="wg-card-subtitle">
              mTLS-агенты, REALITY SNI режимы, синхронизация конфигов и управление Xray
            </p>
          </div>
          <div className="wg-btn-group">
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={busyKey === "notify-test"}
              onClick={() => void handleTestTelegram()}
            >
              <SendIcon size={14} />
              {busyKey === "notify-test" ? "Отправка…" : "Тест Telegram"}
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={busyKey === "system-backup"}
              onClick={() => void handleDownloadBackup()}
            >
              <DownloadIcon size={14} />
              {busyKey === "system-backup" ? "Подготовка…" : "Скачать бэкап БД"}
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={loading}
              onClick={() => void loadAll()}
            >
              <RefreshIcon size={14} />
              Обновить
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-primary wg-btn-sm"
              onClick={openCreateNode}
            >
              <PlusIcon size={14} />
              Добавить узел
            </button>
          </div>
        </div>

        {nodes.length === 0 ? (
          <div className="wg-empty">Узлы не зарегистрированы.</div>
        ) : (
          <div className="wg-table-wrap">
            <table className="wg-table">
              <thead>
                <tr>
                  <th>Узел / Роль</th>
                  <th>Агент и IP</th>
                  <th>REALITY / SNI</th>
                  <th>Xray / Config</th>
                  <th>Последний контакт</th>
                  <th>Действия</th>
                </tr>
              </thead>
              <tbody>
                {nodes.map((node) => {
                  const clientTransport = node.client_transport ?? "xhttp";
                  const targetExitLabel =
                    node.role === "relay" && node.target_exit_node_id != null
                      ? (exitNameById.get(node.target_exit_node_id) ??
                        `#${node.target_exit_node_id}`)
                      : null;
                  return (
                    <tr key={node.id}>
                      <td>
                        <div className="wg-kv">
                          <strong>{node.name}</strong>
                          <span className="wg-badge wg-badge-info">{node.role}</span>
                          <span
                            className={`wg-badge ${
                              node.enabled ? "wg-badge-ok" : "wg-badge-warn"
                            }`}
                          >
                            {node.enabled ? "Вкл" : "Выкл"}
                          </span>
                        </div>
                        {node.host_label_base ? (
                          <div className="wg-small wg-muted">
                            label: {node.host_label_base}
                          </div>
                        ) : null}
                        {targetExitLabel ? (
                          <div className="wg-small wg-muted">
                            exit: {targetExitLabel}
                          </div>
                        ) : null}
                      </td>
                      <td className="wg-small wg-mono">
                        <div>mTLS: {node.agent_addr}</div>
                        {node.public_ipv4 ? <div>v4: {node.public_ipv4}</div> : null}
                        {node.public_ipv6 ? <div>v6: {node.public_ipv6}</div> : null}
                      </td>
                      <td className="wg-small">
                        <div className="wg-kv">
                          <span className="wg-badge">{node.reality_mode}</span>
                          <span
                            className={`wg-badge ${
                              clientTransport === "vision" ? "wg-badge-info" : ""
                            }`}
                          >
                            {clientTransport}
                          </span>
                        </div>
                        <div className="wg-mono" style={{ marginTop: 3 }}>
                          SNI: {node.reality_sni || "—"}
                        </div>
                        {node.reality_mode === "external" && node.reality_dest ? (
                          <div className="wg-mono wg-muted">dest: {node.reality_dest}</div>
                        ) : null}
                      </td>
                      <td className="wg-small wg-mono">
                        <div>v: {node.last_xray_version || "—"}</div>
                        <div className="wg-muted">
                          hash: {shortHash(node.last_config_hash)}
                        </div>
                      </td>
                      <td className="wg-small">
                        <div>{formatDateTime(node.last_seen_at)}</div>
                        {node.last_error ? (
                          <div style={{ color: "var(--danger)" }}>{node.last_error}</div>
                        ) : null}
                      </td>
                      <td>
                        <div className="wg-btn-group">
                          <button
                            type="button"
                            className="wg-btn wg-btn-info wg-btn-sm"
                            disabled={busyKey === `sync-${node.id}`}
                            onClick={() => void handleSync(node)}
                          >
                            Синхронизировать
                          </button>
                          <button
                            type="button"
                            className="wg-btn wg-btn-sm"
                            disabled={busyKey === `restart-${node.id}`}
                            onClick={() => void handleRestart(node)}
                          >
                            Перезапустить Xray
                          </button>
                          <button
                            type="button"
                            className="wg-btn wg-btn-sm"
                            onClick={() => openEditNode(node)}
                          >
                            Изм.
                          </button>
                          <button
                            type="button"
                            className="wg-btn wg-btn-danger wg-btn-sm"
                            disabled={busyKey === `del-${node.id}`}
                            onClick={() => void handleDelete(node)}
                          >
                            Удалить
                          </button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {/* Audit Log */}
      <section className="wg-card" aria-label="Журнал аудита">
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">Журнал аудита</h2>
            <p className="wg-card-subtitle">
              Все мутирующие операции записываются без секретных значений
            </p>
          </div>
          <form
            className="wg-filters"
            onSubmit={(e) => {
              e.preventDefault();
              void loadAll();
            }}
          >
            <input
              aria-label="Фильтр по оператору"
              className="wg-input"
              placeholder="actor"
              value={actorFilter}
              onChange={(e) => setActorFilter(e.target.value)}
            />
            <input
              aria-label="Фильтр по действию"
              className="wg-input"
              placeholder="action"
              value={actionFilter}
              onChange={(e) => setActionFilter(e.target.value)}
            />
            <input
              aria-label="Фильтр по типу цели"
              className="wg-input"
              placeholder="target_kind"
              value={targetKindFilter}
              onChange={(e) => setTargetKindFilter(e.target.value)}
            />
            <input
              aria-label="Фильтр по ID цели"
              className="wg-input"
              placeholder="target_id"
              value={targetIdFilter}
              onChange={(e) => setTargetIdFilter(e.target.value)}
            />
            <button type="submit" className="wg-btn wg-btn-sm">
              Применить
            </button>
          </form>
        </div>

        {audit.length === 0 ? (
          <div className="wg-empty">Записи аудита отсутствуют.</div>
        ) : (
          <div className="wg-table-wrap">
            <table className="wg-table">
              <thead>
                <tr>
                  <th>Время</th>
                  <th>Актор</th>
                  <th>Действие</th>
                  <th>Объект</th>
                  <th>Метаданные</th>
                </tr>
              </thead>
              <tbody>
                {audit.map((entry) => (
                  <tr key={entry.id}>
                    <td className="wg-small wg-muted">{formatDateTime(entry.created_at)}</td>
                    <td className="wg-mono">{entry.actor}</td>
                    <td>
                      <span className="wg-badge">{entry.action}</span>
                    </td>
                    <td className="wg-mono wg-small">
                      {entry.target_kind}:{entry.target_id}
                    </td>
                    <td className="wg-mono wg-small">
                      {entry.meta ? JSON.stringify(entry.meta) : "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <Modal
        open={modalOpen}
        title={nodeForm.id === null ? "Добавить узел" : `Редактировать узел: ${nodeForm.name}`}
        onClose={closeNodeModal}
      >
        <form className="wg-form" onSubmit={handleSaveNode}>
          {modalError ? (
            <div className="wg-banner wg-banner-error" role="alert">
              <span>{modalError}</span>
            </div>
          ) : null}

          {modalNotice ? (
            <div className="wg-banner wg-banner-ok" role="status">
              <span>{modalNotice}</span>
            </div>
          ) : null}

          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-node-name">Имя узла</label>
              <input
                id="wg-node-name"
                className="wg-input"
                required
                value={nodeForm.name}
                onChange={(e) => setNodeForm({ ...nodeForm, name: e.target.value })}
                placeholder="relay-1"
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-node-role">Роль</label>
              <select
                id="wg-node-role"
                className="wg-select"
                value={nodeForm.role}
                onChange={(e) => {
                  const nextRole = e.target.value as NodeRole;
                  setNodeForm((prev) => ({
                    ...prev,
                    role: nextRole,
                    target_exit_node_id:
                      nextRole === "exit" ? "" : prev.target_exit_node_id
                  }));
                }}
              >
                <option value="relay">relay</option>
                <option value="exit">exit</option>
              </select>
            </div>
          </div>

          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-node-transport">Транспорт клиентов</label>
              <select
                id="wg-node-transport"
                className="wg-select"
                value={nodeForm.client_transport}
                onChange={(e) =>
                  setNodeForm({
                    ...nodeForm,
                    client_transport: e.target.value as ClientTransport
                  })
                }
              >
                <option value="xhttp">XHTTP (по умолчанию)</option>
                <option value="vision">Vision TCP / sing-box 1.12+</option>
              </select>
            </div>
            {nodeForm.role === "relay" ? (
              <div className="wg-field">
                <label htmlFor="wg-node-target-exit">Целевой Exit-узел</label>
                <select
                  id="wg-node-target-exit"
                  className="wg-select"
                  value={nodeForm.target_exit_node_id}
                  onChange={(e) =>
                    setNodeForm({
                      ...nodeForm,
                      target_exit_node_id: e.target.value
                    })
                  }
                >
                  <option value="">Авто (основной Exit)</option>
                  {selectableExitNodes.map((exitNode) => (
                    <option key={exitNode.id} value={String(exitNode.id)}>
                      {exitNode.name}
                      {exitNode.enabled ? "" : " (выкл)"}
                    </option>
                  ))}
                  {hasUnknownSelectedExit ? (
                    <option value={nodeForm.target_exit_node_id}>
                      Exit #{nodeForm.target_exit_node_id}
                    </option>
                  ) : null}
                </select>
              </div>
            ) : null}
          </div>

          <div className="wg-field">
            <label htmlFor="wg-node-agent">Адрес агента (wg0 / loopback mTLS)</label>
            <input
              id="wg-node-agent"
              className="wg-input wg-mono"
              required
              value={nodeForm.agent_addr}
              onChange={(e) => setNodeForm({ ...nodeForm, agent_addr: e.target.value })}
              placeholder="10.250.0.2:9223"
            />
          </div>

          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-node-ipv4">Public IPv4</label>
              <input
                id="wg-node-ipv4"
                className="wg-input wg-mono"
                value={nodeForm.public_ipv4}
                onChange={(e) => setNodeForm({ ...nodeForm, public_ipv4: e.target.value })}
                placeholder="198.51.100.10"
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-node-ipv6">Public IPv6</label>
              <input
                id="wg-node-ipv6"
                className="wg-input wg-mono"
                value={nodeForm.public_ipv6}
                onChange={(e) => setNodeForm({ ...nodeForm, public_ipv6: e.target.value })}
                placeholder="2001:db8::10"
              />
            </div>
          </div>

          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-node-rmode">REALITY SNI режим</label>
              <select
                id="wg-node-rmode"
                className="wg-select"
                value={nodeForm.reality_mode}
                onChange={(e) =>
                  setNodeForm({
                    ...nodeForm,
                    reality_mode: e.target.value as RealityMode
                  })
                }
              >
                <option value="self_steal">self_steal</option>
                <option value="external">external</option>
              </select>
            </div>
            <div className="wg-field">
              <label htmlFor="wg-node-sni">REALITY SNI</label>
              <input
                id="wg-node-sni"
                className="wg-input wg-mono"
                required
                value={nodeForm.reality_sni}
                onChange={(e) => setNodeForm({ ...nodeForm, reality_sni: e.target.value })}
                placeholder="relay.example.com"
              />
            </div>
          </div>

          <div className="wg-form-row">
            {nodeForm.reality_mode === "external" ? (
              <div className="wg-field">
                <label htmlFor="wg-node-dest">REALITY External Dest (host:port)</label>
                <input
                  id="wg-node-dest"
                  className="wg-input wg-mono"
                  value={nodeForm.reality_dest}
                  onChange={(e) => setNodeForm({ ...nodeForm, reality_dest: e.target.value })}
                  placeholder="example.com:443"
                />
              </div>
            ) : (
              <div className="wg-field">
                <label htmlFor="wg-node-cover">Cover TLS Port</label>
                <input
                  id="wg-node-cover"
                  className="wg-input"
                  type="number"
                  value={nodeForm.cover_tls_port}
                  onChange={(e) =>
                    setNodeForm({ ...nodeForm, cover_tls_port: e.target.value })
                  }
                />
              </div>
            )}
            <div className="wg-field">
              <label htmlFor="wg-node-label">Базовое имя в подписке</label>
              <input
                id="wg-node-label"
                className="wg-input"
                value={nodeForm.host_label_base}
                onChange={(e) =>
                  setNodeForm({ ...nodeForm, host_label_base: e.target.value })
                }
                placeholder="Relay или Exit"
              />
            </div>
          </div>

          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-node-direct">Direct Port</label>
              <input
                id="wg-node-direct"
                className="wg-input"
                type="number"
                value={nodeForm.direct_port}
                onChange={(e) => setNodeForm({ ...nodeForm, direct_port: e.target.value })}
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-node-transit">Transit Port</label>
              <input
                id="wg-node-transit"
                className="wg-input"
                type="number"
                value={nodeForm.transit_port}
                onChange={(e) => setNodeForm({ ...nodeForm, transit_port: e.target.value })}
              />
            </div>
          </div>

          <div className="wg-card-header" style={{ marginBottom: 0 }}>
            <span className="wg-small wg-muted">
              Ключи REALITY (X25519 + Short ID)
            </span>
            <button
              type="button"
              className="wg-btn wg-btn-info wg-btn-sm"
              disabled={keygenBusy || busyKey === "save-node"}
              onClick={() => void handleGenerateRealityKeys()}
            >
              <KeyIcon size={14} />
              {keygenBusy ? "Генерация…" : "Сгенерировать ключи"}
            </button>
          </div>

          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-node-pubkey">REALITY Public Key</label>
              <input
                id="wg-node-pubkey"
                className="wg-input wg-mono"
                value={nodeForm.reality_public_key}
                onChange={(e) =>
                  setNodeForm({ ...nodeForm, reality_public_key: e.target.value })
                }
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-node-sid">REALITY Short ID</label>
              <input
                id="wg-node-sid"
                className="wg-input wg-mono"
                value={nodeForm.reality_short_id}
                onChange={(e) =>
                  setNodeForm({ ...nodeForm, reality_short_id: e.target.value })
                }
              />
            </div>
          </div>

          <div className="wg-field">
            <label htmlFor="wg-node-privkey">
              REALITY Private Key (write-only, оставить пустым чтобы не менять)
            </label>
            <input
              id="wg-node-privkey"
              className="wg-input wg-mono"
              type="password"
              autoComplete="new-password"
              value={nodeForm.reality_private_key}
              onChange={(e) =>
                setNodeForm({ ...nodeForm, reality_private_key: e.target.value })
              }
            />
          </div>

          <div className="wg-field">
            <label htmlFor="wg-node-slotports">Relay Slot Ports JSON (напр. {`{"1":8446}`})</label>
            <input
              id="wg-node-slotports"
              className="wg-input wg-mono"
              value={nodeForm.relay_slot_ports}
              onChange={(e) =>
                setNodeForm({ ...nodeForm, relay_slot_ports: e.target.value })
              }
            />
          </div>

          <div className="wg-btn-group">
            <label className="wg-checkbox">
              <input
                type="checkbox"
                checked={nodeForm.exit_sni_mux}
                onChange={(e) =>
                  setNodeForm({ ...nodeForm, exit_sni_mux: e.target.checked })
                }
              />
              Exit SNI Mux (acceptProxyProtocol)
            </label>
            <label className="wg-checkbox">
              <input
                type="checkbox"
                checked={nodeForm.enabled}
                onChange={(e) => setNodeForm({ ...nodeForm, enabled: e.target.checked })}
              />
              Узел включён
            </label>
          </div>

          <div className="wg-modal-footer">
            <button type="button" className="wg-btn" onClick={closeNodeModal}>
              Отмена
            </button>
            <button
              type="submit"
              className="wg-btn wg-btn-primary"
              disabled={busyKey === "save-node"}
            >
              {busyKey === "save-node" ? "Сохранение…" : "Сохранить"}
            </button>
          </div>
        </form>
      </Modal>
    </>
  );
}
