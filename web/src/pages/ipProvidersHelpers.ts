import { ApiError, type WaygateApiClient } from "../api/client";
import type {
  BuiltinProviderKind,
  IPCheckDTO,
  IPRotationDTO,
  IPRotationPlanInput,
  IPRotationState,
  NodeDTO,
  ProviderCategory,
  ProviderCreateInput,
  ProviderDTO,
  ProviderDescriptorDTO,
  ProviderFieldDTO,
  ProviderKind,
  ProviderSource
} from "../api/types";
import type { I18nKey, TranslateFn } from "../i18n";

export const BUILTIN_PROVIDER_CATALOG: ProviderDescriptorDTO[] = [
  {
    kind: "manual",
    category: "vm",
    display_name: "Manual IP",
    description: "Operator-supplied public IPv4/IPv6 addresses with no cloud API automation.",
    source: "builtin",
    capabilities: {
      can_allocate_ip: false,
      can_manage_dns: false,
      requires_manual_ip: true,
      can_rotate_ip: false,
      can_reboot_server: false
    },
    fields: [
      {
        key: "label",
        label: "Label",
        type: "text",
        secret: false,
        required: false,
        placeholder: "hetzner-manual"
      },
      {
        key: "notes",
        label: "Notes",
        type: "text",
        secret: false,
        required: false,
        placeholder: "Optional operator notes"
      },
      {
        key: "ipv4",
        label: "Default IPv4",
        type: "text",
        secret: false,
        required: false,
        placeholder: "203.0.113.10"
      },
      {
        key: "ipv6",
        label: "Default IPv6",
        type: "text",
        secret: false,
        required: false,
        placeholder: "2001:db8::10"
      }
    ]
  },
  {
    kind: "hetzner",
    category: "vm",
    display_name: "Hetzner Cloud",
    description: "Hetzner Cloud REST API v1 Primary and Floating IP allocation.",
    source: "builtin",
    capabilities: {
      can_allocate_ip: true,
      can_manage_dns: false,
      requires_manual_ip: false,
      can_rotate_ip: true,
      can_reboot_server: true,
      rotation_flow: [
        "poweroff",
        "unassign_primary_ip",
        "delete_primary_ip",
        "create_primary_ip",
        "assign_primary_ip",
        "poweron"
      ]
    },
    fields: [
      { key: "api_token", label: "API Token", type: "password", secret: true, required: true },
      {
        key: "ip_type",
        label: "IP Type",
        type: "select",
        secret: false,
        required: false,
        options: ["primary", "floating"]
      },
      {
        key: "server_id",
        label: "Server ID",
        type: "text",
        secret: false,
        required: false,
        placeholder: "123456"
      },
      {
        key: "datacenter",
        label: "Datacenter",
        type: "text",
        secret: false,
        required: false,
        placeholder: "fsn1-dc14"
      },
      {
        key: "home_location",
        label: "Home Location",
        type: "text",
        secret: false,
        required: false,
        placeholder: "fsn1"
      },
      {
        key: "base_url",
        label: "API Base URL",
        type: "text",
        secret: false,
        required: false
      }
    ]
  },
  {
    kind: "sprintbox",
    category: "vm",
    display_name: "Sprintbox",
    description: "Sprintbox VDS REST API IP allocation and assignment.",
    source: "builtin",
    capabilities: {
      can_allocate_ip: true,
      can_manage_dns: false,
      requires_manual_ip: false,
      can_rotate_ip: false,
      can_reboot_server: false
    },
    fields: [
      { key: "api_token", label: "API Token", type: "password", secret: true, required: true },
      {
        key: "server_id",
        label: "Server ID",
        type: "text",
        secret: false,
        required: true,
        placeholder: "vds-12345"
      },
      { key: "vds_id", label: "VDS ID", type: "text", secret: false, required: false },
      {
        key: "auth_scheme",
        label: "Auth Scheme",
        type: "select",
        secret: false,
        required: false,
        options: ["Bearer", "Token"]
      },
      {
        key: "base_url",
        label: "API Base URL",
        type: "text",
        secret: false,
        required: false
      },
      {
        key: "endpoint_list_ips",
        label: "List IPs Path",
        type: "text",
        secret: false,
        required: false
      },
      {
        key: "endpoint_allocate_ip",
        label: "Allocate IP Path",
        type: "text",
        secret: false,
        required: false
      },
      {
        key: "endpoint_attach_ip",
        label: "Attach IP Path",
        type: "text",
        secret: false,
        required: false
      },
      {
        key: "endpoint_detach_ip",
        label: "Detach IP Path",
        type: "text",
        secret: false,
        required: false
      },
      {
        key: "endpoint_release_ip",
        label: "Release IP Path",
        type: "text",
        secret: false,
        required: false
      }
    ]
  },
  {
    kind: "cloudflare",
    category: "dns",
    display_name: "Cloudflare DNS",
    description: "Cloudflare API v4 A/AAAA record updates with rollback snapshots.",
    source: "builtin",
    capabilities: {
      can_allocate_ip: false,
      can_manage_dns: true,
      requires_manual_ip: false,
      can_rotate_ip: false,
      can_reboot_server: false
    },
    fields: [
      { key: "api_token", label: "API Token", type: "password", secret: true, required: true },
      {
        key: "zone_id",
        label: "Zone ID",
        type: "text",
        secret: false,
        required: true,
        placeholder: "zone-example-001"
      },
      {
        key: "base_url",
        label: "API Base URL",
        type: "text",
        secret: false,
        required: false
      }
    ]
  }
];

