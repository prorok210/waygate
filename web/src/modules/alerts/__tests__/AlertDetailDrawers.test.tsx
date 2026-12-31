import { screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { createUser, renderWithProviders } from '@/test/testUtils';
import { AlertMuteDetailDrawer } from '../ui/AlertMuteDetailDrawer';
import { AlertRuleDetailDrawer } from '../ui/AlertRuleDetailDrawer';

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

describe('AlertRuleDetailDrawer', () => {
  it('renders deduplicated rule details, muted banner with Clear Mute, Toggle, and Edit actions', async () => {
    const user = createUser();
    const onToggle = vi.fn();
    const onClearMute = vi.fn();
    const onEdit = vi.fn();

    renderWithProviders(
      <AlertRuleDetailDrawer
        rule={SAMPLE_RULE}
        canMutate
        onClose={vi.fn()}
        onToggle={onToggle}
        onClearMute={onClearMute}
        onEdit={onEdit}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: 'Node Unreachable' })).toBeInTheDocument();
    expect(within(dialog).getByText('node_down')).toBeInTheDocument();
    expect(within(dialog).getByText('120 s')).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Clear Mute' }));
    expect(onClearMute).toHaveBeenCalledWith(SAMPLE_RULE);

    await user.click(within(dialog).getByRole('button', { name: 'Disable' }));
    expect(onToggle).toHaveBeenCalledWith(SAMPLE_RULE);

    await user.click(within(dialog).getByTestId('alert-rule-detail-edit-button'));
    expect(onEdit).toHaveBeenCalledWith(SAMPLE_RULE);
  });

  it('hides mutation actions in viewer read-only mode and localizes metric helper in Russian', async () => {
    renderWithProviders(
      <AlertRuleDetailDrawer
        rule={{ ...SAMPLE_RULE, is_builtin: false, muted_until: null }}
        canMutate={false}
        onClose={vi.fn()}
        onToggle={vi.fn()}
        onEdit={vi.fn()}
      />,
      { lang: 'ru' },
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByTestId('alert-rule-detail-edit-button')).not.toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: /Отключить|Disable/ })).not.toBeInTheDocument();
    expect(within(dialog).getByText('1, когда агент узла недоступен')).toBeInTheDocument();
    expect(within(dialog).getByText('== 1 флаг')).toBeInTheDocument();
  });
});

describe('AlertMuteDetailDrawer', () => {
  it('renders target node link without arrows, reason, audit link, and danger-outline Unmute action', async () => {
    const user = createUser();
    const onClose = vi.fn();
    const onRequestUnmute = vi.fn();

    renderWithProviders(
      <AlertMuteDetailDrawer
        mute={SAMPLE_MUTE}
        canMutate
        onClose={onClose}
        onRequestUnmute={onRequestUnmute}
      />,
      {
        routes: [
          { path: '/nodes/$id', element: <div>Node target</div> },
          { path: '/audit', element: <div>Audit target</div> },
        ],
      },
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: 'High CPU Utilization' })).toBeInTheDocument();
    expect(within(dialog).getByText('Planned HAProxy TLS benchmark window')).toBeInTheDocument();
    expect(within(dialog).getByText('admin-ops')).toBeInTheDocument();
    expect(within(dialog).getByRole('link', { name: /edge-eu-01/i })).toHaveAttribute('href', '/nodes/2');
    expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();

    const unmuteBtn = within(dialog).getByRole('button', { name: 'Unmute Now' });
    expect(unmuteBtn).toHaveAttribute('data-variant', 'danger-outline');
    await user.click(unmuteBtn);
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(onRequestUnmute).toHaveBeenCalledWith(SAMPLE_MUTE);
  });

  it('omits duplicate Muted Until tile for until_resolved mutes', async () => {
    renderWithProviders(
      <AlertMuteDetailDrawer
        mute={{ ...SAMPLE_MUTE, mode: 'until_resolved', muted_until: null }}
        canMutate={false}
        onClose={vi.fn()}
      />,
      { routes: [{ path: '/nodes/$id', element: <div>Node target</div> }] },
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getAllByText('Until Resolved')).toHaveLength(1);
    expect(within(dialog).queryByText('Muted Until')).not.toBeInTheDocument();
  });
});
