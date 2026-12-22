import { fn } from 'storybook/test';
import { MOCK_PROVIDER_CATALOG, MOCK_PROVIDERS } from '@/app/mocks/fixtures';
import preview from '../../../../.storybook/preview';
import { ProviderMetaFieldsEditor } from './ProviderMetaFieldsEditor';

const CLOUDFLARE_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'cloudflare')!;

const meta = preview.meta({
  title: 'Nodes/ProviderMetaFieldsEditor',
  component: ProviderMetaFieldsEditor,
  args: {
    idPrefix: 'story-dns-meta',
    label: 'DNS Provider Metadata',
    provider: MOCK_PROVIDERS[0],
    descriptor: CLOUDFLARE_DESC,
    entries: { record_name: 'edge-1.example.com', zone_id: 'zone-example-001', ttl: '120' },
    onChange: fn(),
  },
});

export const CloudflareDnsNodeFields = meta.story({});

export const CloudflareWithCustomMeta = meta.story({
  args: {
    entries: {
      record_name: 'edge-1.example.com',
      zone_id: 'zone-example-001',
      proxied: 'false',
      ttl: '60',
      region_tag: 'eu-central',
    },
  },
});

export const UnschematizedProviderFallback = meta.story({
  args: {
    descriptor: undefined,
    provider: {
      ...MOCK_PROVIDERS[0]!,
      name: 'custom-dns-account',
      kind: 'cloudflare',
    },
    entries: { zone_id: 'zone-example-001', project_id: 'proj-01' },
  },
});
