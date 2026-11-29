import { ApiError, type WaygateApiClient } from "../api/client";
import type {
  ClientTransport,
  NodeCreateInput,
  NodeDTO,
  NodeSummaryMetric,
  ProviderDTO,
  RealityKeypairDTO,
  RealityMode,
  TransitTransport
} from "../api/types";
import { translate, type TranslateFn } from "../i18n";

export type NodeStatusFilter = "all" | "online" | "degraded" | "disabled";
export type NodeHealthState = "online" | "degraded" | "disabled";

export function resolveNodeHealthState(
  node: NodeDTO,
  metric?: NodeSummaryMetric | null
): NodeHealthState {
  if (!node.enabled) {
    return "disabled";
  }
  if (
    Boolean(node.last_error.trim()) ||
    (metric != null && !metric.xray_up) ||
    !node.last_seen_at
  ) {
    return "degraded";
  }
  return "online";
}

export function countNodesByStatus(
  nodes: NodeDTO[],
  metricsById: ReadonlyMap<number, NodeSummaryMetric>
): Record<NodeStatusFilter, number> {
  const counts: Record<NodeStatusFilter, number> = {
    all: nodes.length,
    online: 0,
    degraded: 0,
    disabled: 0
  };
  for (const node of nodes) {
    const state = resolveNodeHealthState(node, metricsById.get(node.id));
    counts[state] += 1;
  }
  return counts;
}

export function filterNodesList(
  nodes: NodeDTO[],
  providers: ProviderDTO[],
  metricsById: ReadonlyMap<number, NodeSummaryMetric>,
  query: string,
  status: NodeStatusFilter
): NodeDTO[] {
  const providerById = new Map(providers.map((p) => [p.id, p.name.toLowerCase()]));
  const needle = query.trim().toLowerCase();
  return nodes.filter((node) => {
    if (
      status !== "all" &&
      resolveNodeHealthState(node, metricsById.get(node.id)) !== status
    ) {
      return false;
    }
    if (!needle) {
      return true;
    }
    const ipProv = node.ip_provider_id ? (providerById.get(node.ip_provider_id) ?? "") : "";
    const dnsProv = node.dns_provider_id ? (providerById.get(node.dns_provider_id) ?? "") : "";
    const haystack = [
      node.name,
      node.public_domain,
      node.public_ipv4,
      node.public_ipv6,
      node.wg_ip,
      node.agent_addr,
      node.reality_sni,
      node.reality_dest,
      node.host_label_base,
      node.client_transport,
      ipProv,
      dnsProv
    ]
      .join(" ")
      .toLowerCase();
    return haystack.includes(needle);
  });
}

export interface NodeFormState {
  id: number | null;
  name: string;
  agent_addr: string;
  public_ipv4: string;
  public_ipv6: string;
  public_domain: string;
  publish_ipv6: boolean;
  wg_ip: string;
  reality_mode: RealityMode;
  reality_sni: string;
  reality_dest: string;
  cover_tls_port: string;
  behind_sni_mux: boolean;
  direct_port: string;
  transit_port: string;
  reality_private_key: string;
  reality_public_key: string;
  reality_short_id: string;
  host_label_base: string;
  client_transport: ClientTransport;
  transit_transport: TransitTransport;
  ip_provider_id: string;
  ip_meta_server_id: string;
  ip_meta_location: string;
  ip_meta_primary_ip_id: string;
  ip_meta_ip_type: string;
  ip_meta_extra: Record<string, string>;
  dns_provider_id: string;
  dns_meta_zone_id: string;
  dns_meta_record_name: string;
  dns_meta_extra: Record<string, string>;
  enabled: boolean;
}

const KNOWN_IP_META_KEYS = new Set(["server_id", "location", "primary_ip_id", "ip_type"]);
const KNOWN_IP_META_KEYS_WITH_DC = new Set([...KNOWN_IP_META_KEYS, "datacenter"]);
const KNOWN_DNS_META_KEYS = new Set(["zone_id", "record_name"]);

