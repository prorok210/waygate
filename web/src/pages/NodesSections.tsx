import { useMemo, useState, type Dispatch, type FormEvent, type SetStateAction } from "react";
import type {
  ClientTransport,
  CoreSettingsDTO,
  CoreSpecDTO,
  NodeDTO,
  NodeSummaryMetric,
  ProviderDTO,
  RealityMode,
  TransitTransport
} from "../api/types";
import { DropdownMenu, type DropdownMenuItem } from "../components/DropdownMenu";
import {
  ActivityIcon,
  AlertIcon,
  EditIcon,
  KeyIcon,
  PlusIcon,
  RefreshIcon,
  SearchIcon
} from "../components/Icons";
import { InlineActivityBadge } from "../components/InlineActivity";
import { Modal } from "../components/Modal";
import { Select } from "../components/Select";
import { useI18n } from "../i18n";
import { formatDateTime, shortHash } from "../utils/format";
import { resolveNodeCoreType } from "./chainsHelpers";
import { resolveCoreDisplayName } from "./nodeCoreHelpers";
import {
  buildCoreSelectOptions,
  buildNodeProviderSelectOptions,
  calcMemoryUsagePct,
  filterProvidersByCategory,
  findProviderNameById,
  formatNodeCoreBadge,
  handleClickableRowKeyDown,
  meterTone,
  resolveEffectiveCoresList,
  resolveNodeSyncStatus,
  type CoreSwitchCompatibilityResult
} from "./nodeDetailHelpers";
import {
  countNodesByStatus,
  filterNodesList,
  resolveNodeHealthState,
  type NodeFormState,
  type NodeStatusFilter
} from "./nodesAuditHelpers";

interface NodesTableSectionProps {
  nodes: NodeDTO[];
  cores?: CoreSpecDTO[];
  providers?: ProviderDTO[];
  metricsById?: ReadonlyMap<number, NodeSummaryMetric>;
  selectedNodeId?: number | null;
  loading: boolean;
  busyKey: string | null;
  onRefresh: () => void;
  onCreateNode: () => void;
  onOpenDetail: (node: NodeDTO) => void;
  onOpenCoreConfig?: (node: NodeDTO) => void;
  onSync: (node: NodeDTO) => void;
  onRestart: (node: NodeDTO) => void;
  onEdit: (node: NodeDTO) => void;
  onDelete: (node: NodeDTO) => void;
}

const EMPTY_METRICS_MAP: ReadonlyMap<number, NodeSummaryMetric> = new Map();

function NodeEndpointCell({ node }: { node: NodeDTO }) {
  const { t } = useI18n();
  const hasPublicIp = Boolean(node.public_ipv4 || node.public_ipv6);
  const subParts: string[] = [];
  if (node.public_ipv4) {
    subParts.push(node.public_ipv4);
  }
  if (node.wg_ip) {
    subParts.push(`wg: ${node.wg_ip}`);
  }
  if (node.public_ipv6) {
    subParts.push(node.public_ipv6);
  }
  if (subParts.length === 0 && node.agent_addr) {
    subParts.push(node.agent_addr);
  }

  return (
    <td className="wg-mono" title={node.agent_addr}>
      <div className="wg-infra-endpoint-cell">
        <div className="wg-infra-endpoint-primary">
          {node.public_domain ? (
            <>
              <span className="wg-muted">{t("nodes.subEndpointDomainLabel")}</span>
              <span title={t("nodes.subEndpointDomainTooltip")}>{node.public_domain}</span>
            </>
          ) : hasPublicIp ? (
            <span
              className="wg-infra-pill is-warn"
              title={t("nodes.subEndpointFallbackIpTooltip")}
            >
              {t("nodes.subEndpointFallbackIp")}
            </span>
          ) : (
            <span className="wg-infra-pill">{t("nodes.subEndpointUnset")}</span>
          )}
        </div>
        <div className="wg-infra-endpoint-sub">
          {subParts.map((part) => (
            <span key={part}>{part}</span>
          ))}
          {node.public_ipv6 && node.publish_ipv6 ? (
            <span className="wg-infra-pill is-healthy">{t("nodes.publishIpv6Badge")}</span>
          ) : null}
        </div>
      </div>
    </td>
  );
}

