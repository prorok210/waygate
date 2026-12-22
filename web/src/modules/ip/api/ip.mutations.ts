import { mutationOptions } from '@tanstack/react-query';
import type { RunIPChecksRequest } from '@/api/types';
import { ipApi } from './ip.queries';

export const ipMutations = {
  runChecks: () =>
    mutationOptions({
      mutationFn: (body?: RunIPChecksRequest) => ipApi.runChecks(body),
    }),
};
