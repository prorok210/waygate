import { expect, fn, screen, waitFor } from 'storybook/test';
import { MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import preview from '../../../../.storybook/preview';
import type { RoutingProfileDTO } from '../model/routingProfileModel';
import { RoutingProfileDetailDrawer } from './RoutingProfileDetailDrawer';

const SAMPLE_PROFILE: RoutingProfileDTO = {
  id: 1,
  name: 'split-gateway-a',
  description: 'Route streaming domains via EU gateway and block telemetry',
  core_type: 'xray',
  enabled: true,
  bound_nodes: 2,
  rules: [
    {
      name: 'Block ads',
      action: 'block',
      domains: ['geosite:category-ads'],
    },
    {
      name: 'Streaming via gateway',
      action: 'gateway',
      gateway_id: MOCK_GATEWAYS[0]!.id,
      domains: ['domain:stream.example.com'],
      ports: '443',
    },
  ],
  created_at: '2026-11-15T10:00:00Z',
  updated_at: '2026-12-02T14:00:00Z',
};

const meta = preview.meta({
  title: 'RoutingProfiles/RoutingProfileDetailDrawer',
  component: RoutingProfileDetailDrawer,
  args: {
    profile: SAMPLE_PROFILE,
    gateways: MOCK_GATEWAYS,
    nodes: MOCK_NODES,
    canMutate: true,
    onClose: fn(),
    onEdit: fn(),
  },
});

export const XrayProfile = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  },
});

export const EmptyRulesViewer = meta.story({
  args: {
    profile: { ...SAMPLE_PROFILE, enabled: false, rules: [] },
    canMutate: false,
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});
