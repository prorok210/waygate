import { Fragment, type FormEvent } from "react";
import type { ChainDTO, ChainEgressMode, GatewayDTO, NodeDTO } from "../api/types";
import { GlobeIcon, PlusIcon, RefreshIcon, ServerIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { Select } from "../components/Select";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import { ChainPuzzleBuilder } from "./ChainPuzzleBuilder";
import { formatChainHopLabel, getUsedGatewayIds, type ChainFormState } from "./chainsHelpers";

export { ChainProbeResultCard } from "./ChainProbeCard";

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
        </div>
        {chain.label ? <div className="wg-small wg-muted">{chain.label}</div> : null}
      </td>
      <td className="wg-small">
        <div className="wg-kv">
          {sortedHops.map((hop, idx) => (
            <Fragment key={`${chain.id}-hop-${hop.hop_order}`}>
              {idx > 0 ? (
                <span className="wg-muted">
                  →{" "}
                  <span
                    className={`wg-badge ${hop.transit_family === "auto" ? "wg-badge-purple" : ""}`}
                  >
                    {hop.transit_family}
                  </span>{" "}
                  →
                </span>
              ) : null}
              <span
                className={`wg-chain-hop-pill ${hop.kind === "gateway" ? "is-gateway" : "is-node"}`}
              >
                {hop.kind === "gateway" ? <GlobeIcon size={12} /> : <ServerIcon size={12} />}
                <strong className="wg-mono">{formatChainHopLabel(hop)}</strong>
              </span>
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
  const toast = useToast();
  const usedInHops = getUsedGatewayIds(form.hops, "direct", "").hopIds;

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
                badge: usedInHops.has(String(gw.id)) ? t("chains.badgeInChain") : gw.protocol
              }))
            ]}
            onChange={(val) => {
              if (val && usedInHops.has(val)) {
                toast.warning(t("chains.errGatewayConflictsEgress"));
                return;
              }
              onChange({ ...form, gateway_id: val });
            }}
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

  return (
    <Modal
      open={open}
      extraWide={true}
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

        <ChainPuzzleBuilder
          form={form}
          nodes={nodes}
          gateways={gateways}
          onChange={onChange}
        />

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
