import { mutationOptions } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { webhooksApi } from './webhooks.queries';

export const webhooksMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: Schemas['CreateEventWebhookRequest']) => webhooksApi.create(body),
    }),
  update: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body: Schemas['PatchEventWebhookRequest'] }) =>
        webhooksApi.update(id, body),
    }),
  remove: () =>
    mutationOptions({
      mutationFn: (id: number) => webhooksApi.remove(id),
    }),
  rotateSecret: () =>
    mutationOptions({
      mutationFn: (id: number) => webhooksApi.rotateSecret(id),
    }),
  sendTest: () =>
    mutationOptions({
      mutationFn: (id: number) => webhooksApi.sendTest(id),
    }),
};
