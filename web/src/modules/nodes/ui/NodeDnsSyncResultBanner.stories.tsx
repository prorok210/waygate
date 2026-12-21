import { expect, fn, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { NodeDNSSyncResponse } from '@/api/types';
import { NodeDnsSyncResultBanner } from './NodeDnsSyncResultBanner';

const MIXED_RESULT: NodeDNSSyncResponse = {
  ok: true,
  node_id: 1,
  provider_id: 2,
  provider_name: 'cf-example-dns',
  provider_kind: 'cloudflare',
  domain: 'edge-eu-01.example.com',
  zone_id: 'zone-example-001',
  changes: [
    {
      type: 'A',
      name: 'edge-eu-01.example.com',
      action: 'created',
      zone_id: 'zone-example-001',
      record_id: 'rec-a-1',
      content: '198.51.100.10',
      ttl: 120,
      proxied: false,
    },
    {
      type: 'A',
      name: 'alt-eu-01.example.com',
      action: 'updated',
      zone_id: 'zone-example-001',
      record_id: 'rec-a-2',
      previous_content: '192.0.2.99',
      content: '198.51.100.11',
      ttl: 1,
      proxied: true,
    },
    {
      type: 'AAAA',
      name: 'edge-eu-01.example.com',
      action: 'unchanged',
      zone_id: 'zone-example-001',
      record_id: 'rec-aaaa-1',
      content: '2001:db8::10',
      ttl: 60,
      proxied: false,
    },
  ],
};

const meta = preview.meta({
  title: 'Nodes/NodeDnsSyncResultBanner',
  component: NodeDnsSyncResultBanner,
  parameters: { layout: 'padded' },
  args: {
    result: MIXED_RESULT,
    error: null,
    retrying: false,
    onRetry: fn(),
    onDismiss: fn(),
  },
});

export const CreatedUpdatedUnchanged = meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const banner = canvas.getByTestId('node-dns-sync-result');
    await expect(banner).toHaveTextContent('1 created · 1 updated · 1 unchanged');
    await expect(banner).toHaveTextContent('192.0.2.99 → 198.51.100.11');
    await expect(banner).toHaveTextContent('TTL 120s');
    await expect(banner).toHaveTextContent('TTL Auto');
    await expect(banner).toHaveTextContent('Proxied');
  },
});

export const EmptyChanges = meta.story({
  args: {
    result: {
      ...MIXED_RESULT,
      changes: [],
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('node-dns-sync-result')).toHaveTextContent(
      /No DNS record changes were reported/i,
    );
  },
});

export const ErrorWithRetry = meta.story({
  args: {
    result: null,
    error: 'cloudflare API error HTTP 502: upstream timeout',
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('node-dns-sync-result')).toHaveTextContent('upstream timeout');
    await expect(canvas.getByRole('button', { name: 'Retry' })).toBeEnabled();
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const banner = canvas.getByTestId('node-dns-sync-result');
    await expect(banner).toHaveTextContent('DNS синхронизирован');
    await expect(banner).toHaveTextContent('TTL 120 с');
    await expect(banner).toHaveTextContent('TTL Авто');
  },
});