function NodeMetersCell({ metric }: { metric?: NodeSummaryMetric }) {
  if (!metric) {
    return (
      <td className="wg-mono wg-small wg-muted" aria-label="CPU / RAM">
        —
      </td>
    );
  }
  const cpuPct = Number.isFinite(metric.cpu_pct)
    ? Math.min(100, Math.max(0, metric.cpu_pct))
    : 0;
  const ramPct = calcMemoryUsagePct(metric.mem_used_bytes, metric.mem_total_bytes);

  return (
    <td>
      <div className="wg-infra-meters-cell wg-mono wg-tabular">
        <div className="wg-infra-meter-row">
          <span className="wg-infra-meter-label">CPU</span>
          <div className="wg-infra-meter-track">
            <div
              className={`wg-infra-meter-fill ${meterTone(cpuPct)}`.trim()}
              style={{ width: `${cpuPct}%` }}
            />
          </div>
          <span className="wg-infra-meter-val">{Math.round(cpuPct)}%</span>
        </div>
        <div className="wg-infra-meter-row">
          <span className="wg-infra-meter-label">RAM</span>
          <div className="wg-infra-meter-track">
            <div
              className={`wg-infra-meter-fill is-ram ${meterTone(ramPct)}`.trim()}
              style={{ width: `${ramPct}%` }}
            />
          </div>
          <span className="wg-infra-meter-val">{Math.round(ramPct)}%</span>
        </div>
      </div>
    </td>
  );
}

function NodeRowActionsCell({
  node,
  busyKey,
  onOpenCoreConfig,
  onSync,
  onRestart,
  onEdit,
  onDelete
}: {
  node: NodeDTO;
  busyKey: string | null;
  onOpenCoreConfig?: (node: NodeDTO) => void;
  onSync: (node: NodeDTO) => void;
  onRestart: (node: NodeDTO) => void;
  onEdit: (node: NodeDTO) => void;
  onDelete: (node: NodeDTO) => void;
}) {
  const { t } = useI18n();
  const items: DropdownMenuItem[] = [
    ...(onOpenCoreConfig
      ? [
          {
            id: `core-config-${node.id}`,
            label: t("nodes.detail.tabCoreConfig"),
            icon: <KeyIcon size={13} />,
            onSelect: () => onOpenCoreConfig(node)
          }
        ]
      : []),
    {
      id: `sync-${node.id}`,
      label: t("nodes.syncButton"),
      icon: <RefreshIcon size={13} />,
      disabled: busyKey === `sync-${node.id}`,
      onSelect: () => onSync(node)
    },
    {
      id: `restart-${node.id}`,
      label: t("nodes.restartButton"),
      icon: <ActivityIcon size={13} />,
      disabled: busyKey === `restart-${node.id}`,
      onSelect: () => onRestart(node)
    },
    {
      id: `edit-${node.id}`,
      label: t("common.edit"),
      icon: <EditIcon size={13} />,
      onSelect: () => onEdit(node)
    },
    {
      id: `delete-${node.id}`,
      label: t("common.delete"),
      danger: true,
      dividerBefore: true,
      disabled: busyKey === `del-${node.id}`,
      onSelect: () => onDelete(node)
    }
  ];

  const menuAriaLabel = `${t("common.moreActions")} (${node.name}): ${onOpenCoreConfig ? `${t("nodes.detail.tabCoreConfig")}, ` : ""}${t("nodes.syncButton")}, ${t("nodes.restartButton")}, ${t("common.edit")}, ${t("common.delete")}`;

  return (
    <td
      className="wg-infra-actions-col"
      onClick={(e) => e.stopPropagation()}
      onKeyDown={(e) => e.stopPropagation()}
    >
      <DropdownMenu items={items} ariaLabel={menuAriaLabel} />
    </td>
  );
}

function NodeIdentityCell({
  node,
  providers,
  health
}: {
  node: NodeDTO;
  providers: ProviderDTO[];
  health: ReturnType<typeof resolveNodeHealthState>;
}) {
  const { t } = useI18n();
  const ipProviderName = findProviderNameById(providers, node.ip_provider_id);
  const dnsProviderName = findProviderNameById(providers, node.dns_provider_id);

  return (
    <td>
      <div className="wg-infra-node-cell">
        <div className="wg-infra-node-head">
          <span className={`wg-infra-dot is-${health}`} aria-hidden="true" />
          <strong className="wg-mono wg-infra-node-name">{node.name}</strong>
          {!node.enabled ? (
            <span className="wg-infra-pill is-warn">{t("common.disabled")}</span>
          ) : health === "degraded" ? (
            <span className="wg-infra-pill is-warn">{t("nodes.filterDegraded")}</span>
          ) : null}
        </div>
        {node.host_label_base || ipProviderName || dnsProviderName ? (
          <div className="wg-infra-node-meta">
            {node.host_label_base ? <span>{node.host_label_base}</span> : null}
            {ipProviderName ? (
              <span className="wg-infra-provider-chip">
                {t("nodes.badgeIpProvider", { name: ipProviderName })}
              </span>
            ) : null}
            {dnsProviderName ? (
              <span className="wg-infra-provider-chip">
                {t("nodes.badgeDnsProvider", { name: dnsProviderName })}
              </span>
            ) : null}
          </div>
        ) : null}
      </div>
    </td>
  );
}

