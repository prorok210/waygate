import { fn } from 'storybook/test';
import { MOCK_PROVIDER_CATALOG, MOCK_PROVIDERS } from '@/app/mocks/fixtures';
import preview from '../../../../.storybook/preview';
import { ProviderMetaFieldsEditor } from './ProviderMetaFieldsEditor';

const HETZNER_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'hetzner')!;
const CLOUDFLARE_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'cloudflare')!;

const meta = preview.meta({
  title: 'Nodes/ProviderMetaFieldsEditor',
  component: ProviderMetaFieldsEditor,
  args: {
    idPrefix: 'story-meta',
    label: 'IP Provider Metadata',
    provider: MOCK_PROVIDERS[0],
    descriptor: HETZNER_DESC,
    entries: { server_id: '123456', ip_type: 'primary' },
    onChange: fn(),
  },
});

export const HetznerTypedFields = meta.story({});

export const HetznerFloatingAndAdvancedOpen = meta.story({
  args: {
    entries: {
      server_id: '987654',
      ip_type: 'floating',
      datacenter: 'fsn1-dc14',
      region_tag: 'legacy-custom',
    },
  },
});

export const CloudflareDnsNodeFields = meta.story({
  args: {
    idPrefix: 'story-dns-meta',
    label: 'DNS Provider Metadata',
    provider: MOCK_PROVIDERS[1],
    descriptor: CLOUDFLARE_DESC,
    entries: { record_name: 'edge-1.example.com', zone_id: 'zone-example-001', ttl: '120' },
  },
});

export const LegacyKeyValueFallback = meta.story({
  args: {
    descriptor: undefined,
    provider: {
      ...MOCK_PROVIDERS[0]!,
      name: 'legacy-manual',
      kind: 'manual',
    },
    entries: { note: 'static-vps' },
  },
});
