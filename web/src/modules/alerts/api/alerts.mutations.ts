import { mutationOptions } from '@tanstack/react-query';
import type { CreateAlertMuteRequest, CreateAlertRuleRequest, PatchAlertRuleRequest } from '@/api/types';
import { alertsApi } from './alerts.queries';

export const alertsMutations = {
  createRule: () =>
    mutationOptions({
      mutationFn: (body: CreateAlertRuleRequest) => alertsApi.createRule(body),
    }),
  patchRule: () =>
    mutationOptions({
      mutationFn: ({ id, patch }: { id: number; patch: PatchAlertRuleRequest }) =>
        alertsApi.patchRule(id, patch),
    }),
  removeRule: () =>
    mutationOptions({
      mutationFn: (id: number) => alertsApi.removeRule(id),
    }),
  createMute: () =>
    mutationOptions({
      mutationFn: (body: CreateAlertMuteRequest) => alertsApi.createMute(body),
    }),
  removeMute: () =>
    mutationOptions({
      mutationFn: (id: number) => alertsApi.removeMute(id),
    }),
};
