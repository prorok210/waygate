import type { Dispatch, FormEvent, SetStateAction } from "react";
import type {
  ClientTransport,
  NodeDTO,
  ProviderDTO,
  RealityMode,
  TransitTransport
} from "../api/types";
import { KeyIcon, PlusIcon, RefreshIcon } from "../components/Icons";
import { InlineActivityBadge } from "../components/InlineActivity";
import { Modal } from "../components/Modal";
import { Select } from "../components/Select";
import { useI18n } from "../i18n";
import { formatDateTime, shortHash } from "../utils/format";
import {
  buildNodeProviderSelectOptions,
  filterProvidersByCategory,
  findProviderNameById,
  handleClickableRowKeyDown
} from "./nodeDetailHelpers";
import type { NodeFormState } from "./nodesAuditHelpers";

interface NodesTableSectionProps {
  nodes: NodeDTO[];
  providers?: ProviderDTO[];
  loading: boolean;
  busyKey: string | null;
  onRefresh: () => void;
  onCreateNode: () => void;
  onOpenDetail: (node: NodeDTO) => void;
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

function NodeRowActionsCell({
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
  return (
    <td onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()}>
      <div className="wg-btn-group">
        <button
          type="button"
          className="wg-btn wg-btn-info wg-btn-sm"
          disabled={busyKey === `sync-${node.id}`}
          onClick={(e) => {
            e.stopPropagation();
            onSync(node);
          }}
        >
          {t("nodes.syncButton")}
        </button>
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          disabled={busyKey === `restart-${node.id}`}
          onClick={(e) => {
            e.stopPropagation();
            onRestart(node);
          }}
        >
          {t("nodes.restartButton")}
        </button>
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          onClick={(e) => {
            e.stopPropagation();
            onEdit(node);
          }}
        >
          {t("common.edit")}
        </button>
        <button
          type="button"
          className="wg-btn wg-btn-danger wg-btn-sm"
          disabled={busyKey === `del-${node.id}`}
          onClick={(e) => {
            e.stopPropagation();
            onDelete(node);
          }}
        >
          {t("common.delete")}
        </button>
      </div>
    </td>
  );
}

export function NodeTransportBadges({
  clientTransport,
  transitTransport,
  className
}: {
  clientTransport?: ClientTransport;
  transitTransport?: TransitTransport;
  className?: string;
}) {
  const { t } = useI18n();
  const client = clientTransport ?? "xhttp";
  const transit = transitTransport ?? "xhttp";
  return (
    <div className={`wg-transport-badges ${className ?? ""}`.trim()}>
      <span
        className={`wg-badge wg-transport-badge ${client === "vision" ? "wg-badge-info" : ""}`.trim()}
        title={t("nodes.fieldClientTransportHint")}
      >
        <span className="wg-transport-badge-key">{t("nodes.badgeClientTransportLabel")}</span>{" "}
        <span className="wg-mono">{client}</span>
      </span>
      <span
        className={`wg-badge wg-transport-badge ${transit === "vision" ? "wg-badge-purple" : ""}`.trim()}
        title={t("nodes.fieldTransitTransportHint")}
      >
        <span className="wg-transport-badge-key">{t("nodes.badgeTransitTransportLabel")}</span>{" "}
        <span className="wg-mono">{transit}</span>
      </span>
    </div>
  );
}

function NodeTableRow({
  node,
  providers,
  busyKey,
  onOpenDetail,
  onSync,
  onRestart,
  onEdit,
  onDelete
}: {
  node: NodeDTO;
  providers: ProviderDTO[];
  busyKey: string | null;
  onOpenDetail: (node: NodeDTO) => void;
  onSync: (node: NodeDTO) => void;
  onRestart: (node: NodeDTO) => void;
  onEdit: (node: NodeDTO) => void;
  onDelete: (node: NodeDTO) => void;
}) {
  const { t } = useI18n();
  const ipProviderName = findProviderNameById(providers, node.ip_provider_id);
  const dnsProviderName = findProviderNameById(providers, node.dns_provider_id);
  const isSyncing = busyKey === `sync-${node.id}`;
  const isRestarting = busyKey === `restart-${node.id}`;
  const isBusy = isSyncing || isRestarting;

  return (
    <tr
      tabIndex={0}
      className={`wg-node-row ${isBusy ? "is-row-active" : ""}`.trim()}
      aria-label={t("nodes.openDetailAria", { name: node.name })}
      onClick={() => onOpenDetail(node)}
      onKeyDown={(event) => handleClickableRowKeyDown(event, () => onOpenDetail(node))}
    >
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
        {ipProviderName || dnsProviderName ? (
          <div className="wg-kv" style={{ marginTop: 4 }}>
            {ipProviderName ? (
              <span className="wg-badge wg-badge-info">
                {t("nodes.badgeIpProvider", { name: ipProviderName })}
              </span>
            ) : null}
            {dnsProviderName ? (
              <span className="wg-badge">
                {t("nodes.badgeDnsProvider", { name: dnsProviderName })}
              </span>
            ) : null}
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
        </div>
        <NodeTransportBadges
          clientTransport={node.client_transport}
          transitTransport={node.transit_transport}
        />
        <div className="wg-mono" style={{ marginTop: 4 }}>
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
        {isBusy ? (
          <InlineActivityBadge
            label={isSyncing ? t("nodes.syncingStatus") : t("nodes.restartingStatus")}
          />
        ) : (
          <div>{formatDateTime(node.last_seen_at)}</div>
        )}
        {node.last_error ? (
          <div style={{ color: "var(--danger)" }}>{node.last_error}</div>
        ) : null}
      </td>
      <NodeRowActionsCell
        node={node}
        busyKey={busyKey}
        onSync={onSync}
        onRestart={onRestart}
        onEdit={onEdit}
        onDelete={onDelete}
      />
    </tr>
  );
}

export function NodesTableSection({
  nodes,
  providers = [],
  loading,
  busyKey,
  onRefresh,
  onCreateNode,
  onOpenDetail,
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
        <>
          <p className="wg-small wg-muted" style={{ marginTop: 0, marginBottom: 10 }}>
            {t("nodes.clickRowHint")}
          </p>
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
                    providers={providers}
                    busyKey={busyKey}
                    onOpenDetail={onOpenDetail}
                    onSync={onSync}
                    onRestart={onRestart}
                    onEdit={onEdit}
                    onDelete={onDelete}
                  />
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </section>
  );
}

interface NodeFormFieldsProps {
  nodeForm: NodeFormState;
  setNodeForm: Dispatch<SetStateAction<NodeFormState>>;
  providers?: ProviderDTO[];
}

function NodeDnsProviderFields({
  nodeForm,
  setNodeForm,
  providers = []
}: NodeFormFieldsProps) {
  const { t } = useI18n();
  const dnsProviders = filterProvidersByCategory(providers, "dns");
  const dnsOptions = buildNodeProviderSelectOptions(dnsProviders, t("nodes.noDnsProvider"));

  return (
    <>
      <div className="wg-form-row" style={{ marginTop: 8 }}>
        <div className="wg-field">
          <label htmlFor="wg-node-dns-provider">{t("nodes.fieldDnsProvider")}</label>
          <Select
            id="wg-node-dns-provider"
            value={nodeForm.dns_provider_id}
            options={dnsOptions}
            onChange={(val) =>
              setNodeForm({
                ...nodeForm,
                dns_provider_id: val,
                ...(val === ""
                  ? { dns_meta_zone_id: "", dns_meta_record_name: "", dns_meta_extra: {} }
                  : {})
              })
            }
          />
        </div>
        {nodeForm.dns_provider_id !== "" ? (
          <div className="wg-field">
            <label htmlFor="wg-node-dns-zone">{t("nodes.fieldDnsMetaZoneId")}</label>
            <input
              id="wg-node-dns-zone"
              className="wg-input wg-mono"
              value={nodeForm.dns_meta_zone_id}
              onChange={(e) => setNodeForm({ ...nodeForm, dns_meta_zone_id: e.target.value })}
              placeholder="zone-id"
            />
          </div>
        ) : null}
      </div>

      {nodeForm.dns_provider_id !== "" ? (
        <div className="wg-field" style={{ marginTop: 6 }}>
          <label htmlFor="wg-node-dns-record">{t("nodes.fieldDnsMetaRecordName")}</label>
          <input
            id="wg-node-dns-record"
            className="wg-input wg-mono"
            value={nodeForm.dns_meta_record_name}
            onChange={(e) =>
              setNodeForm({ ...nodeForm, dns_meta_record_name: e.target.value })
            }
            placeholder={nodeForm.public_domain || "node.example.com"}
          />
        </div>
      ) : null}
    </>
  );
}

function NodeNetworkAddressFields({
  nodeForm,
  setNodeForm,
  providers = []
}: NodeFormFieldsProps) {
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

        <NodeDnsProviderFields
          nodeForm={nodeForm}
          setNodeForm={setNodeForm}
          providers={providers}
        />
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

function NodeIdentityAndNetworkFields({
  nodeForm,
  setNodeForm,
  providers = []
}: NodeFormFieldsProps) {
  const { t } = useI18n();
  const transportOptions = [
    { value: "xhttp", label: t("nodes.transportXhttp") },
    { value: "vision", label: t("nodes.transportVision") }
  ];
  return (
    <>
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

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-node-transport">{t("nodes.fieldTransport")}</label>
          <Select
            id="wg-node-transport"
            value={nodeForm.client_transport}
            options={transportOptions}
            onChange={(val) =>
              setNodeForm({
                ...nodeForm,
                client_transport: val as ClientTransport
              })
            }
          />
          <span className="wg-field-hint">{t("nodes.fieldClientTransportHint")}</span>
        </div>
        <div className="wg-field">
          <label htmlFor="wg-node-transit-transport">{t("nodes.fieldTransitTransport")}</label>
          <Select
            id="wg-node-transit-transport"
            value={nodeForm.transit_transport}
            options={transportOptions}
            onChange={(val) =>
              setNodeForm({
                ...nodeForm,
                transit_transport: val as TransitTransport
              })
            }
          />
          <span className="wg-field-hint">{t("nodes.fieldTransitTransportHint")}</span>
        </div>
      </div>

      <NodeNetworkAddressFields
        nodeForm={nodeForm}
        setNodeForm={setNodeForm}
        providers={providers}
      />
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

function NodeIpProviderBindingFields({
  nodeForm,
  setNodeForm,
  providers = []
}: NodeFormFieldsProps) {
  const { t } = useI18n();
  const vmProviders = filterProvidersByCategory(providers, "vm");
  const vmOptions = buildNodeProviderSelectOptions(vmProviders, t("nodes.noIpProvider"));

  return (
    <div className="wg-nested-panel">
      <div className="wg-field" style={{ marginBottom: 8 }}>
        <label htmlFor="wg-node-ip-provider">{t("nodes.fieldIpProvider")}</label>
        <Select
          id="wg-node-ip-provider"
          value={nodeForm.ip_provider_id}
          options={vmOptions}
          onChange={(val) =>
            setNodeForm({
              ...nodeForm,
              ip_provider_id: val,
              ...(val === ""
                ? {
                    ip_meta_server_id: "",
                    ip_meta_location: "",
                    ip_meta_primary_ip_id: "",
                    ip_meta_ip_type: "",
                    ip_meta_extra: {}
                  }
                : {})
            })
          }
        />
      </div>

      {nodeForm.ip_provider_id !== "" ? (
        <>
          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-node-ip-server-id">{t("nodes.fieldIpMetaServerId")}</label>
              <input
                id="wg-node-ip-server-id"
                className="wg-input wg-mono"
                value={nodeForm.ip_meta_server_id}
                onChange={(e) =>
                  setNodeForm({ ...nodeForm, ip_meta_server_id: e.target.value })
                }
                placeholder="123456"
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-node-ip-location">{t("nodes.fieldIpMetaLocation")}</label>
              <input
                id="wg-node-ip-location"
                className="wg-input wg-mono"
                value={nodeForm.ip_meta_location}
                onChange={(e) =>
                  setNodeForm({ ...nodeForm, ip_meta_location: e.target.value })
                }
                placeholder="fsn1-dc14"
              />
            </div>
          </div>

          <div className="wg-form-row" style={{ marginTop: 8 }}>
            <div className="wg-field">
              <label htmlFor="wg-node-ip-primary-id">
                {t("nodes.fieldIpMetaPrimaryIpId")}
              </label>
              <input
                id="wg-node-ip-primary-id"
                className="wg-input wg-mono"
                value={nodeForm.ip_meta_primary_ip_id}
                onChange={(e) =>
                  setNodeForm({ ...nodeForm, ip_meta_primary_ip_id: e.target.value })
                }
                placeholder="987654"
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-node-ip-type">{t("nodes.fieldIpMetaIpType")}</label>
              <Select
                id="wg-node-ip-type"
                value={nodeForm.ip_meta_ip_type}
                options={[
                  { value: "", label: t("nodes.ipTypeAuto") },
                  { value: "primary", label: t("nodes.ipTypePrimary") },
                  { value: "floating", label: t("nodes.ipTypeFloating") }
                ]}
                onChange={(val) => setNodeForm({ ...nodeForm, ip_meta_ip_type: val })}
              />
            </div>
          </div>
        </>
      ) : null}

      <span className="wg-field-hint" style={{ display: "block", marginTop: 6 }}>
        {t("nodes.providerMetaHint")}
      </span>
    </div>
  );
}

export function NodeFormModal({
  open,
  nodeForm,
  providers = [],
  keygenBusy,
  saving,
  modalError,
  setNodeForm,
  onGenerateKeys,
  onClose,
  onSubmit
}: {
  open: boolean;
  nodeForm: NodeFormState;
  providers?: ProviderDTO[];
  keygenBusy: boolean;
  saving: boolean;
  modalError: string | null;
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

        <NodeIdentityAndNetworkFields
          nodeForm={nodeForm}
          setNodeForm={setNodeForm}
          providers={providers}
        />

        <NodeIpProviderBindingFields
          nodeForm={nodeForm}
          setNodeForm={setNodeForm}
          providers={providers}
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
