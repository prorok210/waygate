import { mutationOptions } from '@tanstack/react-query';
import type { PlanRotationRequest, RunIPChecksRequest } from '@/api/types';
import { ipApi } from './ip.queries';

export const ipMutations = {
  runChecks: () =>
    mutationOptions({
      mutationFn: (body?: RunIPChecksRequest) => ipApi.runChecks(body),
    }),
  planRotation: () =>
    mutationOptions({
      mutationFn: (body: PlanRotationRequest) => ipApi.planRotation(body),
    }),
  gateRotation: () =>
    mutationOptions({
      mutationFn: (id: number) => ipApi.gateRotation(id),
    }),
  cutoverRotation: () =>
    mutationOptions({
      mutationFn: (id: number) => ipApi.cutoverRotation(id),
    }),
  verifyRotation: () =>
    mutationOptions({
      mutationFn: (id: number) => ipApi.verifyRotation(id),
    }),
  rollbackRotation: () =>
    mutationOptions({
      mutationFn: (id: number) => ipApi.rollbackRotation(id),
    }),
};
