import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { QueryClientProvider } from '@tanstack/react-query';
import { act, render, renderHook, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { chainsApi } from '@/modules/chains';
import {
  CoreInstallProgressBanner,
  NodeCoreSetupView,
  XrayInstallDialog,
  useNodeCoreInstall,
} from '@/modules/node-config';
import { nodesApi, nodesKeys } from '@/modules/nodes';
import { metricsApi } from '@/modules/overview';
import { providersApi } from '@/modules/providers';
import { NodeDetailPage } from '@/pages/NodeDetailPage';
import { createTestQueryClient, makeNode, makeNodeDetail, renderWithProviders } from '@/test/nodeTestHelpers';

const VALID_SHA = '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';

describe('XrayInstallDialog & CoreInstallProgressBanner', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('validates semver, 64-hex sha256, source_url allowlist, delivery toggle, and reinstall checkbox', async () => {
    const user = userEvent.setup({ delay: null });
    const onSubmit = vi.fn();

    const { wrapper } = renderWithProviders(
      <XrayInstallDialog
        open
        onOpenChange={() => {}}
        nodeName="edge-eu-01"
        installedVersion="25.4.0"
        managed
        onSubmit={onSubmit}
      />,
    );
    render(wrapper);

    expect(screen.getByText('Managed by agent')).toBeInTheDocument();
    expect(screen.getByText('Xray 25.4.0')).toBeInTheDocument();

    // Submit empty -> required validation errors
    await user.click(screen.getByTestId('xray-install-submit-btn'));
    expect(screen.getByText('Xray version is required.')).toBeInTheDocument();
    expect(screen.getByText('SHA-256 digest is required.')).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();

    // Invalid semver, invalid sha256, disallowed source_url
    await user.type(screen.getByLabelText(/Xray Version/i), 'not-a-semver');
    await user.type(screen.getByLabelText(/Artifact SHA-256/i), 'deadbeef');
    await user.type(
      screen.getByLabelText(/Release URL Override/i),
      'https://evil.example.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip',
    );
    await user.click(screen.getByTestId('xray-install-submit-btn'));
    expect(screen.getByText(/Version must match semver format/i)).toBeInTheDocument();
    expect(screen.getByText(/SHA-256 must be exactly 64 hexadecimal characters/i)).toBeInTheDocument();
    expect(screen.getByText(/Release URL must be an HTTPS URL/i)).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();

    // Same version automatically switches CTA to Reinstall and sends reinstall=true without any checkbox
    expect(
      screen.queryByLabelText(/Reinstall even if this version is already installed/i),
    ).not.toBeInTheDocument();
    const versionInput = screen.getByLabelText(/Xray Version/i);
    await user.clear(versionInput);
    await user.type(versionInput, 'v25.4.0');
    expect(screen.getByTestId('xray-install-submit-btn')).toHaveTextContent('Reinstall Xray v25.4.0');

    // Fill valid fields, switch delivery to proxy_via_cp, and submit
    const shaInput = screen.getByLabelText(/Artifact SHA-256/i);
    await user.clear(shaInput);
    await user.type(shaInput, VALID_SHA.toUpperCase());

    const urlInput = screen.getByLabelText(/Release URL Override/i);
    await user.clear(urlInput);
    await user.type(
      urlInput,
      'https://github.com/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip',
    );

    const deliveryGroup = screen.getByRole('radiogroup', { name: 'Xray binary delivery mode' });
    await user.click(within(deliveryGroup).getByRole('radio', { name: 'Via Control Plane' }));

    await user.click(screen.getByTestId('xray-install-submit-btn'));
    expect(onSubmit).toHaveBeenCalledTimes(1);
    expect(onSubmit).toHaveBeenCalledWith({
      core_type: 'xray',
      version: 'v25.4.0',
      sha256: VALID_SHA,
      delivery: 'proxy_via_cp',
      source_url: 'https://github.com/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip',
      reinstall: true,
    });
  });

  it('auto-selects latest sing-box release and SHA-256 from catalog and collapses advanced options', async () => {
    const user = userEvent.setup({ delay: null });
    const onSubmit = vi.fn();
    const catalogSha = 'a3f9c81e72b04d6f81c2e5a9b4d70f3e6c8a1b2d9e4f7a0c3b6d8e1f49b2d710';

    const { wrapper } = renderWithProviders(
      <XrayInstallDialog
        open
        onOpenChange={() => {}}
        nodeName="edge-eu-01"
        coreType="singbox"
        releaseCatalog={{
          items: [
            {
              version: '1.12.2',
              tag: 'v1.12.2',
              published_at: '2026-12-10T10:00:00Z',
              latest: true,
              prerelease: false,
              asset_name: 'sing-box-1.12.2-linux-amd64.tar.gz',
              sha256: catalogSha,
              download_url:
                'https://github.com/SagerNet/sing-box/releases/download/v1.12.2/sing-box-1.12.2-linux-amd64.tar.gz',
            },
          ],
          loading: false,
          error: false,
          arch: 'amd64',
          repo: 'SagerNet/sing-box',
          includePrerelease: false,
          onIncludePrereleaseChange: () => {},
          onRefresh: () => {},
        }}
        onSubmit={onSubmit}
      />,
    );
    render(wrapper);

    expect(screen.queryByTestId('core-install-sha-verified')).not.toBeInTheDocument();
    expect(screen.getByTestId('xray-install-submit-btn')).toHaveTextContent('Install sing-box 1.12.2');
    expect(screen.queryByLabelText(/Artifact SHA-256/i)).not.toBeInTheDocument();

    // Expanding Advanced without custom URL still keeps SHA-256 hidden
    await user.click(screen.getByTestId('core-install-advanced-toggle'));
    expect(screen.queryByLabelText(/Artifact SHA-256/i)).not.toBeInTheDocument();
    expect(screen.getByLabelText(/Release URL Override/i)).toBeInTheDocument();

    // Entering a custom Release URL Override reveals Artifact SHA-256
    const urlInput = screen.getByLabelText(/Release URL Override/i);
    await user.type(
      urlInput,
      'https://github.com/SagerNet/sing-box/releases/download/v1.12.2/sing-box-1.12.2-linux-amd64.tar.gz',
    );
    expect(screen.getByLabelText(/Artifact SHA-256/i)).toHaveValue(catalogSha);

    // Clearing the URL hides SHA-256 again and submits with the catalog digest
    await user.clear(urlInput);
    expect(screen.queryByLabelText(/Artifact SHA-256/i)).not.toBeInTheDocument();

    await user.click(screen.getByTestId('xray-install-submit-btn'));
    expect(onSubmit).toHaveBeenCalledWith({
      core_type: 'singbox',
      version: '1.12.2',
      sha256: catalogSha,
      delivery: 'direct',
      reinstall: false,
    });
  });

  it('falls back to manual version and SHA-256 inputs when GitHub releases fail to load', () => {
    const { wrapper } = renderWithProviders(
      <XrayInstallDialog
        open
        onOpenChange={() => {}}
        nodeName="edge-eu-01"
        coreType="singbox"
        releaseCatalog={{
          items: [],
          loading: false,
          error: true,
          arch: 'amd64',
          includePrerelease: false,
          onIncludePrereleaseChange: () => {},
          onRefresh: () => {},
        }}
        onSubmit={() => {}}
      />,
    );
    render(wrapper);

    expect(screen.getByText('Could not load releases from GitHub')).toBeInTheDocument();
    expect(screen.getByLabelText(/sing-box Version/i)).toBeInTheDocument();
    expect(screen.getByLabelText(/Artifact SHA-256/i)).toBeInTheDocument();
  });

  it('handles 409 version_already_installed with one-click Reinstall anyway and 409 install_in_progress', async () => {
    const user = userEvent.setup({ delay: null });
    const onClearError = vi.fn();

    const { wrapper } = renderWithProviders(
      <XrayInstallDialog
        open
        onOpenChange={() => {}}
        nodeName="edge-eu-01"
        installedVersion="25.5.1"
        submitError={
          new ApiError({
            status: 409,
            code: 'version_already_installed',
            error: 'version already installed',
          })
        }
        onSubmit={() => {}}
        onClearError={onClearError}
      />,
    );
    const { rerender } = render(wrapper);

    expect(screen.getByText('Version already installed')).toBeInTheDocument();
    expect(
      screen.queryByLabelText(/Reinstall even if this version is already installed/i),
    ).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Reinstall anyway' }));
    expect(onClearError).toHaveBeenCalled();

    const { wrapper: inProgressWrapper } = renderWithProviders(
      <XrayInstallDialog
        open
        onOpenChange={() => {}}
        nodeName="edge-eu-01"
        submitError={
          new ApiError({
            status: 409,
            code: 'install_in_progress',
            error: 'another install job is running',
          })
        }
        onSubmit={() => {}}
      />,
    );
    rerender(inProgressWrapper);
    expect(screen.getByText('Installation already in progress')).toBeInTheDocument();
  });

  it('renders CoreInstallProgressBanner for active stepper, rolled_back, failed, and succeeded states', () => {
    const activeStatus: Schemas['CoreInstallStatusDTO'] = {
      job_id: 'inst-1',
      core_type: 'xray',
      state: 'testing',
      version: 'v25.5.1',
      previous_version: 'v25.4.0',
      progress_pct: 72,
    };

    const { wrapper } = renderWithProviders(<CoreInstallProgressBanner status={activeStatus} />);
    const { rerender } = render(wrapper);

    expect(screen.getByTestId('core-install-progress-banner')).toHaveAttribute(
      'data-install-state',
      'testing',
    );
    expect(screen.getByTestId('core-install-progress-pct')).toHaveTextContent('72%');
    expect(screen.getByTestId('core-install-stage-downloading')).toHaveAttribute(
      'data-stage-status',
      'completed',
    );
    expect(screen.getByTestId('core-install-stage-verifying')).toHaveAttribute(
      'data-stage-status',
      'completed',
    );
    expect(screen.getByTestId('core-install-stage-testing')).toHaveAttribute('data-stage-status', 'current');
    expect(screen.getByTestId('core-install-stage-switching')).toHaveAttribute(
      'data-stage-status',
      'upcoming',
    );
    expect(screen.getByTestId('core-install-stage-restarting')).toHaveAttribute(
      'data-stage-status',
      'upcoming',
    );

    const rolledBack: Schemas['CoreInstallStatusDTO'] = {
      job_id: 'inst-1',
      core_type: 'xray',
      state: 'rolled_back',
      version: 'v25.5.1',
      previous_version: 'v25.4.0',
      progress_pct: 100,
      error: 'xray -test exited with status 23',
    };
    rerender(renderWithProviders(<CoreInstallProgressBanner status={rolledBack} />).wrapper);
    expect(screen.getByTestId('core-install-progress-banner')).toHaveAttribute(
      'data-install-state',
      'rolled_back',
    );
    expect(screen.getByText('Installation rolled back automatically')).toBeInTheDocument();
    expect(screen.getByText(/restored previous version v25\.4\.0/i)).toBeInTheDocument();
    expect(screen.getByText('xray -test exited with status 23')).toBeInTheDocument();

    const failed: Schemas['CoreInstallStatusDTO'] = {
      job_id: 'inst-2',
      core_type: 'xray',
      state: 'failed',
      version: 'v25.5.1',
      progress_pct: 40,
      error: 'sha256 mismatch on archive',
    };
    rerender(renderWithProviders(<CoreInstallProgressBanner status={failed} />).wrapper);
    expect(screen.getByTestId('core-install-progress-banner')).toHaveAttribute(
      'data-install-state',
      'failed',
    );
    expect(screen.getByText('Xray installation failed')).toBeInTheDocument();
    expect(screen.getByText(/sha256 mismatch on archive/i)).toBeInTheDocument();

    const singboxFailed: Schemas['CoreInstallStatusDTO'] = {
      job_id: 'inst-3',
      core_type: 'singbox',
      state: 'failed',
      version: '1.12.2',
      progress_pct: 40,
      error: 'agent: artifact SHA-256 mismatch',
    };
    rerender(renderWithProviders(<CoreInstallProgressBanner status={singboxFailed} />).wrapper);
    expect(screen.getByText('sing-box installation failed')).toBeInTheDocument();
    expect(
      screen.getByText(/Failed to install sing-box 1\.12\.2: agent: artifact SHA-256 mismatch/i),
    ).toBeInTheDocument();
    expect(screen.queryByText(/Xray installation failed/i)).not.toBeInTheDocument();
  });

  it('shows HAProxy system-package capability with no install button on NodeCoreSetupView and NodeDetailPage', async () => {
    const setupNode = makeNode({
      id: 2,
      core_type: 'none',
      core_configured: false,
      installed_cores: [
        { type: 'xray', available: false, service_active: false, managed: false },
        { type: 'haproxy', available: true, version: '2.8.5', service_active: false, managed: false },
      ],
    });
    const onOpenInstall = vi.fn();

    const { unmount } = render(
      renderWithProviders(
        <NodeCoreSetupView
          node={setupNode}
          activatingCore={null}
          onActivateCore={() => {}}
          onOpenXrayInstall={onOpenInstall}
        />,
      ).wrapper,
    );

    const xrayCard = screen.getByTestId('core-setup-card-xray');
    expect(within(xrayCard).getByTestId('open-xray-install-btn')).toHaveTextContent('Install Xray');
    expect(within(xrayCard).queryByTestId('activate-core-xray')).not.toBeInTheDocument();

    const haproxyCard = screen.getByTestId('core-setup-card-haproxy');
    expect(within(haproxyCard).getByText('System Package')).toBeInTheDocument();
    expect(within(haproxyCard).queryByText(/vpn-stack/i)).not.toBeInTheDocument();
    expect(within(haproxyCard).queryByRole('button', { name: /Install/i })).not.toBeInTheDocument();
    expect(within(haproxyCard).getByTestId('activate-core-haproxy')).toBeInTheDocument();
    unmount();

    // NodeDetailPage with core_type="haproxy" on Core tab -> renders HAProxy spec view and NO Xray install button
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue({
      node_id: 2,
      core_type: 'haproxy',
      config_mode: 'managed',
      config_template: '',
      core_config: {},
      rendered_config: 'global\n  maxconn 4096',
      rendered_hash: 'deadbeef12345678',
      deployed_config: 'global\n  maxconn 4096',
      deployed_hash: 'deadbeef12345678',
      in_sync: true,
      secrets_masked: true,
    });
    vi.spyOn(metricsApi, 'timeseries').mockResolvedValue({ node_id: 2, range: '24h', points: [] });
    vi.spyOn(nodesApi, 'getCoreInstallStatus').mockResolvedValue({ state: 'idle', progress_pct: 0 });
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({
        node: makeNode({
          id: 2,
          name: 'relay-haproxy-01',
          core_type: 'haproxy',
          installed_cores: [
            { type: 'haproxy', available: true, version: '2.8.5', service_active: true, managed: false },
          ],
        }),
      }),
    );

    render(
      renderWithProviders(<NodeDetailPage />, {
        initialEntries: ['/nodes/2?tab=core'],
        routePath: '/nodes/:id',
      }).wrapper,
    );

    const user = userEvent.setup({ delay: null });
    expect(await screen.findByText('relay-haproxy-01')).toBeInTheDocument();
    const runtimeCard = await screen.findByTestId('core-runtime-card');
    expect(within(runtimeCard).getByRole('heading', { name: 'HAProxy' })).toBeInTheDocument();
    expect(within(runtimeCard).queryByText(/vpn-stack/i)).not.toBeInTheDocument();
    expect(screen.queryByTestId('core-xray-install-btn')).not.toBeInTheDocument();
    expect(screen.queryByTestId('header-xray-install-btn')).not.toBeInTheDocument();

    await user.click(screen.getByTestId('core-more-actions-btn'));
    expect(await screen.findByRole('menuitem', { name: 'Restart Core' })).toBeInTheDocument();
    expect(screen.queryByRole('menuitem', { name: /Xray/i })).not.toBeInTheDocument();
  });
});

