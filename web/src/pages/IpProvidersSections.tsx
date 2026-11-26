import type { Dispatch, FormEvent, SetStateAction } from "react";
import type {
  IPCheckDTO,
  IPRotationDTO,
  NodeDTO,
  ProviderDTO,
  ProviderKind
} from "../api/types";
import { PlusIcon, RefreshIcon, UndoIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { formatDateTime, formatRtt } from "../utils/format";
import {
  canCutoverRotation,
  canGateRotation,
  canRollbackRotation,
  canVerifyRotation,
  IP_CHECKS_HISTORY_LIMIT,
  PROVIDER_FIELDS,
  rotationBadgeClass,
  rotationStepRank,
  WIZARD_STEPS
} from "./ipProvidersHelpers";

interface IpHealthSectionProps {
  nodes: NodeDTO[];
  latestByNodeFamily: Map<string, IPCheckDTO>;
  filteredChecks: IPCheckDTO[];
  checkNodeFilter: string;
  loading: boolean;
  busyKey: string | null;
  onRunChecks: (nodeId?: number) => void;
  onRefresh: () => void;
  onFilterChange: (nextFilter: string) => void;
}

function NodeIpBadge({ check }: { check?: IPCheckDTO }) {
  if (!check) {
    return <span className="wg-badge">нет данных</span>;
  }
  return (
    <span className={`wg-badge ${check.ok ? "wg-badge-ok" : "wg-badge-danger"}`}>
      {check.ok ? `OK ${formatRtt(check.rtt_ms)}` : `FAIL (${check.detail})`}
    </span>
  );
}

export function IpHealthSection({
  nodes,
  latestByNodeFamily,
  filteredChecks,
  checkNodeFilter,
  loading,
  busyKey,
  onRunChecks,
  onRefresh,
  onFilterChange
}: IpHealthSectionProps) {
  return (
    <section className="wg-card" aria-label="Здоровье IP-адресов">
      <div className="wg-card-header">
        <div>
          <h2 className="wg-card-title">Здоровье IPv4 / IPv6 по узлам</h2>
          <p className="wg-card-subtitle">
            Актуальный статус доступности входных и выходных адресов
          </p>
        </div>
        <div className="wg-btn-group">
          <button
            type="button"
            className="wg-btn wg-btn-primary wg-btn-sm"
            disabled={busyKey === "check-all"}
            onClick={() => onRunChecks()}
          >
            {busyKey === "check-all" ? "Проверка…" : "Проверить сейчас"}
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
        </div>
      </div>

      {nodes.length === 0 ? (
        <div className="wg-empty">Узлы отсутствуют.</div>
      ) : (
        <div className="wg-grid-3" style={{ marginBottom: 14 }}>
          {nodes.map((node) => (
            <article key={node.id} className="wg-card" style={{ padding: 14 }}>
              <div className="wg-card-header" style={{ marginBottom: 8 }}>
                <strong>
                  {node.name} ({node.role})
                </strong>
                <button
                  type="button"
                  className="wg-btn wg-btn-sm"
                  disabled={busyKey === `check-${node.id}`}
                  onClick={() => onRunChecks(node.id)}
                >
                  Проверить
                </button>
              </div>
              <div className="wg-form" style={{ gap: 8 }}>
                <div className="wg-kv">
                  <span className="wg-small wg-mono">IPv4: {node.public_ipv4 || "—"}</span>
                  <NodeIpBadge check={latestByNodeFamily.get(`${node.id}:ipv4`)} />
                </div>
                <div className="wg-kv">
                  <span className="wg-small wg-mono">IPv6: {node.public_ipv6 || "—"}</span>
                  <NodeIpBadge check={latestByNodeFamily.get(`${node.id}:ipv6`)} />
                </div>
              </div>
            </article>
          ))}
        </div>
      )}

      <div className="wg-card-header" style={{ marginBottom: 8 }}>
        <h3 className="wg-card-title">История проверок (`ip_checks`)</h3>
        <select
          aria-label="Фильтр узла для проверок IP"
          className="wg-select"
          style={{ width: "auto" }}
          value={checkNodeFilter}
          onChange={(e) => onFilterChange(e.target.value)}
        >
          <option value="all">Все узлы</option>
          {nodes.map((n) => (
            <option key={n.id} value={String(n.id)}>
              {n.name}
            </option>
          ))}
        </select>
      </div>
      {filteredChecks.length === 0 ? (
        <div className="wg-empty">История проверок пуста.</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>Узел</th>
                <th>IP / Семейство</th>
                <th>Порт</th>
                <th>Результат</th>
                <th>RTT</th>
                <th>Время</th>
              </tr>
            </thead>
            <tbody>
              {filteredChecks.slice(0, IP_CHECKS_HISTORY_LIMIT).map((chk) => (
                <tr key={chk.id}>
                  <td>{chk.node_name || `#${chk.node_id}`}</td>
                  <td className="wg-mono wg-small">
                    {chk.ip} ({chk.family})
                  </td>
                  <td className="wg-mono">{chk.port}</td>
                  <td>
                    <span className={`wg-badge ${chk.ok ? "wg-badge-ok" : "wg-badge-danger"}`}>
                      {chk.ok ? "OK" : "FAIL"}
                    </span>{" "}
                    {chk.detail ? (
                      <span className="wg-small wg-muted">{chk.detail}</span>
                    ) : null}
                  </td>
                  <td className="wg-mono">{formatRtt(chk.rtt_ms)}</td>
                  <td className="wg-small wg-muted">{formatDateTime(chk.checked_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

interface RotationPlanFormProps {
  nodes: NodeDTO[];
  ipProviders: ProviderDTO[];
  dnsProviders: ProviderDTO[];
  planNodeId: string;
  planProviderId: string;
  planDnsProviderId: string;
  planNewIpv4: string;
  planNewIpv6: string;
  planAllocateIpv4: boolean;
  planAllocateIpv6: boolean;
  planDomain: string;
  canAllocateCloudIp: boolean;
  submitting: boolean;
  onPlanNodeIdChange: (val: string) => void;
  onPlanProviderIdChange: (val: string) => void;
  onPlanDnsProviderIdChange: (val: string) => void;
  onPlanNewIpv4Change: (val: string) => void;
  onPlanNewIpv6Change: (val: string) => void;
  onToggleAllocateIpv4: (checked: boolean) => void;
  onToggleAllocateIpv6: (checked: boolean) => void;
  onPlanDomainChange: (val: string) => void;
  onSubmit: (event: FormEvent) => void;
}

export function RotationPlanForm({
  nodes,
  ipProviders,
  dnsProviders,
  planNodeId,
  planProviderId,
  planDnsProviderId,
  planNewIpv4,
  planNewIpv6,
  planAllocateIpv4,
  planAllocateIpv6,
  planDomain,
  canAllocateCloudIp,
  submitting,
  onPlanNodeIdChange,
  onPlanProviderIdChange,
  onPlanDnsProviderIdChange,
  onPlanNewIpv4Change,
  onPlanNewIpv6Change,
  onToggleAllocateIpv4,
  onToggleAllocateIpv6,
  onPlanDomainChange,
  onSubmit
}: RotationPlanFormProps) {
  return (
    <form className="wg-form" onSubmit={onSubmit} style={{ marginBottom: 16 }}>
      <div className="wg-grid-4">
        <div className="wg-field">
          <label htmlFor="wg-rot-node">Узел</label>
          <select
            id="wg-rot-node"
            className="wg-select"
            value={planNodeId}
            onChange={(e) => onPlanNodeIdChange(e.target.value)}
            required
          >
            <option value="">Выберите узел</option>
            {nodes.map((n) => (
              <option key={n.id} value={String(n.id)}>
                {n.name} ({n.role})
              </option>
            ))}
          </select>
        </div>
        <div className="wg-field">
          <label htmlFor="wg-rot-prov">IP-провайдер (опционально)</label>
          <select
            id="wg-rot-prov"
            className="wg-select"
            value={planProviderId}
            onChange={(e) => onPlanProviderIdChange(e.target.value)}
          >
            <option value="">manual (без провайдера)</option>
            {ipProviders.map((p) => (
              <option key={p.id} value={String(p.id)}>
                {p.name} ({p.kind})
              </option>
            ))}
          </select>
        </div>
        <div className="wg-field">
          <label htmlFor="wg-rot-ipv4">Новый IPv4</label>
          <input
            id="wg-rot-ipv4"
            className="wg-input wg-mono"
            value={planNewIpv4}
            disabled={canAllocateCloudIp && planAllocateIpv4}
            onChange={(e) => onPlanNewIpv4Change(e.target.value)}
            placeholder="203.0.113.25"
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-rot-ipv6">Новый IPv6</label>
          <input
            id="wg-rot-ipv6"
            className="wg-input wg-mono"
            value={planNewIpv6}
            disabled={canAllocateCloudIp && planAllocateIpv6}
            onChange={(e) => onPlanNewIpv6Change(e.target.value)}
            placeholder="2001:db8::25"
          />
        </div>
      </div>

      {canAllocateCloudIp ? (
        <div className="wg-btn-group">
          <label className="wg-checkbox">
            <input
              id="wg-rot-alloc-v4"
              type="checkbox"
              checked={planAllocateIpv4}
              onChange={(e) => onToggleAllocateIpv4(e.target.checked)}
            />
            Выделить новый IPv4 через облако (<code>allocate_ipv4</code>)
          </label>
          <label className="wg-checkbox">
            <input
              id="wg-rot-alloc-v6"
              type="checkbox"
              checked={planAllocateIpv6}
              onChange={(e) => onToggleAllocateIpv6(e.target.checked)}
            />
            Выделить новый IPv6 через облако (<code>allocate_ipv6</code>)
          </label>
        </div>
      ) : null}

      <div className="wg-filters">
        <select
          id="wg-rot-dns-prov"
          aria-label="DNS-провайдер Cloudflare"
          className="wg-select"
          value={planDnsProviderId}
          onChange={(e) => onPlanDnsProviderIdChange(e.target.value)}
        >
          <option value="">DNS-провайдер: не выбран</option>
          {dnsProviders.map((p) => (
            <option key={p.id} value={String(p.id)}>
              {p.name} ({p.kind})
            </option>
          ))}
        </select>
        <input
          aria-label="Домен для DNS-обновления"
          className="wg-input wg-mono"
          value={planDomain}
          onChange={(e) => onPlanDomainChange(e.target.value)}
          placeholder="DNS домен (напр. relay.example.com)"
        />
        <button type="submit" className="wg-btn wg-btn-primary" disabled={submitting}>
          {submitting ? "Создание плана…" : "Создать план (Plan)"}
        </button>
      </div>
    </form>
  );
}

interface ActiveRotationCardProps {
  rotation: IPRotationDTO;
  busyKey: string | null;
  onAction: (rot: IPRotationDTO, action: "gate" | "cutover" | "verify" | "rollback") => void;
}

export function ActiveRotationCard({ rotation, busyKey, onAction }: ActiveRotationCardProps) {
  const rank = rotationStepRank(rotation.state);

  return (
    <div className="wg-card" style={{ marginBottom: 14 }}>
      <div className="wg-card-header">
        <div className="wg-kv">
          <strong>
            Ротация #{rotation.id} — {rotation.node_name}
          </strong>
          <span className={`wg-badge ${rotationBadgeClass(rotation.state)}`}>
            {rotation.state}
          </span>
        </div>
        <div className="wg-btn-group">
          {canGateRotation(rotation.state) ? (
            <button
              type="button"
              data-rotation-action="gate"
              className="wg-btn wg-btn-primary wg-btn-sm"
              disabled={busyKey === `rot-gate-${rotation.id}`}
              onClick={() => onAction(rotation, "gate")}
            >
              Gate pre-check
            </button>
          ) : null}
          {canCutoverRotation(rotation.state) ? (
            <button
              type="button"
              data-rotation-action="cutover"
              className="wg-btn wg-btn-primary wg-btn-sm"
              disabled={busyKey === `rot-cutover-${rotation.id}`}
              onClick={() => onAction(rotation, "cutover")}
            >
              {rotation.state === "cutting_over" ? "Возобновить Cutover" : "Cutover"}
            </button>
          ) : null}
          {canVerifyRotation(rotation.state) ? (
            <button
              type="button"
              data-rotation-action="verify"
              className="wg-btn wg-btn-primary wg-btn-sm"
              disabled={busyKey === `rot-verify-${rotation.id}`}
              onClick={() => onAction(rotation, "verify")}
            >
              Verify
            </button>
          ) : null}
          {canRollbackRotation(rotation.state) ? (
            <button
              type="button"
              data-rotation-action="rollback"
              className="wg-btn wg-btn-danger wg-btn-sm"
              disabled={busyKey === `rot-rollback-${rotation.id}`}
              onClick={() => onAction(rotation, "rollback")}
            >
              <UndoIcon size={14} />
              {rotation.state === "rolling_back"
                ? "Возобновить откат (Rollback)"
                : "Откатить (Rollback)"}
            </button>
          ) : null}
        </div>
      </div>

      <div className="wg-stepper" aria-label="Этапы ротации">
        {WIZARD_STEPS.map((step, idx) => {
          let cls = "";
          if (rotation.state === "failed") {
            cls = idx === 0 ? "is-failed" : "";
          } else if (rank > idx || rotation.state === "completed") {
            cls = "is-done";
          } else if (rank === idx) {
            cls = "is-current";
          }
          return (
            <span key={step.key} className={`wg-step ${cls}`}>
              {step.label}
            </span>
          );
        })}
        {rotation.state === "failed" ? (
          <span className="wg-step is-failed">Failed</span>
        ) : null}
        {rotation.state === "rolling_back" ? (
          <span className="wg-step is-current">Rolling Back</span>
        ) : null}
        {rotation.state === "rolled_back" ? (
          <span className="wg-step is-done">Rolled Back</span>
        ) : null}
      </div>

      <div className="wg-small wg-mono" style={{ marginBottom: 10 }}>
        IPv4: {rotation.old_ipv4 || "—"} → {rotation.new_ipv4 || "—"} · IPv6:{" "}
        {rotation.old_ipv6 || "—"} → {rotation.new_ipv6 || "—"}
      </div>

      {rotation.error ? (
        <div className="wg-banner wg-banner-error" style={{ marginBottom: 10 }}>
          {rotation.error}
        </div>
      ) : null}

      <div className="wg-grid-2">
        <div>
          <div className="wg-small wg-muted" style={{ marginBottom: 4 }}>
            План замены (`plan`)
          </div>
          <pre>{JSON.stringify(rotation.plan ?? {}, null, 2)}</pre>
        </div>
        <div>
          <div className="wg-small wg-muted" style={{ marginBottom: 4 }}>
            План отката (`rollback`)
          </div>
          <pre>{JSON.stringify(rotation.rollback ?? {}, null, 2)}</pre>
        </div>
      </div>
    </div>
  );
}

export function RotationsHistoryTable({
  rotations,
  onSelect
}: {
  rotations: IPRotationDTO[];
  onSelect: (id: number) => void;
}) {
  if (rotations.length === 0) {
    return <div className="wg-empty">Операции замены IP ещё не запускались.</div>;
  }

  return (
    <div className="wg-table-wrap">
      <table className="wg-table">
        <thead>
          <tr>
            <th>ID</th>
            <th>Узел</th>
            <th>Статус</th>
            <th>IPv4</th>
            <th>Обновлено</th>
            <th>Действие</th>
          </tr>
        </thead>
        <tbody>
          {rotations.map((rot) => (
            <tr key={rot.id}>
              <td className="wg-mono">#{rot.id}</td>
              <td>{rot.node_name || `#${rot.node_id}`}</td>
              <td>
                <span className={`wg-badge ${rotationBadgeClass(rot.state)}`}>
                  {rot.state}
                </span>
              </td>
              <td className="wg-mono wg-small">
                {rot.old_ipv4 || "—"} → {rot.new_ipv4 || "—"}
              </td>
              <td className="wg-small wg-muted">{formatDateTime(rot.updated_at)}</td>
              <td>
                <button
                  type="button"
                  className="wg-btn wg-btn-sm"
                  onClick={() => onSelect(rot.id)}
                >
                  Открыть
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

interface ProvidersSectionProps {
  providers: ProviderDTO[];
  busyKey: string | null;
  onOpenCreate: () => void;
  onDelete: (provider: ProviderDTO) => void;
}

export function ProvidersSection({
  providers,
  busyKey,
  onOpenCreate,
  onDelete
}: ProvidersSectionProps) {
  return (
    <section className="wg-card" aria-label="Провайдеры облака и DNS">
      <div className="wg-card-header">
        <div>
          <h2 className="wg-card-title">Провайдеры облака и DNS</h2>
          <p className="wg-card-subtitle">
            Секретные токены шифруются на сервере и никогда не возвращаются в UI — отображаются
            только имена ключей (`configured_keys`)
          </p>
        </div>
        <button
          type="button"
          className="wg-btn wg-btn-primary wg-btn-sm"
          onClick={onOpenCreate}
        >
          <PlusIcon size={14} />
          Добавить провайдер
        </button>
      </div>

      {providers.length === 0 ? (
        <div className="wg-empty">Провайдеры не настроены.</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>Название</th>
                <th>Тип</th>
                <th>Настроенные ключи</th>
                <th>Создан</th>
                <th>Действия</th>
              </tr>
            </thead>
            <tbody>
              {providers.map((prov) => (
                <tr key={prov.id}>
                  <td>
                    <strong>{prov.name}</strong>
                  </td>
                  <td>
                    <span className="wg-badge wg-badge-info">{prov.kind}</span>
                  </td>
                  <td>
                    <div className="wg-kv">
                      {prov.configured_keys.length === 0 ? (
                        <span className="wg-muted wg-small">—</span>
                      ) : (
                        prov.configured_keys.map((k) => (
                          <span key={k} className="wg-badge wg-mono">
                            {k}
                          </span>
                        ))
                      )}
                    </div>
                  </td>
                  <td className="wg-small wg-muted">{formatDateTime(prov.created_at)}</td>
                  <td>
                    <button
                      type="button"
                      className="wg-btn wg-btn-danger wg-btn-sm"
                      disabled={busyKey === `del-prov-${prov.id}`}
                      onClick={() => onDelete(prov)}
                    >
                      Удалить
                    </button>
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

interface ProviderModalProps {
  open: boolean;
  providerName: string;
  providerKind: ProviderKind;
  providerConfig: Record<string, string>;
  submitting: boolean;
  onNameChange: (val: string) => void;
  onKindChange: (kind: ProviderKind) => void;
  setProviderConfig: Dispatch<SetStateAction<Record<string, string>>>;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}

export function ProviderModal({
  open,
  providerName,
  providerKind,
  providerConfig,
  submitting,
  onNameChange,
  onKindChange,
  setProviderConfig,
  onClose,
  onSubmit
}: ProviderModalProps) {
  return (
    <Modal open={open} title="Добавить облачный или DNS провайдер" onClose={onClose}>
      <form className="wg-form" onSubmit={onSubmit}>
        <div className="wg-form-row">
          <div className="wg-field">
            <label htmlFor="wg-prov-name">Название</label>
            <input
              id="wg-prov-name"
              className="wg-input"
              required
              value={providerName}
              onChange={(e) => onNameChange(e.target.value)}
              placeholder="cloudflare-main"
            />
          </div>
          <div className="wg-field">
            <label htmlFor="wg-prov-kind">Тип провайдера</label>
            <select
              id="wg-prov-kind"
              className="wg-select"
              value={providerKind}
              onChange={(e) => {
                onKindChange(e.target.value as ProviderKind);
                setProviderConfig({});
              }}
            >
              <option value="manual">manual</option>
              <option value="hetzner">hetzner</option>
              <option value="cloudflare">cloudflare</option>
              <option value="sprintbox">sprintbox</option>
            </select>
          </div>
        </div>

        {PROVIDER_FIELDS[providerKind].map((field) => (
          <div key={field.key} className="wg-field">
            <label htmlFor={`wg-prov-key-${field.key}`}>{field.label}</label>
            <input
              id={`wg-prov-key-${field.key}`}
              className="wg-input wg-mono"
              type={field.secret ? "password" : "text"}
              value={providerConfig[field.key] ?? ""}
              onChange={(e) =>
                setProviderConfig((prev) => ({
                  ...prev,
                  [field.key]: e.target.value
                }))
              }
            />
          </div>
        ))}

        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            Отмена
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={submitting}>
            {submitting ? "Сохранение…" : "Сохранить провайдер"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
