import { mutationOptions } from '@tanstack/react-query';
import type { CreateChainRequest, PatchChainRequest, ProbeChainRequest } from '@/api/types';
import { chainsApi } from './chains.queries';

export const chainsMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: CreateChainRequest) => chainsApi.create(body),
    }),
  patch: () =>
    mutationOptions({
      mutationFn: ({ id, patch }: { id: number; patch: PatchChainRequest }) => chainsApi.patch(id, patch),
    }),
  remove: () =>
    mutationOptions({
      mutationFn: (id: number) => chainsApi.remove(id),
    }),
  probe: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body?: ProbeChainRequest }) => chainsApi.probe(id, body),
    }),
};
