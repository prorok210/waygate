import type { Meta, StoryObj } from '@storybook/react-vite';
import { http, HttpResponse } from 'msw';
import { handlers } from '@/app/mocks/handlers';
import { SubscriptionIpHistorySection } from './SubscriptionIpHistorySection';

const meta: Meta<typeof SubscriptionIpHistorySection> = {
  title: 'Modules/Subscriptions/SubscriptionIpHistorySection',
  component: SubscriptionIpHistorySection,
  args: {
    subscriptionId: 1,
    open: true,
  },
  parameters: {
    msw: { handlers: [...handlers] },
  },
};

export default meta;
type Story = StoryObj<typeof SubscriptionIpHistorySection>;

export const Default: Story = {};
export const Empty: Story = { args: { subscriptionId: 3 } };
export const LoadError: Story = {
  parameters: {
    msw: {
      handlers: [
        http.get('/api/v1/subscriptions/:id/ip-history', () =>
          HttpResponse.json({ code: 'internal_error', error: 'Database unavailable' }, { status: 500 }),
        ),
        ...handlers,
      ],
    },
  },
};
