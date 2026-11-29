import type { GatewayCreateInput, GatewayDTO, GatewayPatchInput } from "../api/types";

export interface GatewayFormState {
  id: number | null;
  name: string;
  raw_config: string;
}

export function emptyGatewayForm(): GatewayFormState {
  return {
    id: null,
    name: "",
    raw_config: ""
  };
}

export function gatewayToFormState(gateway: GatewayDTO): GatewayFormState {
  return {
    id: gateway.id,
    name: gateway.name,
    raw_config: ""
  };
}

export function buildGatewayCreatePayload(form: GatewayFormState): GatewayCreateInput {
  return {
    name: form.name.trim() || undefined,
    raw_config: form.raw_config.trim()
  };
}

export function buildGatewayPatchPayload(form: GatewayFormState): GatewayPatchInput {
  const payload: GatewayPatchInput = {};
  const name = form.name.trim();
  const raw = form.raw_config.trim();
  if (name) {
    payload.name = name;
  }
  if (raw) {
    payload.raw_config = raw;
  }
  return payload;
}

export function formatGatewayEndpoint(gw: GatewayDTO): string {
  if (!gw.summary?.host) {
    return "—";
  }
  return `${String(gw.summary.host)}:${String(gw.summary.port ?? "")}`;
}

export function filterGateways(gateways: readonly GatewayDTO[], query: string): GatewayDTO[] {
  const needle = query.trim().toLowerCase();
  if (!needle) {
    return [...gateways];
  }
  return gateways.filter((gw) => {
    const haystack = [
      gw.name,
      gw.protocol,
      String(gw.summary?.host ?? ""),
      String(gw.summary?.port ?? ""),
      String(gw.summary?.transport ?? ""),
      String(gw.summary?.security ?? ""),
      gw.last_probe_egress_ip ?? ""
    ]
      .join(" ")
      .toLowerCase();
    return haystack.includes(needle);
  });
}
