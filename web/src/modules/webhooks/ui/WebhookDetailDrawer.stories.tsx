import { expect, fn, screen, waitFor } from 'storybook/test';
import type { Schemas } from '@/api/types';
import preview from '../../../../.storybook/preview';
import { WebhookDetailDrawer } from './WebhookDetailDrawer';

const SAMPLE_WEBHOOK: Schemas['EventWebhookDTO'] = {
  id: 3,
  name: 'ops-pager',
  url: 'https://hooks.example.com/waygate/ops',
  events: ['node.offline', 'alert.fired', 'cluster.apply_failed'],
  enabled: true,
  timeout_seconds: 10,
  last_status_code: 200,
  last_error: '',
  last_delivery_at: '2026-12-02T15:00:00Z',
  created_at: '2026-11-20T10:00:00Z',
  updated_at: '2026-12-02T15:00:00Z',
};

const meta = preview.meta({
  title: 'Webhooks/WebhookDetailDrawer',
  component: WebhookDetailDrawer,
  args: {
    webhook: SAMPLE_WEBHOOK,
    onClose: fn(),
    onTest: fn(),
    onOpenDeliveries: fn(),
    onRotateSecret: fn(),
    onEdit: fn(),
  },
});

export const Healthy = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
  },
});

export const NeverDeliveredError = meta.story({
  args: {
    webhook: {
      ...SAMPLE_WEBHOOK,
      enabled: false,
      last_delivery_at: null,
      last_status_code: null,
      last_error: 'context deadline exceeded (10s)',
    },
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});
