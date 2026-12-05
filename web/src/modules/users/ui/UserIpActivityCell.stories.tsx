import { expect, screen } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { UserIpActivityEntry } from '../model/ipActivity';
import { UserIpActivityCell } from './UserIpActivityCell';

const MULTI_ENTRIES: UserIpActivityEntry[] = [
  {
    ip: '198.51.100.42',
    subscriptionId: 1,
    subscriptionName: 'macbook-pro',
    subscriptionStatus: 'active',
  },
  {
    ip: '203.0.113.77',
    subscriptionId: 1,
    subscriptionName: 'macbook-pro',
    subscriptionStatus: 'active',
  },
  {
    ip: '192.0.2.10',
    subscriptionId: 2,
    subscriptionName: 'travel-router',
    subscriptionStatus: 'limited',
  },
];

const meta = preview.meta({
  title: 'Users/UserIpActivityCell',
  component: UserIpActivityCell,
  args: {
    entries: MULTI_ENTRIES,
  },
});

export const MultipleIps = meta.story({
  play: async ({ canvas, userEvent }) => {
    const trigger = canvas.getByTestId('user-ip-activity-trigger');
    await expect(canvas.getByTestId('user-ip-activity-primary')).toHaveTextContent('198.51.100.42');
    await expect(canvas.getByTestId('user-ip-activity-more')).toHaveTextContent('+2 more');

    await userEvent.click(trigger);
    const popover = await screen.findByTestId('user-ip-activity-popover');
    await expect(popover).toBeVisible();
  },
});

export const SingleIp = meta.story({
  args: {
    entries: [MULTI_ENTRIES[0]!],
  },
});

export const Offline = meta.story({
  args: {
    entries: [],
  },
});

export const UnattributedUserFallback = meta.story({
  args: {
    entries: [
      {
        ip: '192.0.2.84',
        subscriptionId: null,
        subscriptionName: null,
        subscriptionStatus: null,
      },
    ],
  },
});

export const LongIPv6AndLongSubscriptionName = meta.story({
  args: {
    entries: [
      {
        ip: '2001:db8:85a3:0:0:8a2e:370:7334',
        subscriptionId: 42,
        subscriptionName: 'engineering-corporate-workstation-eu-central-primary',
        subscriptionStatus: 'active',
      },
      {
        ip: '2001:db8:cafe:11::99',
        subscriptionId: 43,
        subscriptionName: 'mobile-backup-relay-profile',
        subscriptionStatus: 'disabled',
      },
    ],
  },
});

export const MobileViewport = meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain('ещё 2');
  },
});
