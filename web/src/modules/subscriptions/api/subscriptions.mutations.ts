import { mutationOptions } from '@tanstack/react-query';
import type { CreateSubscriptionRequest, PatchSubscriptionRequest } from '@/api/types';
import { subscriptionsApi } from './subscriptions.queries';

export const subscriptionsMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: CreateSubscriptionRequest) => subscriptionsApi.create(body),
    }),
  patch: () =>
    mutationOptions({
      mutationFn: ({ id, patch }: { id: number; patch: PatchSubscriptionRequest }) =>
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
