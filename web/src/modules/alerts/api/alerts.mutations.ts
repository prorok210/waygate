import { mutationOptions } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { alertsApi } from './alerts.queries';

export const alertsMutations = {
  createRule: () =>
    mutationOptions({
      mutationFn: (body: Schemas['CreateAlertRuleRequest']) => alertsApi.createRule(body),
    }),
  patchRule: () =>
    mutationOptions({
      mutationFn: ({ id, patch }: { id: number; patch: Schemas['PatchAlertRuleRequest'] }) =>
        alertsApi.patchRule(id, patch),
    }),
  removeRule: () =>
    mutationOptions({
      mutationFn: (id: number) => alertsApi.removeRule(id),
    }),
  createMute: () =>
    mutationOptions({
      mutationFn: (body: Schemas['CreateAlertMuteRequest']) => alertsApi.createMute(body),
    }),
  removeMute: () =>
    mutationOptions({
      mutationFn: (id: number) => alertsApi.removeMute(id),
    }),
};
