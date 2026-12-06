import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '@/api/client';
import type { IPRotationDTO, NodeDetailDTO, ProviderDescriptorDTO, ProviderDTO } from '@/api/types';
import { ipApi } from '@/modules/ip';
import { NodeIPAndProvidersTab, nodesApi } from '@/modules/nodes';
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
    requires_manual_ip: false,
  },
  meta: {},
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
  });

  it('allows manual staged Change IP without VM provider, omits duplicated Reboot VM, and triggers Run IP Check', async () => {
    const user = userEvent.setup();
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

    expect(screen.getByText(/No VM \/ IP provider bound to this node/i)).toBeInTheDocument();
    expect(screen.getByText(/No IP health checks recorded yet/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Change IP' })).toBeEnabled();
    expect(screen.queryByRole('button', { name: 'Reboot VM' })).not.toBeInTheDocument();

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

  it('supports automatic provider rotate in ChangeNodeIPDrawer, IP checks table, and tri-state null bindings without duplicate Reboot VM', async () => {
    const user = userEvent.setup();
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

    expect(screen.queryByRole('button', { name: 'Reboot VM' })).not.toBeInTheDocument();

    const checksSection = screen.getByRole('region', { name: 'Latest IP Health Checks' });
    const checksTable = await within(checksSection).findByRole('table');
    expect(within(checksTable).getByText('198.51.100.11:443')).toBeInTheDocument();
    expect(within(checksTable).getByText('connection timed out')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Change IP' }));
    const drawer = await screen.findByRole('dialog', { name: /Change IP · edge-eu-01/ });
    await selectRadixOption(user, within(drawer).getByLabelText(/IP Family/i), 'ipv6');
    await user.click(within(drawer).getByRole('button', { name: 'Rotate IP Now' }));
    const confirmDialog = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog).getByRole('button', { name: 'Execute Rotate' }));
    await waitFor(() => expect(rotateSpy).toHaveBeenCalledWith(1, { family: 'ipv6' }));
    expect(await screen.findByText('IP rotation complete')).toBeInTheDocument();
    await user.click(within(drawer).getByRole('button', { name: 'Done' }));

    await selectRadixOption(user, screen.getByLabelText('VM / IP Provider'), '');
    await selectRadixOption(user, screen.getByLabelText('DNS Provider'), '');
    await user.click(screen.getByRole('button', { name: 'Save Bindings' }));
    expect(await screen.findByText('bad_request: invalid meta')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Save Bindings' }));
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
    const user = userEvent.setup();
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

    // Select historical completed rotation #12 to inspect its diff snapshot
    const historySection = screen.getByRole('region', { name: 'Node IP rotations history' });
    const historyTable = await within(historySection).findByRole('table');
    const row12 = within(historyTable).getByText('#12').closest('tr')!;
    await user.click(within(row12).getByRole('button', { name: 'Inspect' }));
    expect(await screen.findByText('Rotation #12 · edge-eu-01')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Hide Rotation Detail' }));

    await user.click(screen.getByRole('button', { name: 'Verify New IP & Complete' }));
    await waitFor(() => expect(verifySpy).toHaveBeenCalledWith(14));
  });

  it('renders typed node_fields with collapsible Advanced section and saves updated metadata', async () => {
    const user = userEvent.setup();
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue(
      makeNode({
        ip_provider_id: 5,
        ip_provider_meta: { server_id: '555', ip_type: 'floating', datacenter: 'fsn1-dc14' },
      }),
    );

    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={makeNodeDetail()} />);
    render(wrapper);

    await selectRadixOption(user, screen.getByLabelText('VM / IP Provider'), '5');

    expect(await screen.findByLabelText(/Server ID/i)).toBeInTheDocument();
    expect(screen.getByLabelText(/IP Type/i)).toBeInTheDocument();
    expect(screen.queryByLabelText(/Datacenter/i)).not.toBeInTheDocument();

    await user.type(screen.getByLabelText(/Server ID/i), '555');
    await selectRadixOption(user, screen.getByLabelText(/IP Type/i), 'floating');
    await user.click(screen.getByRole('button', { name: /Advanced options \(1\)/i }));
    await user.type(screen.getByLabelText(/Datacenter/i), 'fsn1-dc14');

    await user.click(screen.getByRole('button', { name: 'Save Bindings' }));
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
});
