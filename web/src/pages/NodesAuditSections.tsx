import type { Dispatch, FormEvent, SetStateAction } from "react";
import type {
  AuditLogDTO,
  ClientTransport,
  NodeDTO,
  NodeRole,
  RealityMode
} from "../api/types";
import { DownloadIcon, KeyIcon, PlusIcon, RefreshIcon, SendIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { formatDateTime, shortHash } from "../utils/format";
import type { NodeFormState } from "./nodesAuditHelpers";

interface NodesTableSectionProps {
  nodes: NodeDTO[];
  loading: boolean;
  busyKey: string | null;
  onTestTelegram: () => void;
  onDownloadBackup: () => void;
  onRefresh: () => void;
  onCreateNode: () => void;
  onSync: (node: NodeDTO) => void;
  onRestart: (node: NodeDTO) => void;
  onEdit: (node: NodeDTO) => void;
  onDelete: (node: NodeDTO) => void;
}

function NodeTableRow({
  node,
  exitNameById,
  busyKey,
  onSync,
  onRestart,
  onEdit,
  onDelete
}: {
  node: NodeDTO;
  exitNameById: Map<number, string>;
  busyKey: string | null;
  onSync: (node: NodeDTO) => void;
  onRestart: (node: NodeDTO) => void;
  onEdit: (node: NodeDTO) => void;
  onDelete: (node: NodeDTO) => void;
}) {
  const clientTransport = node.client_transport ?? "xhttp";
  const targetExitLabel =
    node.role === "relay" && node.target_exit_node_id != null
      ? (exitNameById.get(node.target_exit_node_id) ?? `#${node.target_exit_node_id}`)
      : null;

  return (
    <tr>
      <td>
        <div className="wg-kv">
          <strong>{node.name}</strong>
          <span className="wg-badge wg-badge-info">{node.role}</span>
          <span className={`wg-badge ${node.enabled ? "wg-badge-ok" : "wg-badge-warn"}`}>
            {node.enabled ? "Вкл" : "Выкл"}
          </span>
        </div>
        {node.host_label_base ? (
          <div className="wg-small wg-muted">label: {node.host_label_base}</div>
        ) : null}
        {targetExitLabel ? (
          <div className="wg-small wg-muted">exit: {targetExitLabel}</div>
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
          <span className={`wg-badge ${clientTransport === "vision" ? "wg-badge-info" : ""}`}>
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
        <div className="wg-muted">hash: {shortHash(node.last_config_hash)}</div>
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
            onClick={() => onSync(node)}
          >
            Синхронизировать
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={busyKey === `restart-${node.id}`}
            onClick={() => onRestart(node)}
          >
            Перезапустить Xray
          </button>
          <button type="button" className="wg-btn wg-btn-sm" onClick={() => onEdit(node)}>
            Изм.
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-danger wg-btn-sm"
            disabled={busyKey === `del-${node.id}`}
            onClick={() => onDelete(node)}
          >
            Удалить
          </button>
        </div>
      </td>
    </tr>
  );
}

export function NodesTableSection({
  nodes,
  loading,
  busyKey,
  onTestTelegram,
  onDownloadBackup,
  onRefresh,
  onCreateNode,
  onSync,
  onRestart,
  onEdit,
  onDelete
}: NodesTableSectionProps) {
  const exitNameById = new Map(
    nodes.filter((n) => n.role === "exit").map((n) => [n.id, n.name])
  );

  return (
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
            onClick={onTestTelegram}
          >
            <SendIcon size={14} />
            {busyKey === "notify-test" ? "Отправка…" : "Тест Telegram"}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={busyKey === "system-backup"}
            onClick={onDownloadBackup}
          >
            <DownloadIcon size={14} />
            {busyKey === "system-backup" ? "Подготовка…" : "Скачать бэкап БД"}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={loading}
            onClick={onRefresh}
          >
            <RefreshIcon size={14} />
            Обновить
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-primary wg-btn-sm"
            onClick={onCreateNode}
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
                <NodeTableRow
                  key={node.id}
                  node={node}
                  exitNameById={exitNameById}
                  busyKey={busyKey}
                  onSync={onSync}
                  onRestart={onRestart}
                  onEdit={onEdit}
                  onDelete={onDelete}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

interface AuditLogSectionProps {
  audit: AuditLogDTO[];
  actorFilter: string;
  actionFilter: string;
  targetKindFilter: string;
  targetIdFilter: string;
  onActorFilterChange: (val: string) => void;
  onActionFilterChange: (val: string) => void;
  onTargetKindFilterChange: (val: string) => void;
  onTargetIdFilterChange: (val: string) => void;
  onApplyFilters: () => void;
}

export function AuditLogSection({
  audit,
  actorFilter,
  actionFilter,
  targetKindFilter,
  targetIdFilter,
  onActorFilterChange,
  onActionFilterChange,
  onTargetKindFilterChange,
  onTargetIdFilterChange,
  onApplyFilters
}: AuditLogSectionProps) {
  return (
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
            onApplyFilters();
          }}
        >
          <input
            aria-label="Фильтр по оператору"
            className="wg-input"
            placeholder="actor"
            value={actorFilter}
            onChange={(e) => onActorFilterChange(e.target.value)}
          />
          <input
            aria-label="Фильтр по действию"
            className="wg-input"
            placeholder="action"
            value={actionFilter}
            onChange={(e) => onActionFilterChange(e.target.value)}
          />
          <input
            aria-label="Фильтр по типу цели"
            className="wg-input"
            placeholder="target_kind"
            value={targetKindFilter}
            onChange={(e) => onTargetKindFilterChange(e.target.value)}
          />
          <input
            aria-label="Фильтр по ID цели"
            className="wg-input"
            placeholder="target_id"
            value={targetIdFilter}
            onChange={(e) => onTargetIdFilterChange(e.target.value)}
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
  );
}

interface NodeFormFieldsProps {
  nodeForm: NodeFormState;
  setNodeForm: Dispatch<SetStateAction<NodeFormState>>;
  selectableExitNodes: NodeDTO[];
  hasUnknownSelectedExit: boolean;
}

function NodeIdentityAndNetworkFields({
  nodeForm,
  setNodeForm,
  selectableExitNodes,
  hasUnknownSelectedExit
}: NodeFormFieldsProps) {
  return (
    <>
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
                target_exit_node_id: nextRole === "exit" ? "" : prev.target_exit_node_id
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
                setNodeForm({ ...nodeForm, target_exit_node_id: e.target.value })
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
    </>
  );
}

function NodeRealityAndPortsFields({
  nodeForm,
  setNodeForm,
  keygenBusy,
  saving,
  onGenerateKeys
}: {
  nodeForm: NodeFormState;
  setNodeForm: Dispatch<SetStateAction<NodeFormState>>;
  keygenBusy: boolean;
  saving: boolean;
  onGenerateKeys: () => void;
}) {
  return (
    <>
      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-node-rmode">REALITY SNI режим</label>
          <select
            id="wg-node-rmode"
            className="wg-select"
            value={nodeForm.reality_mode}
            onChange={(e) =>
              setNodeForm({ ...nodeForm, reality_mode: e.target.value as RealityMode })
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
              onChange={(e) => setNodeForm({ ...nodeForm, cover_tls_port: e.target.value })}
            />
          </div>
        )}
        <div className="wg-field">
          <label htmlFor="wg-node-label">Базовое имя в подписке</label>
          <input
            id="wg-node-label"
            className="wg-input"
            value={nodeForm.host_label_base}
            onChange={(e) => setNodeForm({ ...nodeForm, host_label_base: e.target.value })}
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
        <span className="wg-small wg-muted">Ключи REALITY (X25519 + Short ID)</span>
        <button
          type="button"
          className="wg-btn wg-btn-info wg-btn-sm"
          disabled={keygenBusy || saving}
          onClick={onGenerateKeys}
        >
          <KeyIcon size={14} />
          {keygenBusy ? "Генерация…" : "Сгенерировать ключи"}
        </button>
      </div>
    </>
  );
}

interface NodeFormModalProps {
  open: boolean;
  nodeForm: NodeFormState;
  nodes: NodeDTO[];
  keygenBusy: boolean;
  saving: boolean;
  modalError: string | null;
  modalNotice: string | null;
  setNodeForm: Dispatch<SetStateAction<NodeFormState>>;
  onGenerateKeys: () => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}

export function NodeFormModal({
  open,
  nodeForm,
  nodes,
  keygenBusy,
  saving,
  modalError,
  modalNotice,
  setNodeForm,
  onGenerateKeys,
  onClose,
  onSubmit
}: NodeFormModalProps) {
  const selectableExitNodes = nodes.filter((n) => n.role === "exit" && n.id !== nodeForm.id);
  const hasUnknownSelectedExit =
    nodeForm.role === "relay" &&
    nodeForm.target_exit_node_id !== "" &&
    !selectableExitNodes.some((n) => String(n.id) === nodeForm.target_exit_node_id);

  return (
    <Modal
      open={open}
      title={nodeForm.id === null ? "Добавить узел" : `Редактировать узел: ${nodeForm.name}`}
      onClose={onClose}
    >
      <form className="wg-form" onSubmit={onSubmit}>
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

        <NodeIdentityAndNetworkFields
          nodeForm={nodeForm}
          setNodeForm={setNodeForm}
          selectableExitNodes={selectableExitNodes}
          hasUnknownSelectedExit={hasUnknownSelectedExit}
        />

        <NodeRealityAndPortsFields
          nodeForm={nodeForm}
          setNodeForm={setNodeForm}
          keygenBusy={keygenBusy}
          saving={saving}
          onGenerateKeys={onGenerateKeys}
        />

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
              onChange={(e) => setNodeForm({ ...nodeForm, reality_short_id: e.target.value })}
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
            onChange={(e) => setNodeForm({ ...nodeForm, reality_private_key: e.target.value })}
          />
        </div>

        <div className="wg-field">
          <label htmlFor="wg-node-slotports">
            Relay Slot Ports JSON (напр. {`{"1":8446}`})
          </label>
          <input
            id="wg-node-slotports"
            className="wg-input wg-mono"
            value={nodeForm.relay_slot_ports}
            onChange={(e) => setNodeForm({ ...nodeForm, relay_slot_ports: e.target.value })}
          />
        </div>

        <div className="wg-btn-group">
          <label className="wg-checkbox">
            <input
              type="checkbox"
              checked={nodeForm.exit_sni_mux}
              onChange={(e) => setNodeForm({ ...nodeForm, exit_sni_mux: e.target.checked })}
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
          <button type="button" className="wg-btn" onClick={onClose}>
            Отмена
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
            {saving ? "Сохранение…" : "Сохранить"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
