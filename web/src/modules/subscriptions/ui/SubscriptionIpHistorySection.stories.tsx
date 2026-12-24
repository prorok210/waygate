import type { Meta, StoryObj } from '@storybook/react-vite';
import { delay, http, HttpResponse } from 'msw';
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
export const Loading: Story = {
  parameters: {
    msw: {
      handlers: [
        http.get('/api/v1/subscriptions/:id/ip-history', async () => {
          await delay('infinite');
          return HttpResponse.json({ items: [], total: 0 });
        }),
        ...handlers,
      ],
    },
  },
};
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
export const LongStringsAndPagination: Story = {
  parameters: {
    msw: {
      handlers: [
        http.get('/api/v1/subscriptions/:id/ip-history', () =>
          HttpResponse.json({
            total: 52,
            items: [
              {
                id: 901,
                subscription_id: 1,
                subscription_name: 'ultra-long-workstation-subscription-profile-name-2026',
                ip: '2001:0db8:85a3:0000:0000:8a2e:0370:7334',
                last_node_id: 1,
                last_node_name: 'eu-central-frankfurt-primary-relay-node-production-01',
                first_seen_at: '2026-11-01T00:00:00Z',
                last_seen_at: '2026-12-02T15:00:00Z',
                seen_count: 1420,
                online: true,
              },
            ],
          }),
        ),
        ...handlers,
      ],
    },
  },
};
export const MobileViewport: Story = {
  globals: { viewport: { value: 'mobile1', isRotated: false } },
};
export const RussianLocale: Story = {
  globals: { locale: 'ru' },
};
