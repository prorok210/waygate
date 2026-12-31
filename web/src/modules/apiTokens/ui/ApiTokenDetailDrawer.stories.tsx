import { expect, fn, screen, waitFor } from 'storybook/test';
import type { Schemas } from '@/api/types';
import preview from '../../../../.storybook/preview';
import { ApiTokenDetailDrawer } from './ApiTokenDetailDrawer';

const SAMPLE_TOKEN: Schemas['APITokenDTO'] = {
  id: 5,
  admin_id: 1,
  name: 'ci-deploy-bot',
  token_prefix: 'wg_pat_abcd',
  role: 'operator',
  scopes: ['read:nodes', 'read:chains', 'write:chains'],
  allowed_cidrs: ['192.0.2.0/24', '2001:db8::/32'],
  expires_at: '2027-06-01T00:00:00Z',
  last_used_at: '2026-12-02T14:40:00Z',
  revoked_at: null,
  created_at: '2026-11-01T09:00:00Z',
};

const meta = preview.meta({
  title: 'ApiTokens/ApiTokenDetailDrawer',
  component: ApiTokenDetailDrawer,
  args: {
    token: SAMPLE_TOKEN,
    onClose: fn(),
    onRevoke: fn(),
  },
});

export const Active = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
  },
});

export const Revoked = meta.story({
  args: {
    token: {
      ...SAMPLE_TOKEN,
      allowed_cidrs: [],
      revoked_at: '2026-12-02T15:10:00Z',
    },
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});
