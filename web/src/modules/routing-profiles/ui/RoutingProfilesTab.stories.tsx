import type { Meta, StoryObj } from '@storybook/react-vite';
import { HttpResponse, http } from 'msw';
import { handlers } from '@/app/mocks/handlers';
import { RoutingProfilesTab } from './RoutingProfilesTab';

const meta = {
  title: 'Modules/RoutingProfiles/RoutingProfilesTab',
  component: RoutingProfilesTab,
  parameters: {
    msw: { handlers },
  },
} satisfies Meta<typeof RoutingProfilesTab>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {};

export const Empty: Story = {
  parameters: {
    msw: {
      handlers: [http.get('*/api/v1/routing-profiles', () => HttpResponse.json({ items: [] })), ...handlers],
    },
  },
};

export const LoadError: Story = {
  parameters: {
    msw: {
      handlers: [
        http.get('*/api/v1/routing-profiles', () =>
          HttpResponse.json({ code: 'internal_error', error: 'boom' }, { status: 500 }),
        ),
        ...handlers,
      ],
    },
  },
};

export const RussianLocale: Story = {
  globals: { locale: 'ru' },
};

export const LightTheme: Story = {
  globals: { theme: 'light' },
};

export const MobileViewport: Story = {
  parameters: {
    viewport: { defaultViewport: 'mobile1' },
  },
};