function pickExtraMeta(
  meta: Record<string, string> | undefined,
  knownKeys: Set<string>
): Record<string, string> {
  const out: Record<string, string> = {};
  if (!meta) {
    return out;
  }
  for (const [k, v] of Object.entries(meta)) {
    if (!knownKeys.has(k) && typeof v === "string" && v.trim() !== "") {
      out[k] = v;
    }
  }
  return out;
}

export function emptyNodeForm(): NodeFormState {
  return {
    id: null,
    name: "",
    agent_addr: "10.250.0.2:9223",
    public_ipv4: "",
    public_ipv6: "",
    public_domain: "",
    publish_ipv6: false,
    wg_ip: "",
    reality_mode: "self_steal",
    reality_sni: "",
    reality_dest: "",
    cover_tls_port: "9443",
    behind_sni_mux: false,
    direct_port: "8443",
    transit_port: "8444",
    reality_private_key: "",
    reality_public_key: "",
    reality_short_id: "",
    host_label_base: "",
    client_transport: "xhttp",
    transit_transport: "xhttp",
    ip_provider_id: "",
    ip_meta_server_id: "",
    ip_meta_location: "",
    ip_meta_primary_ip_id: "",
    ip_meta_ip_type: "",
    ip_meta_extra: {},
    dns_provider_id: "",
    dns_meta_zone_id: "",
    dns_meta_record_name: "",
    dns_meta_extra: {},
    enabled: true
  };
}

function optionalIdString(id: number | null | undefined): string {
  return id !== null && id !== undefined ? String(id) : "";
}

function resolveNodeIpMetaFormFields(ipMeta: Record<string, string>) {
  const hasLocation = typeof ipMeta.location === "string" && ipMeta.location.trim() !== "";
  return {
    ip_meta_server_id: ipMeta.server_id ?? "",
    ip_meta_location: hasLocation ? ipMeta.location : (ipMeta.datacenter ?? ""),
    ip_meta_primary_ip_id: ipMeta.primary_ip_id ?? "",
    ip_meta_ip_type: ipMeta.ip_type ?? "",
    ip_meta_extra: pickExtraMeta(
      ipMeta,
      hasLocation ? KNOWN_IP_META_KEYS : KNOWN_IP_META_KEYS_WITH_DC
    )
  };
}

