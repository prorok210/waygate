import type { Meta, StoryObj } from '@storybook/react-vite';
import { http, HttpResponse } from 'msw';
import { handlers } from '@/app/mocks/handlers';
import { UserIpHistorySection } from './UserIpHistorySection';

const meta: Meta<typeof UserIpHistorySection> = {
  title: 'Modules/Users/UserIpHistorySection',
  component: UserIpHistorySection,
  args: {
    userId: 1,
  },
  parameters: {
    msw: { handlers: [...handlers] },
  },
};

export default meta;
type Story = StoryObj<typeof UserIpHistorySection>;

export const Default: Story = {};
export const Empty: Story = { args: { userId: 3 } };
export const LoadError: Story = {
  parameters: {
    msw: {
      handlers: [
        http.get('/api/v1/users/:id/ip-history', () =>
          HttpResponse.json({ code: 'internal_error', error: 'Database unavailable' }, { status: 500 }),
        ),
        ...handlers,
      ],
    },
  },
};
