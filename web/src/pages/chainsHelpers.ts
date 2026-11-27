import type {
  ChainCreateInput,
  ChainDTO,
  ChainEgressMode,
  ChainHopInput,
  ChainPatchInput,
  NodeDTO,
  TransitFamily
} from "../api/types";
import type { TranslateFn } from "../i18n";

export interface ChainHopFormItem {
  node_id: string;
  transit_family: TransitFamily;
  transit_uuid: string;
}

export interface ChainFormState {
  id: number | null;
  name: string;
  label: string;
  entry_port: string;
  egress_mode: ChainEgressMode;
  gateway_id: string;
  enabled: boolean;
  hops: ChainHopFormItem[];
}

export function emptyChainForm(): ChainFormState {
  return {
    id: null,
    name: "",
    label: "",
    entry_port: "0",
    egress_mode: "direct",
    gateway_id: "",
    enabled: true,
    hops: [{ node_id: "", transit_family: "ipv4", transit_uuid: "" }]
  };
}

export function chainToFormState(chain: ChainDTO): ChainFormState {
  const sortedHops = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  return {
    id: chain.id,
    name: chain.name,
    label: chain.label,
    entry_port: String(chain.entry_port),
    egress_mode: chain.egress_mode,
    gateway_id: chain.gateway_id != null ? String(chain.gateway_id) : "",
    enabled: chain.enabled,
    hops:
      sortedHops.length > 0
        ? sortedHops.map((h) => ({
            node_id: String(h.node_id),
            transit_family: h.transit_family,
            transit_uuid: h.transit_uuid
          }))
        : [{ node_id: "", transit_family: "ipv4", transit_uuid: "" }]
  };
}

export function missingTransitIpField(
  node: NodeDTO | undefined,
  family: TransitFamily
): string | null {
  if (!node) {
    return null;
  }
  switch (family) {
    case "ipv4":
      return node.public_ipv4.trim() ? null : "public_ipv4";
    case "ipv6":
      return node.public_ipv6.trim() ? null : "public_ipv6";
    case "wg0":
      return node.wg_ip.trim() ? null : "wg_ip";
  }
}

export function validateChainForm(form: ChainFormState, t: TranslateFn): string | null {
  if (form.hops.length < 1 || form.hops.length > 4) {
    return t("chains.errHopCount");
  }
  const seenNodes = new Set<number>();
  for (let i = 0; i < form.hops.length; i += 1) {
    const hop = form.hops[i];
    const nodeId = Number(hop.node_id);
    if (!hop.node_id.trim() || !Number.isInteger(nodeId) || nodeId <= 0) {
      return t("chains.errHopNodeRequired", { index: i + 1 });
    }
    if (seenNodes.has(nodeId)) {
      return t("chains.errDuplicateHopNode");
    }
    seenNodes.add(nodeId);
  }
  const rawPort = form.entry_port.trim();
  if (rawPort !== "") {
    if (!/^\d+$/.test(rawPort)) {
      return t("chains.errEntryPortRange");
    }
    const port = Number(rawPort);
    if (!Number.isInteger(port) || port < 0 || port > 65535) {
      return t("chains.errEntryPortRange");
    }
  }
  if (form.egress_mode === "gateway") {
    const gwId = Number(form.gateway_id);
    if (!form.gateway_id.trim() || !Number.isInteger(gwId) || gwId <= 0) {
      return t("chains.errGatewayRequired");
    }
  }
  return null;
}

function buildChainHopsPayload(
  hops: ChainHopFormItem[],
  previousChain?: ChainDTO | null
): ChainHopInput[] {
  return hops.map((hop, idx) => {
    const nodeId = Number(hop.node_id);
    const prevHop = previousChain?.hops.find((h) => h.hop_order === idx);
    const preservedUuid =
      idx > 0 && prevHop && prevHop.node_id === nodeId && hop.transit_uuid.trim()
        ? hop.transit_uuid.trim()
        : idx > 0 && !previousChain && hop.transit_uuid.trim()
          ? hop.transit_uuid.trim()
          : undefined;
    return {
      hop_order: idx,
      node_id: nodeId,
      transit_family: idx === 0 ? "ipv4" : hop.transit_family,
      ...(preservedUuid ? { transit_uuid: preservedUuid } : {})
    };
  });
}

export function buildChainCreatePayload(form: ChainFormState): ChainCreateInput {
  const rawPort = form.entry_port.trim();
  const entryPort = rawPort === "" ? 0 : Number(rawPort);
  const payload: ChainCreateInput = {
    name: form.name.trim(),
    label: form.label.trim() || undefined,
    entry_port: entryPort,
    egress_mode: form.egress_mode,
    enabled: form.enabled,
    hops: buildChainHopsPayload(form.hops)
  };
  if (form.egress_mode === "gateway") {
    payload.gateway_id = Number(form.gateway_id);
  }
  return payload;
}

export function buildChainPatchPayload(
  form: ChainFormState,
  previousChain?: ChainDTO | null
): ChainPatchInput {
  const rawPort = form.entry_port.trim();
  const entryPort = rawPort === "" ? 0 : Number(rawPort);
  return {
    name: form.name.trim(),
    label: form.label.trim(),
    entry_port: entryPort,
    egress_mode: form.egress_mode,
    gateway_id: form.egress_mode === "gateway" ? Number(form.gateway_id) : null,
    enabled: form.enabled,
    hops: buildChainHopsPayload(form.hops, previousChain)
  };
}