export function nodeToFormState(node: NodeDTO): NodeFormState {
  const ipMeta = node.ip_provider_meta ?? {};
  const dnsMeta = node.dns_provider_meta ?? {};
  return {
    id: node.id,
    name: node.name,
    agent_addr: node.agent_addr,
    public_ipv4: node.public_ipv4,
    public_ipv6: node.public_ipv6,
    public_domain: node.public_domain ?? "",
    publish_ipv6: node.publish_ipv6 ?? false,
    wg_ip: node.wg_ip ?? "",
    reality_mode: node.reality_mode,
    reality_sni: node.reality_sni,
    reality_dest: node.reality_dest,
    cover_tls_port: String(node.cover_tls_port),
    behind_sni_mux: node.behind_sni_mux ?? node.exit_sni_mux,
    direct_port: String(node.direct_port),
    transit_port: String(node.transit_port),
    reality_private_key: "",
    reality_public_key: node.reality_public_key,
    reality_short_id: node.reality_short_id,
    host_label_base: node.host_label_base,
    client_transport: node.client_transport ?? "xhttp",
    transit_transport: node.transit_transport ?? "xhttp",
    ip_provider_id: optionalIdString(node.ip_provider_id),
    ...resolveNodeIpMetaFormFields(ipMeta),
    dns_provider_id: optionalIdString(node.dns_provider_id),
    dns_meta_zone_id: dnsMeta.zone_id ?? "",
    dns_meta_record_name: dnsMeta.record_name ?? "",
    dns_meta_extra: pickExtraMeta(dnsMeta, KNOWN_DNS_META_KEYS),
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

export async function sendTelegramTestNotification(api: WaygateApiClient): Promise<number> {
  const res = await api.sendTestNotification();
  return res.sent_to;
}

export function formatTelegramTestError(err: unknown, t: TranslateFn): string {
  if (err instanceof ApiError && (err.status === 503 || err.code === "service_unavailable")) {
    return t("settings.telegram.testDisabledError");
  }
  return err instanceof Error ? err.message : t("settings.telegram.testDisabledError");
}

function fallbackTranslate(): TranslateFn {
  return (key, vars) => translate("en", key, vars);
}

export function parseOptionalNodePort(raw: string): number | undefined {
  const trimmed = raw.trim();
  if (trimmed === "") {
    return undefined;
  }
  return /^\d+$/.test(trimmed) ? Number(trimmed) : Number.NaN;
}

function parseOptionalProviderId(raw: string): number | null {
  const trimmed = raw.trim();
  if (!trimmed || !/^\d+$/.test(trimmed)) {
    return null;
  }
  const num = Number(trimmed);
  return Number.isSafeInteger(num) && num > 0 ? num : null;
}

function setTrimmedMetaEntry(target: Record<string, string>, key: string, raw: string): void {
  const trimmed = raw.trim();
  if (trimmed !== "") {
    target[key] = trimmed;
  }
}

export function buildIpProviderMeta(nodeForm: NodeFormState): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(nodeForm.ip_meta_extra)) {
    setTrimmedMetaEntry(out, k, v);
  }
  setTrimmedMetaEntry(out, "server_id", nodeForm.ip_meta_server_id);
  setTrimmedMetaEntry(out, "location", nodeForm.ip_meta_location);
  setTrimmedMetaEntry(out, "primary_ip_id", nodeForm.ip_meta_primary_ip_id);
  setTrimmedMetaEntry(out, "ip_type", nodeForm.ip_meta_ip_type);
  return out;
}

export function buildDnsProviderMeta(nodeForm: NodeFormState): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(nodeForm.dns_meta_extra)) {
    setTrimmedMetaEntry(out, k, v);
  }
  setTrimmedMetaEntry(out, "zone_id", nodeForm.dns_meta_zone_id);
  setTrimmedMetaEntry(out, "record_name", nodeForm.dns_meta_record_name);
  return out;
}

function applyProviderPayloadFields(
  payload: NodeCreateInput,
  nodeForm: NodeFormState,
  isPatch: boolean
): void {
  const ipProviderId = parseOptionalProviderId(nodeForm.ip_provider_id);
  const ipMeta = ipProviderId !== null ? buildIpProviderMeta(nodeForm) : {};
  const dnsProviderId = parseOptionalProviderId(nodeForm.dns_provider_id);
  const dnsMeta = dnsProviderId !== null ? buildDnsProviderMeta(nodeForm) : {};

  if (isPatch) {
    payload.ip_provider_id = ipProviderId;
    payload.ip_provider_meta = ipMeta;
    payload.dns_provider_id = dnsProviderId;
    payload.dns_provider_meta = dnsMeta;
    return;
  }
  if (ipProviderId !== null) {
    payload.ip_provider_id = ipProviderId;
    if (Object.keys(ipMeta).length > 0) {
      payload.ip_provider_meta = ipMeta;
    }
  }
  if (dnsProviderId !== null) {
    payload.dns_provider_id = dnsProviderId;
    if (Object.keys(dnsMeta).length > 0) {
      payload.dns_provider_meta = dnsMeta;
    }
  }
}

