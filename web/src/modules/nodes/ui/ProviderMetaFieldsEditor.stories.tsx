import { fn } from 'storybook/test';
import { MOCK_PROVIDER_CATALOG, MOCK_PROVIDERS } from '@/app/mocks/fixtures';
import preview from '../../../../.storybook/preview';
import { ProviderMetaFieldsEditor } from './ProviderMetaFieldsEditor';

const HETZNER_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'hetzner')!;
const SPRINTBOX_DESC = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'sprintbox')!;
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
    hideDerivedServerFields: true,
    onChange: fn(),
  },
});

export const HetznerWithServerPicker = meta.story({});

export const SprintboxManualOverrideOnly = meta.story({
  args: {
    descriptor: SPRINTBOX_DESC,
    entries: { server_id: 'box-4869' },
    hideDerivedServerFields: true,
  },
});

export const HetznerManualModeAllFields = meta.story({
  args: {
    hideDerivedServerFields: false,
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
    hideDerivedServerFields: false,
    entries: { record_name: 'edge-1.example.com', zone_id: 'zone-example-001', ttl: '120' },
  },
});

export const ExternalPluginFallback = meta.story({
  args: {
    descriptor: undefined,
    hideDerivedServerFields: false,
    provider: {
      ...MOCK_PROVIDERS[0]!,
      name: 'custom-vps-plugin',
      kind: 'custom-vps',
    },
    entries: { project_id: 'proj-01' },
  },
});