describe('useNodeCoreInstall polling & invalidation', () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('polls only during active states, stops on terminal state, and invalidates detail & list queries', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const queryClient = createTestQueryClient();
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');

    const statusSpy = vi
      .spyOn(nodesApi, 'getCoreInstallStatus')
      .mockResolvedValueOnce({
        job_id: 'inst-poll-1',
        core_type: 'xray',
        state: 'downloading',
        version: 'v25.5.1',
        progress_pct: 25,
      })
      .mockResolvedValueOnce({
        job_id: 'inst-poll-1',
        core_type: 'xray',
        state: 'verifying',
        version: 'v25.5.1',
        progress_pct: 60,
      })
      .mockResolvedValue({
        job_id: 'inst-poll-1',
        core_type: 'xray',
        state: 'succeeded',
        version: 'v25.5.1',
        progress_pct: 100,
        finished_at: '2026-12-04T12:00:10Z',
      });

    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={queryClient}>
        <I18nProvider initialLang="en">
          <ToastProvider>{children}</ToastProvider>
        </I18nProvider>
      </QueryClientProvider>
    );

    const { result } = renderHook(() => useNodeCoreInstall(7, true), { wrapper });

    await waitFor(() => expect(result.current.status?.state).toBe('downloading'));
    expect(result.current.isActive).toBe(true);
    expect(statusSpy).toHaveBeenCalledTimes(1);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(1550);
    });
    await waitFor(() => expect(result.current.status?.state).toBe('verifying'));
    expect(statusSpy).toHaveBeenCalledTimes(2);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(1550);
    });
    await waitFor(() => expect(result.current.status?.state).toBe('succeeded'));
    expect(result.current.isActive).toBe(false);
    expect(result.current.isTerminal).toBe(true);

    // Invalidated both detail(7) and all() upon terminal transition
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: nodesKeys.detail(7) });
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: nodesKeys.all() });

    // No further polling after terminal state settles (nodesKeys.all() invalidation may trigger at most 1 final refetch)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(50);
    });
    const settledCallCount = statusSpy.mock.calls.length;
    expect(settledCallCount).toBeLessThanOrEqual(4);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });
    expect(statusSpy).toHaveBeenCalledTimes(settledCallCount);
  });

  it('does not poll when initial state is idle', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const queryClient = createTestQueryClient();
    const statusSpy = vi
      .spyOn(nodesApi, 'getCoreInstallStatus')
      .mockResolvedValue({ state: 'idle', progress_pct: 0 });

    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={queryClient}>
        <I18nProvider initialLang="en">
          <ToastProvider>{children}</ToastProvider>
        </I18nProvider>
      </QueryClientProvider>
    );

    const { result } = renderHook(() => useNodeCoreInstall(8, true), { wrapper });
    await waitFor(() => expect(result.current.status?.state).toBe('idle'));
    expect(result.current.visibleStatus).toBeNull();
    expect(statusSpy).toHaveBeenCalledTimes(1);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });
    expect(statusSpy).toHaveBeenCalledTimes(1);
  });
});
