import type { Meta, StoryObj } from '@storybook/react-vite';
import { handlers } from '@/app/mocks/handlers';
import { SubscriptionDevicesSection } from './SubscriptionDevicesSection';

const meta: Meta<typeof SubscriptionDevicesSection> = {
  title: 'Modules/Subscriptions/SubscriptionDevicesSection',
  component: SubscriptionDevicesSection,
  args: {
    subscriptionId: 1,
    open: true,
    canMutate: true,
  },
  parameters: {
    msw: { handlers: [...handlers] },
  },
};

export default meta;
type Story = StoryObj<typeof SubscriptionDevicesSection>;

export const Default: Story = {};
export const Empty: Story = { args: { subscriptionId: 3 } };
export const ViewerReadOnly: Story = { args: { canMutate: false } };