function builtinFieldsFor(kind: BuiltinProviderKind): ProviderFieldDTO[] {
  return BUILTIN_PROVIDER_CATALOG.find((d) => d.kind === kind)?.fields ?? [];
}

export const VM_PROVIDER_KINDS: ProviderKind[] = ["manual", "hetzner", "sprintbox"];
export const DNS_PROVIDER_KINDS: ProviderKind[] = ["cloudflare"];

export const PROVIDER_FIELDS: Record<BuiltinProviderKind, ProviderFieldDTO[]> = {
  manual: builtinFieldsFor("manual"),
  hetzner: builtinFieldsFor("hetzner"),
  cloudflare: builtinFieldsFor("cloudflare"),
  sprintbox: builtinFieldsFor("sprintbox")
};

const MODAL_FIELD_LABEL_KEYS: Record<string, I18nKey> = {
  api_token: "ip.providerFieldLabels.api_token",
  server_id: "ip.providerFieldLabels.server_id",
  vds_id: "ip.providerFieldLabels.vds_id",
  zone_id: "ip.providerFieldLabels.zone_id",
  ip_type: "ip.providerFieldLabels.ip_type",
  datacenter: "ip.providerFieldLabels.datacenter",
  home_location: "ip.providerFieldLabels.home_location",
  auth_scheme: "ip.providerFieldLabels.auth_scheme",
  base_url: "ip.providerFieldLabels.base_url",
  label: "ip.providerFieldLabels.label",
  notes: "ip.providerFieldLabels.notes",
  ipv4: "ip.providerFieldLabels.ipv4",
  ipv6: "ip.providerFieldLabels.ipv6",
  endpoint_list_ips: "ip.providerFieldLabels.endpoint_list_ips",
  endpoint_allocate_ip: "ip.providerFieldLabels.endpoint_allocate_ip",
  endpoint_attach_ip: "ip.providerFieldLabels.endpoint_attach_ip",
  endpoint_detach_ip: "ip.providerFieldLabels.endpoint_detach_ip",
  endpoint_release_ip: "ip.providerFieldLabels.endpoint_release_ip"
};

const CRED_CHIP_KEY_LABELS: Record<string, I18nKey> = {
  api_token: "ip.credKeys.api_token",
  server_id: "ip.credKeys.server_id",
  vds_id: "ip.credKeys.vds_id",
  zone_id: "ip.credKeys.zone_id",
  account_id: "ip.credKeys.account_id",
  api_key: "ip.credKeys.api_key",
  ip_type: "ip.credKeys.ip_type",
  datacenter: "ip.credKeys.datacenter",
  home_location: "ip.credKeys.home_location",
  auth_scheme: "ip.credKeys.auth_scheme",
  base_url: "ip.credKeys.base_url",
  label: "ip.credKeys.label",
  notes: "ip.credKeys.notes",
  ipv4: "ip.credKeys.ipv4",
  ipv6: "ip.credKeys.ipv6",
  endpoint_list_ips: "ip.credKeys.endpoint_list_ips",
  endpoint_allocate_ip: "ip.credKeys.endpoint_allocate_ip",
  endpoint_attach_ip: "ip.credKeys.endpoint_attach_ip",
  endpoint_detach_ip: "ip.credKeys.endpoint_detach_ip",
  endpoint_release_ip: "ip.credKeys.endpoint_release_ip"
};

