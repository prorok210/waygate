import { afterEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { renderWithProviders } from '@/test/testUtils';
import { clusterApi } from '../api/cluster.api';
import { ApplyChangesModal } from '../ui/ApplyChangesModal';

describe('ApplyChangesModal per-node diff preview', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('fetches node config lazily on expand and renders compact line diff', async () => {
    const user = userEvent.setup({ delay: null });
    const getConfigSpy = vi.spyOn(clusterApi, 'getNodeConfig').mockResolvedValue({
      node_id: 7,
      core_type: 'xray',
      config_mode: 'managed',
      core_config: {},
      config_template: '',
      secrets_masked: false,
      rendered_config: '{\n  "port": 8443,\n  "log": "info"\n}',
      deployed_config: '{\n  "port": 443,\n  "log": "info"\n}',
      rendered_hash: 'aaaa1111bbbb2222',
      deployed_hash: 'cccc3333dddd4444',
      in_sync: false,
      deployed_fetch_error: '',
    });

    const onOpenChange = vi.fn();
    renderWithProviders(
      <ApplyChangesModal
        open
        onOpenChange={onOpenChange}
        applying={false}
        applyError={null}
        onConfirmApply={vi.fn()}
        pending={{
          has_pending: true,
          pending_count: 1,
          disruptive_count: 1,
          nodes: [
            {
              node_id: 7,
              node_name: 'edge-eu-07',
              core_type: 'xray',
              restart_mode: 'restart',
              disruptive: true,
              reason: 'config_changed',
              last_error: '',
            },
          ],
        }}
      />,
      {
        routes: [
          { path: '/', element: <div /> },
          { path: '/nodes/$id/core/edit', element: <div data-testid="core-editor-route" /> },
        ],
      },
    );

    expect(getConfigSpy).not.toHaveBeenCalled();

    const toggle = screen.getByTestId('apply-diff-toggle-7');
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    await user.click(toggle);

    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    await waitFor(() => expect(getConfigSpy).toHaveBeenCalledWith(7, expect.anything()));

    const panel = await screen.findByTestId('apply-diff-panel-7');
    expect(within(panel).getByText('"port": 8443,')).toBeInTheDocument();
    expect(within(panel).getByText('"port": 443,')).toBeInTheDocument();
    expect(within(panel).getByText(/cccc3333 → aaaa1111/)).toBeInTheDocument();

    await user.click(toggle);
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByTestId('apply-diff-panel-7')).not.toBeInTheDocument();

    await user.click(toggle);
    const reopenedPanel = await screen.findByTestId('apply-diff-panel-7');
    await user.click(within(reopenedPanel).getByRole('link', { name: /Open core editor/i }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(await screen.findByTestId('core-editor-route')).toBeInTheDocument();
  });
});
