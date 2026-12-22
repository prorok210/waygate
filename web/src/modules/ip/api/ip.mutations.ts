import { mutationOptions } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { ipApi } from './ip.queries';

export const ipMutations = {
  runChecks: () =>
    mutationOptions({
      mutationFn: (body?: Schemas['RunIPChecksRequest']) => ipApi.runChecks(body),
    }),
};