export function findProviderDescriptor(
  catalog: readonly ProviderDescriptorDTO[],
  kind?: string | null
): ProviderDescriptorDTO | undefined {
  if (!kind) {
    return undefined;
  }
  return (
    catalog.find((d) => d.kind === kind) ??
    BUILTIN_PROVIDER_CATALOG.find((d) => d.kind === kind)
  );
}

export function catalogForCategory(
  catalog: readonly ProviderDescriptorDTO[],
  category: ProviderCategory
): ProviderDescriptorDTO[] {
  const matched = catalog.filter((d) => d.category === category);
  if (matched.length > 0) {
    return matched;
  }
  return BUILTIN_PROVIDER_CATALOG.filter((d) => d.category === category);
}

export function defaultKindForCategory(
  catalog: readonly ProviderDescriptorDTO[],
  category: ProviderCategory
): ProviderKind {
  const items = catalogForCategory(catalog, category);
  const preferred = category === "dns" ? "cloudflare" : "hetzner";
  return items.find((d) => d.kind === preferred)?.kind ?? items[0]?.kind ?? preferred;
}

export function providerCategoryForKind(
  kind: ProviderKind,
  catalog: readonly ProviderDescriptorDTO[] = BUILTIN_PROVIDER_CATALOG
): ProviderCategory {
  return (
    findProviderDescriptor(catalog, kind)?.category ?? (kind === "cloudflare" ? "dns" : "vm")
  );
}

export function resolveProviderMeta(
  kind: ProviderKind,
  catalog: readonly ProviderDescriptorDTO[],
  t: TranslateFn
): { displayName: string; source: ProviderSource; sourceLabel: string } {
  const desc = findProviderDescriptor(catalog, kind);
  const source: ProviderSource = desc?.source ?? "builtin";
  const sourceLabel = source === "plugin" ? t("ip.sourcePlugin") : t("ip.sourceBuiltin");
  if (desc?.display_name) {
    return { displayName: desc.display_name, source, sourceLabel };
  }
  const fallbackNames: Record<string, I18nKey> = {
    manual: "ip.kindManual",
    hetzner: "ip.kindHetzner",
    sprintbox: "ip.kindSprintbox",
    cloudflare: "ip.kindCloudflare"
  };
  const i18nKey = fallbackNames[kind];
  return {
    displayName: i18nKey ? t(i18nKey) : kind,
    source,
    sourceLabel
  };
}

export function resolveProviderFieldLabel(
  field: Pick<ProviderFieldDTO, "key" | "label">,
  t: TranslateFn
): string {
  const i18nKey = MODAL_FIELD_LABEL_KEYS[field.key];
  if (i18nKey) {
    return t(i18nKey);
  }
  return field.label || field.key;
}

export function resolveCredentialChipLabel(
  key: string,
  t: TranslateFn,
  descriptor?: ProviderDescriptorDTO
): string {
  const i18nKey = CRED_CHIP_KEY_LABELS[key];
  const label = i18nKey
    ? t(i18nKey)
    : (descriptor?.fields.find((f) => f.key === key)?.label ?? key);
  return t("ip.credConfigured", { key: label });
}

export function buildProviderCreatePayload(
  name: string,
  kind: ProviderKind,
  config: Record<string, string>
): ProviderCreateInput {
  const cleanedConfig: Record<string, string> = {};
  for (const [k, v] of Object.entries(config)) {
    const trimmed = v.trim();
    if (trimmed) {
      cleanedConfig[k] = trimmed;
    }
  }
  return {
    name: name.trim(),
    kind,
    config: cleanedConfig
  };
}

export async function fetchProviderCatalogSafe(
  api: WaygateApiClient
): Promise<ProviderDescriptorDTO[]> {
  if (typeof api.getProviderCatalog !== "function") {
    return BUILTIN_PROVIDER_CATALOG;
  }
  try {
    const res = await api.getProviderCatalog();
    if (Array.isArray(res?.items) && res.items.length > 0) {
      return res.items;
    }
    return BUILTIN_PROVIDER_CATALOG;
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) {
      throw err;
    }
    return BUILTIN_PROVIDER_CATALOG;
  }
}

export const WIZARD_STEPS: Array<{ key: IPRotationState }> = [
  { key: "planned" },
  { key: "gated" },
  { key: "cutting_over" },
  { key: "verifying" },
  { key: "completed" }
];

export function rotationStepRank(state: IPRotationState): number {
  switch (state) {
    case "planned":
      return 0;
    case "gated":
      return 1;
    case "cutting_over":
      return 2;
    case "verifying":
      return 3;
    case "completed":
      return 4;
    default:
      return -1;
  }
}

