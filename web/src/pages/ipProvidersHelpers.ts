import type { WaygateApiClient } from "../api/client";
import type {
  IPCheckDTO,
  IPRotationPlanInput,
  IPRotationState,
  NodeDTO,
  ProviderKind
} from "../api/types";

export const PROVIDER_FIELDS: Record<
  ProviderKind,
  Array<{ key: string; label: string; secret?: boolean }>
> = {
  manual: [
    { key: "label", label: "Метка (label)" },
    { key: "notes", label: "Заметки (notes)" }
  ],
  hetzner: [
    { key: "api_token", label: "API Token", secret: true },
    { key: "ip_type", label: "IP Type (primary / floating)" },
    { key: "server_id", label: "Server ID" },
    { key: "datacenter", label: "Datacenter (опционально)" },
    {
      key: "home_location",
      label: "Home Location (для floating IP без Server ID, опционально)"
    }
  ],
  cloudflare: [
    { key: "api_token", label: "API Token", secret: true },
    { key: "zone_id", label: "Zone ID" }
  ],
  sprintbox: [
    { key: "api_token", label: "API Token", secret: true },
    { key: "server_id", label: "Server ID" },
    { key: "base_url", label: "API Base URL (опционально, HTTPS)" }
  ]
};

export const WIZARD_STEPS: Array<{ key: string; label: string }> = [
  { key: "planned", label: "1. Plan" },
  { key: "gated", label: "2. Gate" },
  { key: "cutting_over", label: "3. Cutover" },
  { key: "verifying", label: "4. Verify" },
  { key: "completed", label: "5. Completed" }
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

export function isCloudIpAllocator(kind?: ProviderKind | null): boolean {
  return kind === "hetzner" || kind === "sprintbox";
}

export interface RotationPlanFormValues {
  nodeId: number;
  providerId: string;
  providerKind?: ProviderKind | null;
  dnsProviderId: string;
  newIpv4: string;
  newIpv6: string;
  allocateIpv4: boolean;
  allocateIpv6: boolean;
  domain: string;
}

export function buildRotationPlanPayload(values: RotationPlanFormValues): IPRotationPlanInput {
  const canAllocate = isCloudIpAllocator(values.providerKind);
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
