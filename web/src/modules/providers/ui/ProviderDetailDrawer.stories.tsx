import { expect, fn, screen, waitFor } from 'storybook/test';
import { MOCK_NODES, MOCK_PROVIDERS } from '@/app/mocks/fixtures';
import { MOCK_PROVIDER_CATALOG } from '@/app/mocks/fixturesProviders';
import preview from '../../../../.storybook/preview';
import { ProviderDetailDrawer } from './ProviderDetailDrawer';

const SAMPLE_PROVIDER = MOCK_PROVIDERS[0]!;
const SAMPLE_DESCRIPTOR = MOCK_PROVIDER_CATALOG.find((d) => d.kind === SAMPLE_PROVIDER.kind);

const meta = preview.meta({
  title: 'Providers/ProviderDetailDrawer',
  component: ProviderDetailDrawer,
  args: {
    provider: SAMPLE_PROVIDER,
    descriptor: SAMPLE_DESCRIPTOR,
    boundNodes: MOCK_NODES.slice(0, 2),
    canMutate: true,
    onClose: fn(),
    onTestConnection: fn(),
    onEdit: fn(),
  },
});

export const Default = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  },
});

export const UnboundError = meta.story({
  args: {
    boundNodes: [],
    liveTestState: {
      ok: false,
      detail: 'Cloudflare API token lacks Zone.DNS:Edit permission',
    },
  },
});

export const ViewerReadOnly = meta.story({
  args: { canMutate: false },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});