export function buildNodePayload(nodeForm: NodeFormState): NodeCreateInput {
  const isPatch = nodeForm.id !== null;
  const optStr = (val: string): string | undefined => {
    const trimmed = val.trim();
    return isPatch ? trimmed : trimmed || undefined;
  };

  const payload: NodeCreateInput = {
    name: nodeForm.name.trim(),
    agent_addr: nodeForm.agent_addr.trim(),
    public_ipv4: optStr(nodeForm.public_ipv4),
    public_ipv6: optStr(nodeForm.public_ipv6),
    public_domain: optStr(nodeForm.public_domain),
    publish_ipv6: nodeForm.publish_ipv6,
    wg_ip: optStr(nodeForm.wg_ip),
    reality_mode: nodeForm.reality_mode,
    reality_sni: optStr(nodeForm.reality_sni),
    reality_dest:
      nodeForm.reality_mode === "external"
        ? optStr(nodeForm.reality_dest)
        : isPatch
          ? ""
          : undefined,
    cover_tls_port: parseOptionalNodePort(nodeForm.cover_tls_port),
    behind_sni_mux: nodeForm.behind_sni_mux,
    direct_port: parseOptionalNodePort(nodeForm.direct_port),
    transit_port: parseOptionalNodePort(nodeForm.transit_port),
    reality_public_key: optStr(nodeForm.reality_public_key),
    reality_short_id: optStr(nodeForm.reality_short_id),
    host_label_base: optStr(nodeForm.host_label_base),
    client_transport: nodeForm.client_transport,
    transit_transport: nodeForm.transit_transport,
    enabled: nodeForm.enabled
  };
  if (nodeForm.reality_private_key.trim()) {
    payload.reality_private_key = nodeForm.reality_private_key.trim();
  }
  applyProviderPayloadFields(payload, nodeForm, isPatch);
  return payload;
}

export interface NodeModalControllerBindings {
  sessionRef: { current: number };
  setModalOpen: (open: boolean) => void;
  setEditingOriginalNode: (node: NodeDTO | null) => void;
  setNodeForm: (updater: NodeFormState | ((prev: NodeFormState) => NodeFormState)) => void;
  setKeygenBusy: (busy: boolean) => void;
  setModalError: (msg: string | null) => void;
  onNotice?: (msg: string) => void;
  t?: TranslateFn;
}

export function createNodeModalController(
  api: WaygateApiClient,
  bindings: NodeModalControllerBindings
) {
  const tr = bindings.t ?? fallbackTranslate();
  return {
    openCreateNode() {
      bindings.sessionRef.current += 1;
      bindings.setKeygenBusy(false);
      bindings.setEditingOriginalNode(null);
      bindings.setNodeForm(emptyNodeForm());
      bindings.setModalError(null);
      bindings.setModalOpen(true);
    },
    openEditNode(node: NodeDTO) {
      bindings.sessionRef.current += 1;
      bindings.setKeygenBusy(false);
      bindings.setEditingOriginalNode(node);
      bindings.setNodeForm(nodeToFormState(node));
      bindings.setModalError(null);
      bindings.setModalOpen(true);
    },
    closeNodeModal() {
      bindings.sessionRef.current += 1;
      bindings.setModalOpen(false);
      bindings.setKeygenBusy(false);
      bindings.setEditingOriginalNode(null);
      bindings.setNodeForm(emptyNodeForm());
      bindings.setModalError(null);
    },
    async handleGenerateRealityKeys() {
      const session = bindings.sessionRef.current;
      bindings.setKeygenBusy(true);
      bindings.setModalError(null);
      try {
        const pair = await api.generateRealityKeypair();
        if (bindings.sessionRef.current !== session) {
          return;
        }
        bindings.setNodeForm((prev) => applyRealityKeypairToForm(prev, pair));
        bindings.onNotice?.(tr("nodes.keysGenerated"));
      } catch (err) {
        if (bindings.sessionRef.current !== session) {
          return;
        }
        bindings.setModalError(err instanceof Error ? err.message : tr("nodes.keysGenError"));
      } finally {
        if (bindings.sessionRef.current === session) {
          bindings.setKeygenBusy(false);
        }
      }
    }
  };
}
