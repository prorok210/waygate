import { expect, fn, screen, waitFor } from 'storybook/test';
import type { Schemas } from '@/api/types';
import preview from '../../../../.storybook/preview';
import { AlertMuteDetailDrawer } from './AlertMuteDetailDrawer';

const SAMPLE_MUTE: Schemas['AlertMuteDTO'] = {
  id: 7,
  rule_id: 4,
  rule_name: 'High CPU Utilization',
  node_id: 2,
  node_name: 'edge-eu-01',
  mode: 'duration',
  muted_until: '2026-12-02T17:00:00Z',
  reason: 'Planned HAProxy TLS benchmark window',
  created_by: 'admin-ops',
  created_at: '2026-12-02T14:00:00Z',
};

const meta = preview.meta({
  title: 'Alerts/AlertMuteDetailDrawer',
  component: AlertMuteDetailDrawer,
  args: {
    mute: SAMPLE_MUTE,
    canMutate: true,
    onClose: fn(),
    onRequestUnmute: fn(),
  },
});

export const DurationMute = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  },
});

export const UntilResolvedViewer = meta.story({
  args: {
    mute: {
      ...SAMPLE_MUTE,
      mode: 'until_resolved',
      muted_until: null,
      node_id: null,
      node_name: '',
    },
    canMutate: false,
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});