function NodeTransportCell({ node, cores }: { node: NodeDTO; cores?: CoreSpecDTO[] }) {
  const { t } = useI18n();
  const coreBadge = formatNodeCoreBadge(node, cores);
  return (
    <td>
      <div className="wg-infra-sni-cell">
        <div className="wg-infra-sni-tags">
          <span
            className={`wg-core-type-badge ${coreBadge.isHaproxy ? "is-haproxy" : ""}`.trim()}
            data-core-badge={coreBadge.coreType}
          >
            {coreBadge.label}
          </span>
          {coreBadge.isHaproxy ? (
            <span className="wg-infra-proto-tag">{t("nodes.coreL4Submeta")}</span>
          ) : (
            <>
              <NodeTransportBadges
                clientTransport={node.client_transport}
                transitTransport={node.transit_transport}
                className="wg-detail-transport-badges"
              />
              <span className="wg-infra-proto-tag">
                {node.reality_mode === "self_steal" ? "Self-steal" : "External"}
              </span>
            </>
          )}
        </div>
        {coreBadge.isHaproxy ? (
          <div className="wg-mono wg-infra-sni-host">
            {node.public_domain || node.agent_addr || "—"}
          </div>
        ) : (
          <>
            <div className="wg-mono wg-infra-sni-host">{node.reality_sni || "—"}</div>
            {node.reality_mode === "external" && node.reality_dest ? (
              <div className="wg-mono wg-small wg-muted">{node.reality_dest}</div>
            ) : null}
          </>
        )}
      </div>
    </td>
  );
}

function NodeXrayCell({
  node,
  isSyncing,
  isRestarting
}: {
  node: NodeDTO;
  isSyncing: boolean;
  isRestarting: boolean;
}) {
  const { t } = useI18n();
  const isBusy = isSyncing || isRestarting;
  const syncStatus = resolveNodeSyncStatus(node, t, isSyncing, isRestarting);
  const coreVersion = node.last_core_version || node.last_xray_version || "—";
  return (
    <td>
      <div className="wg-infra-xray-cell">
        <div className="wg-infra-xray-ver wg-mono">
          <span>{coreVersion}</span>
          {node.last_config_hash ? (
            <span className="wg-small wg-muted">{shortHash(node.last_config_hash, 8)}</span>
          ) : null}
        </div>
        <div className="wg-infra-xray-sub">
          <span
            className={`wg-infra-pill is-${syncStatus.tone}`}
            data-testid={`wg-node-sync-status-${node.id}`}
          >
            {syncStatus.label}
          </span>
          {node.config_mode && node.config_mode !== "managed" ? (
            <span className="wg-infra-proto-tag">
              {t("nodes.configModeBadge", { mode: node.config_mode })}
            </span>
          ) : null}
          {isBusy ? (
            <InlineActivityBadge
              label={isSyncing ? t("nodes.syncingStatus") : t("nodes.restartingStatus")}
              compact
            />
          ) : (
            <span>{formatDateTime(node.last_seen_at)}</span>
          )}
        </div>
        {node.last_error ? (
          <div className="wg-infra-xray-err" title={node.last_error}>
            {node.last_error}
          </div>
        ) : null}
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
  cores,
  providers,
  metric,
  selected,
  busyKey,
  onOpenDetail,
  onOpenCoreConfig,
  onSync,
  onRestart,
  onEdit,
  onDelete
}: {
  node: NodeDTO;
  cores?: CoreSpecDTO[];
  providers: ProviderDTO[];
  metric?: NodeSummaryMetric;
  selected: boolean;
  busyKey: string | null;
  onOpenDetail: (node: NodeDTO) => void;
  onOpenCoreConfig?: (node: NodeDTO) => void;
  onSync: (node: NodeDTO) => void;
  onRestart: (node: NodeDTO) => void;
  onEdit: (node: NodeDTO) => void;
  onDelete: (node: NodeDTO) => void;
}) {
  const { t } = useI18n();
  const isSyncing = busyKey === `sync-${node.id}`;
  const isRestarting = busyKey === `restart-${node.id}`;
  const isBusy = isSyncing || isRestarting;
  const health = resolveNodeHealthState(node, metric);
  const rowClasses = [
    "wg-node-row",
    isBusy ? "is-row-active" : "",
    selected ? "is-selected" : ""
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <tr
      tabIndex={0}
      className={rowClasses}
      aria-label={t("nodes.openDetailAria", { name: node.name })}
      onClick={() => onOpenDetail(node)}
      onKeyDown={(event) => handleClickableRowKeyDown(event, () => onOpenDetail(node))}
    >
      <NodeIdentityCell node={node} providers={providers} health={health} />
      <NodeEndpointCell node={node} />
      <NodeTransportCell node={node} cores={cores} />
      <NodeMetersCell metric={metric} />
      <NodeXrayCell node={node} isSyncing={isSyncing} isRestarting={isRestarting} />
      <NodeRowActionsCell
        node={node}
        busyKey={busyKey}
        onOpenCoreConfig={onOpenCoreConfig}
        onSync={onSync}
        onRestart={onRestart}
        onEdit={onEdit}
        onDelete={onDelete}
      />
    </tr>
  );
}

