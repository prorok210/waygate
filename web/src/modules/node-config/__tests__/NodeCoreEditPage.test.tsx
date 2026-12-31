import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useLocation } from '@tanstack/react-router';
import { AuthProvider } from '@/modules/auth';
import { chainsApi } from '@/modules/chains';
import { nodesApi } from '@/modules/nodes';
import { NodeCoreEditPage } from '@/pages/NodeCoreEditPage';
import { selectRadixOption } from '@/test/testUtils';
import { SAMPLE_CORES, makeNode, makeNodeDetail, renderWithProviders } from '@/test/nodeTestHelpers';

function LocationProbe() {
  const loc = useLocation();
  return <div data-testid="core-edit-loc">{`${loc.pathname}${loc.searchStr}`}</div>;
}

describe('NodeCoreEditPage (/nodes/$id/core/edit)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: SAMPLE_CORES });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue({
      node_id: 1,
      core_type: 'xray',
      config_mode: 'managed',
      config_template: '',
      core_config: { client_transport: 'xhttp' },
      rendered_config: '{\n  "inbounds": [{"port": 8443}]\n}',
      rendered_hash: 'e4b2c109deadbeef',
      deployed_config: '{\n  "inbounds": [{"port": 8443}]\n}',
      deployed_hash: 'e4b2c109deadbeef',
      in_sync: true,
      secrets_masked: false,
    });
  });

  it('renders Configure Xray heading, guards dirty back navigation with discard dialog, and returns to Core tab on confirm', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail());

    const { wrapper } = renderWithProviders(
      <>
        <LocationProbe />
        <NodeCoreEditPage />
      </>,
      {
        initialEntries: ['/nodes/1/core/edit'],
        routePath: '/nodes/$id/core/edit',
      },
    );
    render(wrapper);

    expect(await screen.findByRole('heading', { name: 'Configure Xray' })).toBeInTheDocument();
    expect(screen.getByTestId('core-edit-back-btn')).toHaveTextContent('edge-eu-01');

    // Make Builder dirty -> Back triggers discard confirmation dialog
    await user.click(await screen.findByTestId('xray-inbound-edit-primary'));
    const drawer = await screen.findByTestId('xray-inbound-drawer-form');
    await selectRadixOption(user, within(drawer).getByLabelText(/Client Transport/i), 'vision');
    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));
    await user.click(screen.getByTestId('core-edit-back-btn'));

    const discardDialog = await screen.findByRole('alertdialog');
    expect(within(discardDialog).getByText('Discard unsaved core changes?')).toBeInTheDocument();
    await user.click(within(discardDialog).getByRole('button', { name: 'Keep Editing' }));
    expect(screen.getByTestId('core-edit-loc')).toHaveTextContent('/nodes/1/core/edit');

    // Duplicate Cancel button is omitted; confirming discard via back button navigates back to /nodes/1?tab=core
    expect(screen.queryByRole('button', { name: 'Cancel' })).not.toBeInTheDocument();
    await user.click(screen.getByTestId('core-edit-back-btn'));
    const discardDialog2 = await screen.findByRole('alertdialog');
    await user.click(within(discardDialog2).getByRole('button', { name: 'Discard & Leave' }));

    await waitFor(() => expect(screen.getByTestId('core-edit-loc')).toHaveTextContent('/nodes/1?tab=core'));
  });

  it('blocks direct edit of uninstalled HAProxy and sing-box on agent-only node', async () => {
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({
        node: makeNode({
          id: 4,
          name: 'standby-fi-04',
          core_type: 'none',
          core_configured: false,
          installed_cores: [
            { type: 'xray', available: true, version: '25.5.1', service_active: false, managed: true },
            { type: 'haproxy', available: false, service_active: false, managed: false },
            { type: 'singbox', available: false, service_active: false, managed: false },
          ],
        }),
      }),
    );
    vi.spyOn(nodesApi, 'getCoreInstallStatus').mockResolvedValue({ state: 'idle', progress_pct: 0 });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue({
      node_id: 4,
      core_type: 'none',
      config_mode: 'managed',
      config_template: '',
      core_config: {},
      rendered_config: '',
      rendered_hash: '',
      deployed_config: '',
      deployed_hash: '',
      in_sync: false,
      secrets_masked: false,
    });

    const { wrapper, unmount } = (() => {
      const rendered = renderWithProviders(<NodeCoreEditPage />, {
        initialEntries: ['/nodes/4/core/edit?driver=haproxy'],
        routePath: '/nodes/$id/core/edit',
      });
      const ctl = render(rendered.wrapper);
      return { wrapper: rendered.wrapper, unmount: ctl.unmount };
    })();
    void wrapper;

    expect(await screen.findByRole('heading', { name: 'Configure HAProxy' })).toBeInTheDocument();
    expect(screen.getByTestId('node-core-uninstalled-guard')).toBeInTheDocument();
    expect(screen.getByText('HAProxy is not installed on standby-fi-04')).toBeInTheDocument();
    expect(screen.getByText('sudo apt install -y haproxy')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Check again' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Back to Core selection' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Activate & Apply/i })).not.toBeInTheDocument();
    unmount();

    const singboxRendered = renderWithProviders(<NodeCoreEditPage />, {
      initialEntries: ['/nodes/4/core/edit?driver=singbox'],
      routePath: '/nodes/$id/core/edit',
    });
    render(singboxRendered.wrapper);
    expect(await screen.findByText('sing-box is not installed on standby-fi-04')).toBeInTheDocument();
    expect(screen.getByTestId('guard-install-core-btn')).toHaveTextContent('Install sing-box');
    expect(screen.queryByRole('button', { name: /Activate & Apply/i })).not.toBeInTheDocument();
  });

  it('navigates viewer back to /nodes when clicking Back to Nodes', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(makeNodeDetail());

    const { wrapper } = renderWithProviders(
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 2, username: 'viewer', role: 'viewer', totp_enabled: false }}
      >
        <LocationProbe />
        <NodeCoreEditPage />
      </AuthProvider>,
      {
        initialEntries: ['/nodes/1/core/edit'],
        routePath: '/nodes/$id/core/edit',
      },
    );
    render(wrapper);

    expect(await screen.findByText('Read-only viewer session')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Back to Nodes' }));
    await waitFor(() => expect(screen.getByTestId('core-edit-loc')).toHaveTextContent('/nodes'));
  });
});
