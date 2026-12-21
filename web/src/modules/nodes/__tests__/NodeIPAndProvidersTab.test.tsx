import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '@/api/client';
import type { IPRotationDTO, NodeDetailDTO, ProviderDescriptorDTO, ProviderDTO } from '@/api/types';
import { ipApi } from '@/modules/ip';
import { NodeIPAndProvidersTab, NodeProvidersCard, nodesApi } from '@/modules/nodes';
import { providersApi } from '@/modules/providers';
import { selectRadixOption } from '@/test/testUtils';
import { makeNode, makeNodeDetail, renderWithProviders } from './testHelpers';

const CATALOG: ProviderDescriptorDTO[] = [
  {
    kind: 'hetzner',
    display_name: 'Hetzner Cloud',
    category: 'vm',
    source: 'builtin',
    description: 'Hetzner Cloud',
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
        placeholder: 'primary',
        options: ['primary', 'floating'],
      },
      {
        key: 'datacenter',
        label: 'Datacenter',
        type: 'text',
        required: false,
        secret: false,
        advanced: true,
        placeholder: 'fsn1-dc14',
      },
    ],
  },
  {
    kind: 'cloudflare',
    display_name: 'Cloudflare DNS',
    category: 'dns',
    source: 'builtin',
    description: 'Cloudflare DNS',
    capabilities: {
      can_allocate_ip: false,
      can_manage_dns: true,
      can_reboot_server: false,
      can_rotate_ip: false,
      can_discover_servers: false,
      requires_manual_ip: false,
    },
    fields: [{ key: 'api_token', label: 'API Token', type: 'password', required: true, secret: true }],
    node_fields: [
      {
        key: 'record_name',
        label: 'Record Name',
        type: 'text',
        required: false,
        secret: false,
        placeholder: 'edge-1.example.com',
      },
      {
        key: 'proxied',
        label: 'Proxied',
        type: 'select',
        required: false,
        secret: false,
        advanced: true,
        placeholder: 'false',
        options: ['false', 'true'],
      },
    ],
  },
];

