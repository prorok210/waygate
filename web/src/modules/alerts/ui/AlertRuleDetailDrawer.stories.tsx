import { expect, fn, screen, waitFor } from 'storybook/test';
import type { Schemas } from '@/api/types';
import preview from '../../../../.storybook/preview';
import { AlertRuleDetailDrawer } from './AlertRuleDetailDrawer';

const SAMPLE_RULE: Schemas['AlertRuleDTO'] = {
  id: 1,
  builtin_key: 'node_down',
  name: 'Node Unreachable',
  metric: 'node_down',
  operator: '==',
  threshold: 1,
  duration_sec: 120,
  severity: 'critical',
  enabled: true,
  is_builtin: true,
  muted_until: '2026-12-03T12:00:00Z',
};

const meta = preview.meta({
  title: 'Alerts/AlertRuleDetailDrawer',
  component: AlertRuleDetailDrawer,
  args: {
    rule: SAMPLE_RULE,
    canMutate: true,
    onClose: fn(),
    onToggle: fn(),
    onClearMute: fn(),
    onEdit: fn(),
  },
});

export const BuiltinMuted = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
  },
});

export const CustomViewer = meta.story({
  args: {
    rule: {
      ...SAMPLE_RULE,
      id: 9,
      builtin_key: '',
      name: 'High CPU Utilization',
      metric: 'cpu_pct',
      operator: '>',
      threshold: 85,
      duration_sec: 300,
      severity: 'warning',
      is_builtin: false,
      muted_until: null,
    },
    canMutate: false,
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});
