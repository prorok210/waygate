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
  play: async ({ canvasElement, userEvent }) => {
    const canvas = within(canvasElement);
    const pill = canvas.getByTestId('provider-bound-nodes-zero');
    await expect(pill).toHaveTextContent('0');
    await expect(pill.className).toContain('waygate-pill');
    await expect(pill.className).toContain('mono');
    await expect(pill.className).toContain('px-2.5');
    await expect(canvas.queryByRole('button')).not.toBeInTheDocument();
    await userEvent.click(pill);
    await expect(screen.queryByTestId('provider-bound-nodes-popover')).not.toBeInTheDocument();
  },
});

export const AlignmentComparison = meta.story({
  render: () => (
    <div className="inline-flex flex-col items-start gap-2 rounded-md border border-line-hairline bg-surface p-3">
      <ProviderBoundNodesCell nodes={[]} />
      <ProviderBoundNodesCell nodes={MOCK_NODES.slice(0, 1)} />
      <ProviderBoundNodesCell nodes={MOCK_NODES.slice(0, 3)} />
      <ProviderBoundNodesCell nodes={MANY_NODES} />
    </div>
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const zeroPill = canvas.getByTestId('provider-bound-nodes-zero');
    const triggers = canvas.getAllByTestId('provider-bound-nodes-trigger');
    const singleDigitPill = triggers[0]!.querySelector('.waygate-pill');
    await expect(singleDigitPill).not.toBeNull();

    const zeroRect = zeroPill.getBoundingClientRect();
    const nonZeroRect = singleDigitPill!.getBoundingClientRect();
    const zeroLabel = zeroPill.querySelector('.waygate-pill-label');
    const nonZeroLabel = singleDigitPill!.querySelector('.waygate-pill-label');
    await expect(zeroLabel).not.toBeNull();
    await expect(nonZeroLabel).not.toBeNull();

    const zeroLabelRect = zeroLabel!.getBoundingClientRect();
    const nonZeroLabelRect = nonZeroLabel!.getBoundingClientRect();
    const zeroLabelOffsetY = zeroLabelRect.top - zeroRect.top;
    const nonZeroLabelOffsetY = nonZeroLabelRect.top - nonZeroRect.top;
    await expect(Math.abs(zeroRect.height - nonZeroRect.height)).toBeLessThanOrEqual(0.5);
    await expect(Math.abs(zeroRect.left - nonZeroRect.left)).toBeLessThanOrEqual(0.5);
    await expect(Math.abs(zeroRect.width - nonZeroRect.width)).toBeLessThanOrEqual(0.5);
    await expect(Math.abs(zeroLabelRect.left - nonZeroLabelRect.left)).toBeLessThanOrEqual(0.5);
    await expect(Math.abs(zeroLabelOffsetY - nonZeroLabelOffsetY)).toBeLessThanOrEqual(0.5);
    await expect(getComputedStyle(zeroPill).cursor).not.toBe('pointer');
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
