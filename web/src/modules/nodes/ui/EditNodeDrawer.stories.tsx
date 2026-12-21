import { expect, fn, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { handlers } from '@/app/mocks/handlers';
import { EditNodeDrawer } from './EditNodeDrawer';

const directNode = MOCK_NODES[0]!;
const reverseNode = MOCK_NODES[3]!;

const meta = preview.meta({
  title: 'Nodes/EditNodeDrawer',
  component: EditNodeDrawer,
  parameters: { layout: 'fullscreen', useMsw: true },
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
  args: {
    open: true,
    onOpenChange: fn(),
    node: directNode,
  },
});

export const DirectNodeWithProviders = meta.story({
  play: async () => {
    const dialog = await within(document.body).findByRole('dialog');
    const checkbox = await within(dialog).findByTestId('edit-node-providers-sync-dns-on-save');
    await expect(checkbox).not.toBeChecked();
  },
});

export const ReverseTunnelNode = meta.story({
  args: {
    node: reverseNode,
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});
