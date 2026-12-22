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
      mutationFn: (input: number | { id: number; rotate_credentials?: boolean }) =>
        typeof input === 'number'
          ? subscriptionsApi.rotateToken(input)
          : subscriptionsApi.rotateToken(
              input.id,
              input.rotate_credentials !== undefined
                ? { rotate_credentials: input.rotate_credentials }
                : undefined,
            ),
    }),
};