export function canGateRotation(state: IPRotationState): boolean {
  return state === "planned";
}

export function canCutoverRotation(state: IPRotationState): boolean {
  return state === "gated" || state === "cutting_over";
}

export function canVerifyRotation(state: IPRotationState): boolean {
  return state === "verifying";
}

export function canRollbackRotation(state: IPRotationState): boolean {
  return (
    state === "cutting_over" ||
    state === "verifying" ||
    state === "failed" ||
    state === "rolling_back"
  );
}

export function isCloudIpAllocator(
  kind?: ProviderKind | null,
  catalog: readonly ProviderDescriptorDTO[] = BUILTIN_PROVIDER_CATALOG
): boolean {
  if (!kind) {
    return false;
  }
  const desc = findProviderDescriptor(catalog, kind);
  if (desc) {
    return Boolean(desc.capabilities.can_allocate_ip);
  }
  return kind === "hetzner" || kind === "sprintbox";
}

export interface RotationPlanFormValues {
  nodeId: number;
  providerId: string;
  providerKind?: ProviderKind | null;
  canAllocateIp?: boolean;
  catalog?: readonly ProviderDescriptorDTO[];
  dnsProviderId: string;
  newIpv4: string;
  newIpv6: string;
  allocateIpv4: boolean;
  allocateIpv6: boolean;
  domain: string;
}

export function buildRotationPlanPayload(values: RotationPlanFormValues): IPRotationPlanInput {
  const canAllocate =
    values.canAllocateIp ??
    isCloudIpAllocator(values.providerKind, values.catalog ?? BUILTIN_PROVIDER_CATALOG);
  const allocateIpv4 = canAllocate && values.allocateIpv4;
  const allocateIpv6 = canAllocate && values.allocateIpv6;
  return {
    node_id: values.nodeId,
    provider_id: values.providerId ? Number(values.providerId) : null,
    dns_provider_id: values.dnsProviderId ? Number(values.dnsProviderId) : null,
    new_ipv4: allocateIpv4 ? undefined : values.newIpv4.trim() || undefined,
    new_ipv6: allocateIpv6 ? undefined : values.newIpv6.trim() || undefined,
    allocate_ipv4: canAllocate ? allocateIpv4 : undefined,
    allocate_ipv6: canAllocate ? allocateIpv6 : undefined,
    domain: values.domain.trim() || undefined
  };
}

export function rotationBadgeClass(state: IPRotationState): string {
  switch (state) {
    case "completed":
      return "wg-badge-ok";
    case "rolled_back":
    case "rolling_back":
      return "wg-badge-warn";
    case "failed":
      return "wg-badge-danger";
    default:
      return "wg-badge-info";
  }
}

export const IP_CHECKS_HISTORY_LIMIT = 100;
export const IP_CHECKS_LATEST_GLOBAL_LIMIT = 500;

export function parseFilterNodeId(filter: string): number | undefined {
  if (!filter || filter === "all") {
    return undefined;
  }
  const parsed = Number(filter);
  return Number.isInteger(parsed) && parsed > 0 ? parsed : undefined;
}

export function buildLatestByNodeFamily(checks: IPCheckDTO[]): Map<string, IPCheckDTO> {
  const map = new Map<string, IPCheckDTO>();
  for (const chk of checks) {
    const key = `${chk.node_id}:${chk.family}`;
    const existing = map.get(key);
    if (!existing) {
      map.set(key, chk);
      continue;
    }
    const chkTs = Date.parse(chk.checked_at);
    const existingTs = Date.parse(existing.checked_at);
    const isNewer =
      Number.isFinite(chkTs) && Number.isFinite(existingTs) && chkTs !== existingTs
        ? chkTs > existingTs
        : chk.id > existing.id;
    if (isNewer) {
      map.set(key, chk);
    }
  }
  return map;
}

export async function fetchIpChecksHistory(
  api: WaygateApiClient,
  filterNodeId?: number
): Promise<IPCheckDTO[]> {
  const res = await api.listIpChecks(
    filterNodeId !== undefined
      ? { node_id: filterNodeId, limit: IP_CHECKS_HISTORY_LIMIT }
      : { limit: IP_CHECKS_HISTORY_LIMIT }
  );
  return res.items;
}

