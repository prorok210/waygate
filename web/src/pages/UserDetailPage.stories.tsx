import { useState } from 'react';
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from '@tanstack/react-router';
import { HttpResponse, http } from 'msw';
import { expect } from 'storybook/test';
import preview from '../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { MOCK_SUBSCRIPTIONS, MOCK_USERS } from '@/app/mocks/fixtures';
import { handlers } from '@/app/mocks/handlers';
import { UserDetailPage } from './UserDetailPage';

function UserDetailRouteHarness({ path }: { path: string }) {
  const [router] = useState(() => {
    const rootRoute = createRootRoute();
    const detailRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: '/users/$id',
      component: UserDetailPage,
    });
    const usersRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: '/users',
      component: () => null,
    });
    return createRouter({
      routeTree: rootRoute.addChildren([detailRoute, usersRoute]),
      history: createMemoryHistory({ initialEntries: [path] }),
    });
  });
  return <RouterProvider router={router} />;
}

const SPARSE_USER_DETAIL: Schemas['UserDetailDTO'] = {
  ...MOCK_USERS[1]!,
  display_name: '',
  telegram_id: '',
  note: '',
  connected_ip: null,
  total_traffic_limit_bytes: 0,
  total_traffic_used_bytes: 1.5 * 1024 ** 3,
  subscriptions_count: 0,
  active_subscriptions_count: 0,
  subscriptions: [],
};

const MANY_IPS_LONG_USER: Schemas['UserDetailDTO'] = {
  ...MOCK_USERS[0]!,
  display_name: 'Alexandra Bartholomew-Kowalski (Platform SRE Lead)',
  telegram_id: '@alexandra_platform_sre_ops',
  note: 'Primary corporate workstation + travel failover devices across EU and APAC gateways.',
  subscriptions: [
    {
      ...MOCK_SUBSCRIPTIONS[0]!,
      name: 'engineering-corporate-workstation-eu-central-primary',
      connected_ip: '2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12',
    },
    {
      ...MOCK_SUBSCRIPTIONS[1]!,
      id: 102,
      user_id: 1,
      name: 'iphone-travel-relay',
      xray_email: 'alice/iphone-travel-relay',
      connected_ip: '192.0.2.10, 203.0.113.44, 203.0.113.77',
    },
  ],
};

const meta = preview.meta({
  title: 'Pages/UserDetailPage',
  component: UserDetailRouteHarness,
  parameters: {
    layout: 'padded',
    useMsw: true,
  },
  args: {
    path: '/users/1',
  },
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
});

export const Default = meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('user-detail-summary')).toBeVisible();
    await expect(await canvas.findByRole('heading', { name: 'Owned Subscriptions' })).toBeVisible();
  },
});

export const Loading = meta.story({
  parameters: { skipQuerySettle: true },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/users/1', () => new Promise(() => {})),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(canvas.queryByTestId('user-detail-summary')).not.toBeInTheDocument();
  },
});

export const SparseNoSubscriptions = meta.story({
  args: {
    path: '/users/2',
  },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/users/2', () => HttpResponse.json(SPARSE_USER_DETAIL)),
      ...handlers,
    );
  },
});

export const LongStringsAndManyIps = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/users/1', () => HttpResponse.json(MANY_IPS_LONG_USER)),
      ...handlers,
    );
  },
});

export const MobileViewport = meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('user-detail-summary')).toBeVisible();
  },
});

export const LoadError = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/users/1', () =>
        HttpResponse.json({ code: 'unavailable', error: 'Unable to load user.' }, { status: 500 }),
      ),
      ...handlers,
    );
  },
});

export const NotFound = meta.story({
  args: {
    path: '/users/999',
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});
