import { mutationOptions } from '@tanstack/react-query';
import type {
  CreateGatewayRequest,
  PatchGatewayRequest,
  ProbeGatewayRequest,
  ProbeRawGatewayRequest,
} from '@/api/types';
import { gatewaysApi } from './gateways.queries';

export const gatewaysMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: CreateGatewayRequest) => gatewaysApi.create(body),
    }),
  patch: () =>
    mutationOptions({
      mutationFn: ({ id, patch }: { id: number; patch: PatchGatewayRequest }) => gatewaysApi.patch(id, patch),
    }),
  remove: () =>
    mutationOptions({
      mutationFn: (id: number) => gatewaysApi.remove(id),
    }),
  probe: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body?: ProbeGatewayRequest }) => gatewaysApi.probe(id, body),
    }),
  probeRaw: () =>
    mutationOptions({
      mutationFn: (body: ProbeRawGatewayRequest) => gatewaysApi.probeRaw(body),
    }),
};
