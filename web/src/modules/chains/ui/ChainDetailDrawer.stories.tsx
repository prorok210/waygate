import { expect, fn, screen, waitFor } from 'storybook/test';
import { MOCK_CHAINS, MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import preview from '../../../../.storybook/preview';
import { ChainDetailDrawer } from './ChainDetailDrawer';

const NODES_BY_ID = new Map(MOCK_NODES.map((n) => [n.id, n]));
const GATEWAYS_BY_ID = new Map(MOCK_GATEWAYS.map((g) => [g.id, g]));

const meta = preview.meta({
  title: 'Chains/ChainDetailDrawer',
  component: ChainDetailDrawer,
  args: {
    chain: MOCK_CHAINS[0]!,
    nodesById: NODES_BY_ID,
    gatewaysById: GATEWAYS_BY_ID,
    subCount: 2,
    canMutate: true,
    onClose: fn(),
    onProbe: fn(),
    onOpenEditor: fn(),
  },
});

export const GatewayEgress = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('a[href="/gateways?gateway=1"]')).not.toBeNull();
  },
});

export const DirectEgress = meta.story({
  args: {
    chain: MOCK_CHAINS[1]!,
    subCount: 1,
  },
});

export const BlackholeWithProbeError = meta.story({
  args: {
    chain: MOCK_CHAINS[2]!,
    subCount: 1,
  },
});

export const MultiHopSingboxAndXray = meta.story({
  args: {
    chain: MOCK_CHAINS[3]!,
    subCount: 0,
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
