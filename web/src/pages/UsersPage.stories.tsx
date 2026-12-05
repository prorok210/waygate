import { HttpResponse, http } from 'msw';
import { expect, screen, within } from 'storybook/test';
import preview from '../../.storybook/preview';
import { handlers } from '@/app/mocks/handlers';
import { UsersPage } from './UsersPage';

const meta = preview.meta({
  title: 'Pages/UsersPage',
  component: UsersPage,
  parameters: {
    layout: 'padded',
  },
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
});

export const Default = meta.story({
  play: async ({ canvas, userEvent }) => {
    const table = await canvas.findByRole('table');
    const aliceRow = within(table).getByRole('link', { name: 'alice' }).closest('tr')!;
    await userEvent.click(within(aliceRow).getByText('1 / 1 active'));

    const expanded = await within(table).findByTestId('user-expanded-subscriptions');
    await expect(expanded).toBeVisible();
    await expect(within(expanded).getByText('macbook-pro')).toBeVisible();

    await userEvent.click(within(aliceRow).getByTestId('user-ip-activity-trigger'));
    await expect(await screen.findByTestId('user-ip-activity-popover')).toBeVisible();
  },
});

export const EmptyUsers = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/users', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/subscriptions', () => HttpResponse.json({ items: [] })),
      ...handlers,
    );
  },
});

export const LoadError = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/users', () =>
        HttpResponse.json({ code: 'unavailable', error: 'Unable to load users.' }, { status: 500 }),
      ),
      ...handlers,
    );
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});
