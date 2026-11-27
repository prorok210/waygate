import { Fragment, type FormEvent } from "react";
import type {
  ChainDTO,
  ChainEgressMode,
  ChainProbeResultDTO,
  GatewayDTO,
  NodeDTO,
  TransitFamily
} from "../api/types";
import { CloseIcon, PlusIcon, RefreshIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { Select } from "../components/Select";
import { useI18n } from "../i18n";
import { formatRtt } from "../utils/format";
import {
  missingTransitIpField,
  type ChainFormState,
  type ChainHopFormItem
} from "./chainsHelpers";
import { formatNodeRole } from "./nodesAuditHelpers";

function formatEgressSummary(
  chain: ChainDTO,
  gatewayById: Map<number, GatewayDTO>,
  t: ReturnType<typeof useI18n>["t"]
) {
  if (chain.egress_mode === "gateway") {
    const gwName =
      chain.gateway_id != null
        ? (gatewayById.get(chain.gateway_id)?.name ?? `#${chain.gateway_id}`)
        : "—";
    return (
      <div className="wg-kv">
        <span className="wg-badge wg-badge-info">{t("chains.egressGateway")}</span>
        <span className="wg-small wg-mono">{gwName}</span>
      </div>
    );
  }
  if (chain.egress_mode === "blackhole") {
    return <span className="wg-badge wg-badge-danger">{t("chains.egressBlackhole")}</span>;
  }
  return <span className="wg-badge wg-badge-ok">{t("chains.egressDirect")}</span>;
}

export function ChainProbeResultCard({
  result,
  chains = [],
  onClose
}: {
  result: ChainProbeResultDTO | null;
  chains?: ChainDTO[];
  onClose: () => void;
}) {
  const { t } = useI18n();
  if (!result) {
    return null;
  }
  const chainName =
    chains.find((c) => c.id === result.chain_id)?.name ?? `#${result.chain_id}`;
  return (
    <section
      id="wg-chain-probe-result"
      className="wg-card"
      aria-label={t("chains.probeResultTitle", { name: chainName })}
    >
      <div className="wg-card-header">
        <div className="wg-kv">
          <h3 className="wg-card-title">
            {t("chains.probeResultTitle", { name: chainName })}
          </h3>
          <span className={`wg-badge ${result.ok ? "wg-badge-ok" : "wg-badge-danger"}`}>
            {result.ok ? t("chains.probeOverallOk") : t("chains.probeOverallFail")}
          </span>
        </div>
        <button type="button" className="wg-btn wg-btn-sm" onClick={onClose}>
          <CloseIcon size={14} />
          {t("common.close")}
        </button>
      </div>

      {result.error ? (
        <div className="wg-banner wg-banner-error" role="alert" style={{ marginBottom: 12 }}>
          <span>{result.error}</span>
        </div>
      ) : null}

      {result.hops.length > 0 ? (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>{t("chains.colRoute")}</th>
                <th>{t("chains.hopFieldFamily")}</th>
                <th>{t("upstreams.colTarget")}</th>
                <th>{t("upstreams.colProbe")}</th>
              </tr>
            </thead>
            <tbody>
              {result.hops.map((hop, idx) => (
                <tr key={`${hop.from_node_id}-${hop.to_node_id}-${idx}`}>
                  <td>
                    {hop.from_node_name || `#${hop.from_node_id}`} →{" "}
                    {hop.to_node_name || `#${hop.to_node_id}`}
                  </td>
                  <td>
                    <span className="wg-badge">{hop.transit_family}</span>
                  </td>
                  <td className="wg-mono wg-small">{hop.target || "—"}</td>
                  <td className="wg-small">
                    {hop.skipped ? (
                      <span className="wg-badge wg-badge-info">
                        {t("chains.probeSkipped")}
                      </span>
                    ) : hop.ok ? (
                      <span className="wg-badge wg-badge-ok">
                        {t("upstreams.probeOk", { rtt: formatRtt(hop.rtt_ms) })}
                      </span>
                    ) : (
                      <div>
                        <span className="wg-badge wg-badge-danger">
                          {t("chains.probeOverallFail")}
                        </span>
                        {hop.error ? <div className="wg-muted">{hop.error}</div> : null}
                      </div>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}

      {result.gateway_probe ? (
        <div className="wg-nested-panel" style={{ marginTop: 12 }}>
          <div className="wg-kv">
            <strong>{t("chains.probeGatewayLabel")}:</strong>
            {result.gateway_probe.ok ? (
              <span className="wg-badge wg-badge-ok">
                {t("upstreams.probeOk", { rtt: formatRtt(result.gateway_probe.rtt_ms) })}
                {result.gateway_probe.egress_ip ? ` · ${result.gateway_probe.egress_ip}` : ""}
              </span>
            ) : (
              <span className="wg-badge wg-badge-danger">
                {result.gateway_probe.error || t("chains.probeOverallFail")}
              </span>
            )}
          </div>
        </div>
      ) : null}
    </section>
  );
}

function ChainRow({
  chain,
  gatewayById,
  busyKey,
  onProbe,
  onEdit,
  onDelete
}: {
  chain: ChainDTO;
  gatewayById: Map<number, GatewayDTO>;
  busyKey: string | null;
  onProbe: (chain: ChainDTO) => void;
  onEdit: (chain: ChainDTO) => void;
  onDelete: (chain: ChainDTO) => void;
}) {
  const { t } = useI18n();
  const sortedHops = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  return (
    <tr>
      <td>
        <div className="wg-kv">
          <strong>{chain.name}</strong>
          <span className={`wg-badge ${chain.enabled ? "wg-badge-ok" : "wg-badge-warn"}`}>
            {chain.enabled ? t("common.enabled") : t("common.disabled")}
          </span>
          {chain.legacy_slot !== null ? (
            <span className="wg-badge">
              {t("chains.legacySlotBadge", { slot: chain.legacy_slot })}
            </span>
          ) : null}
        </div>
        {chain.label ? <div className="wg-small wg-muted">{chain.label}</div> : null}
      </td>
      <td className="wg-small">
        <div className="wg-kv">
          {sortedHops.map((hop, idx) => (
            <Fragment key={`${chain.id}-hop-${hop.hop_order}`}>
              {idx > 0 ? (
                <span className="wg-muted">
                  → <span className="wg-badge">{hop.transit_family}</span> →
                </span>
              ) : null}
              <strong className="wg-mono">{hop.node_name || `#${hop.node_id}`}</strong>
            </Fragment>
          ))}
        </div>
        <div className="wg-small wg-muted" style={{ marginTop: 3 }}>
          {chain.entry_port > 0
            ? t("chains.entryPortBadge", { port: chain.entry_port })
            : t("chains.entryPortDefault")}
        </div>
      </td>
      <td>{formatEgressSummary(chain, gatewayById, t)}</td>
      <td>
        <div className="wg-btn-group">
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            aria-label={`${t("chains.probeButton")} (${chain.name})`}
            disabled={busyKey === `probe-${chain.id}`}
            onClick={() => onProbe(chain)}
          >
            {busyKey === `probe-${chain.id}`
              ? t("chains.probingButton")
              : t("chains.probeButton")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            aria-label={`${t("common.edit")} (${chain.name})`}
            onClick={() => onEdit(chain)}
          >
            {t("common.edit")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-danger wg-btn-sm"
            aria-label={`${t("common.delete")} (${chain.name})`}
            disabled={busyKey === `del-${chain.id}`}
            onClick={() => onDelete(chain)}
          >
            {t("common.delete")}
          </button>
        </div>
      </td>
    </tr>
  );
}

export function ChainsTableSection({
  chains,
  gateways,
  loading,
  busyKey,
  onRefresh,
  onCreate,
  onProbe,
  onEdit,
  onDelete
}: {
  chains: ChainDTO[];
  gateways: GatewayDTO[];
  loading: boolean;
  busyKey: string | null;
  onRefresh: () => void;
  onCreate: () => void;
  onProbe: (chain: ChainDTO) => void;
  onEdit: (chain: ChainDTO) => void;
  onDelete: (chain: ChainDTO) => void;
}) {
  const { t } = useI18n();
  const gatewayById = new Map(gateways.map((g) => [g.id, g]));

  return (
    <section className="wg-card" aria-label={t("chains.title")}>
      <div className="wg-card-header">
        <div>
          <h2 className="wg-card-title">{t("chains.title")}</h2>
          <p className="wg-card-subtitle">{t("chains.subtitle")}</p>
        </div>
        <div className="wg-btn-group">
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={loading}
            onClick={onRefresh}
          >
            <RefreshIcon size={14} />
            {t("common.refresh")}
          </button>
          <button
            id="wg-chain-add-btn"
            type="button"
            className="wg-btn wg-btn-primary wg-btn-sm"
            onClick={onCreate}
          >
            <PlusIcon size={14} />
            {t("chains.createChain")}
          </button>
        </div>
      </div>

      {chains.length === 0 ? (
        <div className="wg-empty">{t("chains.noChains")}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>{t("chains.colChain")}</th>
                <th>{t("chains.colRoute")}</th>
                <th>{t("chains.colEgress")}</th>
                <th>{t("chains.colActions")}</th>
              </tr>
            </thead>
            <tbody>
              {chains.map((chain) => (
                <ChainRow
                  key={chain.id}
                  chain={chain}
                  gatewayById={gatewayById}
                  busyKey={busyKey}
                  onProbe={onProbe}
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

function ChainHopEditorRow({
  idx,
  hop,
  canRemove,
  nodes,
  onUpdateHop,
  onRemoveHop
}: {
  idx: number;
  hop: ChainHopFormItem;
  canRemove: boolean;
  nodes: NodeDTO[];
  onUpdateHop: (idx: number, next: ChainHopFormItem) => void;
  onRemoveHop: (idx: number) => void;
}) {
  const { t } = useI18n();
  const selectedNode = nodes.find((n) => String(n.id) === hop.node_id);
  const missingIp = idx > 0 ? missingTransitIpField(selectedNode, hop.transit_family) : null;

  return (
    <div className="wg-nested-panel wg-form" style={{ gap: 8 }}>
      <div className="wg-card-header" style={{ marginBottom: 0 }}>
        <div className="wg-kv">
          <strong>{t("chains.hopOrderLabel", { index: idx + 1 })}</strong>
          {idx === 0 ? (
            <span className="wg-badge wg-badge-info">{t("chains.hopEntryBadge")}</span>
          ) : null}
        </div>
        <button
          id={`wg-chain-hop-${idx}-remove`}
          type="button"
          className="wg-btn wg-btn-danger wg-btn-sm"
          disabled={!canRemove}
          onClick={() => onRemoveHop(idx)}
        >
          {t("chains.removeHop")}
        </button>
      </div>

      <div className={idx > 0 ? "wg-form-row" : undefined}>
        <div className="wg-field">
          <label htmlFor={`wg-chain-hop-${idx}-node`}>{t("chains.hopFieldNode")}</label>
          <Select
            id={`wg-chain-hop-${idx}-node`}
            required
            placeholder={t("chains.selectNode")}
            value={hop.node_id}
            options={[
              { value: "", label: t("chains.selectNode") },
              ...nodes.map((n) => ({
                value: String(n.id),
                label: n.name,
                badge: n.enabled ? formatNodeRole(n.role, t) : t("common.disabled")
              }))
            ]}
            onChange={(val) =>
              onUpdateHop(idx, {
                ...hop,
                node_id: val,
                transit_uuid: val === hop.node_id ? hop.transit_uuid : ""
              })
            }
          />
        </div>

        {idx > 0 ? (
          <div className="wg-field">
            <label htmlFor={`wg-chain-hop-${idx}-family`}>{t("chains.hopFieldFamily")}</label>
            <Select
              id={`wg-chain-hop-${idx}-family`}
              value={hop.transit_family}
              options={[
                { value: "ipv4", label: t("chains.familyIpv4") },
                { value: "ipv6", label: t("chains.familyIpv6") },
                { value: "wg0", label: t("chains.familyWg0") }
              ]}
              onChange={(val) =>
                onUpdateHop(idx, { ...hop, transit_family: val as TransitFamily })
              }
            />
          </div>
        ) : null}
      </div>

      {missingIp ? (
        <div className="wg-banner wg-banner-warn" role="status">
          <span>{t("chains.missingTransitIpWarn", { field: missingIp })}</span>
        </div>
      ) : null}
    </div>
  );
}

function ChainBaseFields({
  form,
  gateways,
  onChange
}: {
  form: ChainFormState;
  gateways: GatewayDTO[];
  onChange: (next: ChainFormState) => void;
}) {
  const { t } = useI18n();
  return (
    <>
      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-chain-name">{t("chains.fieldName")}</label>
          <input
            id="wg-chain-name"
            className="wg-input"
            required
            maxLength={128}
            value={form.name}
            onChange={(e) => onChange({ ...form, name: e.target.value })}
            placeholder={t("chains.fieldNamePlaceholder")}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-chain-label">{t("chains.fieldLabel")}</label>
          <input
            id="wg-chain-label"
            className="wg-input"
            maxLength={64}
            value={form.label}
            onChange={(e) => onChange({ ...form, label: e.target.value })}
            placeholder={t("chains.fieldLabelPlaceholder")}
          />
        </div>
      </div>

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-chain-entry-port">{t("chains.fieldEntryPort")}</label>
          <input
            id="wg-chain-entry-port"
            className="wg-input"
            type="number"
            min={0}
            max={65535}
            step={1}
            value={form.entry_port}
            onChange={(e) => onChange({ ...form, entry_port: e.target.value })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-chain-egress-mode">{t("chains.fieldEgressMode")}</label>
          <Select
            id="wg-chain-egress-mode"
            value={form.egress_mode}
            options={[
              { value: "direct", label: t("chains.egressDirect") },
              { value: "gateway", label: t("chains.egressGateway") },
              { value: "blackhole", label: t("chains.egressBlackhole") }
            ]}
            onChange={(val) => {
              const nextMode = val as ChainEgressMode;
              onChange({
                ...form,
                egress_mode: nextMode,
                gateway_id: nextMode === "gateway" ? form.gateway_id : ""
              });
            }}
          />
        </div>
      </div>

      {form.egress_mode === "gateway" ? (
        <div className="wg-field">
          <label htmlFor="wg-chain-gateway">{t("chains.fieldGateway")}</label>
          <Select
            id="wg-chain-gateway"
            required
            placeholder={t("chains.selectGateway")}
            value={form.gateway_id}
            options={[
              { value: "", label: t("chains.selectGateway") },
              ...gateways.map((gw) => ({
                value: String(gw.id),
                label: gw.name,
                badge: gw.protocol
              }))
            ]}
            onChange={(val) => onChange({ ...form, gateway_id: val })}
          />
        </div>
      ) : null}
    </>
  );
}

export function ChainFormModal({
  open,
  form,
  nodes,
  gateways,
  saving,
  modalError,
  onChange,
  onClose,
  onSubmit
}: {
  open: boolean;
  form: ChainFormState;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  saving: boolean;
  modalError: string | null;
  onChange: (next: ChainFormState) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  const isCreate = form.id === null;

  function updateHop(idx: number, nextHop: ChainHopFormItem) {
    onChange({
      ...form,
      hops: form.hops.map((h, i) => (i === idx ? nextHop : h))
    });
  }

  function removeHop(idx: number) {
    if (form.hops.length <= 1) {
      return;
    }
    onChange({
      ...form,
      hops: form.hops.filter((_, i) => i !== idx)
    });
  }

  function addHop() {
    if (form.hops.length >= 4) {
      return;
    }
    onChange({
      ...form,
      hops: [...form.hops, { node_id: "", transit_family: "ipv4", transit_uuid: "" }]
    });
  }

  return (
    <Modal
      open={open}
      wide={true}
      title={isCreate ? t("chains.modalCreate") : t("chains.modalEdit", { name: form.name })}
      onClose={onClose}
    >
      <form className="wg-form" onSubmit={onSubmit}>
        {modalError ? (
          <div className="wg-banner wg-banner-error" role="alert">
            <span>{modalError}</span>
          </div>
        ) : null}

        <ChainBaseFields form={form} gateways={gateways} onChange={onChange} />

        <div className="wg-card-header" style={{ marginBottom: 0 }}>
          <strong>{t("chains.hopsTitle")}</strong>
          <button
            id="wg-chain-add-hop"
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={form.hops.length >= 4}
            onClick={addHop}
          >
            <PlusIcon size={14} />
            {t("chains.addHop")}
          </button>
        </div>

        {form.hops.map((hop, idx) => (
          <ChainHopEditorRow
            key={idx}
            idx={idx}
            hop={hop}
            canRemove={form.hops.length > 1}
            nodes={nodes}
            onUpdateHop={updateHop}
            onRemoveHop={removeHop}
          />
        ))}

        <label className="wg-checkbox">
          <input
            id="wg-chain-enabled"
            type="checkbox"
            checked={form.enabled}
            onChange={(e) => onChange({ ...form, enabled: e.target.checked })}
          />
          {t("chains.fieldEnabled")}
        </label>

        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            {t("common.cancel")}
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
            {saving ? t("common.saving") : t("chains.saveChain")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
