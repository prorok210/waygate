import type { Dispatch, FormEvent, SetStateAction } from "react";
import type {
  IPCheckDTO,
  IPRotationDTO,
  IPRotationState,
  NodeDTO,
  ProviderCategory,
  ProviderDTO,
  ProviderDescriptorDTO,
  ProviderFieldDTO,
  ProviderKind
} from "../api/types";
import { PlusIcon, RefreshIcon, UndoIcon } from "../components/Icons";
import { InlineActivityBadge } from "../components/InlineActivity";
import { Modal } from "../components/Modal";
import { Select, type SelectOption } from "../components/Select";
import { useI18n, type TranslateFn } from "../i18n";
import { formatDateTime, formatRtt } from "../utils/format";
import {
  BUILTIN_PROVIDER_CATALOG,
  canCutoverRotation,
  canGateRotation,
  canRollbackRotation,
  canVerifyRotation,
  catalogForCategory,
  findProviderDescriptor,
  IP_CHECKS_HISTORY_LIMIT,
  resolveCredentialChipLabel,
  resolveProviderFieldLabel,
  resolveProviderMeta,
  rotationBadgeClass,
  rotationStepRank,
  WIZARD_STEPS
} from "./ipProvidersHelpers";

function NodeIpBadge({ check, checking = false }: { check?: IPCheckDTO; checking?: boolean }) {
  const { t } = useI18n();
  if (checking) {
    return <InlineActivityBadge label={t("ip.checking")} compact />;
  }
  if (!check) {
    return <span className="wg-badge">{t("ip.noCheckData")}</span>;
  }
  return (
    <span className={`wg-badge ${check.ok ? "wg-badge-ok" : "wg-badge-danger"}`}>
      {check.ok ? `OK ${formatRtt(check.rtt_ms)}` : `FAIL (${check.detail})`}
    </span>
  );
}

