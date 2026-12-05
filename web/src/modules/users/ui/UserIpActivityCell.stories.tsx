import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { UserIpActivityCell } from './UserIpActivityCell';

const meta = preview.meta({
  title: 'Users/UserIpActivityCell',
  component: UserIpActivityCell,
  args: {
    entries: [],
  },
});

export const Offline = meta.story({
  args: {
    entries: [],
  },
});

export const SingleActiveSession = meta.story({
  args: {
    entries: [
      {
        ip: '198.51.100.42',
        subscriptionId: 1,
        subscriptionName: 'work-laptop',
        subscriptionStatus: 'active',
      },
    ],
  },
});

export const MultipleIpsWithOverflow = meta.story({
  args: {
    entries: [
      {
        ip: '198.51.100.42',
        subscriptionId: 1,
        subscriptionName: 'work-laptop',
        subscriptionStatus: 'active',
      },
      {
        ip: '203.0.113.77',
        subscriptionId: 2,
        subscriptionName: 'iphone-16',
        subscriptionStatus: 'active',
      },
      {
        ip: '192.0.2.10',
        subscriptionId: 3,
        subscriptionName: 'travel-router',
        subscriptionStatus: 'limited',
      },
    ],
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain('+2 more');
  },
});

export const LongIpv6AndName = meta.story({
  args: {
    entries: [
      {
        ip: '2001:db8:85a3::8a2e:370:7334',
        subscriptionId: 4,
        subscriptionName: 'very-long-subscription-device-identifier',
        subscriptionStatus: 'active',
      },
      {
        ip: '2001:db8:85a3::1',
        subscriptionId: 5,
        subscriptionName: 'backup',
        subscriptionStatus: 'active',
      },
    ],
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  args: {
    entries: [
      {
        ip: '198.51.100.42',
        subscriptionId: 1,
        subscriptionName: 'work-laptop',
        subscriptionStatus: 'active',
      },
      {
        ip: '203.0.113.77',
        subscriptionId: 2,
        subscriptionName: 'iphone-16',
        subscriptionStatus: 'active',
      },
      {
        ip: '192.0.2.10',
        subscriptionId: 3,
        subscriptionName: 'travel-router',
        subscriptionStatus: 'limited',
      },
    ],
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain('ещё 2');
  },
});
