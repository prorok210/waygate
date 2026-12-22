import { mutationOptions } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { subscriptionsApi } from './subscriptions.queries';

export const subscriptionsMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: Schemas['CreateSubscriptionRequest']) => subscriptionsApi.create(body),
    }),
  patch: () =>
    mutationOptions({
      mutationFn: ({ id, patch }: { id: number; patch: Schemas['PatchSubscriptionRequest'] }) =>
        subscriptionsApi.patch(id, patch),
    }),
  remove: () =>
    mutationOptions({
      mutationFn: (id: number) => subscriptionsApi.remove(id),
    }),
  rotateToken: () =>
    mutationOptions({
      mutationFn: (id: number) => subscriptionsApi.rotateToken(id),
    }),
};