export function NodeIpStatusStrip({
  nodes,
  latestByNodeFamily,
  checksCount,
  busyKey,
  onRunChecks,
  onOpenHistory
}: {
  nodes: NodeDTO[];
  latestByNodeFamily: Map<string, IPCheckDTO>;
  checksCount: number;
  busyKey: string | null;
  onRunChecks: (nodeId?: number) => void;
  onOpenHistory: () => void;
}) {
  const { t } = useI18n();
  return (
    <section className="wg-card wg-card-compact" aria-label={t("ip.nodeStatusStripTitle")}>
      <div className="wg-card-header" style={{ marginBottom: nodes.length > 0 ? 10 : 0 }}>
        <div className="wg-kv">
          <h2 className="wg-card-title">{t("ip.nodeStatusStripTitle")}</h2>
          <span className="wg-badge">{nodes.length}</span>
        </div>
        <div className="wg-btn-group">
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={busyKey === "check-all"}
            onClick={() => onRunChecks()}
          >
            <RefreshIcon size={13} />
            {busyKey === "check-all" ? t("ip.checking") : t("ip.runChecksAll")}
          </button>
          <button type="button" className="wg-btn wg-btn-sm" onClick={onOpenHistory}>
            {t("ip.viewHistoryBtn")} ({checksCount})
          </button>
        </div>
      </div>
      {nodes.length === 0 ? (
        <div className="wg-small wg-muted">{t("ip.noNodes")}</div>
      ) : (
        <div className="wg-ip-strip">
          {nodes.map((node) => {
            const isChecking = busyKey === "check-all" || busyKey === `check-${node.id}`;
            return (
              <div
                key={node.id}
                className={`wg-ip-chip ${isChecking ? "is-row-active" : ""}`.trim()}
              >
                <div className="wg-ip-chip-head">
                  <strong>{node.name}</strong>
                </div>
                <div className="wg-ip-chip-row">
                  <span className="wg-small wg-mono">{node.public_ipv4 || "—"}</span>
                  <NodeIpBadge
                    check={latestByNodeFamily.get(`${node.id}:ipv4`)}
                    checking={isChecking}
                  />
                </div>
                {node.public_ipv6 ? (
                  <div className="wg-ip-chip-row">
                    <span className="wg-small wg-mono">{node.public_ipv6}</span>
                    <NodeIpBadge
                      check={latestByNodeFamily.get(`${node.id}:ipv6`)}
                      checking={isChecking}
                    />
                  </div>
                ) : null}
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}

function NodeHealthCard({
  node,
  latestByNodeFamily,
  checking,
  onCheckNode
}: {
  node: NodeDTO;
  latestByNodeFamily: Map<string, IPCheckDTO>;
  checking: boolean;
  onCheckNode: (nodeId: number) => void;
}) {
  const { t } = useI18n();
  return (
    <article className={`wg-card wg-card-compact ${checking ? "is-row-active" : ""}`.trim()}>
      <div className="wg-card-header" style={{ marginBottom: 8 }}>
        <strong>{node.name}</strong>
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          disabled={checking}
          onClick={() => onCheckNode(node.id)}
        >
          {checking ? t("ip.checking") : t("ip.checkNode")}
        </button>
      </div>
      <div className="wg-form" style={{ gap: 8 }}>
        <div className="wg-kv">
          <span className="wg-small wg-mono">IPv4: {node.public_ipv4 || "—"}</span>
          <NodeIpBadge check={latestByNodeFamily.get(`${node.id}:ipv4`)} checking={checking} />
        </div>
        <div className="wg-kv">
          <span className="wg-small wg-mono">IPv6: {node.public_ipv6 || "—"}</span>
          <NodeIpBadge check={latestByNodeFamily.get(`${node.id}:ipv6`)} checking={checking} />
        </div>
      </div>
    </article>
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
}: {
  nodes: NodeDTO[];
  latestByNodeFamily: Map<string, IPCheckDTO>;
  filteredChecks: IPCheckDTO[];
  checkNodeFilter: string;
  loading: boolean;
  busyKey: string | null;
  onRunChecks: (nodeId?: number) => void;
  onRefresh: () => void;
  onFilterChange: (nextFilter: string) => void;
}) {
  const { t } = useI18n();
  return (
    <section className="wg-card" aria-label={t("ip.healthTitle")}>
      <div className="wg-card-header">
        <div>
          <h2 className="wg-card-title">{t("ip.healthTitle")}</h2>
          <p className="wg-card-subtitle">{t("ip.healthSubtitle")}</p>
        </div>
        <div className="wg-btn-group">
          <button
            type="button"
            className="wg-btn wg-btn-primary wg-btn-sm"
            disabled={busyKey === "check-all"}
            onClick={() => onRunChecks()}
          >
            {busyKey === "check-all" ? t("ip.checking") : t("ip.runChecksAll")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={loading}
            onClick={onRefresh}
          >
            <RefreshIcon size={14} />
            {t("common.refresh")}
          </button>
        </div>
      </div>

      {nodes.length === 0 ? (
        <div className="wg-empty">{t("ip.noNodes")}</div>
      ) : (
        <div className="wg-grid-3" style={{ marginBottom: 14 }}>
          {nodes.map((node) => (
            <NodeHealthCard
              key={node.id}
              node={node}
              latestByNodeFamily={latestByNodeFamily}
              checking={busyKey === "check-all" || busyKey === `check-${node.id}`}
              onCheckNode={(id) => onRunChecks(id)}
            />
          ))}
        </div>
      )}

      <div className="wg-card-header" style={{ marginBottom: 8 }}>
        <h3 className="wg-card-title">{t("ip.historyTitle")}</h3>
        <Select
          ariaLabel={t("ip.filterNodeAria")}
          autoWidth
          value={checkNodeFilter}
          options={[
            { value: "all", label: t("ip.allNodes") },
            ...nodes.map((n) => ({ value: String(n.id), label: n.name }))
          ]}
          onChange={onFilterChange}
        />
      </div>
      {filteredChecks.length === 0 ? (
        <div className="wg-empty">{t("ip.noCheckHistory")}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>{t("ip.colNode")}</th>
                <th>{t("ip.colIpFamily")}</th>
                <th>{t("ip.colPort")}</th>
                <th>{t("ip.colResult")}</th>
                <th>{t("ip.colRtt")}</th>
                <th>{t("ip.colTime")}</th>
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

function buildProviderOptions(
  providers: ProviderDTO[],
  catalog: ProviderDescriptorDTO[],
  emptyLabel: string,
  t: TranslateFn
): SelectOption[] {
  return [
    { value: "", label: emptyLabel },
    ...providers.map((p) => {
      const meta = resolveProviderMeta(p.kind, catalog, t);
      return {
        value: String(p.id),
        label: p.name,
        badge: meta.displayName
      };
    })
  ];
}

export function RotationPlanForm(props: {
  nodes: NodeDTO[];
  ipProviders: ProviderDTO[];
  dnsProviders: ProviderDTO[];
  catalog?: ProviderDescriptorDTO[];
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
}) {
  const { t } = useI18n();
  const catalog = props.catalog ?? BUILTIN_PROVIDER_CATALOG;
  const nodeOptions: SelectOption[] = [
    { value: "", label: t("ip.selectNode") },
    ...props.nodes.map((n) => ({
      value: String(n.id),
      label: n.name,
      badge: n.enabled ? undefined : t("common.disabled")
    }))
  ];
  const vmProviderOptions = buildProviderOptions(
    props.ipProviders,
    catalog,
    t("ip.manualNoProvider"),
    t
  );
  const dnsProviderOptions = buildProviderOptions(
    props.dnsProviders,
    catalog,
    t("ip.noDnsProvider"),
    t
  );

  return (
    <form className="wg-form" onSubmit={props.onSubmit} style={{ marginBottom: 16 }}>
      <div className="wg-grid-4">
        <div className="wg-field">
          <label htmlFor="wg-rot-node">{t("ip.fieldNode")}</label>
          <Select
            id="wg-rot-node"
            required
            placeholder={t("ip.selectNode")}
            value={props.planNodeId}
            options={nodeOptions}
            onChange={props.onPlanNodeIdChange}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-rot-prov">{t("ip.fieldVmProvider")}</label>
          <Select
            id="wg-rot-prov"
            value={props.planProviderId}
            options={vmProviderOptions}
            onChange={props.onPlanProviderIdChange}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-rot-ipv4">{t("ip.fieldNewIpv4")}</label>
          <input
            id="wg-rot-ipv4"
            className="wg-input wg-mono"
            value={props.planNewIpv4}
            disabled={props.canAllocateCloudIp && props.planAllocateIpv4}
            onChange={(e) => props.onPlanNewIpv4Change(e.target.value)}
            placeholder="203.0.113.25"
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-rot-ipv6">{t("ip.fieldNewIpv6")}</label>
          <input
            id="wg-rot-ipv6"
            className="wg-input wg-mono"
            value={props.planNewIpv6}
            disabled={props.canAllocateCloudIp && props.planAllocateIpv6}
            onChange={(e) => props.onPlanNewIpv6Change(e.target.value)}
            placeholder="2001:db8::25"
          />
        </div>
      </div>

      {props.canAllocateCloudIp ? (
        <div className="wg-btn-group">
          <label className="wg-checkbox">
            <input
              id="wg-rot-alloc-v4"
              type="checkbox"
              checked={props.planAllocateIpv4}
              onChange={(e) => props.onToggleAllocateIpv4(e.target.checked)}
            />
            {t("ip.allocateIpv4Label")}
          </label>
          <label className="wg-checkbox">
            <input
              id="wg-rot-alloc-v6"
              type="checkbox"
              checked={props.planAllocateIpv6}
              onChange={(e) => props.onToggleAllocateIpv6(e.target.checked)}
            />
            {t("ip.allocateIpv6Label")}
          </label>
        </div>
      ) : null}

      <div className="wg-filters">
        <Select
          id="wg-rot-dns-prov"
          ariaLabel={t("ip.fieldDnsProvider")}
          autoWidth
          value={props.planDnsProviderId}
          options={dnsProviderOptions}
          onChange={props.onPlanDnsProviderIdChange}
        />
        <input
          aria-label={t("ip.fieldDomain")}
          className="wg-input wg-mono"
          value={props.planDomain}
          onChange={(e) => props.onPlanDomainChange(e.target.value)}
          placeholder={t("ip.fieldDomain")}
        />
        <button type="submit" className="wg-btn wg-btn-primary" disabled={props.submitting}>
          {props.submitting ? t("ip.creatingPlan") : t("ip.createPlan")}
        </button>
      </div>
    </form>
  );
}

function stepLabelForKey(key: IPRotationState, t: TranslateFn): string {
  switch (key) {
    case "planned":
      return t("ip.stepPlan");
    case "gated":
      return t("ip.stepGate");
    case "cutting_over":
      return t("ip.stepCutover");
    case "verifying":
      return t("ip.stepVerify");
    default:
      return t("ip.stepCompleted");
  }
}

function RotationStepper({ state }: { state: IPRotationState }) {
  const { t } = useI18n();
  const rank = rotationStepRank(state);

  return (
    <div className="wg-stepper" aria-label={t("ip.wizardTitle")}>
      {WIZARD_STEPS.map((step, idx) => {
        let cls = "";
        if (state === "failed") {
          cls = idx === 0 ? "is-failed" : "";
        } else if (rank > idx || state === "completed") {
          cls = "is-done";
        } else if (rank === idx) {
          cls = "is-current";
        }
        return (
          <span key={step.key} className={`wg-step ${cls}`}>
            {stepLabelForKey(step.key, t)}
          </span>
        );
      })}
      {state === "failed" ? (
        <span className="wg-step is-failed">{t("ip.stepFailed")}</span>
      ) : null}
      {state === "rolling_back" ? (
        <span className="wg-step is-current">{t("ip.stepRollingBack")}</span>
      ) : null}
      {state === "rolled_back" ? (
        <span className="wg-step is-done">{t("ip.stepRolledBack")}</span>
      ) : null}
    </div>
  );
}

export function ActiveRotationCard({
  rotation,
  busyKey,
  onAction
}: {
  rotation: IPRotationDTO;
  busyKey: string | null;
  onAction: (rot: IPRotationDTO, action: "gate" | "cutover" | "verify" | "rollback") => void;
}) {
  const { t } = useI18n();

  return (
    <div className="wg-card" style={{ marginBottom: 14 }}>
      <div className="wg-card-header">
        <div className="wg-kv">
          <strong>
            {t("ip.rotationTitle", { id: rotation.id, node: rotation.node_name })}
          </strong>
          <span className={`wg-badge ${rotationBadgeClass(rotation.state)}`}>
            {t(`ip.stateLabels.${rotation.state}`)}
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
              {t("ip.actionGate")}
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
              {rotation.state === "cutting_over"
                ? t("ip.actionResumeCutover")
                : t("ip.actionCutover")}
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
              {t("ip.actionVerify")}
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
                ? t("ip.actionResumeRollback")
                : t("ip.actionRollback")}
            </button>
          ) : null}
        </div>
      </div>

      <RotationStepper state={rotation.state} />

      <div className="wg-grid-3" style={{ marginBottom: 12 }}>
        <div className="wg-summary-tile">
          <div className="wg-small wg-muted">{t("ip.colNode")}</div>
          <strong>{rotation.node_name || `#${rotation.node_id}`}</strong>
        </div>
        <div className="wg-summary-tile">
          <div className="wg-small wg-muted">IPv4</div>
          <div className="wg-mono wg-small">
            {rotation.old_ipv4 || "—"} → {rotation.new_ipv4 || "—"}
          </div>
        </div>
        <div className="wg-summary-tile">
          <div className="wg-small wg-muted">IPv6</div>
          <div className="wg-mono wg-small">
            {rotation.old_ipv6 || "—"} → {rotation.new_ipv6 || "—"}
          </div>
        </div>
      </div>

      {rotation.error ? (
        <div className="wg-banner wg-banner-error" role="alert" style={{ marginBottom: 10 }}>
          {rotation.error}
        </div>
      ) : null}

      <details className="wg-details">
        <summary className="wg-details-summary">{t("ip.technicalDetails")}</summary>
        <div className="wg-grid-2" style={{ marginTop: 10 }}>
          <div>
            <div className="wg-small wg-muted" style={{ marginBottom: 4 }}>
              {t("ip.planPayloadLabel")}
            </div>
            <pre>{JSON.stringify(rotation.plan ?? {}, null, 2)}</pre>
          </div>
          <div>
            <div className="wg-small wg-muted" style={{ marginBottom: 4 }}>
              {t("ip.rollbackPayloadLabel")}
            </div>
            <pre>{JSON.stringify(rotation.rollback ?? {}, null, 2)}</pre>
          </div>
        </div>
      </details>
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
  const { t } = useI18n();
  if (rotations.length === 0) {
    return <div className="wg-empty">{t("ip.historyRotationsEmpty")}</div>;
  }

  return (
    <div className="wg-table-wrap">
      <table className="wg-table">
        <thead>
          <tr>
            <th>{t("ip.colId")}</th>
            <th>{t("ip.colNode")}</th>
            <th>{t("common.status")}</th>
            <th>{t("ip.colIpv4Change")}</th>
            <th>{t("ip.colUpdated")}</th>
            <th>{t("ip.colAction")}</th>
          </tr>
        </thead>
        <tbody>
          {rotations.map((rot) => (
            <tr key={rot.id}>
              <td className="wg-mono">#{rot.id}</td>
              <td>{rot.node_name || `#${rot.node_id}`}</td>
              <td>
                <span className={`wg-badge ${rotationBadgeClass(rot.state)}`}>
                  {t(`ip.stateLabels.${rot.state}`)}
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
                  {t("ip.openRotation")}
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function ProviderTable({
  providers,
  catalog,
  emptyLabel,
  busyKey,
  onDelete
}: {
  providers: ProviderDTO[];
  catalog: ProviderDescriptorDTO[];
  emptyLabel: string;
  busyKey: string | null;
  onDelete: (provider: ProviderDTO) => void;
}) {
  const { t } = useI18n();
  if (providers.length === 0) {
    return <div className="wg-empty">{emptyLabel}</div>;
  }
  return (
    <div className="wg-table-wrap">
      <table className="wg-table">
        <thead>
          <tr>
            <th>{t("ip.colProviderName")}</th>
            <th>{t("ip.colProviderKind")}</th>
            <th>{t("ip.colCredentials")}</th>
            <th>{t("ip.colCreated")}</th>
            <th>{t("common.actions")}</th>
          </tr>
        </thead>
        <tbody>
          {providers.map((prov) => {
            const meta = resolveProviderMeta(prov.kind, catalog, t);
            const descriptor = findProviderDescriptor(catalog, prov.kind);
            return (
              <tr key={prov.id}>
                <td>
                  <strong>{prov.name}</strong>
                </td>
                <td>
                  <div className="wg-kv">
                    <span className="wg-badge">{meta.displayName}</span>
                    <span
                      className={
                        meta.source === "plugin" ? "wg-badge wg-badge-info" : "wg-badge"
                      }
                    >
                      {meta.sourceLabel}
                    </span>
                  </div>
                </td>
                <td>
                  <div className="wg-kv">
                    {prov.configured_keys.length === 0 ? (
                      <span className="wg-badge">{t("ip.noCredentialsNeeded")}</span>
                    ) : (
                      prov.configured_keys.map((k) => (
                        <span key={k} className="wg-badge wg-badge-ok">
                          {resolveCredentialChipLabel(k, t, descriptor)}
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
                    {t("common.delete")}
                  </button>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

export function ProvidersSection({
  vmProviders,
  dnsProviders,
  catalog,
  activeProviderTab,
  busyKey,
  onTabChange,
  onOpenCreate,
  onDelete
}: {
  vmProviders: ProviderDTO[];
  dnsProviders: ProviderDTO[];
  catalog: ProviderDescriptorDTO[];
  activeProviderTab: ProviderCategory;
  busyKey: string | null;
  onTabChange: (tab: ProviderCategory) => void;
  onOpenCreate: (category: ProviderCategory) => void;
  onDelete: (provider: ProviderDTO) => void;
}) {
  const { t } = useI18n();
  const isVm = activeProviderTab === "vm";

  return (
    <section className="wg-card" aria-label={t("ip.providersVmTab")}>
      <div className="wg-card-header">
        <div>
          <div className="wg-segmented" role="tablist" aria-label={t("ip.providersVmTab")}>
            <button
              type="button"
              role="tab"
              aria-selected={isVm}
              className={isVm ? "is-active" : ""}
              onClick={() => onTabChange("vm")}
            >
              {t("ip.providersVmTab")} ({vmProviders.length})
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={!isVm}
              className={!isVm ? "is-active" : ""}
              onClick={() => onTabChange("dns")}
            >
              {t("ip.providersDnsTab")} ({dnsProviders.length})
            </button>
          </div>
          <p className="wg-card-subtitle" style={{ marginTop: 8 }}>
            {isVm ? t("ip.providersVmSubtitle") : t("ip.providersDnsSubtitle")}
          </p>
        </div>

        <button
          type="button"
          className="wg-btn wg-btn-primary wg-btn-sm"
          onClick={() => onOpenCreate(activeProviderTab)}
        >
          <PlusIcon size={14} />
          {isVm ? t("ip.addVmProvider") : t("ip.addDnsProvider")}
        </button>
      </div>

      {isVm ? (
        <ProviderTable
          providers={vmProviders}
          catalog={catalog}
          emptyLabel={t("ip.noVmProviders")}
          busyKey={busyKey}
          onDelete={onDelete}
        />
      ) : (
        <ProviderTable
          providers={dnsProviders}
          catalog={catalog}
          emptyLabel={t("ip.noDnsProviders")}
          busyKey={busyKey}
          onDelete={onDelete}
        />
      )}
    </section>
  );
}

function DynamicProviderField({
  field,
  value,
  onChange
}: {
  field: ProviderFieldDTO;
  value: string;
  onChange: (nextVal: string) => void;
}) {
  const { t } = useI18n();
  const inputId = `wg-prov-key-${field.key}`;
  const fieldLabel = resolveProviderFieldLabel(field, t);

  if (field.type === "select") {
    return (
      <div className="wg-field">
        <label htmlFor={inputId}>{fieldLabel}</label>
        <Select
          id={inputId}
          required={field.required}
          placeholder={t("ip.selectOption")}
          value={value}
          options={[
            { value: "", label: t("ip.selectOption") },
            ...(field.options ?? []).map((opt) => ({ value: opt, label: opt }))
          ]}
          onChange={onChange}
        />
      </div>
    );
  }

  const isPassword = field.type === "password" || field.secret;
  return (
    <div className="wg-field">
      <label htmlFor={inputId}>{fieldLabel}</label>
      <input
        id={inputId}
        className="wg-input wg-mono"
        type={isPassword ? "password" : "text"}
        autoComplete={isPassword ? "new-password" : undefined}
        required={field.required}
        placeholder={field.placeholder ?? ""}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    </div>
  );
}

export function ProviderModal({
  open,
  category,
  catalog,
  providerName,
  providerKind,
  providerConfig,
  submitting,
  modalError = null,
  onNameChange,
  onKindChange,
  setProviderConfig,
  onClose,
  onSubmit
}: {
  open: boolean;
  category: ProviderCategory;
  catalog: ProviderDescriptorDTO[];
  providerName: string;
  providerKind: ProviderKind;
  providerConfig: Record<string, string>;
  submitting: boolean;
  modalError?: string | null;
  onNameChange: (val: string) => void;
  onKindChange: (kind: ProviderKind) => void;
  setProviderConfig: Dispatch<SetStateAction<Record<string, string>>>;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  const categoryCatalog = catalogForCategory(catalog, category);
  const selectedDescriptor =
    categoryCatalog.find((d) => d.kind === providerKind) ?? categoryCatalog[0];
  const selectedKind = selectedDescriptor?.kind ?? providerKind;
  const selectedSourceLabel =
    selectedDescriptor?.source === "plugin" ? t("ip.sourcePlugin") : t("ip.sourceBuiltin");

  return (
    <Modal
      open={open}
      title={category === "dns" ? t("ip.modalAddDnsProvider") : t("ip.modalAddVmProvider")}
      onClose={onClose}
    >
      <form className="wg-form" onSubmit={onSubmit}>
        {modalError ? (
          <div className="wg-banner wg-banner-error" role="alert">
            <span>{modalError}</span>
          </div>
        ) : null}
        <div className="wg-form-row">
          <div className="wg-field">
            <label htmlFor="wg-prov-name">{t("ip.fieldProviderName")}</label>
            <input
              id="wg-prov-name"
              className="wg-input"
              required
              value={providerName}
              onChange={(e) => onNameChange(e.target.value)}
              placeholder={category === "dns" ? "cloudflare-main" : "hetzner-eu"}
            />
          </div>
          <div className="wg-field">
            <label htmlFor="wg-prov-kind">{t("ip.fieldProviderKind")}</label>
            <Select
              id="wg-prov-kind"
              value={selectedKind}
              options={categoryCatalog.map((desc) => ({
                value: desc.kind,
                label: desc.display_name,
                badge: desc.source === "plugin" ? t("ip.sourcePlugin") : t("ip.sourceBuiltin")
              }))}
              onChange={(val) => {
                onKindChange(val);
                setProviderConfig({});
              }}
            />
          </div>
        </div>

        {selectedDescriptor ? (
          <div className="wg-nested-panel">
            <div className="wg-kv">
              <strong>{selectedDescriptor.display_name}</strong>
              <span
                className={
                  selectedDescriptor.source === "plugin"
                    ? "wg-badge wg-badge-info"
                    : "wg-badge"
                }
              >
                {selectedSourceLabel}
              </span>
            </div>
            {selectedDescriptor.description ? (
              <p className="wg-card-subtitle" style={{ marginTop: 6 }}>
                {selectedDescriptor.description}
              </p>
            ) : null}
          </div>
        ) : null}

        {(selectedDescriptor?.fields ?? []).map((field) => (
          <DynamicProviderField
            key={field.key}
            field={field}
            value={providerConfig[field.key] ?? ""}
            onChange={(nextVal) =>
              setProviderConfig((prev) => ({
                ...prev,
                [field.key]: nextVal
              }))
            }
          />
        ))}

        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            {t("common.cancel")}
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={submitting}>
            {submitting ? t("common.saving") : t("ip.saveProvider")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
