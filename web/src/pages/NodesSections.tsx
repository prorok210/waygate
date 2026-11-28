import type { Dispatch, FormEvent, SetStateAction } from "react";
import type { ClientTransport, NodeDTO, RealityMode } from "../api/types";
import { KeyIcon, PlusIcon, RefreshIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { Select } from "../components/Select";
import { useI18n } from "../i18n";
import { formatDateTime, shortHash } from "../utils/format";
import type { NodeFormState } from "./nodesAuditHelpers";

interface NodesTableSectionProps {
  nodes: NodeDTO[];
  loading: boolean;
  busyKey: string | null;
  onRefresh: () => void;
  onCreateNode: () => void;
  onSync: (node: NodeDTO) => void;
  onRestart: (node: NodeDTO) => void;
  onEdit: (node: NodeDTO) => void;
  onDelete: (node: NodeDTO) => void;
}

function NodeAddressesCell({ node }: { node: NodeDTO }) {
  const { t } = useI18n();
  const hasPublicIp = Boolean(node.public_ipv4 || node.public_ipv6);
  return (
    <td className="wg-small wg-mono">
      <div>{node.agent_addr}</div>
      <div className="wg-sub-endpoint-row">
        {node.public_domain ? (
          <>
            <span className="wg-muted">{t("nodes.subEndpointDomainLabel")}</span>
            <span
              className="wg-badge wg-badge-info"
              title={t("nodes.subEndpointDomainTooltip")}
            >
              {node.public_domain}
            </span>
          </>
        ) : hasPublicIp ? (
          <span
            className="wg-badge wg-badge-warn"
            title={t("nodes.subEndpointFallbackIpTooltip")}
          >
            {t("nodes.subEndpointFallbackIp")}
          </span>
        ) : (
          <span className="wg-badge">{t("nodes.subEndpointUnset")}</span>
        )}
      </div>
      {node.public_ipv4 ? <div>v4: {node.public_ipv4}</div> : null}
      {node.public_ipv6 ? (
        <div>
          v6: {node.public_ipv6}{" "}
          {node.publish_ipv6 ? (
            <span className="wg-badge wg-badge-ok">{t("nodes.publishIpv6Badge")}</span>
          ) : null}
        </div>
      ) : null}
      {node.wg_ip ? <div>wg: {node.wg_ip}</div> : null}
    </td>
  );
}

function NodeTableRow({
  node,
  busyKey,
  onSync,
  onRestart,
  onEdit,
  onDelete
}: {
  node: NodeDTO;
  busyKey: string | null;
  onSync: (node: NodeDTO) => void;
  onRestart: (node: NodeDTO) => void;
  onEdit: (node: NodeDTO) => void;
  onDelete: (node: NodeDTO) => void;
}) {
  const { t } = useI18n();
  const clientTransport = node.client_transport ?? "xhttp";

  return (
    <tr>
      <td>
        <div className="wg-kv">
          <strong>{node.name}</strong>
          <span className={`wg-badge ${node.enabled ? "wg-badge-ok" : "wg-badge-warn"}`}>
            {node.enabled ? t("common.enabled") : t("common.disabled")}
          </span>
        </div>
        {node.host_label_base ? (
          <div className="wg-small wg-muted">
            {t("nodes.hostLabelPrefix", { label: node.host_label_base })}
          </div>
        ) : null}
      </td>
      <NodeAddressesCell node={node} />
      <td className="wg-small">
        <div className="wg-kv">
          <span className="wg-badge">
            {node.reality_mode === "self_steal"
              ? t("nodes.realitySelfSteal")
              : t("nodes.realityExternal")}
          </span>
          <span className={`wg-badge ${clientTransport === "vision" ? "wg-badge-info" : ""}`}>
            {clientTransport}
          </span>
        </div>
        <div className="wg-mono" style={{ marginTop: 3 }}>
          SNI: {node.reality_sni || "—"}
        </div>
        {node.reality_mode === "external" && node.reality_dest ? (
          <div className="wg-mono wg-muted">{node.reality_dest}</div>
        ) : null}
      </td>
      <td className="wg-small wg-mono">
        <div>{node.last_xray_version || "—"}</div>
        <div className="wg-muted">{shortHash(node.last_config_hash)}</div>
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
            {t("nodes.syncButton")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={busyKey === `restart-${node.id}`}
            onClick={() => onRestart(node)}
          >
            {t("nodes.restartButton")}
          </button>
          <button type="button" className="wg-btn wg-btn-sm" onClick={() => onEdit(node)}>
            {t("common.edit")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-danger wg-btn-sm"
            disabled={busyKey === `del-${node.id}`}
            onClick={() => onDelete(node)}
          >
            {t("common.delete")}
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
  onRefresh,
  onCreateNode,
  onSync,
  onRestart,
  onEdit,
  onDelete
}: NodesTableSectionProps) {
  const { t } = useI18n();

  return (
    <section className="wg-card" aria-label={t("nodes.title")}>
      <div className="wg-card-header">
        <div>
          <h2 className="wg-card-title">{t("nodes.title")}</h2>
          <p className="wg-card-subtitle">{t("nodes.subtitle")}</p>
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
            type="button"
            className="wg-btn wg-btn-primary wg-btn-sm"
            onClick={onCreateNode}
          >
            <PlusIcon size={14} />
            {t("nodes.addNode")}
          </button>
        </div>
      </div>

      {nodes.length === 0 ? (
        <div className="wg-empty">{t("nodes.noNodes")}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>{t("nodes.colNode")}</th>
                <th>{t("nodes.colNetwork")}</th>
                <th>{t("nodes.colReality")}</th>
                <th>{t("nodes.colEngine")}</th>
                <th>{t("nodes.colLastSeen")}</th>
                <th>{t("nodes.colActions")}</th>
              </tr>
            </thead>
            <tbody>
              {nodes.map((node) => (
                <NodeTableRow
                  key={node.id}
                  node={node}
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

interface NodeFormFieldsProps {
  nodeForm: NodeFormState;
  setNodeForm: Dispatch<SetStateAction<NodeFormState>>;
}

function NodeNetworkAddressFields({
  nodeForm,
  setNodeForm
}: {
  nodeForm: NodeFormState;
  setNodeForm: Dispatch<SetStateAction<NodeFormState>>;
}) {
  const { t } = useI18n();
  const canCopySni =
    nodeForm.reality_mode === "self_steal" &&
    Boolean(nodeForm.reality_sni.trim()) &&
    nodeForm.public_domain.trim() !== nodeForm.reality_sni.trim();

  return (
    <>
      <div className="wg-domain-callout">
        <div className="wg-field-label-row">
          <label htmlFor="wg-node-domain">{t("nodes.fieldPublicDomain")}</label>
          <span className="wg-badge wg-badge-info">{t("nodes.domainRecommendedBadge")}</span>
        </div>
        <div className="wg-field-inline">
          <input
            id="wg-node-domain"
            className="wg-input wg-mono"
            value={nodeForm.public_domain}
            onChange={(e) => setNodeForm({ ...nodeForm, public_domain: e.target.value })}
            placeholder={t("nodes.fieldPublicDomainPlaceholder")}
          />
          {canCopySni ? (
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              onClick={() =>
                setNodeForm({ ...nodeForm, public_domain: nodeForm.reality_sni.trim() })
              }
            >
              {t("nodes.copyFromSni")}
            </button>
          ) : null}
        </div>
        <span className="wg-field-hint">{t("nodes.fieldPublicDomainHint")}</span>
      </div>

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-node-agent">{t("nodes.fieldAgentAddr")}</label>
          <input
            id="wg-node-agent"
            className="wg-input wg-mono"
            required
            value={nodeForm.agent_addr}
            onChange={(e) => setNodeForm({ ...nodeForm, agent_addr: e.target.value })}
            placeholder="10.250.0.2:9223"
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-node-wgip">{t("nodes.fieldWgIp")}</label>
          <input
            id="wg-node-wgip"
            className="wg-input wg-mono"
            value={nodeForm.wg_ip}
            onChange={(e) => setNodeForm({ ...nodeForm, wg_ip: e.target.value })}
            placeholder="10.250.0.2"
          />
        </div>
      </div>

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-node-ipv4">{t("nodes.fieldIpv4")}</label>
          <input
            id="wg-node-ipv4"
            className="wg-input wg-mono"
            value={nodeForm.public_ipv4}
            onChange={(e) => setNodeForm({ ...nodeForm, public_ipv4: e.target.value })}
            placeholder="198.51.100.10"
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-node-ipv6">{t("nodes.fieldIpv6")}</label>
          <input
            id="wg-node-ipv6"
            className="wg-input wg-mono"
            value={nodeForm.public_ipv6}
            onChange={(e) => setNodeForm({ ...nodeForm, public_ipv6: e.target.value })}
            placeholder="2001:db8::10"
          />
        </div>
      </div>

      <label className="wg-checkbox">
        <input
          id="wg-node-publish-ipv6"
          type="checkbox"
          checked={nodeForm.publish_ipv6}
          onChange={(e) => setNodeForm({ ...nodeForm, publish_ipv6: e.target.checked })}
        />
        {t("nodes.fieldPublishIpv6")}
      </label>
    </>
  );
}

function NodeIdentityAndNetworkFields({ nodeForm, setNodeForm }: NodeFormFieldsProps) {
  const { t } = useI18n();
  return (
    <>
      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-node-name">{t("nodes.fieldName")}</label>
          <input
            id="wg-node-name"
            className="wg-input"
            required
            value={nodeForm.name}
            onChange={(e) => setNodeForm({ ...nodeForm, name: e.target.value })}
            placeholder={t("nodes.fieldNamePlaceholder")}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-node-transport">{t("nodes.fieldTransport")}</label>
          <Select
            id="wg-node-transport"
            value={nodeForm.client_transport}
            options={[
              { value: "xhttp", label: t("nodes.transportXhttp") },
              { value: "vision", label: t("nodes.transportVision") }
            ]}
            onChange={(val) =>
              setNodeForm({
                ...nodeForm,
                client_transport: val as ClientTransport
              })
            }
          />
        </div>
      </div>

      <NodeNetworkAddressFields nodeForm={nodeForm} setNodeForm={setNodeForm} />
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
  const { t } = useI18n();
  return (
    <>
      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-node-rmode">{t("nodes.fieldRealityMode")}</label>
          <Select
            id="wg-node-rmode"
            value={nodeForm.reality_mode}
            options={[
              { value: "self_steal", label: t("nodes.realitySelfSteal") },
              { value: "external", label: t("nodes.realityExternal") }
            ]}
            onChange={(val) => setNodeForm({ ...nodeForm, reality_mode: val as RealityMode })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-node-sni">{t("nodes.fieldRealitySni")}</label>
          <input
            id="wg-node-sni"
            className="wg-input wg-mono"
            value={nodeForm.reality_sni}
            onChange={(e) => setNodeForm({ ...nodeForm, reality_sni: e.target.value })}
            placeholder="node.example.com"
          />
        </div>
      </div>

      <div className="wg-form-row">
        {nodeForm.reality_mode === "external" ? (
          <div className="wg-field">
            <label htmlFor="wg-node-dest">{t("nodes.fieldRealityDest")}</label>
            <input
              id="wg-node-dest"
              className="wg-input wg-mono"
              required={nodeForm.reality_mode === "external"}
              value={nodeForm.reality_dest}
              onChange={(e) => setNodeForm({ ...nodeForm, reality_dest: e.target.value })}
              placeholder="example.com:443"
            />
          </div>
        ) : (
          <div className="wg-field">
            <label htmlFor="wg-node-cover">{t("nodes.fieldCoverPort")}</label>
            <input
              id="wg-node-cover"
              className="wg-input"
              type="number"
              min={1}
              max={65535}
              step={1}
              value={nodeForm.cover_tls_port}
              onChange={(e) => setNodeForm({ ...nodeForm, cover_tls_port: e.target.value })}
            />
          </div>
        )}
        <div className="wg-field">
          <label htmlFor="wg-node-label">{t("nodes.fieldHostLabel")}</label>
          <input
            id="wg-node-label"
            className="wg-input"
            value={nodeForm.host_label_base}
            onChange={(e) => setNodeForm({ ...nodeForm, host_label_base: e.target.value })}
            placeholder={t("nodes.fieldHostLabelPlaceholder")}
          />
        </div>
      </div>

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-node-direct">{t("nodes.fieldDirectPort")}</label>
          <input
            id="wg-node-direct"
            className="wg-input"
            type="number"
            min={1}
            max={65535}
            step={1}
            value={nodeForm.direct_port}
            onChange={(e) => setNodeForm({ ...nodeForm, direct_port: e.target.value })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-node-transit">{t("nodes.fieldTransitPort")}</label>
          <input
            id="wg-node-transit"
            className="wg-input"
            type="number"
            min={1}
            max={65535}
            step={1}
            value={nodeForm.transit_port}
            onChange={(e) => setNodeForm({ ...nodeForm, transit_port: e.target.value })}
          />
        </div>
      </div>

      <div className="wg-card-header" style={{ marginBottom: 0 }}>
        <span className="wg-small wg-muted">{t("nodes.realityKeysTitle")}</span>
        <button
          type="button"
          className="wg-btn wg-btn-info wg-btn-sm"
          disabled={keygenBusy || saving}
          onClick={onGenerateKeys}
        >
          <KeyIcon size={14} />
          {keygenBusy ? t("nodes.generatingKeys") : t("nodes.generateKeys")}
        </button>
      </div>
    </>
  );
}

export function NodeFormModal({
  open,
  nodeForm,
  keygenBusy,
  saving,
  modalError,
  modalNotice,
  setNodeForm,
  onGenerateKeys,
  onClose,
  onSubmit
}: {
  open: boolean;
  nodeForm: NodeFormState;
  keygenBusy: boolean;
  saving: boolean;
  modalError: string | null;
  modalNotice: string | null;
  setNodeForm: Dispatch<SetStateAction<NodeFormState>>;
  onGenerateKeys: () => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();

  return (
    <Modal
      open={open}
      title={
        nodeForm.id === null
          ? t("nodes.modalCreate")
          : t("nodes.modalEdit", { name: nodeForm.name })
      }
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

        <NodeIdentityAndNetworkFields nodeForm={nodeForm} setNodeForm={setNodeForm} />

        <NodeRealityAndPortsFields
          nodeForm={nodeForm}
          setNodeForm={setNodeForm}
          keygenBusy={keygenBusy}
          saving={saving}
          onGenerateKeys={onGenerateKeys}
        />

        <div className="wg-form-row">
          <div className="wg-field">
            <label htmlFor="wg-node-pubkey">{t("nodes.fieldPublicKey")}</label>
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
            <label htmlFor="wg-node-sid">{t("nodes.fieldShortId")}</label>
            <input
              id="wg-node-sid"
              className="wg-input wg-mono"
              value={nodeForm.reality_short_id}
              onChange={(e) => setNodeForm({ ...nodeForm, reality_short_id: e.target.value })}
            />
          </div>
        </div>

        <div className="wg-field">
          <label htmlFor="wg-node-privkey">{t("nodes.fieldPrivateKey")}</label>
          <input
            id="wg-node-privkey"
            className="wg-input wg-mono"
            type="password"
            autoComplete="new-password"
            value={nodeForm.reality_private_key}
            onChange={(e) => setNodeForm({ ...nodeForm, reality_private_key: e.target.value })}
          />
        </div>

        <div className="wg-btn-group">
          <label className="wg-checkbox">
            <input
              id="wg-node-sni-mux"
              type="checkbox"
              checked={nodeForm.behind_sni_mux}
              onChange={(e) => setNodeForm({ ...nodeForm, behind_sni_mux: e.target.checked })}
            />
            {t("nodes.fieldBehindSniMux")}
          </label>
          <label className="wg-checkbox">
            <input
              id="wg-node-enabled"
              type="checkbox"
              checked={nodeForm.enabled}
              onChange={(e) => setNodeForm({ ...nodeForm, enabled: e.target.checked })}
            />
            {t("nodes.fieldEnabled")}
          </label>
        </div>

        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            {t("common.cancel")}
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
            {saving ? t("common.saving") : t("common.save")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
