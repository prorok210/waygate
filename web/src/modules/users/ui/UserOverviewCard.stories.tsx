import preview from '../../../../.storybook/preview';
import type { UserDetailDTO } from '@/api/types';
import { MOCK_SUBSCRIPTIONS, MOCK_USERS } from '@/app/mocks/fixtures';
import { UserOverviewCard } from './UserOverviewCard';

const FULL_USER: UserDetailDTO = {
  ...MOCK_USERS[0]!,
  subscriptions_count: 2,
  active_subscriptions_count: 2,
  subscriptions: [
    {
      ...MOCK_SUBSCRIPTIONS[0]!,
      connected_ip: '198.51.100.42, 203.0.113.77',
    },
    {
      ...MOCK_SUBSCRIPTIONS[1]!,
      id: 102,
      user_id: 1,
      name: 'iphone-travel',
      xray_email: 'alice/iphone-travel',
      connected_ip: '192.0.2.10',
    },
  ],
};

const SPARSE_USER: UserDetailDTO = {
  ...MOCK_USERS[1]!,
  display_name: '',
  telegram_id: '',
  note: '',
  connected_ip: null,
  total_traffic_limit_bytes: 0,
  total_traffic_used_bytes: 1.5 * 1024 ** 3,
  subscriptions: [],
  subscriptions_count: 0,
  active_subscriptions_count: 0,
};

const DISABLED_MANY_IPS_USER: UserDetailDTO = {
  ...MOCK_USERS[2]!,
  status: 'disabled',
  subscriptions_count: 2,
  active_subscriptions_count: 0,
  subscriptions: [
    {
      ...MOCK_SUBSCRIPTIONS[2]!,
      status: 'disabled',
      connected_ip: '198.51.100.11, 198.51.100.12, 198.51.100.13, 203.0.113.44, 2001:db8::99',
    },
  ],
};

const LONG_VALUES_USER: UserDetailDTO = {
  ...FULL_USER,
  display_name: 'Alexandra Bartholomew-Kowalski (Platform SRE Lead EU-Central)',
  telegram_id: '@alexandra_platform_sre_ops',
  note: 'Primary corporate workstation + travel failover devices across EU and APAC gateways; do not auto-suspend during maintenance windows.',
  subscriptions: [
    {
      ...MOCK_SUBSCRIPTIONS[0]!,
      name: 'corporate-workstation-eu-primary',
      connected_ip: '2001:db8:85a3:0:0:8a2e:370:7334',
    },
  ],
};

const meta = preview.meta({
  title: 'Users/UserOverviewCard',
  component: UserOverviewCard,
  args: {
    user: FULL_USER,
  },
});

export const FullProfileMultiIp = meta.story({});

export const SparseMinimalProfile = meta.story({
  args: {
    user: SPARSE_USER,
  },
});

export const DisabledManyIps = meta.story({
  args: {
    user: DISABLED_MANY_IPS_USER,
  },
});

export const LongValues = meta.story({
  args: {
    user: LONG_VALUES_USER,
  },
});

export const MobileViewport = meta.story({
  parameters: {
    viewport: {
      options: {
        mobile390: { name: 'Mobile 390px', styles: { width: '390px', height: '844px' }, type: 'mobile' },
      },
    },
  },
  globals: {
    viewport: { value: 'mobile390', isRotated: false },
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});
