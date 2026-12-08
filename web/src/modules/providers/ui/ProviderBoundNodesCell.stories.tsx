import { expect, fn, screen, within } from 'storybook/test';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import preview from '../../../../.storybook/preview';
import { ProviderBoundNodesCell } from './ProviderBoundNodesCell';

const MANY_NODES = Array.from({ length: 65 }, (_, idx) => ({
  ...MOCK_NODES[0]!,
  id: 200 + idx,
  name: `node-cluster-${String(idx + 1).padStart(3, '0')}`,
}));

const meta = preview.meta({
  title: 'Providers/ProviderBoundNodesCell',
  component: ProviderBoundNodesCell,
  args: {
    nodes: MOCK_NODES.slice(0, 3),
    onSelectNode: fn(),
  },
});

export const ZeroNodes = meta.story({
  args: {
    nodes: [],
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('provider-bound-nodes-zero')).toHaveTextContent('0');
  },
});

export const FewNodesHoverPopover = meta.story({
  play: async ({ canvasElement, userEvent }) => {
    const canvas = within(canvasElement);
    const trigger = canvas.getByTestId('provider-bound-nodes-trigger');
    await expect(trigger).toHaveTextContent('3');
    await userEvent.click(trigger);
    const popover = await screen.findByTestId('provider-bound-nodes-popover');
    await expect(within(popover).getByText(MOCK_NODES[0]!.name)).toBeVisible();
  },
});

export const LargeListWithFilterAndCap = meta.story({
  args: {
    nodes: MANY_NODES,
  },
  play: async ({ canvasElement, userEvent }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('provider-bound-nodes-trigger'));
    const popover = await screen.findByTestId('provider-bound-nodes-popover');
    await expect(within(popover).getByText('Showing 50 of 65 nodes')).toBeVisible();
    await userEvent.type(within(popover).getByPlaceholderText('Filter bound nodes…'), '065');
    await expect(within(popover).getByText('node-cluster-065')).toBeVisible();
  },
});
