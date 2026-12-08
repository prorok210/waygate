import { mutationOptions } from '@tanstack/react-query';
import type { UpdateMirrorSettingsRequest } from '../model/mirrorSettings';
import {
  type CreateMirrorPayload,
  type MirrorPreflightPayload,
  type UpdateMirrorPayload,
  mirrorsApi,
} from './mirrors.queries';

export const mirrorsMutations = {
  preflight: () =>
    mutationOptions({
      mutationFn: (body: MirrorPreflightPayload) => mirrorsApi.preflight(body),
    }),
  create: () =>
    mutationOptions({
      mutationFn: (body: CreateMirrorPayload) => mirrorsApi.create(body),
    }),
  patch: () =>
    mutationOptions({
      mutationFn: ({ id, patch }: { id: number; patch: UpdateMirrorPayload }) => mirrorsApi.patch(id, patch),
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
  updateSettings: () =>
    mutationOptions({
      mutationFn: (body: UpdateMirrorSettingsRequest) => mirrorsApi.updateSettings(body),
    }),
};
