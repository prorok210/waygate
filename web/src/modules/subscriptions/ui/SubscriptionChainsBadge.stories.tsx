import { expect, screen, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { SubscriptionChainDTO } from '@/api/types';
import { MOCK_SUBSCRIPTIONS } from '@/app/mocks/fixtures';
import { SubscriptionChainsBadge } from './SubscriptionChainsBadge';

const MANY_CHAINS: SubscriptionChainDTO[] = [
  ...MOCK_SUBSCRIPTIONS[0]!.chains,
  {
    chain_id: 4,
    chain_name: 'sg-low-latency',
    chain_label: 'SG Low Latency',
    client_uuid: '11111111-2222-4333-8444-555555555510',
  },
  {
    chain_id: 5,
    chain_name: 'jp-edge-xhttp',
    chain_label: 'JP Edge XHTTP',
    client_uuid: '11111111-2222-4333-8444-555555555511',
  },
  {
    chain_id: 6,
    chain_name: 'nl-mesh-primary',
    chain_label: 'NL Mesh Primary',
    client_uuid: '11111111-2222-4333-8444-555555555512',
  },
  {
    chain_id: 7,
    chain_name: 'fi-direct-exit',
    chain_label: 'FI Direct Exit',
    client_uuid: '11111111-2222-4333-8444-555555555513',
  },
  {
    chain_id: 8,
    chain_name: 'uk-vision-edge',
    chain_label: 'UK Vision Edge',
    client_uuid: '11111111-2222-4333-8444-555555555514',
  },
  {
    chain_id: 9,
    chain_name: 'ch-privacy-relay',
    chain_label: 'CH Privacy Relay',
    client_uuid: '11111111-2222-4333-8444-555555555515',
  },
  {
    chain_id: 10,
    chain_name: 'ca-fallback-exit',
    chain_label: 'CA Fallback Exit',
    client_uuid: '11111111-2222-4333-8444-555555555516',
  },
];

const meta = preview.meta({
  title: 'Subscriptions/SubscriptionChainsBadge',
  component: SubscriptionChainsBadge,
  args: {
    chains: MOCK_SUBSCRIPTIONS[0]!.chains,
  },
});

export const OverflowMorePopover = meta.story({
  args: {
    chains: MANY_CHAINS.slice(0, 4),
  },
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.getByRole('link', { name: 'eu-xhttp-relay' })).toBeVisible();
    await expect(canvas.getByRole('link', { name: 'de-direct-vision' })).toBeVisible();
    await expect(canvas.queryByText(/11111111/)).toBeNull();

    const trigger = canvas.getByTestId('subscription-chains-trigger');
    await expect(trigger).toHaveTextContent('+2 more');
    await userEvent.click(trigger);

    const popover = await screen.findByTestId('subscription-chains-popover');
    await expect(popover).toBeVisible();
    await expect(within(popover).getByRole('link', { name: 'us-backup-vision' })).toBeVisible();
    await expect(within(popover).getByRole('link', { name: 'sg-low-latency' })).toBeVisible();
    await expect(within(popover).queryByText(/11111111/)).toBeNull();
  },
});

export const TwoChains = meta.story({
  args: {
    chains: MOCK_SUBSCRIPTIONS[0]!.chains.slice(0, 2),
  },
});

export const SingleChain = meta.story({
  args: {
    chains: MOCK_SUBSCRIPTIONS[1]!.chains,
  },
});

export const Unbound = meta.story({
  args: {
    chains: [],
  },
});

export const LongChainNames = meta.story({
  args: {
    chains: [
      {
        chain_id: 21,
        chain_name: 'eu-frankfurt-primary-multihop-xhttp-relay-01',
        chain_label: 'Long EU Relay',
        client_uuid: '11111111-2222-4333-8444-555555555521',
      },
      {
        chain_id: 22,
        chain_name: 'us-virginia-secondary-vision-egress-02',
        chain_label: 'Long US Exit',
        client_uuid: '11111111-2222-4333-8444-555555555522',
      },
      {
        chain_id: 23,
        chain_name: 'ap-singapore-failover-multihop-exit-03',
        chain_label: 'Long SG Exit',
        client_uuid: '11111111-2222-4333-8444-555555555523',
      },
    ],
  },
});

export const ManyChainsScrollable = meta.story({
  args: {
    chains: MANY_CHAINS,
  },
  play: async ({ canvas, userEvent }) => {
    const trigger = canvas.getByTestId('subscription-chains-trigger');
    await expect(trigger).toHaveTextContent('+8 more');
    await userEvent.click(trigger);

    const popover = await screen.findByTestId('subscription-chains-popover');
    await expect(popover).toBeVisible();
    await expect(within(popover).getAllByRole('link')).toHaveLength(8);
  },
});

export const RussianLocale = meta.story({
  args: {
    chains: MANY_CHAINS.slice(0, 4),
  },
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas, userEvent }) => {
    const trigger = canvas.getByTestId('subscription-chains-trigger');
    await expect(trigger).toHaveTextContent('+ещё 2');
    await userEvent.click(trigger);
    const popover = await screen.findByTestId('subscription-chains-popover');
    await expect(within(popover).getByText('Ещё цепочки')).toBeVisible();
  },
});

export const MobileViewport = meta.story({
  args: {
    chains: MANY_CHAINS.slice(0, 4),
  },
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
});
