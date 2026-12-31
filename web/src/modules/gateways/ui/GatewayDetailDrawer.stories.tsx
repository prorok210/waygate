import { expect, fn, screen, waitFor } from 'storybook/test';
import { MOCK_CHAINS, MOCK_GATEWAYS } from '@/app/mocks/fixtures';
import preview from '../../../../.storybook/preview';
import { GatewayDetailDrawer } from './GatewayDetailDrawer';

const meta = preview.meta({
  title: 'Gateways/GatewayDetailDrawer',
  component: GatewayDetailDrawer,
  args: {
    gateway: MOCK_GATEWAYS[0]!,
    linkedChains: [MOCK_CHAINS[0]!],
    canMutate: true,
    onClose: fn(),
    onProbe: fn(),
    onEdit: fn(),
  },
});

export const Healthy = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  },
});

export const DistinctEgressIp = meta.story({
  args: {
    gateway: {
      ...MOCK_GATEWAYS[0]!,
      last_probe_egress_ip: '198.51.100.77',
    },
  },
});

export const ProbeFailed = meta.story({
  args: {
    gateway: {
      ...MOCK_GATEWAYS[0]!,
      last_probe_ok: false,
      last_probe_error: 'tls handshake timeout',
      last_probe_rtt_ms: 0,
    },
    linkedChains: [],
  },
});

export const ViewerReadOnly = meta.story({
  args: {
    canMutate: false,
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});

export const LightTheme = meta.story({
  globals: { theme: 'light' },
});

export const MobileViewport = meta.story({
  globals: { viewport: { value: 'mobile1' } },
});
