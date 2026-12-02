import { expect, screen } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_SUBSCRIPTIONS } from '@/app/mocks/fixtures';
import { SubscriptionChainsBadge } from './SubscriptionChainsBadge';

const meta = preview.meta({
  title: 'Subscriptions/SubscriptionChainsBadge',
  component: SubscriptionChainsBadge,
  parameters: {
    a11y: {
      // Base 43b49cc HoverPopover (Radix Popover) omits aria-label on role="dialog" content; tracked for Worker 1.
      config: { rules: [{ id: 'aria-dialog-name', enabled: false }] },
    },
  },
  args: {
    chains: MOCK_SUBSCRIPTIONS[0]!.chains,
  },
});

export const MultipleChains = meta.story({
  play: async ({ canvas, userEvent }) => {
    const trigger = canvas.getByTestId('subscription-chains-trigger');
    await userEvent.click(trigger);
    const popover = await screen.findByTestId('subscription-chains-popover');
    await expect(popover).toBeVisible();
  },
});

export const SingleChain = meta.story({
  args: {
    chains: MOCK_SUBSCRIPTIONS[1]!.chains,
  },
});

export const Unbound = meta.story({
  args: {
    chains: [],
  },
});
