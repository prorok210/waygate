import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useLocation } from '@tanstack/react-router';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '@/api/client';
import { chainsApi } from '@/modules/chains';
import { ipApi } from '@/modules/ip';
import { nodesApi, validateAgentAddr, validateProviderMetaEntry } from '@/modules/nodes';
import { providersApi } from '@/modules/providers';
import { NodesPage } from '@/pages/NodesPage';
import { selectRadixOption } from '@/test/testUtils';
import { SAMPLE_CORES, makeChain, makeNode, renderWithProviders } from './testHelpers';

function LocationProbe() {
  const loc = useLocation();
  return <div data-testid="location-probe">{`${loc.pathname}${loc.searchStr}`}</div>;
}

describe('NodesPage (S04)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: SAMPLE_CORES });
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: [] });
    vi.spyOn(providersApi, 'servers').mockResolvedValue({ items: [] });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [makeChain()] });
    vi.spyOn(ipApi, 'listChecks').mockResolvedValue({ items: [] });
    vi.spyOn(ipApi, 'listRotations').mockResolvedValue({ items: [] });
  });

  it('renders clean SubHeaderStrip, Pending First Poll, Core badges, Transport badges without managed noise, and filters', async () => {
    const user = userEvent.setup({ delay: null });
    const nodes = [
      makeNode({ id: 1, name: 'edge-eu-01', core_type: 'xray', last_seen_at: null, enabled: true }),
      makeNode({
        id: 2,
        name: 'relay-ha-01',
        core_type: 'haproxy',
        agent_addr: '10.250.0.12:9223',
        public_ipv4: '198.51.100.12',
        public_domain: 'relay-ha-01.example.com',
        enabled: false,
      }),
    ];
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: nodes });

    const { wrapper } = renderWithProviders(<NodesPage />);
    render(wrapper);

    expect(await screen.findByRole('heading', { name: 'Cluster Nodes' })).toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Infrastructure views' })).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Cores' })).not.toBeInTheDocument();

    const table = await screen.findByRole('table');
    expect(within(table).getByRole('columnheader', { name: 'Transport' })).toBeInTheDocument();
    expect(
      within(table).queryByRole('columnheader', { name: /Config \/ Transport/i }),
    ).not.toBeInTheDocument();

    expect(await screen.findAllByText('Pending First Poll')).not.toHaveLength(0);
    expect(screen.getAllByText('Pending').length).toBeGreaterThan(0);
    expect(screen.getAllByText('HAProxy Down').length).toBeGreaterThan(0);
    expect(screen.queryByText(/HAProxy \(L4\)/i)).not.toBeInTheDocument();
    expect(screen.getAllByText('L4 · passthrough').length).toBeGreaterThan(0);
    expect(screen.queryByText(/\bmanaged\b/i)).not.toBeInTheDocument();

    // Filter to Disabled
    await user.click(screen.getByRole('button', { name: /Disabled \(1\)/i }));
    expect(screen.queryByText('edge-eu-01')).not.toBeInTheDocument();
    expect(screen.getAllByText('relay-ha-01').length).toBeGreaterThan(0);

    // Reset to All and search
    await user.click(screen.getByRole('button', { name: /All \(2\)/i }));
    await user.type(screen.getByLabelText('Search nodes'), 'edge-eu');
    expect(screen.getAllByText('edge-eu-01').length).toBeGreaterThan(0);
    expect(screen.queryByText('relay-ha-01')).not.toBeInTheDocument();
  });

  it('renders always-visible inline filters (no Filters toggle button), conditional Reset, and clickable desktop rows + mobile cards without hijacking inline actions', async () => {
    const user = userEvent.setup({ delay: null });
    const nodes = [
      makeNode({
        id: 3,
        name: 'exit-us-03',
        core_type: 'xray',
        public_ipv4: '203.0.113.77',
        wg_ip: '10.250.0.13',
        last_error: 'agent health check timed out (10s)',
      }),
      makeNode({
        id: 4,
        name: 'edge-ha-04',
        core_type: 'haproxy',
        public_ipv4: '192.0.2.10',
        wg_ip: '10.250.0.10',
        last_error: '',
      }),
      makeNode({
        id: 5,
        name: 'relay-off-05',
        core_type: 'xray',
        public_ipv4: '198.51.100.55',
        wg_ip: '10.250.0.15',
        enabled: false,
      }),
    ];
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: nodes });
    const syncSpy = vi.spyOn(nodesApi, 'sync').mockResolvedValue({
      ok: true,
      node_id: 3,
      config_hash: 'abcd1234',
    });

    const { wrapper } = renderWithProviders(
      <>
        <LocationProbe />
        <NodesPage />
      </>,
      { initialEntries: ['/nodes'] },
    );
    render(wrapper);

    const mobileCard = await screen.findByTestId('mobile-node-card-3');
    expect(within(mobileCard).getByText('exit-us-03')).toBeInTheDocument();
    expect(within(mobileCard).getByText('agent health check timed out (10s)')).toBeInTheDocument();
    // Standalone arrow link removed; node name remains a semantic link while whole card navigates
    expect(within(mobileCard).queryByRole('link', { name: 'Open exit-us-03' })).not.toBeInTheDocument();

    // No toggleable Filters button and no toolbar Reset button; status pills and Core Select are always visible
    expect(screen.queryByRole('button', { name: /^Filters/i })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'All (3)' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Up (1)' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Attention (1)' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Disabled (1)' })).toBeInTheDocument();

    // Filter by Up status pill -> Reset button stays absent; restore via All pill
    await user.click(screen.getByRole('button', { name: 'Up (1)' }));
    expect(screen.getAllByText('edge-ha-04').length).toBeGreaterThan(0);
    expect(screen.queryByText('exit-us-03')).not.toBeInTheDocument();
    expect(screen.queryByText('relay-off-05')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'All (3)' }));
    expect(screen.getAllByText('exit-us-03').length).toBeGreaterThan(0);

    // Filter by Core driver directly via always-visible Radix Select
    await selectRadixOption(user, screen.getByLabelText('Filter nodes by core driver'), 'haproxy');
    expect(screen.getAllByText('edge-ha-04').length).toBeGreaterThan(0);
    expect(screen.queryByText('exit-us-03')).not.toBeInTheDocument();
    await selectRadixOption(user, screen.getByLabelText('Filter nodes by core driver'), 'all');

    // Inline Sync button inside desktop row stops propagation (never navigates away)
    const table = await screen.findByRole('table');
    const row3 = within(table).getByText('exit-us-03').closest('tr') as HTMLElement;
    await user.click(within(row3).getByRole('button', { name: 'Sync' }));
    await waitFor(() => expect(syncSpy).toHaveBeenCalledWith(3));
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/nodes');

    // Clicking desktop table row navigates to /nodes/3
    await user.click(row3);
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/nodes/3');

    // Clicking mobile summary card navigates to /nodes/4
    await user.click(screen.getByTestId('mobile-node-card-4'));
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/nodes/4');
  });

  it('shows 409 conflict ConfirmDialog when deleting a node referenced by chains', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [makeNode()] });
    vi.spyOn(nodesApi, 'remove').mockRejectedValue(
      new ApiError({ status: 409, code: 'conflict', error: 'node is referenced by chain eu-transit-01' }),
    );

    const { wrapper } = renderWithProviders(<NodesPage />);
    render(wrapper);

    await screen.findAllByText('edge-eu-01');
    const table = await screen.findByRole('table');
    const row = within(table).getByText('edge-eu-01').closest('tr') as HTMLElement;
    await user.click(within(row).getByTestId('node-actions-menu-1'));
    await user.click(await screen.findByRole('menuitem', { name: 'Delete' }));

    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Delete Node' }));

    expect(await screen.findByText(/409 Conflict/i)).toBeInTheDocument();
    const chainLink = screen.getByRole('link', { name: /eu-transit-01/i });
    expect(chainLink).toBeInTheDocument();
    expect(chainLink).toHaveAttribute('href', '/chains?chain=10');
  });

  it('validates agent_addr, probes agent with non-destructive IP auto-fill, validates provider meta, and creates core_type="none" node', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({
      items: [
        {
          kind: 'hetzner',
          display_name: 'Hetzner Cloud',
          category: 'vm',
          source: 'builtin',
          description: 'Hetzner',
          capabilities: {
            can_allocate_ip: true,
            can_manage_dns: false,
            can_reboot_server: true,
            can_rotate_ip: true,
            can_discover_servers: true,
            requires_manual_ip: false,
          },
          fields: [{ key: 'api_token', label: 'API Token', type: 'password', required: true, secret: true }],
          node_fields: [
            {
              key: 'server_id',
              label: 'Server ID',
              type: 'text',
              required: true,
              secret: false,
              placeholder: '123456',
            },
            {
              key: 'ip_type',
              label: 'IP Type',
              type: 'select',
              required: false,
              secret: false,
              options: ['primary', 'floating'],
            },
          ],
        },
      ],
    });
    vi.spyOn(providersApi, 'list').mockResolvedValue({
      items: [
        {
          id: 5,
          name: 'hetzner-main',
          kind: 'hetzner',
          category: 'vm',
          configured_keys: ['api_token'],
          public_config: {},
          created_at: '2026-12-01T00:00:00Z',
          updated_at: '2026-12-01T00:00:00Z',
        },
      ],
    });

    vi.spyOn(providersApi, 'servers').mockResolvedValue({
      items: [
        {
          id: '123456',
          name: 'eu-agent-11-vm',
          status: 'running',
          public_ipv4: '203.0.113.99',
          public_ipv6: '2001:db8::11',
        },
      ],
    });
    const probeSpy = vi.spyOn(nodesApi, 'probeAgent').mockResolvedValue({
      agent_addr: '10.250.0.11:9223',
      reachable: true,
      agent_version: '0.5.0',
      core_type: 'none',
      core_configured: false,
      core_running: false,
      hostname: 'vps-eu-11.example.com',
      os: 'linux',
      distro: 'Debian 12',
      arch: 'amd64',
      detected_ipv4: '198.51.100.11',
      detected_ipv6: '2001:db8::11',
      detected_wg_ip: '10.250.0.11',
      installed_cores: [
        { type: 'xray', available: true, version: '25.5.1', service_active: false, managed: true },
        { type: 'haproxy', available: false, service_active: false, managed: false },
      ],
    });

    const createSpy = vi
      .spyOn(nodesApi, 'create')
      .mockResolvedValue(
        makeNode({ id: 42, name: 'agent-eu-11', core_type: 'none', core_configured: false }),
      );

    const { wrapper } = renderWithProviders(<NodesPage />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: /Add Node/i }));

    // Agent-first drawer must NOT expose core selector, Xray ports, or REALITY section
    const addDialog = screen.getByRole('dialog');
    expect(screen.queryByRole('radiogroup', { name: /Core driver type/i })).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Direct Port/i)).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/REALITY SNI/i)).not.toBeInTheDocument();
    expect(
      within(addDialog).getByText(/Connect a waygate-agent host via reverse tunnel or direct mTLS/i),
    ).toBeInTheDocument();
    expect(screen.queryByText(/WireGuard mTLS/i)).not.toBeInTheDocument();

    await user.type(screen.getByLabelText(/Node Name/i), 'agent-eu-11');

    const agentInput = screen.getByLabelText(/mTLS Agent Address/i);
    await user.type(agentInput, '0.0.0.0:9223');
    expect(screen.getByText(/cannot be wildcard/i)).toBeInTheDocument();

    // Check Agent must block invalid agent_addr client-side
    await user.click(screen.getByRole('button', { name: 'Check Agent' }));
    expect(probeSpy).not.toHaveBeenCalled();

    await user.clear(agentInput);
    await user.type(agentInput, 'https://10.250.0.11:9223');
    expect(screen.getByText(/without an http:\/\/ or https:\/\/ scheme/i)).toBeInTheDocument();

    await user.clear(agentInput);
    await user.type(agentInput, '10.250.0.11:9223');
    expect(screen.queryByText(/cannot be wildcard/i)).not.toBeInTheDocument();

    // Expand shared optional settings & providers section to pre-fill Public IPv4 manually
    await user.click(within(addDialog).getByTestId('node-settings-toggle'));
    expect(within(addDialog).getByText(/WireGuard, AmneziaWG, Tailscale, cloud VPC/i)).toBeInTheDocument();
    await user.type(screen.getByLabelText(/Public IPv4/i), '203.0.113.99');

    await user.click(screen.getByRole('button', { name: 'Check Agent' }));
    await waitFor(() => expect(probeSpy).toHaveBeenCalledWith('10.250.0.11:9223'));

    const probeCard = await screen.findByTestId('agent-probe-result');
    expect(within(probeCard).getByText('Agent reachable')).toBeInTheDocument();
    expect(within(probeCard).getByText('v0.5.0')).toBeInTheDocument();
    expect(within(probeCard).getByText(/vps-eu-11\.example\.com/)).toBeInTheDocument();
    expect(within(probeCard).getByTestId('probe-core-chip-xray')).toHaveTextContent('Xray 25.5.1');
    expect(within(probeCard).getByTestId('probe-core-chip-haproxy')).toHaveTextContent(
      'HAProxy · not installed',
    );
    expect(within(probeCard).getByText(/Existing address fields were preserved/i)).toBeInTheDocument();

    // Empty fields auto-filled; pre-typed IPv4 preserved!
    expect(screen.getByLabelText(/Public IPv4/i)).toHaveValue('203.0.113.99');
    expect(screen.getByLabelText(/Public IPv6/i)).toHaveValue('2001:db8::11');
    expect(screen.getByLabelText(/Private \/ Overlay IP/i)).toHaveValue('10.250.0.11');

    await user.click(screen.getByTestId('add-node-bind-provider-btn'));
    await user.click(await screen.findByRole('menuitem', { name: /hetzner-main/i }));
    // Discovery-backed built-in providers never show Custom metadata or Manual server parameters
    expect(screen.queryByRole('button', { name: /Custom metadata/i })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Manual server parameters/i })).not.toBeInTheDocument();
    const serverCombo = await screen.findByLabelText(/^Server$/i);
    await selectRadixOption(user, serverCombo, '123456');

    await user.click(screen.getByRole('button', { name: 'Create Node' }));

    await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(1));
    expect(createSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'agent-eu-11',
        core_type: 'none',
        agent_addr: '10.250.0.11:9223',
        public_ipv4: '203.0.113.99',
        public_ipv6: '2001:db8::11',
        wg_ip: '10.250.0.11',
        ip_provider_id: 5,
        ip_provider_meta: { server_id: '123456' },
      }),
    );
  });

  it('requires ConfirmDialog before restarting node core from inventory row', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [makeNode({ id: 7, name: 'edge-confirm-01' })] });
    const restartSpy = vi.spyOn(nodesApi, 'restart').mockResolvedValue({
      ok: true,
      node_id: 7,
      xray_version: '25.1.1',
    });

    const { wrapper } = renderWithProviders(<NodesPage />);
    render(wrapper);

    await screen.findAllByText('edge-confirm-01');
    const table = await screen.findByRole('table');
    const row = within(table).getByText('edge-confirm-01').closest('tr') as HTMLElement;
    await user.click(within(row).getByTestId('node-actions-menu-7'));
    await user.click(await screen.findByRole('menuitem', { name: 'Restart' }));

    expect(restartSpy).not.toHaveBeenCalled();
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/Restart core on edge-confirm-01/i)).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Restart Core' }));
    await waitFor(() => expect(restartSpy).toHaveBeenCalledWith(7));
  });

  it('enforces Go parity in validateAgentAddr and validateProviderMetaEntry', () => {
    expect(validateAgentAddr('10.250.0.11:08080')).not.toBeNull();
    expect(validateAgentAddr('[fd00:db8::1]:09223')).not.toBeNull();
    expect(validateAgentAddr('0.0.0.0:9223')).not.toBeNull();
    expect(validateAgentAddr('[::]:9223')).not.toBeNull();
    expect(validateAgentAddr('169.254.1.1:9223')).not.toBeNull();
    expect(validateAgentAddr('[fe80::1]:9223')).not.toBeNull();
    expect(validateAgentAddr('224.0.0.1:9223')).not.toBeNull();
    expect(validateAgentAddr('[::ffff:7f00:1]:9223')).not.toBeNull();
    expect(validateAgentAddr('[0:0:0:0:0:ffff:c000:201]:9223')).not.toBeNull();
    expect(validateAgentAddr('[2001:db8::192.0.2.1]:9223')).not.toBeNull();
    expect(validateAgentAddr('exit.\u212A.example.com:9223')).not.toBeNull();
    expect(validateAgentAddr('0177.0.0.1:9223')).not.toBeNull();
    expect(validateAgentAddr('0x7f000001:9223')).not.toBeNull();
    expect(validateAgentAddr('0x7f0000000000000001:9223')).not.toBeNull();
    expect(validateAgentAddr('10.250.0.11:9223')).toBeNull();
    expect(validateAgentAddr('198.51.100.10:9223')).toBeNull();
    expect(validateAgentAddr('[2001:db8::1]:9223')).toBeNull();
    expect(validateAgentAddr('exit.example.com:9223')).toBeNull();
    expect(validateAgentAddr('agent-1:9223')).toBeNull();

    expect(validateProviderMetaEntry('api.key', 'value')).not.toBeNull();
    expect(validateProviderMetaEntry('my-secret', 'value')).not.toBeNull();
    expect(validateProviderMetaEntry('my key', 'value')).not.toBeNull();
    expect(validateProviderMetaEntry('zone', 'line1\n-----BEGIN PRIVATE KEY-----')).not.toBeNull();
    expect(validateProviderMetaEntry('endpoint', 'https://user:pass@example.com')).not.toBeNull();
    expect(validateProviderMetaEntry('hdr', 'basic dXNlcjpwYXNz')).not.toBeNull();
    expect(validateProviderMetaEntry('ref', 'foo&token=123')).not.toBeNull();
    expect(validateProviderMetaEntry('ref', 'foo?token=123')).not.toBeNull();
    expect(validateProviderMetaEntry('hdr', 'Bearer%20xxx')).not.toBeNull();
    expect(validateProviderMetaEntry('proxy', 'socks5h://proxy.example.com:1080')).not.toBeNull();
    expect(validateProviderMetaEntry('proxy', 'socks5h://user:pass@proxy.example.com:1080')).not.toBeNull();
    expect(validateProviderMetaEntry('server_id', '12345')).toBeNull();
    expect(validateProviderMetaEntry('region', 'eu-central-1')).toBeNull();
  });

  it('renders separate Agent/Core status badges for core_type="none", disables Sync/Restart, and filters by Not configured', async () => {
    const user = userEvent.setup({ delay: null });
    const nodes = [
      makeNode({
        id: 10,
        name: 'agent-only-10',
        core_type: 'none',
        core_configured: false,
        core_running: false,
        enabled: true,
        last_seen_at: '2026-12-01T00:10:00Z',
        last_error: '',
      }),
      makeNode({
        id: 11,
        name: 'xray-up-11',
        core_type: 'xray',
        core_configured: true,
        core_running: true,
        enabled: true,
        last_seen_at: '2026-12-01T00:10:00Z',
        last_error: '',
      }),
    ];
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: nodes });

    const { wrapper } = renderWithProviders(<NodesPage />);
    render(wrapper);

    const table = await screen.findByRole('table');
    const noneRow = within(table).getByText('agent-only-10').closest('tr') as HTMLElement;
    expect(within(noneRow).getByText('Not configured')).toBeInTheDocument();
    expect(within(noneRow).getByTestId('node-conn-mode-10')).toHaveTextContent('Online · mTLS');
    expect(within(noneRow).getByTestId('node-transport-unconfigured')).toHaveTextContent('—');
    expect(within(noneRow).getByRole('button', { name: 'Sync' })).toBeDisabled();
    await user.click(within(noneRow).getByTestId('node-actions-menu-10'));
    expect(await screen.findByRole('menuitem', { name: 'Restart' })).toHaveAttribute('aria-disabled', 'true');
    await user.keyboard('{Escape}');

    const xrayRow = within(table).getByText('xray-up-11').closest('tr') as HTMLElement;
    expect(within(xrayRow).getByText('Xray')).toBeInTheDocument();
    expect(within(xrayRow).getByText('Running')).toBeInTheDocument();
    expect(within(xrayRow).getByTestId('node-conn-mode-11')).toHaveTextContent('Online · mTLS');
    expect(within(xrayRow).getByTestId('node-endpoint-ipv6-11')).toHaveTextContent('2001:db8::11');
    expect(within(xrayRow).getByRole('button', { name: 'Sync' })).toBeEnabled();
    await user.click(within(xrayRow).getByTestId('node-actions-menu-11'));
    expect(await screen.findByRole('menuitem', { name: 'Restart' })).not.toHaveAttribute(
      'aria-disabled',
      'true',
    );
    await user.keyboard('{Escape}');

    const mobileXrayCard = screen.getByTestId('mobile-node-card-11');
    expect(within(mobileXrayCard).getByTestId('mobile-node-endpoint-ipv6-11')).toHaveTextContent(
      '2001:db8::11',
    );

    await selectRadixOption(user, screen.getByLabelText('Filter nodes by core driver'), 'none');
    expect(within(table).getByText('agent-only-10')).toBeInTheDocument();
    expect(within(table).queryByText('xray-up-11')).not.toBeInTheDocument();
  });

  it('omits FQDN/IP/agent_addr under node name, displays public_domain only in Endpoints when set, keeps cells vertically centered, and right-aligns Actions', async () => {
    const nodes = [
      makeNode({
        id: 21,
        name: 'fqdn-edge-21',
        public_domain: 'fqdn-edge-21.example.com',
        public_ipv4: '198.51.100.21',
        public_ipv6: '2001:db8::21',
        agent_addr: '10.250.0.21:9223',
        core_type: 'xray',
        core_configured: true,
        core_running: true,
      }),
      makeNode({
        id: 22,
        name: 'ip-only-22',
        public_domain: '',
        public_ipv4: '203.0.113.22',
        public_ipv6: '',
        agent_addr: '10.250.0.22:9223',
        core_type: 'haproxy',
        core_configured: true,
        core_running: true,
      }),
    ];
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: nodes });

    const { wrapper } = renderWithProviders(<NodesPage />);
    render(wrapper);

    const table = await screen.findByRole('table');
    const row21 = within(table).getByText('fqdn-edge-21').closest('tr') as HTMLElement;
    const cells21 = within(row21).getAllByRole('cell');
    expect(within(cells21[0]!).queryByText('fqdn-edge-21.example.com')).not.toBeInTheDocument();
    expect(within(cells21[0]!).queryByText('198.51.100.21')).not.toBeInTheDocument();
    expect(within(cells21[0]!).queryByText(/10\.250\.0\.21:9223/)).not.toBeInTheDocument();
    for (const cell of cells21) {
      expect(cell.className).not.toContain('align-top');
    }

    const endpoints21 = within(row21).getByTestId('node-endpoints-21');
    expect(within(endpoints21).getByTestId('node-endpoint-domain-21')).toHaveTextContent(
      'fqdn-edge-21.example.com',
    );
    expect(within(endpoints21).getByText('198.51.100.21')).toBeInTheDocument();
    expect(within(endpoints21).getByTestId('node-endpoint-ipv6-21')).toHaveTextContent('2001:db8::21');
    expect(within(endpoints21).queryByText(/mTLS/)).not.toBeInTheDocument();
    expect(within(row21).getByTestId('node-conn-mode-21')).toHaveTextContent('mTLS');
    expect(within(row21).getByTestId('node-conn-mode-21')).toHaveTextContent('10.250.0.21:9223');

    const actions21 = within(row21).getByTestId('node-actions-21');
    expect(actions21).toHaveClass('flex', 'w-full', 'flex-nowrap', 'items-center', 'justify-end');
    expect(actions21.className).not.toContain('inline-flex');

    const row22 = within(table).getByText('ip-only-22').closest('tr') as HTMLElement;
    const cells22 = within(row22).getAllByRole('cell');
    expect(within(cells22[0]!).queryByText('203.0.113.22')).not.toBeInTheDocument();
    expect(within(cells22[0]!).queryByText(/10\.250\.0\.22:9223/)).not.toBeInTheDocument();
    const endpoints22 = within(row22).getByTestId('node-endpoints-22');
    expect(within(endpoints22).queryByTestId('node-endpoint-domain-22')).not.toBeInTheDocument();
    expect(within(endpoints22).queryByTestId('node-endpoint-ipv6-22')).not.toBeInTheDocument();
    expect(within(endpoints22).getByText('203.0.113.22')).toBeInTheDocument();
    expect(within(endpoints22).queryByText(/mTLS/)).not.toBeInTheDocument();
    expect(within(row22).getByTestId('node-conn-mode-22')).toHaveTextContent('10.250.0.22:9223');

    const mobileCard21 = screen.getByTestId('mobile-node-card-21');
    expect(within(mobileCard21).getByTestId('mobile-node-endpoint-domain-21')).toHaveTextContent(
      'fqdn-edge-21.example.com',
    );
    const mobileCard22 = screen.getByTestId('mobile-node-card-22');
    expect(within(mobileCard22).queryByTestId('mobile-node-endpoint-domain-22')).not.toBeInTheDocument();
  });

  it('omits IP Health banner, Run IP Checks button, and Change IP row action while keeping row IP status chips linking to ?tab=ip and direct row actions', async () => {
    vi.spyOn(nodesApi, 'list').mockResolvedValue({
      items: [
        makeNode({ id: 1, name: 'core-de-02' }),
        makeNode({ id: 3, name: 'exit-us-03', public_ipv4: '203.0.113.77' }),
      ],
    });
    vi.spyOn(ipApi, 'listChecks').mockResolvedValue({
      items: [
        {
          id: 701,
          node_id: 1,
          node_name: 'core-de-02',
          family: 'ipv4',
          ip: '198.51.100.11',
          port: 443,
          ok: true,
          rtt_ms: 14,
          detail: 'ok',
          checked_at: '2026-12-02T14:58:00Z',
        },
        {
          id: 703,
          node_id: 3,
          node_name: 'exit-us-03',
          family: 'ipv4',
          ip: '203.0.113.77',
          port: 443,
          ok: false,
          rtt_ms: 0,
          detail: 'timeout',
          checked_at: '2026-12-02T14:58:10Z',
        },
      ],
    });
    vi.spyOn(ipApi, 'listRotations').mockResolvedValue({
      items: [
        {
          id: 801,
          node_id: 3,
          node_name: 'exit-us-03',
          provider_id: null,
          state: 'verifying',
          old_ipv4: '203.0.113.77',
          new_ipv4: '203.0.113.88',
          old_ipv6: '',
          new_ipv6: '',
          error: '',
          plan: null,
          rollback: null,
          created_at: '2026-12-02T14:35:00Z',
          updated_at: '2026-12-02T14:56:00Z',
        },
      ],
    });

    const user = userEvent.setup({ delay: null });
    const { wrapper } = renderWithProviders(
      <>
        <LocationProbe />
        <NodesPage />
      </>,
      { initialEntries: ['/nodes'] },
    );
    render(wrapper);

    const table = await screen.findByRole('table');
    expect(screen.queryByText('1/2 probes reachable')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Run IP Checks' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Change IP' })).not.toBeInTheDocument();

    const row3 = within(table).getByText('exit-us-03').closest('tr') as HTMLElement;
    expect(await within(row3).findByRole('link', { name: /IP Rotation #801/i })).toHaveAttribute(
      'href',
      '/nodes/3?tab=ip&rotation=801',
    );
    expect(within(row3).getByTestId('node-error-trigger-3')).toHaveAttribute(
      'aria-label',
      expect.stringContaining('IP probe failed (IPV4)'),
    );
    expect(within(row3).getByRole('button', { name: 'Sync' })).toBeInTheDocument();
    await user.click(within(row3).getByTestId('node-actions-menu-3'));
    expect(await screen.findByRole('menuitem', { name: 'Restart' })).toBeInTheDocument();
    expect(screen.getByRole('menuitem', { name: 'Disable' })).toBeInTheDocument();
    expect(screen.getByRole('menuitem', { name: 'Make Subscription Mirror' })).toHaveAttribute(
      'aria-disabled',
      'true',
    );
    expect(screen.getByRole('menuitem', { name: 'Delete' })).toBeInTheDocument();
  });

  it('supports provider server discovery, IP auto-match, metadata prefill, and empty-IP offer inside AddNodeDrawer', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(providersApi, 'list').mockResolvedValue({
      items: [
        {
          id: 11,
          name: 'hetzner-prod',
          kind: 'hetzner',
          category: 'vm',
          configured_keys: ['api_token'],
          public_config: {},
          created_at: '2026-12-01T00:00:00Z',
          updated_at: '2026-12-01T00:00:00Z',
        },
      ],
    });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({
      items: [
        {
          kind: 'hetzner',
          display_name: 'Hetzner Cloud',
          category: 'vm',
          source: 'builtin',
          description: 'Hetzner',
          capabilities: {
            can_allocate_ip: true,
            can_manage_dns: false,
            can_reboot_server: true,
            can_rotate_ip: true,
            can_discover_servers: true,
            requires_manual_ip: false,
          },
          fields: [],
          node_fields: [
            { key: 'server_id', label: 'Server ID', type: 'text', required: true, secret: false },
            {
              key: 'datacenter',
              label: 'Datacenter',
              type: 'text',
              required: false,
              secret: false,
              advanced: true,
            },
            {
              key: 'home_location',
              label: 'Home Location',
              type: 'text',
              required: false,
              secret: false,
              advanced: true,
            },
            {
              key: 'primary_ip_id_ipv4',
              label: 'Primary IPv4 ID',
              type: 'text',
              required: false,
              secret: false,
              advanced: true,
            },
            {
              key: 'primary_ip_id_ipv6',
              label: 'Primary IPv6 ID',
              type: 'text',
              required: false,
              secret: false,
              advanced: true,
            },
          ],
        },
      ],
    });
    vi.spyOn(providersApi, 'servers').mockResolvedValue({
      items: [
        {
          id: 'srv-101',
          name: 'de-edge-101',
          status: 'running',
          datacenter: 'fsn1-dc14',
          location: 'fsn1',
          server_type: 'cpx11',
          public_ipv4: '198.51.100.77',
          public_ipv6: '2001:db8::77',
          primary_ipv4_id: 'pid4-101',
          primary_ipv6_id: 'pid6-101',
        },
        {
          id: 'srv-102',
          name: 'fi-nat-102',
          status: 'running',
          datacenter: 'hel1-dc2',
          location: 'hel1',
          server_type: 'cpx21',
          public_ipv4: '203.0.113.88',
          public_ipv6: '2001:db8:2::88',
          primary_ipv4_id: 'pid4-102',
          primary_ipv6_id: 'pid6-102',
        },
      ],
    });

    const createSpy = vi
      .spyOn(nodesApi, 'create')
      .mockResolvedValue(
        makeNode({ id: 88, name: 'discovered-node', core_type: 'none', core_configured: false }),
      );

    const { wrapper } = renderWithProviders(<NodesPage />);
    render(wrapper);

    await user.click(screen.getByRole('button', { name: 'Add Node' }));
    const dialog = await screen.findByRole('dialog');

    await user.type(within(dialog).getByLabelText(/Node Name/i), 'discovered-node');
    await user.type(within(dialog).getByLabelText(/Agent Address/i), '10.250.0.77:9223');
    await user.click(within(dialog).getByTestId('node-settings-toggle'));

    await user.click(within(dialog).getByTestId('add-node-bind-provider-btn'));
    await user.click(await screen.findByRole('menuitem', { name: /hetzner-prod/i }));
    const pickerSection = await within(dialog).findByTestId('add-node-server-discovery');

    // No noisy Find by IP / Matches node IP / Manual server parameters for discovery-enabled VM providers
    expect(within(pickerSection).queryByRole('button', { name: 'Find by IP' })).not.toBeInTheDocument();
    expect(
      within(pickerSection).queryByRole('button', { name: /Manual server parameters/i }),
    ).not.toBeInTheDocument();
    // Public IPv4 & IPv6 lock to VM provider so they can never diverge from the selected cloud server
    expect(within(dialog).getByLabelText(/Public IPv4/i)).toBeDisabled();
    expect(within(dialog).getByLabelText(/Public IPv6/i)).toBeDisabled();
    expect(within(dialog).queryByLabelText(/Advertise IPv6/i)).not.toBeInTheDocument();

    // Server picker opens immediately; selecting srv-102 populates locked IPv4 & IPv6 and displays both cleanly.
    const pickerCombo = await within(pickerSection).findByLabelText(/^Server$/i);
    await selectRadixOption(user, pickerCombo, 'srv-102');
    const summary = within(pickerSection).getByTestId('add-node-selected-server-summary');
    expect(summary).toHaveTextContent('fi-nat-102');
    expect(summary).toHaveTextContent('203.0.113.88');
    expect(summary).toHaveTextContent('2001:db8:2::88');
    expect(within(dialog).getByLabelText(/Public IPv4/i)).toHaveValue('203.0.113.88');
    expect(within(dialog).getByLabelText(/Public IPv6/i)).toHaveValue('2001:db8:2::88');

    // Switching to srv-101 immediately updates locked Public IPv4 & IPv6 and derived metadata unconditionally.
    await selectRadixOption(user, pickerCombo, 'srv-101');
    expect(within(pickerSection).getByTestId('add-node-selected-server-summary')).toHaveTextContent(
      'de-edge-101',
    );
    expect(within(dialog).getByLabelText(/Public IPv4/i)).toHaveValue('198.51.100.77');
    expect(within(dialog).getByLabelText(/Public IPv6/i)).toHaveValue('2001:db8::77');

    await user.click(within(dialog).getByRole('button', { name: 'Create Node' }));
    await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(1));
    expect(createSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        public_ipv4: '198.51.100.77',
        public_ipv6: '2001:db8::77',
        ip_provider_id: 11,
        ip_provider_meta: expect.objectContaining({
          server_id: 'srv-101',
          datacenter: 'fsn1-dc14',
          home_location: 'fsn1',
          primary_ip_id_ipv4: 'pid4-101',
          primary_ip_id_ipv6: 'pid6-101',
        }),
      }),
    );
  });

  it('disables already-bound provider servers and configures DNS zone, subdomain, synced Public Hostname, and Proxied switch', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({
      items: [
        makeNode({
          id: 1,
          name: 'existing-edge-01',
          ip_provider_id: 11,
          ip_provider_meta: { server_id: 'srv-busy' },
        }),
      ],
    });
    vi.spyOn(providersApi, 'list').mockResolvedValue({
      items: [
        {
          id: 11,
          name: 'hetzner-eu',
          kind: 'hetzner',
          category: 'vm',
          configured_keys: ['api_token'],
          public_config: {},
          created_at: '2026-12-01T00:00:00Z',
          updated_at: '2026-12-01T00:00:00Z',
        },
        {
          id: 12,
          name: 'cf-main',
          kind: 'cloudflare',
          category: 'dns',
          configured_keys: ['api_token', 'zone_id'],
          public_config: { zone_id: 'zone-example-001' },
          created_at: '2026-12-01T00:00:00Z',
          updated_at: '2026-12-01T00:00:00Z',
        },
      ],
    });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({
      items: [
        {
          kind: 'hetzner',
          display_name: 'Hetzner Cloud',
          category: 'vm',
          source: 'builtin',
          description: 'Hetzner',
          capabilities: {
            can_allocate_ip: true,
            can_manage_dns: false,
            can_reboot_server: true,
            can_rotate_ip: true,
            can_discover_servers: true,
            requires_manual_ip: false,
          },
          fields: [],
          node_fields: [
            { key: 'server_id', label: 'Server ID', type: 'text', required: true, secret: false },
          ],
        },
        {
          kind: 'cloudflare',
          display_name: 'Cloudflare DNS',
          category: 'dns',
          source: 'builtin',
          description: 'Cloudflare',
          capabilities: {
            can_allocate_ip: false,
            can_manage_dns: true,
            can_reboot_server: false,
            can_rotate_ip: false,
            can_discover_servers: false,
            requires_manual_ip: false,
          },
          fields: [],
          node_fields: [
            { key: 'record_name', label: 'Record Name', type: 'text', required: false, secret: false },
            { key: 'zone_id', label: 'Zone ID', type: 'text', required: false, secret: false },
          ],
        },
      ],
    });
    vi.spyOn(providersApi, 'servers').mockResolvedValue({
      items: [
        {
          id: 'srv-busy',
          name: 'busy-vm-01',
          status: 'running',
          location: 'fsn1',
          public_ipv4: '192.0.2.10',
        },
        {
          id: 'srv-free',
          name: 'free-vm-02',
          status: 'running',
          location: 'hel1',
          public_ipv4: '198.51.100.55',
        },
      ],
    });
    vi.spyOn(providersApi, 'listZones').mockResolvedValue({
      items: [
        { id: 'zone-example-001', name: 'example.com', status: 'active' },
        { id: 'zone-example-002', name: 'vpn.example.com', status: 'active' },
      ],
    });
    const createSpy = vi
      .spyOn(nodesApi, 'create')
      .mockResolvedValue(makeNode({ id: 99, name: 'edge-fi-02', core_type: 'none', core_configured: false }));

    const { wrapper } = renderWithProviders(<NodesPage />);
    render(wrapper);

    await user.click(screen.getByRole('button', { name: 'Add Node' }));
    const dialog = await screen.findByRole('dialog');

    await user.type(within(dialog).getByLabelText(/Node Name/i), 'edge-fi-02');
    await user.type(within(dialog).getByLabelText(/mTLS Agent Address/i), '10.250.0.55:9223');

    // Expand unified optional settings & providers section
    await user.click(within(dialog).getByTestId('node-settings-toggle'));
    expect(within(dialog).getByLabelText(/^Host Label/i)).toBeInTheDocument();
    expect(within(dialog).queryByLabelText(/Host Label Base/i)).not.toBeInTheDocument();
    await user.type(within(dialog).getByLabelText(/^Host Label/i), 'FI Edge');

    // VM provider: bind via menu, searchable combobox opens on click/type; busy server is disabled and labeled with owning node; free server is selectable.
    await user.click(within(dialog).getByTestId('add-node-bind-provider-btn'));
    await user.click(await screen.findByRole('menuitem', { name: /hetzner-eu/i }));
    const pickerCombo = await within(dialog).findByLabelText(/^Server$/i);
    await user.click(pickerCombo);
    const busyOption = await screen.findByRole('option', { name: /busy-vm-01/i });
    expect(busyOption).toHaveAttribute('aria-disabled', 'true');
    expect(busyOption).toHaveTextContent(/Bound to existing-edge-01/i);
    // Type directly into the combobox selector to filter down to the free server
    await user.type(pickerCombo, 'hel1');
    const freeOption = await screen.findByRole('option', { name: /free-vm-02/i });
    expect(freeOption).not.toHaveAttribute('aria-disabled', 'true');
    await user.click(freeOption);

    // Typing a hostname outside Cloudflare zones BEFORE binding DNS must not diverge after binding DNS
    const publicHostnameInput = within(dialog).getByLabelText(/Public Hostname/i);
    await user.type(publicHostnameInput, 'stale.example.org');

    // DNS provider: bind via menu, Public Hostname locks to DNS provider so it can never diverge
    await user.click(within(dialog).getByTestId('add-node-bind-provider-btn'));
    await user.click(await screen.findByRole('menuitem', { name: /cf-main/i }));
    const dnsEditor = await within(dialog).findByTestId('add-node-dns-dns-editor');
    expect(within(dialog).getByLabelText(/Public Hostname/i)).toBeDisabled();
    expect(within(dialog).getByLabelText(/Public Hostname/i)).toHaveValue('');
    // Bind provider button stays visible but disabled once all available provider categories are bound
    expect(within(dialog).getByTestId('add-node-bind-provider-btn')).toBeDisabled();

    await selectRadixOption(user, await within(dnsEditor).findByLabelText(/DNS Zone/i), 'zone-example-002');
    await user.type(within(dnsEditor).getByLabelText(/Subdomain/i), 'fi-02');

    expect(within(dialog).getByLabelText(/Public Hostname/i)).toHaveValue('fi-02.vpn.example.com');
    expect(within(dnsEditor).queryByRole('switch', { name: /Cloudflare Proxied/i })).not.toBeInTheDocument();
    await user.click(within(dnsEditor).getByRole('button', { name: /Advanced DNS options/i }));
    const proxiedSwitch = within(dnsEditor).getByRole('switch', { name: /Cloudflare Proxied/i });
    expect(proxiedSwitch).toHaveAttribute('aria-checked', 'false');
    await user.click(proxiedSwitch);
    expect(proxiedSwitch).toHaveAttribute('aria-checked', 'true');

    await user.click(within(dialog).getByRole('button', { name: 'Create Node' }));
    await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(1));
    expect(createSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'edge-fi-02',
        host_label_base: 'FI Edge',
        public_domain: 'fi-02.vpn.example.com',
        public_ipv4: '198.51.100.55',
        ip_provider_id: 11,
        ip_provider_meta: expect.objectContaining({ server_id: 'srv-free', home_location: 'hel1' }),
        dns_provider_id: 12,
        dns_provider_meta: expect.objectContaining({
          zone_id: 'zone-example-002',
          record_name: 'fi-02.vpn.example.com',
          proxied: 'true',
        }),
      }),
    );
  });

  it('formats failing IPv6 probe endpoints with RFC 3986 brackets in node error details', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({
      items: [makeNode({ id: 1, name: 'edge-v6-01', public_ipv6: '2001:db8::10' })],
    });
    vi.spyOn(ipApi, 'listChecks').mockResolvedValue({
      items: [
        {
          id: 91,
          node_id: 1,
          node_name: 'edge-v6-01',
          family: 'ipv6',
          ip: '2001:db8::10',
          port: 443,
          ok: false,
          rtt_ms: 0,
          detail: 'connection refused',
          checked_at: '2026-12-01T00:10:00Z',
        },
      ],
    });

    const { wrapper } = renderWithProviders(<NodesPage />);
    render(wrapper);

    const row = (await screen.findAllByText('edge-v6-01'))[0]!.closest('tr')!;
    const inspectBtn = within(row).getByRole('button', { name: /Error|Issue|Fail|Attention/i });
    await user.click(inspectBtn);

    const matches = await screen.findAllByText(/IPV6 \[2001:db8::10\]:443 — connection refused/i);
    expect(matches.length).toBeGreaterThanOrEqual(1);
  });
});
