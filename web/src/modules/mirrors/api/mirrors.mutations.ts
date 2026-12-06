import { mutationOptions } from '@tanstack/react-query';
import type { CreateMirrorRequest, MirrorPreflightRequest, UpdateMirrorRequest } from '@/api/types';
import { mirrorsApi } from './mirrors.queries';

export const mirrorsMutations = {
  preflight: () =>
    mutationOptions({
      mutationFn: (body: MirrorPreflightRequest) => mirrorsApi.preflight(body),
    }),
  create: () =>
    mutationOptions({
      mutationFn: (body: CreateMirrorRequest) => mirrorsApi.create(body),
    }),
  patch: () =>
    mutationOptions({
      mutationFn: ({ id, patch }: { id: number; patch: UpdateMirrorRequest }) => mirrorsApi.patch(id, patch),
    }),
  remove: () =>
    mutationOptions({
      mutationFn: ({ id, cleanupDns = false }: { id: number; cleanupDns?: boolean }) =>
        mirrorsApi.remove(id, cleanupDns),
    }),
  check: () =>
    mutationOptions({
      mutationFn: (id: number) => mirrorsApi.check(id),
    }),
  renew: () =>
    mutationOptions({
      mutationFn: (id: number) => mirrorsApi.renew(id),
    }),
};