export async function fetchLatestIpChecksForNodes(
  api: WaygateApiClient,
  nodes: NodeDTO[],
  seedChecks: IPCheckDTO[] = [],
  seedIsUnfiltered = false
): Promise<IPCheckDTO[]> {
  const combined = [...seedChecks];
  let latestMap = buildLatestByNodeFamily(combined);

  const hasMissingConfiguredFamily = (node: NodeDTO): boolean => {
    if (node.public_ipv4 && !latestMap.has(`${node.id}:ipv4`)) {
      return true;
    }
    if (node.public_ipv6 && !latestMap.has(`${node.id}:ipv6`)) {
      return true;
    }
    if (!node.public_ipv4 && !node.public_ipv6) {
      return !latestMap.has(`${node.id}:ipv4`) && !latestMap.has(`${node.id}:ipv6`);
    }
    return false;
  };

  let missingNodes = nodes.filter(hasMissingConfiguredFamily);
  if (missingNodes.length === 0) {
    return Array.from(latestMap.values());
  }

  if (seedIsUnfiltered && seedChecks.length < IP_CHECKS_HISTORY_LIMIT) {
    return Array.from(latestMap.values());
  }

  const globalRes = await api.listIpChecks({ limit: IP_CHECKS_LATEST_GLOBAL_LIMIT });
  const globalReturnedCount = globalRes.items.length;
  combined.push(...globalRes.items);
  latestMap = buildLatestByNodeFamily(combined);
  missingNodes = nodes.filter(hasMissingConfiguredFamily);

  if (missingNodes.length > 0 && globalReturnedCount >= IP_CHECKS_LATEST_GLOBAL_LIMIT) {
    const perNodeResults = await Promise.all(
      missingNodes.map((node) =>
        api.listIpChecks({ node_id: node.id, limit: IP_CHECKS_HISTORY_LIMIT })
      )
    );
    for (const res of perNodeResults) {
      combined.push(...res.items);
    }
    latestMap = buildLatestByNodeFamily(combined);
  }

  return Array.from(latestMap.values());
}

export async function fetchIpProvidersBundle(
  api: WaygateApiClient,
  filterNodeId?: number
): Promise<{
  nodes: NodeDTO[];
  historyItems: IPCheckDTO[];
  latestItems: IPCheckDTO[];
  vmProviders: ProviderDTO[];
  dnsProviders: ProviderDTO[];
  rotations: Awaited<ReturnType<WaygateApiClient["listIpRotations"]>>["items"];
  catalog: ProviderDescriptorDTO[];
}> {
  const [nodesRes, historyItems, vmProvidersRes, dnsProvidersRes, rotationsRes, catalog] =
    await Promise.all([
      api.listNodes(),
      fetchIpChecksHistory(api, filterNodeId),
      api.listProviders({ category: "vm" }),
      api.listProviders({ category: "dns" }),
      api.listIpRotations(),
      fetchProviderCatalogSafe(api)
    ]);
  const latestItems = await fetchLatestIpChecksForNodes(
    api,
    nodesRes.items,
    historyItems,
    filterNodeId === undefined
  );
  const vmProviders = vmProvidersRes.items.filter((p) => p.category !== "dns");
  const dnsProviders = dnsProvidersRes.items.filter(
    (p) => p.category === "dns" || p.kind === "cloudflare"
  );
  return {
    nodes: nodesRes.items,
    historyItems,
    latestItems,
    vmProviders,
    dnsProviders,
    rotations: rotationsRes.items,
    catalog
  };
}

export type IpRotationActionKind = "gate" | "cutover" | "verify" | "rollback";

export async function executeRotationAction(
  api: WaygateApiClient,
  rot: IPRotationDTO,
  action: IpRotationActionKind,
  callbacks: {
    setRotations: (updater: (prev: IPRotationDTO[]) => IPRotationDTO[]) => void;
    setActiveRotationId: (id: number | null) => void;
    setNotice: (msg: string | null) => void;
    loadAll: () => Promise<void>;
    t: TranslateFn;
  }
): Promise<IPRotationDTO> {
  const runners: Record<IpRotationActionKind, () => Promise<IPRotationDTO>> = {
    gate: () => api.gateIpRotation(rot.id),
    cutover: () => api.cutoverIpRotation(rot.id),
    verify: () => api.verifyIpRotation(rot.id),
    rollback: () => api.rollbackIpRotation(rot.id)
  };
  const updated = await runners[action]();
  callbacks.setRotations((prev) =>
    prev.map((item) => (item.id === updated.id ? updated : item))
  );
  callbacks.setActiveRotationId(updated.id);
  callbacks.setNotice(
    callbacks.t("ip.rotationActionNotice", {
      id: updated.id,
      state: callbacks.t(`ip.stateLabels.${updated.state}`)
    })
  );
  await callbacks.loadAll();
  return updated;
}