function NodesFilterToolbar({
  searchQuery,
  statusFilter,
  statusCounts,
  onSearchChange,
  onStatusChange
}: {
  searchQuery: string;
  statusFilter: NodeStatusFilter;
  statusCounts: Record<NodeStatusFilter, number>;
  onSearchChange: (val: string) => void;
  onStatusChange: (val: NodeStatusFilter) => void;
}) {
  const { t } = useI18n();
  const filterOptions: Array<{ value: NodeStatusFilter; label: string }> = [
    { value: "all", label: t("nodes.filterAll") },
    { value: "online", label: t("nodes.filterOnline") },
    { value: "degraded", label: t("nodes.filterDegraded") },
    { value: "disabled", label: t("common.disabled") }
  ];

  return (
    <div className="wg-infra-toolbar">
      <div className="wg-infra-toolbar-left">
        <div className="wg-infra-search-wrap">
          <SearchIcon size={13} className="wg-infra-search-icon" />
          <input
            id="wg-nodes-search"
            type="search"
            className="wg-infra-search-input"
            value={searchQuery}
            onChange={(e) => onSearchChange(e.target.value)}
            placeholder={t("nodes.searchPlaceholder")}
            aria-label={t("nodes.searchAria")}
          />
        </div>
        <div className="wg-infra-seg" role="group" aria-label={t("nodes.filterAria")}>
          {filterOptions.map((opt) => (
            <button
              key={opt.value}
              type="button"
              aria-pressed={statusFilter === opt.value}
              className={`wg-infra-seg-btn ${statusFilter === opt.value ? "is-active" : ""}`.trim()}
              onClick={() => onStatusChange(opt.value)}
            >
              <span>{opt.label}</span>
              <span className="wg-infra-seg-count wg-tabular">{statusCounts[opt.value]}</span>
            </button>
          ))}
        </div>
      </div>
      <span className="wg-small wg-muted">{t("nodes.clickRowHint")}</span>
    </div>
  );
}