const PROVIDERS: ProviderDTO[] = [
  {
    id: 5,
    name: 'hetzner-eu',
    kind: 'hetzner',
    category: 'vm',
    configured_keys: ['api_token'],
    public_config: {},
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
  {
    id: 8,
    name: 'cf-dns',
    kind: 'cloudflare',
    category: 'dns',
    configured_keys: ['api_token'],
    public_config: {},
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
];

const BOUND_IP_PROVIDER: NonNullable<NodeDetailDTO['ip_provider']> = {
  id: 5,
  name: 'hetzner-eu',
  kind: 'hetzner',
  category: 'vm',
  configured_keys: ['api_token'],
  capabilities: {
    can_allocate_ip: true,
    can_manage_dns: false,
    can_reboot_server: true,
    can_rotate_ip: true,
    can_discover_servers: true,
    requires_manual_ip: false,
  },
  meta: { server_id: '100201', ip_type: 'primary' },
};

const BOUND_DNS_PROVIDER: NonNullable<NodeDetailDTO['dns_provider']> = {
  id: 8,
  name: 'cf-dns',
  kind: 'cloudflare',
  category: 'dns',
  configured_keys: ['api_token'],
  capabilities: {
    can_allocate_ip: false,
    can_manage_dns: true,
    can_reboot_server: false,
    can_rotate_ip: false,
    can_discover_servers: false,
    requires_manual_ip: false,
  },
  meta: {},
};

describe('NodeIPAndProvidersTab', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: PROVIDERS });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: CATALOG });
    vi.spyOn(ipApi, 'listChecks').mockResolvedValue({ items: [] });
    vi.spyOn(ipApi, 'listRotations').mockResolvedValue({ items: [] });
    vi.spyOn(providersApi, 'servers').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'providerInfo').mockResolvedValue({
      node_id: 1,
      supported: false,
      server: null,
      ipv4_drift: false,
      ipv6_drift: false,
    });
  });

  it('allows manual staged Change IP without VM provider, omits duplicated Reboot, and triggers Run IP Check', async () => {
    const user = userEvent.setup({ delay: null });
    const runChecksSpy = vi
      .spyOn(ipApi, 'runChecks')
      .mockRejectedValueOnce(new Error('probe timeout'))
      .mockResolvedValueOnce({ items: [] });
    const planSpy = vi.spyOn(ipApi, 'planRotation').mockResolvedValue({
      id: 91,
      node_id: 1,
      node_name: 'edge-eu-01',
      provider_id: null,
      state: 'planned',
      old_ipv4: '198.51.100.11',
      new_ipv4: '203.0.113.105',
      old_ipv6: '',
      new_ipv6: '',
      error: '',
      plan: null,
      rollback: null,
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    });

    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={makeNodeDetail()} />);
    render(wrapper);

    expect(screen.getByText(/No providers bound to this node yet/i)).toBeInTheDocument();
    expect(screen.getByText(/No IP health checks recorded yet/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Change IP' })).toBeEnabled();
    expect(screen.queryByRole('button', { name: 'Reboot' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Run IP Check' }));
    expect(await screen.findByText('IP check failed')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Run IP Check' }));
    await waitFor(() => expect(runChecksSpy).toHaveBeenCalledTimes(2));
    expect(await screen.findByText('IP health check completed')).toBeInTheDocument();

    // Open Change IP drawer -> starts cleanly in manual staged mode without provider_id
    await user.click(screen.getByRole('button', { name: 'Change IP' }));
    const dialog = await screen.findByRole('dialog', { name: /Change IP · edge-eu-01/ });
    await user.type(within(dialog).getByLabelText(/New IPv4/i), '203.0.113.105');
    await user.click(within(dialog).getByRole('button', { name: 'Create Rotation Plan' }));

    await waitFor(() =>
      expect(planSpy).toHaveBeenCalledWith({
        node_id: 1,
        domain: 'edge-eu-01.example.com',
        new_ipv4: '203.0.113.105',
      }),
    );
  });

  it('supports automatic provider rotate in ChangeNodeIPDrawer, IP checks table, and unbinding providers to null', async () => {
    const user = userEvent.setup({ delay: null });
    const detailWithProvider = makeNodeDetail({
      node: makeNode({ ip_provider_id: 5, dns_provider_id: 8 }),
      ip_provider: BOUND_IP_PROVIDER,
      dns_provider: BOUND_DNS_PROVIDER,
      latest_ip_checks: [
        {
          id: 1,
          node_id: 1,
          node_name: 'edge-eu-01',
          family: 'ipv4',
          ip: '198.51.100.11',
          port: 443,
          ok: false,
          rtt_ms: 0,
          detail: 'connection timed out',
          checked_at: '2026-12-01T00:10:00Z',
        },
        {
          id: 2,
          node_id: 1,
          node_name: 'edge-eu-01',
          family: 'ipv6',
          ip: '2001:db8::10',
          port: 443,
          ok: true,
          rtt_ms: 19,
          detail: '',
          checked_at: '2026-12-01T00:10:01Z',
        },
      ],
    });

    const rotateSpy = vi.spyOn(nodesApi, 'rotateIp').mockResolvedValue({
      ok: true,
      node_id: 1,
      node: makeNode(),
      family: 'ipv6',
      old_ip: '2001:db8::11',
      new_ip: '2001:db8::22',
      dns_updated: false,
      reconciled: false,
      reconcile_error: 'pending agent sync',
      steps_completed: ['allocate'],
    });
    const patchSpy = vi
      .spyOn(nodesApi, 'patch')
      .mockRejectedValueOnce(new ApiError({ status: 400, code: 'bad_request', error: 'invalid meta' }))
      .mockResolvedValueOnce(makeNode({ ip_provider_id: null, dns_provider_id: null }));

    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={detailWithProvider} />);
    render(wrapper);

    expect(screen.queryByRole('button', { name: 'Reboot' })).not.toBeInTheDocument();
    expect(screen.getByTestId('bound-provider-summary-5')).toHaveTextContent('hetzner-eu');
    expect(screen.getByTestId('bound-provider-summary-8')).toHaveTextContent('cf-dns');

    const checksSection = screen.getByRole('region', { name: 'Latest IP Health Checks' });
    const checksTable = await within(checksSection).findByRole('table');
    expect(within(checksTable).getByText('198.51.100.11:443')).toBeInTheDocument();
    expect(within(checksTable).getByText('[2001:db8::10]:443')).toBeInTheDocument();
    expect(within(checksTable).getByText('connection timed out')).toBeInTheDocument();
    const checksMobile = within(checksSection).getByTestId('datatable-mobile-cards');
    expect(within(checksMobile).getByText('198.51.100.11:443')).toBeInTheDocument();
    expect(within(checksMobile).getByText('[2001:db8::10]:443')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Change IP' }));
    const drawer = await screen.findByRole('dialog', { name: /Change IP · edge-eu-01/ });
    await selectRadixOption(user, within(drawer).getByLabelText(/IP Family/i), 'ipv6');
    await user.click(within(drawer).getByRole('button', { name: 'Rotate IP Now' }));
    const confirmDialog = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog).getByRole('button', { name: 'Execute Rotate' }));
    await waitFor(() => expect(rotateSpy).toHaveBeenCalledWith(1, { family: 'ipv6' }));
    expect(await screen.findByText('IP rotation complete')).toBeInTheDocument();
    await user.click(within(drawer).getByRole('button', { name: 'Done' }));

    // Enter inline Providers edit mode and unbind both providers -> sends tri-state null
    await user.click(screen.getByTestId('node-providers-edit-btn'));
    await user.click(screen.getByTestId('node-detail-providers-unbind-vm-provider'));
    await user.click(screen.getByTestId('node-detail-providers-unbind-dns-provider'));
    await user.click(screen.getByTestId('node-providers-save-btn'));
    expect(await screen.findByText('invalid meta')).toBeInTheDocument();

    await user.click(screen.getByTestId('node-providers-save-btn'));
    await waitFor(() =>
      expect(patchSpy).toHaveBeenLastCalledWith(1, {
        ip_provider_id: null,
        dns_provider_id: null,
        ip_provider_meta: {},
        dns_provider_meta: {},
      }),
    );
  });

  it('renders active RotationStepper inline, locks Change IP button, and inspects historical rotations', async () => {
    const user = userEvent.setup({ delay: null });
    const rotations: IPRotationDTO[] = [
      {
        id: 14,
        node_id: 1,
        node_name: 'edge-eu-01',
        provider_id: null,
        state: 'verifying',
        old_ipv4: '198.51.100.11',
        new_ipv4: '203.0.113.105',
        old_ipv6: '',
        new_ipv6: '',
        error: '',
        plan: { step: 'plan' },
        rollback: { prior_ipv4: '198.51.100.11' },
        created_at: '2026-12-01T00:00:00Z',
        updated_at: '2026-12-01T00:05:00Z',
      },
      {
        id: 12,
        node_id: 1,
        node_name: 'edge-eu-01',
        provider_id: null,
        state: 'completed',
        old_ipv4: '192.0.2.1',
        new_ipv4: '198.51.100.11',
        old_ipv6: '',
        new_ipv6: '',
        error: '',
        plan: { historical: true },
        rollback: null,
        created_at: '2026-11-20T00:00:00Z',
        updated_at: '2026-11-20T00:05:00Z',
      },
    ];
    vi.spyOn(ipApi, 'listRotations').mockResolvedValue({ items: rotations });
    const verifySpy = vi.spyOn(ipApi, 'verifyRotation').mockResolvedValue({
      ...rotations[0]!,
      state: 'completed',
    });

    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={makeNodeDetail()} />);
    render(wrapper);

    expect(await screen.findByText(/Staged rotation #14 is currently active/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Change IP' })).toBeDisabled();

    // Rotations history tab is auto-selected when rotations exist
    const historySection = await screen.findByRole('region', { name: 'Node IP rotations history' });
    const historyTable = await within(historySection).findByRole('table');
    const row12 = within(historyTable).getByText('#12').closest('tr')!;
    await user.click(within(row12).getByRole('button', { name: 'Inspect' }));
    expect(await screen.findByText('Rotation #12 · edge-eu-01')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Hide Rotation Detail' }));

    await user.click(screen.getByRole('button', { name: 'Verify New IP & Complete' }));
    await waitFor(() => expect(verifySpy).toHaveBeenCalledWith(14));
  });

  it('binds a provider via AddNodeProvidersSection, renders typed node_fields + Manual server parameters, and saves metadata', async () => {
    const user = userEvent.setup({ delay: null });
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue(
      makeNode({
        ip_provider_id: 5,
        ip_provider_meta: { server_id: '555', ip_type: 'floating', datacenter: 'fsn1-dc14' },
      }),
    );

    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={makeNodeDetail()} />);
    render(wrapper);

    await user.click(screen.getByTestId('node-providers-edit-btn'));
    await user.click(await screen.findByTestId('node-detail-providers-bind-provider-btn'));
    await user.click(await screen.findByRole('menuitem', { name: /hetzner-eu/i }));

    // Primary configurable field (IP Type) is visible; derived server fields are tucked under Manual server parameters
    // and Custom metadata is hidden for built-in providers.
    expect(await screen.findByLabelText(/IP Type/i)).toBeInTheDocument();
    expect(screen.queryByLabelText(/Server ID/i)).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Datacenter/i)).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Custom metadata/i })).not.toBeInTheDocument();

    await selectRadixOption(user, screen.getByLabelText(/IP Type/i), 'floating');
    await user.click(screen.getByRole('button', { name: /Manual server parameters/i }));
    await user.type(screen.getByLabelText(/Server ID/i), '555');
    await user.type(screen.getByLabelText(/Datacenter/i), 'fsn1-dc14');

    await user.click(screen.getByTestId('node-providers-save-btn'));
    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(1, {
        ip_provider_id: 5,
        dns_provider_id: null,
        ip_provider_meta: {
          server_id: '555',
          ip_type: 'floating',
          datacenter: 'fsn1-dc14',
        },
        dns_provider_meta: {},
      }),
    );
  });

  it('embeds live Cloud VM status strip with IP drift warning & Sync IP inside Providers card, plus Find by IP in edit mode', async () => {
    const user = userEvent.setup({ delay: null });
    const serversSpy = vi.spyOn(providersApi, 'servers').mockResolvedValue({
      items: [
        {
          id: '100201',
          name: 'de-edge-201',
          status: 'off',
          datacenter: 'fsn1-dc14',
          location: 'fsn1',
          server_type: 'cpx21',
          public_ipv4: '203.0.113.99',
          public_ipv6: '2001:db8:9::99',
          primary_ipv4_id: '701',
          primary_ipv6_id: '702',
        },
        {
          id: '100202',
          name: 'match-edge-202',
          status: 'running',
          datacenter: 'hel1-dc2',
          location: 'hel1',
          server_type: 'cpx11',
          public_ipv4: '198.51.100.11',
          public_ipv6: '2001:db8::11',
          primary_ipv4_id: '703',
          primary_ipv6_id: '704',
        },
      ],
    });
    vi.spyOn(nodesApi, 'providerInfo').mockResolvedValue({
      node_id: 1,
      supported: true,
      provider_id: 5,
      provider_name: 'hetzner-eu',
      provider_kind: 'hetzner',
      server_id: '100201',
      server: {
        id: '100201',
        name: 'de-edge-201',
        status: 'off',
        datacenter: 'fsn1-dc14',
        location: 'fsn1',
        server_type: 'cpx21',
        public_ipv4: '203.0.113.99',
        public_ipv6: '2001:db8:9::99',
      },
      ipv4_drift: true,
      ipv6_drift: true,
      node_public_ipv4: '198.51.100.11',
      node_public_ipv6: '2001:db8::11',
    });
    const patchSpy = vi
      .spyOn(nodesApi, 'patch')
      .mockResolvedValue(makeNode({ public_ipv4: '203.0.113.99', public_ipv6: '2001:db8:9::99' }));

    const { wrapper } = renderWithProviders(
      <NodeIPAndProvidersTab
        detail={makeNodeDetail({
          node: makeNode({
            ip_provider_id: 5,
            ip_provider_meta: { server_id: '100201', ip_type: 'primary' },
          }),
          ip_provider: BOUND_IP_PROVIDER,
          dns_provider: BOUND_DNS_PROVIDER,
        })}
      />,
    );
    render(wrapper);

    const card = await screen.findByTestId('node-cloud-status-card');
    expect(await within(card).findByText('de-edge-201')).toBeInTheDocument();
    expect(within(card).getByText('Off')).toBeInTheDocument();
    expect(within(card).getByText('Node public IP differs from provider VM')).toBeInTheDocument();

    await user.click(within(card).getByRole('button', { name: 'Sync IP from provider' }));
    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(1, {
        public_ipv4: '203.0.113.99',
        public_ipv6: '2001:db8:9::99',
      }),
    );

    // Server picker does not eagerly hit /servers on page mount; entering edit mode loads and Find by IP selects 100202.
    expect(serversSpy).not.toHaveBeenCalled();
    await user.click(screen.getByTestId('node-providers-edit-btn'));
    const picker = await screen.findByTestId('node-detail-providers-server-discovery');
    const findBtn = await within(picker).findByRole('button', { name: 'Find by IP' });
    await user.click(findBtn);
    await waitFor(() => expect(serversSpy).toHaveBeenCalledWith(5, false, expect.anything()));
    expect(
      await within(picker).findByTestId('node-detail-providers-selected-server-summary'),
    ).toHaveTextContent('match-edge-202');
    await user.click(screen.getByRole('button', { name: /Manual server parameters/i }));
    expect(screen.getByLabelText(/Server ID/i)).toHaveValue('100202');
  });

  it('does not query providerInfo or render cloud card when unbound or capability unsupported', () => {
    const providerInfoSpy = vi.spyOn(nodesApi, 'providerInfo');
    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={makeNodeDetail()} />);
    render(wrapper);

    expect(screen.queryByTestId('node-cloud-status-card')).not.toBeInTheDocument();
    expect(providerInfoSpy).not.toHaveBeenCalled();
  });

  it('respects fresh backend bound_node_id during Find by IP so occupied VMs are never matched', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(providersApi, 'servers').mockResolvedValue({
      items: [
        {
          id: '100202',
          name: 'already-taken-vm',
          status: 'running',
          datacenter: 'hel1-dc2',
          location: 'hel1',
          server_type: 'cpx11',
          public_ipv4: '198.51.100.11',
          bound_node_id: 99,
          bound_node_name: 'other-node-99',
        },
        {
          id: '100203',
          name: 'free-other-ip-vm',
          status: 'running',
          datacenter: 'hel1-dc2',
          location: 'hel1',
          server_type: 'cpx11',
          public_ipv4: '203.0.113.200',
        },
      ],
    });

    const { wrapper } = renderWithProviders(
      <NodeIPAndProvidersTab
        detail={makeNodeDetail({
          node: makeNode({
            id: 1,
            public_ipv4: '198.51.100.11',
            ip_provider_id: 5,
            ip_provider_meta: {},
          }),
          ip_provider: { ...BOUND_IP_PROVIDER, meta: {} },
        })}
      />,
    );
    render(wrapper);

    await user.click(screen.getByTestId('node-providers-edit-btn'));
    const picker = await screen.findByTestId('node-detail-providers-server-discovery');
    await user.click(await within(picker).findByRole('button', { name: 'Find by IP' }));

    expect(await within(picker).findByText(/No cloud VM matched IP 198\.51\.100\.11/i)).toBeInTheDocument();
    expect(
      within(picker).queryByTestId('node-detail-providers-selected-server-summary'),
    ).not.toBeInTheDocument();
  });

  it('unifies DNS and non-VM provider binding metadata inside inset strips with humanized labels and zone names', async () => {
    const detail = makeNodeDetail({
      node: makeNode({
        ip_provider_id: 5,
        dns_provider_id: 8,
        ip_provider_meta: { server_id: '100201', ip_type: 'primary' },
        dns_provider_meta: {
          zone_id: 'zone-example-001',
          zone_name: 'example.com',
          record_name: 'edge-eu-01.example.com',
          proxied: 'false',
          ttl: '60',
          pool_id: 'pool-7',
        },
      }),
      ip_provider: BOUND_IP_PROVIDER,
      dns_provider: {
        ...BOUND_DNS_PROVIDER,
        meta: {
          zone_id: 'zone-example-001',
          zone_name: 'example.com',
          record_name: 'edge-eu-01.example.com',
          proxied: 'false',
          ttl: '60',
          pool_id: 'pool-7',
        },
      },
      latest_ip_checks: [
        {
          id: 9,
          node_id: 1,
          node_name: 'edge-eu-01',
          family: 'ipv6',
          ip: '2001:db8::',
          port: 8443,
          ok: true,
          rtt_ms: 11,
          detail: '',
          checked_at: '2026-12-01T00:12:00Z',
        },
      ],
    });

    vi.spyOn(nodesApi, 'providerInfo').mockResolvedValue({
      node_id: 1,
      supported: true,
      server: {
        id: '100201',
        name: 'edge-eu-01',
        status: 'running',
        datacenter: 'fsn1-dc14',
        location: 'fsn1',
        server_type: 'cx22',
        public_ipv4: '198.51.100.11',
      },
      ipv4_drift: false,
      ipv6_drift: false,
    });

    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={detail} />);
    render(wrapper);

    await screen.findByTestId('node-cloud-status-card');

    const dnsMetaStrip = screen.getByTestId('bound-provider-meta-8');
    expect(dnsMetaStrip).toHaveClass('rounded-md', 'border', 'border-line-hairline', 'bg-input/60');
    expect(dnsMetaStrip).toHaveTextContent('Zone ID:');
    expect(dnsMetaStrip).toHaveTextContent('example.com');
    expect(dnsMetaStrip).toHaveTextContent('(zone-example-001)');
    expect(dnsMetaStrip).toHaveTextContent('Record Name:');
    expect(dnsMetaStrip).toHaveTextContent('edge-eu-01.example.com');
    expect(dnsMetaStrip).toHaveTextContent('Proxied:');
    expect(dnsMetaStrip).toHaveTextContent('TTL (seconds):');
    expect(dnsMetaStrip).toHaveTextContent('Pool ID:');
    expect(dnsMetaStrip.textContent).not.toMatch(/\bzone_id:|record_name:|pool_id:/);

    const checksSection = screen.getByRole('region', { name: 'Latest IP Health Checks' });
    const checksTable = await within(checksSection).findByRole('table');
    expect(within(checksTable).getByText('[2001:db8::]:8443')).toBeInTheDocument();
    expect(
      within(within(checksSection).getByTestId('datatable-mobile-cards')).getByText('[2001:db8::]:8443'),
    ).toBeInTheDocument();
  });

  it('renders empty-meta inset strip, combined IP+DNS provider metadata, and resolved dnsZones names', () => {
    const combinedDescriptor = {
      ...CATALOG[0]!,
      kind: 'combined_cloud',
      display_name: 'Combined Cloud & DNS',
      category: 'vm' as const,
      capabilities: {
        ...BOUND_IP_PROVIDER.capabilities,
        can_manage_dns: true,
        can_discover_servers: false,
      },
    };
    const combinedProvider = {
      ...BOUND_IP_PROVIDER,
      id: 12,
      name: 'combined-main',
      kind: 'combined_cloud',
      category: 'vm' as const,
      capabilities: combinedDescriptor.capabilities,
    };

    const descriptorByKind = new Map(CATALOG.map((item) => [item.kind, item]));
    descriptorByKind.set('combined_cloud', combinedDescriptor);

    const { wrapper } = renderWithProviders(
      <div className="flex flex-col gap-4">
        <NodeProvidersCard
          node={makeNode({
            ip_provider_id: 12,
            dns_provider_id: 12,
            ip_provider_meta: { server_id: 'srv-12' },
            dns_provider_meta: { zone_id: 'zone-example-001', record_name: 'node12.example.com' },
          })}
          boundIpProvider={combinedProvider}
          boundDnsProvider={combinedProvider}
          editing={false}
          saving={false}
          allProviders={[]}
          descriptorByKind={descriptorByKind}
          ipProviderId="12"
          dnsProviderId="12"
          ipMeta={{}}
          dnsMeta={{}}
          serverDiscovery={{
            supported: false,
            servers: [],
            isLoading: false,
            isFetching: false,
            error: null,
            refresh: vi.fn(),
            onSelectServer: vi.fn(),
          }}
          dnsZones={{
            supported: true,
            zones: [{ id: 'zone-example-001', name: 'example.com', status: 'active' }],
            isLoading: false,
            isFetching: false,
            error: null,
            refresh: vi.fn(),
          }}
          onStartEdit={vi.fn()}
          onCancelEdit={vi.fn()}
          onSave={vi.fn()}
          onIpProviderChange={vi.fn()}
          onDnsProviderChange={vi.fn()}
          onIpMetaChange={vi.fn()}
          onDnsMetaChange={vi.fn()}
        />
        <NodeProvidersCard
          node={makeNode({ ip_provider_id: null, dns_provider_id: 8, dns_provider_meta: {} })}
          boundIpProvider={null}
          boundDnsProvider={{ ...BOUND_DNS_PROVIDER, meta: {} }}
          editing={false}
          saving={false}
          allProviders={[]}
          descriptorByKind={descriptorByKind}
          ipProviderId=""
          dnsProviderId="8"
          ipMeta={{}}
          dnsMeta={{}}
          serverDiscovery={{
            supported: false,
            servers: [],
            isLoading: false,
            isFetching: false,
            error: null,
            refresh: vi.fn(),
            onSelectServer: vi.fn(),
          }}
          dnsZones={{
            supported: true,
            zones: [],
            isLoading: false,
            isFetching: false,
            error: null,
            refresh: vi.fn(),
          }}
          onStartEdit={vi.fn()}
          onCancelEdit={vi.fn()}
          onSave={vi.fn()}
          onIpProviderChange={vi.fn()}
          onDnsProviderChange={vi.fn()}
          onIpMetaChange={vi.fn()}
          onDnsMetaChange={vi.fn()}
        />
      </div>,
    );
    render(wrapper);

    const combinedStrip = screen.getByTestId('bound-provider-meta-12');
    expect(combinedStrip).toHaveClass('rounded-md', 'bg-input/60');
    expect(combinedStrip).toHaveTextContent('Server ID:');
    expect(combinedStrip).toHaveTextContent('srv-12');
    expect(combinedStrip).toHaveTextContent('Zone ID:');
    expect(combinedStrip).toHaveTextContent('example.com');
    expect(combinedStrip).toHaveTextContent('(zone-example-001)');
    expect(combinedStrip).toHaveTextContent('Record Name:');
    expect(combinedStrip).toHaveTextContent('node12.example.com');

    const emptyStrip = screen.getByTestId('bound-provider-meta-8');
    expect(emptyStrip).toHaveClass('rounded-md', 'border', 'border-line-hairline', 'bg-input/60');
    expect(emptyStrip).toHaveTextContent('No metadata configured');
  });

  it('uses stable fixed column widths and wrap-safe detail cells for healthy and long-error IP health checks', async () => {
    const healthyChecks = [
      {
        id: 101,
        node_id: 1,
        node_name: 'edge-eu-01',
        family: 'ipv4' as const,
        ip: '198.51.100.11',
        port: 443,
        ok: true,
        rtt_ms: 14,
        detail: 'tls 1.3 ok (sni=edge.example.com)',
        checked_at: '2026-12-01T00:10:00Z',
      },
    ];
    const longErrorChecks = [
      ...healthyChecks,
      {
        id: 102,
        node_id: 1,
        node_name: 'edge-eu-01',
        family: 'ipv6' as const,
        ip: '2001:db8:a:1ffd::1',
        port: 443,
        ok: false,
        rtt_ms: 0,
        detail: 'tcp connect failed: dial tcp6 [2001:db8:a:1ffd::1]:443: connect: no route to host',
        checked_at: '2026-12-01T00:10:05Z',
      },
    ];

    vi.spyOn(ipApi, 'listChecks').mockResolvedValueOnce({ items: healthyChecks });
    const { wrapper: healthyWrapper } = renderWithProviders(
      <NodeIPAndProvidersTab detail={makeNodeDetail({ latest_ip_checks: healthyChecks })} />,
    );
    const { unmount } = render(healthyWrapper);

    const healthyRegion = screen.getByRole('region', { name: 'Latest IP Health Checks' });
    const healthyTable = await within(healthyRegion).findByRole('table');
    expect(healthyTable.className).toContain('table-fixed');
    expect(healthyTable.className).toContain('min-w-[880px]');
    const healthyHeaderClasses = within(healthyTable)
      .getAllByRole('columnheader')
      .map((th) => th.className);
    unmount();

    vi.spyOn(ipApi, 'listChecks').mockResolvedValueOnce({ items: longErrorChecks });
    const { wrapper: errorWrapper } = renderWithProviders(
      <NodeIPAndProvidersTab detail={makeNodeDetail({ latest_ip_checks: longErrorChecks })} />,
    );
    render(errorWrapper);

    const errorRegion = screen.getByRole('region', { name: 'Latest IP Health Checks' });
    const errorTable = await within(errorRegion).findByRole('table');
    expect(errorTable.className).toContain('table-fixed');
    expect(errorTable.className).toContain('min-w-[880px]');

    const errorHeaderClasses = within(errorTable)
      .getAllByRole('columnheader')
      .map((th) => th.className);
    expect(errorHeaderClasses).toEqual(healthyHeaderClasses);

    const desktopDetailText = within(errorTable).getByText(
      'tcp connect failed: dial tcp6 [2001:db8:a:1ffd::1]:443: connect: no route to host',
    );
    expect(desktopDetailText.className).toContain('break-words');
    expect(desktopDetailText.className).toContain('[overflow-wrap:anywhere]');

    const mobileCards = within(errorRegion).getByTestId('datatable-mobile-cards');
    const mobileDetailText = within(mobileCards).getByText(
      'tcp connect failed: dial tcp6 [2001:db8:a:1ffd::1]:443: connect: no route to host',
    );
    expect(mobileDetailText.className).toContain('break-words');
    expect(mobileDetailText.className).toContain('[overflow-wrap:anywhere]');
  });

  it('syncs DNS via confirmation dialog, shows created/updated/unchanged result banner, and handles errors with retry', async () => {
    const user = userEvent.setup({ delay: null });
    const syncSpy = vi
      .spyOn(nodesApi, 'syncDns')
      .mockResolvedValueOnce({
        ok: true,
        node_id: 1,
        provider_id: 8,
        provider_name: 'cf-dns',
        provider_kind: 'cloudflare',
        domain: 'edge-eu-01.example.com',
        zone_id: 'zone-1',
        changes: [
          {
            type: 'A',
            name: 'edge-eu-01.example.com',
            action: 'updated',
            zone_id: 'zone-1',
            record_id: 'rec-a',
            previous_content: '192.0.2.10',
            content: '198.51.100.11',
            ttl: 120,
            proxied: false,
          },
          {
            type: 'AAAA',
            name: 'edge-eu-01.example.com',
            action: 'unchanged',
            zone_id: 'zone-1',
            record_id: 'rec-aaaa',
            content: '2001:db8::11',
            ttl: 120,
            proxied: true,
          },
        ],
      })
      .mockRejectedValueOnce(
        new ApiError({ status: 502, code: 'ip_rotation_failed', error: 'upstream timeout' }),
      );

    const { wrapper } = renderWithProviders(
      <NodeIPAndProvidersTab
        detail={makeNodeDetail({
          node: makeNode({
            dns_provider_id: 8,
            dns_provider_meta: { record_name: 'edge-eu-01.example.com', ttl: '120', proxied: 'false' },
            public_ipv4: '198.51.100.11',
            public_ipv6: '2001:db8::11',
            publish_ipv6: true,
          }),
          dns_provider: BOUND_DNS_PROVIDER,
        })}
      />,
    );
    render(wrapper);

    const syncBtn = await screen.findByTestId('node-sync-dns-btn');
    expect(syncBtn).toBeEnabled();
    await user.click(syncBtn);

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getAllByText('edge-eu-01.example.com').length).toBeGreaterThanOrEqual(2);
    expect(within(dialog).getByText('198.51.100.11')).toBeInTheDocument();
    expect(within(dialog).getByText('2001:db8::11')).toBeInTheDocument();

    await user.click(within(dialog).getByTestId('node-sync-dns-confirm-btn'));
    await waitFor(() => expect(syncSpy).toHaveBeenCalledWith(1));

    const banner = await screen.findByTestId('node-dns-sync-result');
    expect(banner).toHaveTextContent('192.0.2.10 → 198.51.100.11');
    expect(banner).toHaveTextContent('Updated');
    expect(banner).toHaveTextContent('Unchanged');
    expect(banner).toHaveTextContent('Proxied');

    // Second sync fails -> error banner shown with Retry button.
    await user.click(syncBtn);
    await user.click(await screen.findByTestId('node-sync-dns-confirm-btn'));
    await waitFor(() => expect(syncSpy).toHaveBeenCalledTimes(2));
    expect(await screen.findByTestId('node-dns-sync-result')).toHaveTextContent('upstream timeout');
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument();
  });

  it('disables Sync DNS button with explanatory title when publishable IP is missing and supports inline edit sync-on-save', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: PROVIDERS });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: CATALOG });
    vi.spyOn(providersApi, 'listZones').mockResolvedValue({
      items: [{ id: 'zone-1', name: 'example.com' }],
    });
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue(
      makeNode({
        dns_provider_id: 8,
        dns_provider_meta: { zone_id: 'zone-1', record_name: 'edge-eu-01.example.com' },
      }),
    );
    const syncSpy = vi
      .spyOn(nodesApi, 'syncDns')
      .mockRejectedValueOnce(
        new ApiError({ status: 502, code: 'ip_rotation_failed', error: 'dns api down' }),
      );

    const { wrapper } = renderWithProviders(
      <NodeIPAndProvidersTab
        detail={makeNodeDetail({
          node: makeNode({
            dns_provider_id: 8,
            dns_provider_meta: { zone_id: 'zone-1', record_name: 'edge-eu-01.example.com' },
            public_ipv4: '',
            public_ipv6: '2001:db8::11',
            publish_ipv6: false,
          }),
          dns_provider: BOUND_DNS_PROVIDER,
        })}
      />,
    );
    const { unmount } = render(wrapper);
    const disabledBtn = await screen.findByTestId('node-sync-dns-btn');
    expect(disabledBtn).toBeDisabled();
    expect(disabledBtn.getAttribute('title')).toMatch(/Publish IPv6 is disabled/i);
    unmount();

    // Inline edit mode: sync-on-save defaults to false; checking it runs syncDns after patch and warns on failure.
    const { wrapper: editableWrapper } = renderWithProviders(
      <NodeIPAndProvidersTab
        detail={makeNodeDetail({
          node: makeNode({
            dns_provider_id: 8,
            dns_provider_meta: { zone_id: 'zone-1', record_name: 'edge-eu-01.example.com' },
            public_ipv4: '198.51.100.11',
          }),
          dns_provider: BOUND_DNS_PROVIDER,
        })}
      />,
    );
    render(editableWrapper);

    await user.click(await screen.findByTestId('node-providers-edit-btn'));
    const checkbox = await screen.findByTestId('node-detail-providers-sync-dns-on-save');
    expect(checkbox).not.toBeChecked();
    await user.click(checkbox);
    await user.click(screen.getByTestId('node-providers-save-btn'));

    await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(syncSpy).toHaveBeenCalledWith(1));
    expect(await screen.findByText(/Saved, but DNS sync failed/i)).toBeInTheDocument();
  });
});
