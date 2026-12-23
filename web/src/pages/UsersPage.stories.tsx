import { HttpResponse, http } from 'msw';
import { expect, screen, within } from 'storybook/test';
import preview from '../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { MOCK_SUBSCRIPTIONS, MOCK_USERS, STORY_NOW } from '@/app/mocks/fixtures';
import { handlers } from '@/app/mocks/handlers';
import { UsersPage } from './UsersPage';

const LONG_USERS: Schemas['UserDTO'][] = [
  {
    ...MOCK_USERS[0]!,
    id: 11,
    username: 'alexandra.bartholomew-kowalski-eu-ops',
    display_name: 'Alexandra Bartholomew-Kowalski (Platform SRE Lead)',
    telegram_id: '@alexandra_platform_sre_team_eu',
    subscriptions_count: 2,
    active_subscriptions_count: 2,
    connected_ip: '2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12',
  },
  ...MOCK_USERS,
];

const LONG_SUBS: Schemas['SubscriptionDTO'][] = [
  {
    ...MOCK_SUBSCRIPTIONS[0]!,
    id: 201,
    user_id: 11,
    username: 'alexandra.bartholomew-kowalski-eu-ops',
    name: 'engineering-corporate-workstation-eu-central-primary',
    connected_ip: '2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12, 203.0.113.44',
  },
  {
    ...MOCK_SUBSCRIPTIONS[1]!,
    id: 202,
    user_id: 11,
    username: 'alexandra.bartholomew-kowalski-eu-ops',
    name: 'backup-travel-relay-gateway-profile',
    connected_ip: '192.0.2.88, 203.0.113.99',
    updated_at: STORY_NOW,
  },
  ...MOCK_SUBSCRIPTIONS,
];

const meta = preview.meta({
  title: 'Pages/UsersPage',
  component: UsersPage,
  parameters: {
    layout: 'padded',
    useMsw: true,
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

export const Loading = meta.story({
  parameters: { skipQuerySettle: true },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/users', () => new Promise(() => {})),
      http.get('/api/v1/subscriptions', () => new Promise(() => {})),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(canvas.queryByRole('table')).not.toBeInTheDocument();
  },
});

export const EmptyUsers = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/users', () => HttpResponse.json({ items: [], total: 0 })),
      http.get('/api/v1/subscriptions', () => HttpResponse.json({ items: [], total: 0 })),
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

export const DeleteUserError = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.delete('/api/v1/users/:id', () =>
        HttpResponse.json(
          { code: 'internal_error', error: 'Delete failed on control plane.' },
          { status: 500 },
        ),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas, userEvent }) => {
    const table = await canvas.findByRole('table');
    const aliceRow = within(table).getByRole('link', { name: 'alice' }).closest('tr')!;
    await userEvent.click(within(aliceRow).getByRole('button', { name: 'Delete' }));
    const dialog = await screen.findByRole('alertdialog');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Delete User' }));
    await expect(await within(dialog).findByRole('alert')).toHaveTextContent(
      'Delete failed on control plane.',
    );
  },
});

export const LongStringsAndManyIps = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/users', () => HttpResponse.json({ items: LONG_USERS, total: LONG_USERS.length })),
      http.get('/api/v1/subscriptions', () =>
        HttpResponse.json({ items: LONG_SUBS, total: LONG_SUBS.length }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas, userEvent }) => {
    const table = await canvas.findByRole('table');
    const longRow = within(table)
      .getByRole('link', { name: 'alexandra.bartholomew-kowalski-eu-ops' })
      .closest('tr')!;
    await userEvent.click(within(longRow).getByTestId('user-ip-activity-trigger'));
    await expect(await screen.findByTestId('user-ip-activity-popover')).toBeVisible();
  },
});

export const MobileViewport = meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
  play: async ({ canvas, userEvent }) => {
    const mobileCards = await canvas.findByTestId('datatable-mobile-cards');
    await expect(mobileCards).toBeVisible();
    const aliceCard = within(mobileCards).getByRole('link', { name: 'alice' }).closest('[tabindex]')!;
    await userEvent.click(within(aliceCard as HTMLElement).getByRole('button', { name: 'Show Details' }));
    await expect(await within(mobileCards).findByTestId('user-expanded-subscriptions')).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});
