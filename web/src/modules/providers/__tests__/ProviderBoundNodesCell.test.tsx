import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { renderWithProviders } from '@/test/testUtils';
import { ProviderBoundNodesCell } from '../ui/ProviderBoundNodesCell';
import { makeNode } from './fixtures';

describe('ProviderBoundNodesCell', () => {
  it('renders zero-node state inside a non-interactive muted Pill matching non-zero pill geometry', async () => {
    const user = userEvent.setup({ delay: null });
    const onParentClick = vi.fn();

    renderWithProviders(
      <div>
        <div onClick={onParentClick}>
          <ProviderBoundNodesCell nodes={[]} />
        </div>
        <ProviderBoundNodesCell nodes={[makeNode({ id: 1, name: 'edge-eu-01' })]} />
      </div>,
    );

    const zeroPill = screen.getByTestId('provider-bound-nodes-zero');
    expect(zeroPill).toHaveTextContent('0');
    expect(zeroPill.tagName).toBe('SPAN');
    expect(zeroPill).toHaveClass('waygate-pill', 'h-5', 'px-2.5', 'mono', 'text-fg-muted');
    expect(zeroPill.className).not.toContain('cursor-pointer');
    expect(zeroPill.className).not.toContain('hover:');

    const zeroLabel = zeroPill.querySelector('.waygate-pill-label');
    expect(zeroLabel).not.toBeNull();
    expect(zeroLabel).toHaveAttribute('translate', 'no');
    expect(zeroLabel).toHaveTextContent('0');

    const nonZeroTrigger = screen.getByTestId('provider-bound-nodes-trigger');
    const nonZeroPill = nonZeroTrigger.querySelector('.waygate-pill');
    expect(nonZeroPill).not.toBeNull();
    expect(nonZeroPill).toHaveClass('h-5', 'px-2.5', 'mono', 'text-fg');

    // Only the non-zero cell renders an interactive button trigger
    expect(screen.getAllByRole('button')).toHaveLength(1);

    // Clicking the non-interactive zero pill does not open a popover and lets row click bubble
    await user.click(zeroPill);
    expect(screen.queryByTestId('provider-bound-nodes-popover')).not.toBeInTheDocument();
    expect(onParentClick).toHaveBeenCalledTimes(1);
  });

  it('keeps zero-node pill consistent across Russian locale', () => {
    renderWithProviders(<ProviderBoundNodesCell nodes={[]} />, { lang: 'ru' });

    const zeroPill = screen.getByTestId('provider-bound-nodes-zero');
    expect(zeroPill).toHaveTextContent('0');
    expect(zeroPill).toHaveClass('waygate-pill', 'h-5', 'px-2.5', 'mono');
  });
});
