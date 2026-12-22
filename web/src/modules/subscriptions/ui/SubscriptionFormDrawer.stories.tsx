import { expect, fn, screen } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { MOCK_CHAINS, MOCK_NODES, MOCK_SUBSCRIPTIONS, MOCK_USERS } from '@/app/mocks/fixtures';
import { SubscriptionFormDrawer } from './SubscriptionFormDrawer';

const HAPROXY_CUSTOM_DEFAULT_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[1]!,
  id: 20,
  name: 'edge-ha-8443',
  core_type: 'haproxy',
  core_config: {
    ...(MOCK_NODES[1]!.core_config ?? {}),
    default_listen_port: 8443,
  },
};

const STORY_CHAINS: Schemas['ChainDTO'][] = [
  MOCK_CHAINS[0]!,
  {
    ...MOCK_CHAINS[2]!,
    entry_port: 0,
  },
  {
    ...MOCK_CHAINS[0]!,
    id: 4,
    name: 'nl-haproxy-auto-8443',
    label: 'NL HAProxy Default',
    entry_port: 0,
    hops: [
      {
        id: 41,
        hop_order: 0,
        kind: 'node',
        node_id: 20,
        node_name: 'edge-ha-8443',
        gateway_id: null,
        gateway_name: '',
        transit_family: 'wg0',
        transit_inbound_tag: '',
        fallback_transit_inbound_tag: '',
        transit_uuid: '',
      },
      MOCK_CHAINS[0]!.hops[1]!,
    ],
  },
];

const meta = preview.meta({
  title: 'Subscriptions/SubscriptionFormDrawer',
  component: SubscriptionFormDrawer,
  args: {
    open: true,
    onOpenChange: fn(),
    mode: 'create',
    defaultUserId: 1,
    users: MOCK_USERS,
    chains: STORY_CHAINS,
    nodes: [...MOCK_NODES, HAPROXY_CUSTOM_DEFAULT_NODE],
  },
});

export const WithDefaultEntryPortChains = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(dialog.textContent).toContain(':443 (default)');
    await expect(dialog.textContent).toContain(':8443 (default)');
    await expect(dialog.textContent).not.toContain(':0');
  },
});

export const EditExistingSubscription = meta.story({
  args: {
    mode: 'edit',
    subscription: MOCK_SUBSCRIPTIONS[0]!,
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(dialog.textContent).toContain(':443 (по умолч.)');
    await expect(dialog.textContent).toContain(':8443 (по умолч.)');
  },
});