export function NodesTableSection({
  nodes,
  cores,
  providers = [],
  metricsById = EMPTY_METRICS_MAP,
  selectedNodeId = null,
  loading,
  busyKey,
  onRefresh,
  onCreateNode,
  onOpenDetail,
  onOpenCoreConfig,
  onSync,
  onRestart,
  onEdit,
  onDelete
}: NodesTableSectionProps) {
  const { t } = useI18n();
  const [searchQuery, setSearchQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState<NodeStatusFilter>("all");

  const statusCounts = useMemo(
    () => countNodesByStatus(nodes, metricsById),
    [nodes, metricsById]
  );
  const filteredNodes = useMemo(
    () => filterNodesList(nodes, providers, metricsById, searchQuery, statusFilter),
    [nodes, providers, metricsById, searchQuery, statusFilter]
  );

  return (
    <div className="wg-infra-page">
      <section className="wg-card wg-infra-table-card" aria-label={t("nodes.title")}>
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
              className="wg-btn wg-btn-primary wg-infra-cta-primary wg-btn-sm"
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
            <NodesFilterToolbar
              searchQuery={searchQuery}
              statusFilter={statusFilter}
              statusCounts={statusCounts}
              onSearchChange={setSearchQuery}
              onStatusChange={setStatusFilter}
            />

            {filteredNodes.length === 0 ? (
              <div className="wg-empty">{t("nodes.noFilterMatches")}</div>
            ) : (
              <div className="wg-table-wrap">
                <table className="wg-table wg-infra-table">
                  <thead>
                    <tr>
                      <th>{t("nodes.colNode")}</th>
                      <th>{t("nodes.colEndpointIp")}</th>
                      <th>{t("nodes.colReality")}</th>
                      <th>CPU / RAM</th>
                      <th>{t("nodes.colEngine")}</th>
                      <th className="wg-infra-actions-col">{t("nodes.colActions")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {filteredNodes.map((node) => (
                      <NodeTableRow
                        key={node.id}
                        node={node}
                        cores={cores}
                        providers={providers}
                        metric={metricsById.get(node.id)}
                        selected={selectedNodeId === node.id}
                        busyKey={busyKey}
                        onOpenDetail={onOpenDetail}
                        onOpenCoreConfig={onOpenCoreConfig}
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
          </>
        )}
      </section>
    </div>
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

export function CoreSwitchCompatibilityBanners({
  compat,
  cores
}: {
  compat: CoreSwitchCompatibilityResult;
  cores?: CoreSpecDTO[];
}) {
  const { t } = useI18n();
  if (!compat.changed) {
    return null;
  }
  const fromLabel = resolveCoreDisplayName(compat.fromCore, cores);
  const toLabel = resolveCoreDisplayName(compat.toCore, cores);

  if (!compat.compatible) {
    return (
      <div
        className="wg-banner wg-banner-error"
        role="alert"
        data-testid="wg-core-switch-conflict"
      >
        <div className="wg-banner-content" style={{ alignItems: "flex-start" }}>
          <AlertIcon size={15} />
          <div>
            <div>
              {t("nodes.coreSwitchChainConflict", {
                to: toLabel,
                chains: compat.conflictingChains.map((c) => c.chainName).join(", ")
              })}
            </div>
            <ul className="wg-core-validation-list">
              {compat.conflictingChains.map((c) => (
                <li key={c.chainId}>
                  <strong>{c.chainName}:</strong> {c.reason}
                </li>
              ))}
            </ul>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div
      className="wg-banner wg-banner-warn"
      role="status"
      data-testid="wg-core-switch-warning"
    >
      <div className="wg-banner-content" style={{ alignItems: "flex-start" }}>
        <AlertIcon size={15} />
        <div>
          <div>
            {t("nodes.coreSwitchWarnNotice", {
              from: fromLabel,
              to: toLabel
            })}
          </div>
          {compat.affectedChains.length > 0 ? (
            <div className="wg-small" style={{ marginTop: 4 }}>
              {t("nodes.coreSwitchAffectedChains", {
                chains: compat.affectedChains.join(", ")
              })}
            </div>
          ) : null}
        </div>
      </div>
    </div>
  );
}

function CoreCapabilityPills({ spec }: { spec: CoreSpecDTO }) {
  const { t } = useI18n();
  const caps: Array<{ enabled: boolean; label: string }> = [
    {
      enabled: spec.capabilities.supports_client_termination,
      label: t("nodes.coresTab.capTermination")
    },
    { enabled: spec.capabilities.supports_l4_passthrough, label: t("nodes.coresTab.capL4") },
    {
      enabled: spec.capabilities.supports_live_user_sync,
      label: t("nodes.coresTab.capLiveUsers")
    },
    {
      enabled: spec.capabilities.supports_traffic_stats,
      label: t("nodes.coresTab.capTrafficStats")
    },
    {
      enabled: spec.capabilities.supports_graceful_reload,
      label: t("nodes.coresTab.capGracefulReload")
    },
    {
      enabled: spec.capabilities.supports_raw_template,
      label: t("nodes.coresTab.capRawTemplate")
    }
  ];
  return (
    <div className="wg-infra-core-caps">
      {caps
        .filter((c) => c.enabled)
        .map((c) => (
          <span key={c.label} className="wg-infra-provider-chip">
            {c.label}
          </span>
        ))}
    </div>
  );
}

function CoreDriverCard({
  spec,
  coreNodes,
  onOpenCoreConfig
}: {
  spec: CoreSpecDTO;
  coreNodes: NodeDTO[];
  onOpenCoreConfig: (node: NodeDTO) => void;
}) {
  const { t } = useI18n();
  const isHaproxy = spec.type === "haproxy";
  return (
    <article className="wg-infra-core-card" data-core-card={spec.type}>
      <div className="wg-infra-core-card-head">
        <div className="wg-infra-node-head">
          <span className={`wg-core-type-badge ${isHaproxy ? "is-haproxy" : ""}`.trim()}>
            {spec.display_name}
          </span>
          <span className="wg-infra-pill is-neutral wg-tabular">
            {t("nodes.coresTab.nodesCount", { count: coreNodes.length })}
          </span>
        </div>
      </div>

      <div className="wg-infra-core-card-meta wg-mono">
        <span>
          {t("nodes.coresTab.configFormatLabel")}: {spec.config_format}
        </span>
        <span>·</span>
        <span>
          {t("nodes.coresTab.templateFormatLabel")}: {spec.template_format}
        </span>
      </div>

      <CoreCapabilityPills spec={spec} />

      <div className="wg-infra-core-nodes">
        {coreNodes.length === 0 ? (
          <span className="wg-small wg-muted">{t("nodes.coresTab.noNodesForCore")}</span>
        ) : (
          coreNodes.map((n) => {
            const syncStatus = resolveNodeSyncStatus(n, t);
            return (
              <div key={n.id} className="wg-infra-core-node-row">
                <div className="wg-infra-node-head">
                  <span className="wg-mono wg-infra-node-name">{n.name}</span>
                  <span className={`wg-infra-pill is-${syncStatus.tone}`}>
                    {syncStatus.label}
                  </span>
                </div>
                <button
                  id={`wg-cores-jump-node-${n.id}`}
                  type="button"
                  className="wg-btn wg-btn-sm"
                  onClick={() => onOpenCoreConfig(n)}
                >
                  {t("nodes.coresTab.configureCoreBtn")}
                </button>
              </div>
            );
          })
        )}
      </div>
    </article>
  );
}

function NodeCoreMatrixCard({
  nodes,
  effectiveCores,
  onOpenCoreConfig
}: {
  nodes: NodeDTO[];
  effectiveCores: CoreSpecDTO[];
  onOpenCoreConfig: (node: NodeDTO) => void;
}) {
  const { t } = useI18n();
  return (
    <section
      className="wg-card wg-infra-table-card"
      aria-label={t("nodes.coresTab.nodesAssignmentTitle")}
    >
      <div className="wg-card-header">
        <div>
          <h3 className="wg-card-title">{t("nodes.coresTab.nodesAssignmentTitle")}</h3>
          <p className="wg-card-subtitle">{t("nodes.coresTab.nodesAssignmentSubtitle")}</p>
        </div>
      </div>
      {nodes.length === 0 ? (
        <div className="wg-empty">{t("nodes.noNodes")}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table wg-infra-table">
            <thead>
              <tr>
                <th>{t("nodes.colNode")}</th>
                <th>{t("nodes.coresTab.colCoreDriver")}</th>
                <th>{t("nodes.coresTab.colConfigMode")}</th>
                <th>{t("nodes.coresTab.colSyncStatus")}</th>
                <th className="wg-infra-actions-col">{t("nodes.colActions")}</th>
              </tr>
            </thead>
            <tbody>
              {nodes.map((node) => {
                const badge = formatNodeCoreBadge(node, effectiveCores);
                const sync = resolveNodeSyncStatus(node, t);
                return (
                  <tr key={node.id}>
                    <td className="wg-mono">{node.name}</td>
                    <td>
                      <span
                        className={`wg-core-type-badge ${badge.isHaproxy ? "is-haproxy" : ""}`.trim()}
                      >
                        {badge.label}
                      </span>
                    </td>
                    <td className="wg-mono">{node.config_mode || "managed"}</td>
                    <td>
                      <span className={`wg-infra-pill is-${sync.tone}`}>{sync.label}</span>
                    </td>
                    <td className="wg-infra-actions-col">
                      <button
                        id={`wg-cores-matrix-btn-${node.id}`}
                        type="button"
                        className="wg-btn wg-btn-sm"
                        onClick={() => onOpenCoreConfig(node)}
                      >
                        {t("nodes.coresTab.configureCoreBtn")}
                      </button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

function CoreTemplatesSummaryCard({ coreSettings }: { coreSettings: CoreSettingsDTO | null }) {
  const { t } = useI18n();
  const templateItems = [
    {
      key: "clash",
      label: t("nodes.coresTab.templateClashLabel"),
      custom: Boolean(coreSettings?.clash_template?.trim())
    },
    {
      key: "singbox",
      label: t("nodes.coresTab.templateSingboxLabel"),
      custom: Boolean(coreSettings?.singbox_template?.trim())
    },
    {
      key: "xray",
      label: t("nodes.coresTab.templateXrayJsonLabel"),
      custom: Boolean(coreSettings?.xray_json_template?.trim())
    }
  ];

  return (
    <section
      className="wg-card wg-infra-table-card"
      aria-label={t("nodes.coresTab.templatesCardTitle")}
    >
      <div className="wg-card-header">
        <div>
          <h3 className="wg-card-title">{t("nodes.coresTab.templatesCardTitle")}</h3>
          <p className="wg-card-subtitle">{t("nodes.coresTab.templatesCardSubtitle")}</p>
        </div>
        <div className="wg-btn-group">
          <button
            id="wg-cores-goto-defaults"
            type="button"
            className="wg-btn wg-btn-sm"
            onClick={() => {
              window.location.hash = "#settings/general";
            }}
          >
            {t("nodes.coresTab.openCoreDefaultsLink")}
          </button>
          <button
            id="wg-cores-goto-templates"
            type="button"
            className="wg-btn wg-btn-sm"
            onClick={() => {
              window.location.hash = "#settings/subscription-page";
            }}
          >
            {t("nodes.coresTab.openSubTemplatesLink")}
          </button>
        </div>
      </div>

      <div className="wg-infra-templates-grid">
        <div className="wg-infra-template-tile">
          <span className="wg-small wg-muted">
            {t("settings.coreDefaults.defaultFingerprint")}
          </span>
          <strong className="wg-mono">{coreSettings?.default_fingerprint || "firefox"}</strong>
          <span className="wg-small wg-mono wg-muted">
            {coreSettings?.xhttp_path || "/xhttp"} · {coreSettings?.xhttp_mode || "stream-one"}{" "}
            · {coreSettings?.x_padding_bytes || "100-1000"}
          </span>
        </div>
        {templateItems.map((tpl) => (
          <div key={tpl.key} className="wg-infra-template-tile">
            <span className="wg-small wg-muted">{tpl.label}</span>
            <div>
              <span className={`wg-infra-pill ${tpl.custom ? "is-healthy" : "is-neutral"}`}>
                {tpl.custom
                  ? t("nodes.coresTab.customTemplateActive")
                  : t("nodes.coresTab.builtinTemplateActive")}
              </span>
            </div>
          </div>
        ))}
      </div>
    </section>
  );
}

export function CoresTemplatesSection({
  nodes,
  cores,
  coreSettings,
  loading,
  onRefresh,
  onOpenCoreConfig
}: {
  nodes: NodeDTO[];
  cores: CoreSpecDTO[];
  coreSettings: CoreSettingsDTO | null;
  loading: boolean;
  onRefresh: () => void;
  onOpenCoreConfig: (node: NodeDTO) => void;
}) {
  const { t } = useI18n();
  const effectiveCores = useMemo(() => resolveEffectiveCoresList(cores), [cores]);

  return (
    <div className="wg-infra-page" data-testid="wg-cores-templates-section">
      <section className="wg-card wg-infra-table-card" aria-label={t("nodes.coresTab.title")}>
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">{t("nodes.coresTab.title")}</h2>
            <p className="wg-card-subtitle">{t("nodes.coresTab.subtitle")}</p>
          </div>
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

        <div className="wg-infra-cores-grid">
          {effectiveCores.map((spec) => (
            <CoreDriverCard
              key={spec.type}
              spec={spec}
              coreNodes={nodes.filter((n) => resolveNodeCoreType(n) === spec.type)}
              onOpenCoreConfig={onOpenCoreConfig}
            />
          ))}
        </div>
      </section>

      <NodeCoreMatrixCard
        nodes={nodes}
        effectiveCores={effectiveCores}
        onOpenCoreConfig={onOpenCoreConfig}
      />

      <CoreTemplatesSummaryCard coreSettings={coreSettings} />
    </div>
  );
}

function NodeFormSettingsSection({
  nodeForm,
  cores,
  coreType,
  onCoreTypeChange,
  coreSwitchCompat,
  providers,
  setNodeForm
}: {
  nodeForm: NodeFormState;
  cores?: CoreSpecDTO[];
  coreType: string;
  onCoreTypeChange: (val: string) => void;
  coreSwitchCompat?: CoreSwitchCompatibilityResult | null;
  providers: ProviderDTO[];
  setNodeForm: Dispatch<SetStateAction<NodeFormState>>;
}) {
  const { t } = useI18n();
  const coreOptions = buildCoreSelectOptions(cores);

  return (
    <section className="wg-infra-form-section" aria-label={t("nodes.formSectionNodeSettings")}>
      <div className="wg-infra-form-section-head">
        <div>
          <h3 className="wg-infra-form-section-title">{t("nodes.formSectionNodeSettings")}</h3>
          <p className="wg-infra-form-section-sub">{t("nodes.formSectionNodeSettingsSub")}</p>
        </div>
      </div>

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
          <label htmlFor="wg-node-core-type">{t("nodes.fieldCoreType")}</label>
          <Select
            id="wg-node-core-type"
            value={coreType}
            options={coreOptions}
            onChange={onCoreTypeChange}
          />
          <span className="wg-field-hint">{t("nodes.fieldCoreTypeHint")}</span>
        </div>
      </div>

      {coreSwitchCompat ? (
        <CoreSwitchCompatibilityBanners compat={coreSwitchCompat} cores={cores} />
      ) : null}

      <NodeNetworkAddressFields
        nodeForm={nodeForm}
        setNodeForm={setNodeForm}
        providers={providers}
      />

      <NodeIpProviderBindingFields
        nodeForm={nodeForm}
        setNodeForm={setNodeForm}
        providers={providers}
      />

      <label className="wg-checkbox">
        <input
          id="wg-node-enabled"
          type="checkbox"
          checked={nodeForm.enabled}
          onChange={(e) => setNodeForm({ ...nodeForm, enabled: e.target.checked })}
        />
        {t("nodes.fieldEnabled")}
      </label>
    </section>
  );
}

function NodeFormCoreProxySection({
  nodeForm,
  isXray,
  keygenBusy,
  saving,
  setNodeForm,
  onGenerateKeys,
  onOpenCoreConfig
}: {
  nodeForm: NodeFormState;
  isXray: boolean;
  keygenBusy: boolean;
  saving: boolean;
  setNodeForm: Dispatch<SetStateAction<NodeFormState>>;
  onGenerateKeys: () => void;
  onOpenCoreConfig?: () => void;
}) {
  const { t } = useI18n();
  const transportOptions = [
    { value: "xhttp", label: t("nodes.transportXhttp") },
    { value: "vision", label: t("nodes.transportVision") }
  ];

  return (
    <section className="wg-infra-form-section" aria-label={t("nodes.formSectionCoreProxy")}>
      <div className="wg-infra-form-section-head">
        <div>
          <h3 className="wg-infra-form-section-title">{t("nodes.formSectionCoreProxy")}</h3>
          <p className="wg-infra-form-section-sub">{t("nodes.formSectionCoreProxySub")}</p>
        </div>
        {nodeForm.id !== null && onOpenCoreConfig ? (
          <button
            id="wg-node-modal-open-core-config"
            type="button"
            className="wg-btn wg-btn-sm"
            onClick={onOpenCoreConfig}
          >
            {t("nodes.openCoreConfigTabBtn")}
          </button>
        ) : null}
      </div>

      {isXray ? (
        <>
          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-node-transport">{t("nodes.fieldTransport")}</label>
              <Select
                id="wg-node-transport"
                value={nodeForm.client_transport}
                options={transportOptions}
                onChange={(val) =>
                  setNodeForm({ ...nodeForm, client_transport: val as ClientTransport })
                }
              />
              <span className="wg-field-hint">{t("nodes.fieldClientTransportHint")}</span>
            </div>
            <div className="wg-field">
              <label htmlFor="wg-node-transit-transport">
                {t("nodes.fieldTransitTransport")}
              </label>
              <Select
                id="wg-node-transit-transport"
                value={nodeForm.transit_transport}
                options={transportOptions}
                onChange={(val) =>
                  setNodeForm({ ...nodeForm, transit_transport: val as TransitTransport })
                }
              />
              <span className="wg-field-hint">{t("nodes.fieldTransitTransportHint")}</span>
            </div>
          </div>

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
                onChange={(e) =>
                  setNodeForm({ ...nodeForm, reality_short_id: e.target.value })
                }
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
              onChange={(e) =>
                setNodeForm({ ...nodeForm, reality_private_key: e.target.value })
              }
            />
          </div>

          <label className="wg-checkbox">
            <input
              id="wg-node-sni-mux"
              type="checkbox"
              checked={nodeForm.behind_sni_mux}
              onChange={(e) => setNodeForm({ ...nodeForm, behind_sni_mux: e.target.checked })}
            />
            {t("nodes.fieldBehindSniMux")}
          </label>
        </>
      ) : (
        <div
          className="wg-banner wg-banner-info"
          role="note"
          data-testid="wg-node-modal-haproxy-hint"
        >
          <span>{t("nodes.haproxyCreateHint")}</span>
        </div>
      )}
    </section>
  );
}

export function NodeFormModal({
  open,
  nodeForm,
  cores,
  coreType,
  onCoreTypeChange,
  coreSwitchCompat = null,
  onOpenCoreConfig,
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
  cores?: CoreSpecDTO[];
  coreType: string;
  onCoreTypeChange: (val: string) => void;
  coreSwitchCompat?: CoreSwitchCompatibilityResult | null;
  onOpenCoreConfig?: () => void;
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
  const effectiveCoreType = coreType || "xray";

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

        <NodeFormSettingsSection
          nodeForm={nodeForm}
          cores={cores}
          coreType={effectiveCoreType}
          onCoreTypeChange={onCoreTypeChange}
          coreSwitchCompat={coreSwitchCompat}
          providers={providers}
          setNodeForm={setNodeForm}
        />

        <NodeFormCoreProxySection
          nodeForm={nodeForm}
          isXray={effectiveCoreType === "xray"}
          keygenBusy={keygenBusy}
          saving={saving}
          setNodeForm={setNodeForm}
          onGenerateKeys={onGenerateKeys}
          onOpenCoreConfig={onOpenCoreConfig}
        />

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
