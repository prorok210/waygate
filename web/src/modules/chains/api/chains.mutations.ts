import { mutationOptions } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { chainsApi } from './chains.queries';

export const chainsMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: Schemas['CreateChainRequest']) => chainsApi.create(body),
    }),
  patch: () =>
    mutationOptions({
      mutationFn: ({ id, patch }: { id: number; patch: Schemas['PatchChainRequest'] }) =>
        chainsApi.patch(id, patch),
    }),
  remove: () =>
    mutationOptions({
      mutationFn: (id: number) => chainsApi.remove(id),
    }),
  probe: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body?: Schemas['ProbeChainRequest'] }) =>
        chainsApi.probe(id, body),
    }),
};
