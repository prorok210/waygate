import { mutationOptions } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { gatewaysApi } from './gateways.queries';

export const gatewaysMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: Schemas['CreateGatewayRequest']) => gatewaysApi.create(body),
    }),
  patch: () =>
    mutationOptions({
      mutationFn: ({ id, patch }: { id: number; patch: Schemas['PatchGatewayRequest'] }) =>
        gatewaysApi.patch(id, patch),
    }),
  remove: () =>
    mutationOptions({
      mutationFn: (id: number) => gatewaysApi.remove(id),
    }),
  probe: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body?: Schemas['ProbeGatewayRequest'] }) =>
        gatewaysApi.probe(id, body),
    }),
  probeRaw: () =>
    mutationOptions({
      mutationFn: (body: Schemas['ProbeRawGatewayRequest']) => gatewaysApi.probeRaw(body),
    }),
};
