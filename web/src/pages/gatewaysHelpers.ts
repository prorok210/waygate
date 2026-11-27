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
