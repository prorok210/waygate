import type { Meta, StoryObj } from '@storybook/react-vite';
import { fn } from 'storybook/test';
import { MOCK_ACCESS_GROUPS, MOCK_CHAINS } from '@/app/mocks/fixtures';
import { SubscriptionsBulkBar } from './SubscriptionsBulkBar';

const meta: Meta<typeof SubscriptionsBulkBar> = {
  title: 'Modules/Subscriptions/SubscriptionsBulkBar',
  component: SubscriptionsBulkBar,
  args: {
    selectedCount: 3,
    accessGroups: MOCK_ACCESS_GROUPS,
    chains: MOCK_CHAINS,
    isPending: false,
    onClear: fn(),
    onApply: fn(async () => undefined),
  },
};

export default meta;
type Story = StoryObj<typeof SubscriptionsBulkBar>;

export const SelectedThree: Story = {};
export const Pending: Story = { args: { isPending: true } };
export const MobileViewport: Story = {
  parameters: { viewport: { defaultViewport: 'mobile390' } },
};
