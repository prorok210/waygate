import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '@/api/client';
import type {
  IPCheckDTO,
  IPRotationDTO,
  NodeDTO,
  NodeRotateIPResponse,
  ProviderDTO,
  ProviderDescriptorDTO,
} from '@/api/types';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { RotationStepper, ipApi } from '@/modules/ip';
import { nodesApi } from '@/modules/nodes';
import { providersApi } from '@/modules/providers';
import { IPLifecyclePage } from '@/pages/IPLifecyclePage';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import { selectRadixOption } from '@/test/testUtils';

const MOCK_NODES: NodeDTO[] = [
  {
    id: 3,
    name: 'exit-us-03',
    agent_addr: '10.250.0.3:9443',
    behind_sni_mux: false,
    exit_sni_mux: true,
    core_type: 'xray',
    config_mode: 'managed',
    direct_port: 443,
    cover_tls_port: 8443,
    transit_port: 8444,
    transit_transport: 'xhttp',
    public_ipv4: '203.0.113.77',
    public_ipv6: '2001:db8:20::77',
    publish_ipv6: true,
    public_domain: 'exit-us.example.com',
    wg_ip: '10.250.0.3',
    host_label_base: 'Exit',
    reality_mode: 'external',
    reality_public_key: 'pk_example',
    reality_short_id: '0123456789abcdef',
    reality_sni: 'cdn.example.com',
    reality_dest: 'cdn.example.com:443',
    client_transport: 'xhttp',
    ip_provider_id: 2,
    ip_provider_meta: {},
    dns_provider_id: 5,
    dns_provider_meta: {},
    enabled: true,
    last_seen_at: '2026-12-01T00:00:00Z',
    last_error: '',
    last_config_hash: 'hash1',
    last_xray_version: '25.1.1',
    last_core_version: '25.1.1',
    created_at: '2026-11-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
];

const MOCK_PROVIDERS: ProviderDTO[] = [
  {
    id: 2,
    name: 'hetzner-eu',
    kind: 'hetzner',
    category: 'vm',
    configured_keys: ['api_token'],
    public_config: {},
    created_at: '2026-11-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
  {
    id: 4,
    name: 'manual-vm',
    kind: 'custom-manual',
    category: 'vm',
    configured_keys: [],
    public_config: {},
    created_at: '2026-11-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
  {
    id: 5,
    name: 'cf-dns',
    kind: 'cloudflare',
    category: 'dns',
    configured_keys: ['api_token', 'zone_id'],
    public_config: { zone_id: 'zone-example-001' },
    created_at: '2026-11-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
];

const MOCK_PROVIDER_CATALOG: ProviderDescriptorDTO[] = [
  {
    kind: 'hetzner',
    display_name: 'Hetzner Cloud',
    description: 'Hetzner VM & IP provider',
    category: 'vm',
    source: 'builtin',
    fields: [],
    capabilities: {
      can_allocate_ip: true,
      can_rotate_ip: true,
      can_reboot_server: true,
      can_discover_servers: true,
      can_manage_dns: false,
      requires_manual_ip: false,
    },
  },
  {
    kind: 'custom-manual',
    display_name: 'Custom Manual',
    description: 'Manual IP assignment plugin',
    category: 'vm',
    source: 'plugin',
    fields: [],
    capabilities: {
      can_allocate_ip: false,
      can_rotate_ip: false,
      can_reboot_server: false,
      can_discover_servers: false,
      can_manage_dns: false,
      requires_manual_ip: true,
    },
  },
  {
    kind: 'cloudflare',
    display_name: 'Cloudflare DNS',
    description: 'Cloudflare DNS management',
    category: 'dns',
    source: 'builtin',
    fields: [],
    capabilities: {
      can_allocate_ip: false,
      can_rotate_ip: false,
      can_reboot_server: false,
      can_discover_servers: false,
      can_manage_dns: true,
      requires_manual_ip: false,
    },
  },
];

const MOCK_CHECKS: IPCheckDTO[] = [
  {
    id: 1,
    node_id: 3,
    node_name: 'exit-us-03',
    family: 'ipv4',
    ip: '203.0.113.77',
    port: 8443,
    ok: true,
    rtt_ms: 14,
    detail: 'tcp+tls ok',
    checked_at: '2026-12-01T00:10:00Z',
  },
  {
    id: 2,
    node_id: 3,
    node_name: 'exit-us-03',
    family: 'ipv6',
    ip: '2001:db8:20::77',
    port: 8443,
    ok: false,
    rtt_ms: 0,
    detail: 'dial timeout',
    checked_at: '2026-12-01T00:09:00Z',
  },
];

function makeRotation(overrides: Partial<IPRotationDTO> = {}): IPRotationDTO {
  return {
    id: 14,
    node_id: 3,
    node_name: 'exit-us-03',
    provider_id: 2,
    old_ipv4: '203.0.113.77',
    new_ipv4: '203.0.113.105',
    old_ipv6: '2001:db8:20::77',
    new_ipv6: '2001:db8:20::105',
    state: 'planned',
    plan: { auto_rollback: false, steps: ['plan', 'gate', 'cutover', 'verify'] },
    rollback: null,
    error: '',
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:05:00Z',
    ...overrides,
  };
}

function renderIPLifecycle(initialEntry = '/ip-lifecycle') {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <I18nProvider initialLang="en">
        <ToastProvider>
          <TestMemoryRouter
            initialEntries={[initialEntry]}
            routes={[
              { path: '/ip-lifecycle', element: <IPLifecyclePage /> },
              { path: '/nodes', element: <div>Nodes Target</div> },
              { path: '/nodes/$id', element: <div>Node Detail Target</div> },
            ]}
          />
        </ToastProvider>
      </I18nProvider>
    </QueryClientProvider>,
  );
}

describe('IPLifecyclePage & RotationStepper (S12)', () => {
  beforeEach(() => {
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: MOCK_NODES });
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: MOCK_PROVIDERS });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: MOCK_PROVIDER_CATALOG });
    vi.spyOn(ipApi, 'listChecks').mockResolvedValue({ items: MOCK_CHECKS });
    vi.spyOn(ipApi, 'listRotations').mockResolvedValue({ items: [makeRotation()] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('runs IP checks, filters client-side by ok status, and shows capped-window footer', async () => {
    const user = userEvent.setup();
    const runChecksSpy = vi.spyOn(ipApi, 'runChecks').mockResolvedValue({ items: MOCK_CHECKS });

    renderIPLifecycle('/ip-lifecycle?tab=checks');
    expect(await screen.findByText(/Showing 2 IP checks \(window capped at 100\)/)).toBeInTheDocument();

    await selectRadixOption(user, screen.getByLabelText('Filter checks by status'), 'failed');
    expect(screen.getByText(/Showing 1 IP checks \(window capped at 100\)/)).toBeInTheDocument();

    await user.click(screen.getAllByRole('button', { name: 'Run IP Checks' })[0]!);
    await waitFor(() => {
      expect(runChecksSpy).toHaveBeenCalledWith({});
    });
  });

  it('shows informative info toast when Run IP Checks completes with 0 probe targets (S12.1)', async () => {
    const user = userEvent.setup();
    vi.spyOn(ipApi, 'listChecks').mockResolvedValue({ items: [] });
    const runChecksSpy = vi.spyOn(ipApi, 'runChecks').mockResolvedValue({ items: [] });

    renderIPLifecycle('/ip-lifecycle?tab=checks');
    await screen.findByText('No IP reachability checks recorded');

    await user.click(screen.getAllByRole('button', { name: 'Run IP Checks' })[0]!);
    await waitFor(() => {
      expect(runChecksSpy).toHaveBeenCalledWith({});
    });

    const toast = await screen.findByRole('status');
    expect(toast).toHaveTextContent('IP checks completed (0 probes)');
    expect(toast).toHaveTextContent(
      'No probe targets active — enable a non-blackhole chain on an entry node.',
    );
    expect(screen.queryByText('All probed IPs are reachable.')).not.toBeInTheDocument();
  });

  it('drives 5-step RotationStepper transitions (planned -> gated -> verifying -> completed) and enforces gated Rollback guard', async () => {
    const user = userEvent.setup();
    let currentRot = makeRotation({ state: 'planned' });

    vi.spyOn(ipApi, 'listRotations').mockImplementation(async () => ({ items: [currentRot] }));
    const gateSpy = vi.spyOn(ipApi, 'gateRotation').mockImplementation(async () => {
      currentRot = makeRotation({ state: 'gated' });
      return currentRot;
    });
    const cutoverSpy = vi.spyOn(ipApi, 'cutoverRotation').mockImplementation(async () => {
      currentRot = makeRotation({ state: 'verifying' });
      return currentRot;
    });
    const verifySpy = vi.spyOn(ipApi, 'verifyRotation').mockImplementation(async () => {
      currentRot = makeRotation({ state: 'completed' });
      return currentRot;
    });

    renderIPLifecycle('/ip-lifecycle?tab=rotations&rotation=14');

    expect(await screen.findByText(/Rotation #14 · exit-us-03/)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Run Pre-Cutover Gate' }));
    await waitFor(() => expect(gateSpy).toHaveBeenCalledWith(14));

    const disabledRollbackBtn = await screen.findByRole('button', { name: 'Rollback Rotation' });
    expect(disabledRollbackBtn).toBeDisabled();
    expect(
      screen.getByText(/Rollback becomes available once Cutover starts \(nothing mutated yet in Gated\)/),
    ).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Execute Cutover' }));
    await user.click(screen.getAllByRole('button', { name: 'Execute Cutover' }).pop()!);
    await waitFor(() => expect(cutoverSpy).toHaveBeenCalledWith(14));

    const enabledRollbackBtn = await screen.findByRole('button', { name: 'Rollback Rotation' });
    expect(enabledRollbackBtn).toBeEnabled();

    await user.click(screen.getByRole('button', { name: 'Verify New IP & Complete' }));
    await waitFor(() => expect(verifySpy).toHaveBeenCalledWith(14));
    expect(await screen.findByText('Rotation verified and completed.')).toBeInTheDocument();
  });

  it('refetches persisted error on gate 409 and verify 502 and enables Rollback on failed state', async () => {
    const user = userEvent.setup();
    let currentRot = makeRotation({ state: 'planned' });

    const listRotationsSpy = vi
      .spyOn(ipApi, 'listRotations')
      .mockImplementation(async () => ({ items: [currentRot] }));

    vi.spyOn(ipApi, 'gateRotation').mockImplementation(async () => {
      currentRot = makeRotation({ state: 'planned', error: 'pre-cutover DNS TTL exceeds threshold' });
      throw new ApiError({ status: 409, code: 'conflict', error: 'rotation state conflict' });
    });

    vi.spyOn(ipApi, 'verifyRotation').mockImplementation(async () => {
      currentRot = makeRotation({ state: 'failed', error: 'probe 203.0.113.105:8443 timed out' });
      throw new ApiError({
        status: 502,
        code: 'ip_rotation_failed',
        error: 'verification probe failed',
      });
    });

    const rollbackSpy = vi.spyOn(ipApi, 'rollbackRotation').mockImplementation(async () => {
      currentRot = makeRotation({ state: 'rolled_back', error: '' });
      return currentRot;
    });

    renderIPLifecycle('/ip-lifecycle?tab=rotations&rotation=14');
    await screen.findByText(/Rotation #14/);

    await user.click(screen.getByRole('button', { name: 'Run Pre-Cutover Gate' }));
    expect(await screen.findByText('pre-cutover DNS TTL exceeds threshold')).toBeInTheDocument();
    expect(listRotationsSpy.mock.calls.length).toBeGreaterThanOrEqual(2);

    currentRot = makeRotation({ state: 'verifying', error: '' });
    await selectRadixOption(user, screen.getByLabelText('Rotations window size'), '100');
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Verify New IP & Complete' })).toBeInTheDocument(),
    );
    await user.click(screen.getByRole('button', { name: 'Verify New IP & Complete' }));
    expect(await screen.findByText('probe 203.0.113.105:8443 timed out')).toBeInTheDocument();

    const rollbackBtn = screen.getByRole('button', { name: 'Rollback Rotation' });
    expect(rollbackBtn).toBeEnabled();
    await user.click(rollbackBtn);
    await user.click(screen.getByRole('button', { name: 'Confirm Rollback' }));
    await waitFor(() => expect(rollbackSpy).toHaveBeenCalledWith(14));
  });

  it('validates mutually exclusive IPv4/IPv6 fields and provider capability in PlanRotationDrawer', async () => {
    const user = userEvent.setup();
    const planSpy = vi.spyOn(ipApi, 'planRotation').mockResolvedValue(makeRotation({ id: 15 }));

    renderIPLifecycle('/ip-lifecycle?tab=rotations');
    await user.click(screen.getByRole('button', { name: 'Plan Staged Rotation' }));

    const dialog = screen.getByRole('dialog', { name: 'Plan Staged IP Rotation' });
    await selectRadixOption(user, within(dialog).getByLabelText(/Target Node/), '3');

    const allocV4Checkbox = within(dialog).getByLabelText('Allocate new IPv4 via provider');
    const manualV4Input = within(dialog).getByLabelText(/Manual New IPv4/);
    await user.click(allocV4Checkbox);
    expect(manualV4Input).toBeDisabled();

    await selectRadixOption(user, within(dialog).getByLabelText(/VM \/ IP Provider/), '4');
    await user.click(within(dialog).getByRole('button', { name: 'Create Rotation Plan' }));
    expect(await within(dialog).findByText(/does not support automatic IP allocation/)).toBeInTheDocument();

    await user.click(allocV4Checkbox);
    expect(manualV4Input).toBeEnabled();
    await user.type(manualV4Input, '203.0.113.109');
    await user.click(within(dialog).getByRole('button', { name: 'Create Rotation Plan' }));

    await waitFor(() => {
      expect(planSpy).toHaveBeenCalledWith({
        node_id: 3,
        provider_id: 4,
        new_ipv4: '203.0.113.109',
      });
    });
  });

  it('executes One-Click Node IP Rotate Drawer with ConfirmDialog and displays summary', async () => {
    const user = userEvent.setup();
    const response: NodeRotateIPResponse = {
      ok: true,
      node_id: 3,
      family: 'ipv4',
      old_ip: '203.0.113.77',
      new_ip: '203.0.113.120',
      steps_completed: ['allocate_ip', 'update_dns', 'reconcile_cluster'],
      dns_updated: true,
      dns_domain: 'exit-us.example.com',
      reconciled: true,
      node: MOCK_NODES[0]!,
    };
    const rotateIpSpy = vi.spyOn(nodesApi, 'rotateIp').mockResolvedValue(response);

    renderIPLifecycle('/ip-lifecycle?tab=rotations');
    await user.click(screen.getByRole('button', { name: 'One-Click Rotate' }));

    const dialog = screen.getByRole('dialog', { name: 'One-Click Node IP Rotate' });
    await selectRadixOption(user, within(dialog).getByLabelText(/Target Node/), '3');
    await user.click(within(dialog).getByRole('button', { name: 'Rotate Node IP' }));
    await user.click(screen.getByRole('button', { name: 'Execute One-Click Rotate' }));

    await waitFor(() => {
      expect(rotateIpSpy).toHaveBeenCalledWith(3, { family: 'ipv4' });
    });

    expect(await screen.findByText('Rotation Summary')).toBeInTheDocument();
    expect(screen.getByText('203.0.113.120')).toBeInTheDocument();
    expect(screen.getByText('allocate_ip')).toBeInTheDocument();
    expect(screen.getByText('reconcile_cluster')).toBeInTheDocument();
  });

  it('navigates to /nodes/:id?tab=ip when clicking node link in Rotations DataTable without onRowClick clobber and links Radix Tabs ARIA', async () => {
    const user = userEvent.setup();
    renderIPLifecycle('/ip-lifecycle?tab=rotations');

    const rotationsTab = await screen.findByRole('tab', { name: /Staged IP Rotations/ });
    expect(rotationsTab).toHaveAttribute('id', 'ip-tab-rotations');
    expect(rotationsTab).toHaveAttribute('aria-controls', 'ip-panel-rotations');
    const panel = screen.getByRole('tabpanel');
    expect(panel).toHaveAttribute('id', 'ip-panel-rotations');
    expect(panel).toHaveAttribute('aria-labelledby', 'ip-tab-rotations');

    const table = await within(panel).findByRole('table');
    const nodeLink = within(table).getByRole('link', { name: 'exit-us-03' });
    await user.click(nodeLink);

    expect(await screen.findByText('Node Detail Target')).toBeInTheDocument();
  });

  it('clears RotationStepper stale actionError when switching rotations in IPLifecyclePage or directly without key', async () => {
    const user = userEvent.setup();
    const rot14 = makeRotation({ id: 14, state: 'planned', error: '' });
    const rot15 = makeRotation({ id: 15, state: 'planned', error: '' });

    vi.spyOn(ipApi, 'listRotations').mockResolvedValue({ items: [rot14, rot15] });
    vi.spyOn(ipApi, 'gateRotation').mockRejectedValue(
      new ApiError({ status: 409, code: 'conflict', error: 'rotation #14 gate blocked' }),
    );

    const { unmount } = renderIPLifecycle('/ip-lifecycle?tab=rotations&rotation=14');
    await screen.findByText(/Rotation #14 · exit-us-03/);

    const stepper14 = screen.getByRole('region', { name: 'IP Rotation #14 stepper' });
    await user.click(within(stepper14).getByRole('button', { name: 'Run Pre-Cutover Gate' }));
    expect(await within(stepper14).findByRole('alert')).toHaveTextContent('rotation #14 gate blocked');

    const table = screen.getByRole('table');
    const inspectButtons = within(table).getAllByRole('button', { name: 'Inspect' });
    await user.click(inspectButtons[0]!);

    const stepper15 = await screen.findByRole('region', { name: 'IP Rotation #15 stepper' });
    expect(within(stepper15).getByText(/Rotation #15 · exit-us-03/)).toBeInTheDocument();
    expect(within(stepper15).queryByRole('alert')).not.toBeInTheDocument();
    unmount();

    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const { rerender } = render(
      <QueryClientProvider client={queryClient}>
        <I18nProvider initialLang="en">
          <ToastProvider>
            <TestMemoryRouter>
              <RotationStepper rotation={rot14} />
            </TestMemoryRouter>
          </ToastProvider>
        </I18nProvider>
      </QueryClientProvider>,
    );

    const directStepper14 = screen.getByRole('region', { name: 'IP Rotation #14 stepper' });
    await user.click(within(directStepper14).getByRole('button', { name: 'Run Pre-Cutover Gate' }));
    expect(await within(directStepper14).findByRole('alert')).toHaveTextContent('rotation #14 gate blocked');

    rerender(
      <QueryClientProvider client={queryClient}>
        <I18nProvider initialLang="en">
          <ToastProvider>
            <TestMemoryRouter>
              <RotationStepper rotation={rot15} />
            </TestMemoryRouter>
          </ToastProvider>
        </I18nProvider>
      </QueryClientProvider>,
    );

    const directStepper15 = screen.getByRole('region', { name: 'IP Rotation #15 stepper' });
    expect(within(directStepper15).queryByRole('alert')).not.toBeInTheDocument();
  });

  it('renders always-visible inline Search and custom Selects without toolbar Reset on IP checks and rotations', async () => {
    const user = userEvent.setup();
    renderIPLifecycle('/ip-lifecycle?tab=checks');

    expect(await screen.findByText(/Showing 2 IP checks/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Filters/i })).not.toBeInTheDocument();
    expect(document.querySelector('select')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    const searchInput = screen.getByRole('textbox', { name: 'Search IP checks' });
    await user.type(searchInput, 'dial timeout');
    expect(screen.getByText(/Showing 1 IP checks/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    await user.clear(searchInput);
    expect(searchInput).toHaveValue('');
    expect(screen.getByText(/Showing 2 IP checks/)).toBeInTheDocument();
  });
});
