import { expect, screen } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { OnlineIpsList } from './OnlineIpsList';

const meta = preview.meta({
  title: 'Subscriptions/OnlineIpsList',
  component: OnlineIpsList,
  args: {
    ips: ['192.0.2.10', '198.51.100.20', '203.0.113.30', '2001:db8::40'],
  },
});

export const OverflowWithHoverPopover = meta.story({
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.getAllByTestId('online-ip-chip')).toHaveLength(3);
    await expect(canvas.getByTestId('online-ips-overflow')).toHaveTextContent('+1');

    await userEvent.click(canvas.getByTestId('online-ips-trigger'));
    const popover = await screen.findByTestId('online-ips-popover');
    await expect(popover).toBeVisible();
    await expect(popover).toHaveTextContent('2001:db8::40');
  },
});

export const ColumnUpToThree = meta.story({
  args: {
    ips: ['198.51.100.42', '203.0.113.77', '192.0.2.10'],
  },
});

export const SingleIp = meta.story({
  args: {
    ips: ['198.51.100.42'],
  },
});

export const Offline = meta.story({
  args: {
    ips: [],
  },
});

export const ManyIpsScrollable = meta.story({
  args: {
    ips: [
      '192.0.2.10',
      '192.0.2.11',
      '198.51.100.20',
      '198.51.100.21',
      '203.0.113.30',
      '203.0.113.31',
      '2001:db8:85a3:0:0:8a2e:370:7334',
      '2001:db8:cafe:11::99',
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
});
