import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  AuditLogDTO,
  NodeCreateInput,
  NodeDTO,
  NodePatchInput,
  NodeRole,
  RealityMode
} from "../api/types";
import { PlusIcon, RefreshIcon } from "../components/Icons";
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
    enabled: node.enabled
  };
}

export function buildNodePayload(
  nodeForm: NodeFormState,
  parsedRelayPorts?: Record<string, number>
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
    enabled: nodeForm.enabled
  };
  if (nodeForm.reality_private_key.trim()) {
    payload.reality_private_key = nodeForm.reality_private_key.trim();
  }
  return payload;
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
  const [nodeForm, setNodeForm] = useState<NodeFormState>(
    initialEditingNode ? nodeToFormState(initialEditingNode) : emptyNodeForm()
  );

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
    setNodeForm(emptyNodeForm());
    setModalOpen(true);
  }

  function openEditNode(node: NodeDTO) {
    setNodeForm(nodeToFormState(node));
    setModalOpen(true);
  }

  async function handleSaveNode(event: FormEvent) {
    event.preventDefault();
    setError(null);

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
        setError(
          err instanceof Error
            ? `Ошибка в relay_slot_ports JSON: ${err.message}`
            : "Некорректный JSON в relay_slot_ports"
        );
        return;
      }
    }

    const payload = buildNodePayload(nodeForm, parsedRelayPorts);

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
      setModalOpen(false);
      setNodeForm(emptyNodeForm());
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось сохранить узел");
    } finally {
      setBusyKey(null);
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
                {nodes.map((node) => (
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
                        <div className="wg-small wg-muted">label: {node.host_label_base}</div>
                      ) : null}
                    </td>
                    <td className="wg-small wg-mono">
                      <div>mTLS: {node.agent_addr}</div>
                      {node.public_ipv4 ? <div>v4: {node.public_ipv4}</div> : null}
                      {node.public_ipv6 ? <div>v6: {node.public_ipv6}</div> : null}
                    </td>
                    <td className="wg-small">
                      <span className="wg-badge">{node.reality_mode}</span>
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
                ))}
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
        onClose={() => setModalOpen(false)}
      >
        <form className="wg-form" onSubmit={handleSaveNode}>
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
                onChange={(e) =>
                  setNodeForm({ ...nodeForm, role: e.target.value as NodeRole })
                }
              >
                <option value="relay">relay</option>
                <option value="exit">exit</option>
              </select>
            </div>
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
            <button type="button" className="wg-btn" onClick={() => setModalOpen(false)}>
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
