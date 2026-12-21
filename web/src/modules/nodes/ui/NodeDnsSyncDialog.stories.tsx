import { expect, fn, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { NodeDnsSyncPreview } from '../model/dnsSync';
import { NodeDnsSyncDialog } from './NodeDnsSyncDialog';

const DEFAULT_PREVIEW: NodeDnsSyncPreview = {
  domain: 'edge-eu-01.example.com',
  zoneId: 'zone-example-001',
  ipv4: '198.51.100.10',
  ipv6: '2001:db8::10',
  ipv6Skipped: false,
  ttl: '',
  proxied: false,
  records: [
    { type: 'A', name: 'edge-eu-01.example.com', content: '198.51.100.10' },
    { type: 'AAAA', name: 'edge-eu-01.example.com', content: '2001:db8::10' },
  ],
  ready: true,
  disabledReasonKey: null,
};

const meta = preview.meta({
  title: 'Nodes/NodeDnsSyncDialog',
  component: NodeDnsSyncDialog,
  parameters: { layout: 'fullscreen' },
  args: {
    open: true,
    onOpenChange: fn(),
    providerName: 'cf-example-dns',
    providerKind: 'cloudflare',
    preview: DEFAULT_PREVIEW,
    loading: false,
    onConfirm: fn(),
  },
});

export const DefaultOpen = meta.story({
  play: async () => {
    const dialog = await within(document.body).findByRole('dialog');
    await expect(within(dialog).getByTestId('node-sync-dns-confirm-btn')).toBeEnabled();
    await expect(dialog).toHaveTextContent('Default (120s)');
    await expect(dialog).toHaveTextContent('DNS only');
  },
});

export const ProxiedAutoTtl = meta.story({
  args: {
    preview: {
      ...DEFAULT_PREVIEW,
      ttl: '300',
      proxied: true,
    },
  },
  play: async () => {
    const dialog = await within(document.body).findByRole('dialog');
    await expect(dialog).toHaveTextContent('Auto');
    await expect(dialog).toHaveTextContent('Proxied');
  },
});

export const LoadingState = meta.story({
  args: {
    loading: true,
  },
  play: async () => {
    const dialog = await within(document.body).findByRole('dialog');
    await expect(within(dialog).getByTestId('node-sync-dns-confirm-btn')).toBeDisabled();
  },
});

export const Ipv6SkippedNotice = meta.story({
  args: {
    preview: {
      ...DEFAULT_PREVIEW,
      ipv6: '',
      ipv6Skipped: true,
      ttl: '120',
      records: [{ type: 'A', name: 'edge-eu-01.example.com', content: '198.51.100.10' }],
    },
  },
  play: async () => {
    const dialog = await within(document.body).findByRole('dialog');
    await expect(dialog).toHaveTextContent('120s');
    await expect(dialog).toHaveTextContent(/AAAA will be skipped/i);
  },
});

export const LongDomainMobile = meta.story({
  args: {
    preview: {
      ...DEFAULT_PREVIEW,
      domain: 'primary-relay-node-eu-central-01.very-long-delegated-subdomain.example.com',
      ttl: '300',
      records: [
        {
          type: 'A',
          name: 'primary-relay-node-eu-central-01.very-long-delegated-subdomain.example.com',
          content: '198.51.100.10',
        },
        {
          type: 'AAAA',
          name: 'primary-relay-node-eu-central-01.very-long-delegated-subdomain.example.com',
          content: '2001:db8:abcd:ef01::10',
        },
      ],
    },
  },
  parameters: {
    viewport: {
      options: {
        mobile390: {
          name: 'Mobile 390×844',
          styles: { width: '390px', height: '844px' },
          type: 'mobile',
        },
      },
    },
  },
  globals: {
    viewport: { value: 'mobile390', isRotated: false },
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  args: {
    preview: { ...DEFAULT_PREVIEW, ttl: '120' },
  },
  play: async () => {
    const dialog = await within(document.body).findByRole('dialog');
    await expect(dialog).toHaveTextContent('Синхронизация DNS-записей');
    await expect(dialog).toHaveTextContent('120 с');
  },
});
