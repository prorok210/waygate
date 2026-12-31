import { expect, fn, screen, waitFor } from 'storybook/test';
import type { Schemas } from '@/api/types';
import { MOCK_CHAINS } from '@/app/mocks/fixtures';
import preview from '../../../../.storybook/preview';
import { AccessGroupDetailDrawer } from './AccessGroupDetailDrawer';

const SAMPLE_GROUP: Schemas['AccessGroupDTO'] = {
  id: 1,
  name: 'eu-standard',
  description: 'Standard European multi-hop access pool',
  default_traffic_limit_bytes: 214_748_364_800,
  default_reset_strategy: 'month',
  chain_ids: [MOCK_CHAINS[0]!.id, MOCK_CHAINS[1]!.id],
  subscription_count: 4,
  created_at: '2026-11-10T09:00:00Z',
  updated_at: '2026-12-01T18:30:00Z',
};

const meta = preview.meta({
  title: 'Subscriptions/AccessGroupDetailDrawer',
  component: AccessGroupDetailDrawer,
  args: {
    group: SAMPLE_GROUP,
    chains: MOCK_CHAINS,
    canMutate: true,
    onClose: fn(),
    onEdit: fn(),
  },
});

export const Default = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  },
});

export const UnlimitedEmptyViewer = meta.story({
  args: {
    group: {
      ...SAMPLE_GROUP,
      default_traffic_limit_bytes: 0,
      default_reset_strategy: 'none',
      chain_ids: [],
      subscription_count: 0,
    },
    canMutate: false,
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});
