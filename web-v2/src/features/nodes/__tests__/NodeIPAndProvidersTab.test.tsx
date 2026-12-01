import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '../../../api/client';
import { ipApi, nodesApi, providersApi } from '../../../api/queries';
import type { NodeDetailDTO, ProviderDTO } from '../../../api/types';
import { NodeIPAndProvidersTab } from '../NodeIPAndProvidersTab';
import { makeNode, makeNodeDetail, renderWithProviders } from './testHelpers';

const PROVIDERS: ProviderDTO[] = [
  {
    id: 5,
    name: 'hetzner-eu',
    kind: 'hetzner',
    category: 'vm',
    configured_keys: ['api_token'],
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
  {
    id: 8,
    name: 'cf-dns',
    kind: 'cloudflare',
    category: 'dns',
    configured_keys: ['api_token'],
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
  });

  it('disables Quick Rotate IP and Reboot VM when no capable provider is bound and triggers Run IP Check', async () => {
    const user = userEvent.setup();
    const runChecksSpy = vi
      .spyOn(ipApi, 'runChecks')
      .mockRejectedValueOnce(new Error('probe timeout'))
      .mockResolvedValueOnce({ items: [] });

    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={makeNodeDetail()} />);
    render(wrapper);

    expect(screen.getByText(/No VM \/ IP provider bound to this node/i)).toBeInTheDocument();
    expect(screen.getByText(/No IP health checks recorded yet/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Quick Rotate IP' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Reboot VM' })).toBeDisabled();

    await user.click(screen.getByRole('button', { name: 'Run IP Check' }));
    expect(await screen.findByText('IP check failed')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Run IP Check' }));
    await waitFor(() => expect(runChecksSpy).toHaveBeenCalledTimes(2));
    expect(await screen.findByText('IP health check completed')).toBeInTheDocument();
  });

  it('supports Quick Rotate IP, Reboot VM, IP checks table, and tri-state null provider bindings', async () => {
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
    const rebootSpy = vi.spyOn(nodesApi, 'reboot').mockResolvedValue({
      ok: true,
      node_id: 1,
      rebooted: true,
      server_id: 'srv-01',
      status: 'rebooting',
    });
    const patchSpy = vi
      .spyOn(nodesApi, 'patch')
      .mockRejectedValueOnce(new ApiError({ status: 400, code: 'bad_request', error: 'invalid meta' }))
      .mockResolvedValueOnce(makeNode({ ip_provider_id: null, dns_provider_id: null }));

    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={detailWithProvider} />);
    render(wrapper);

    const checksTable = screen.getByRole('table');
    expect(within(checksTable).getByText('198.51.100.11:443')).toBeInTheDocument();
    expect(within(checksTable).getByText('connection timed out')).toBeInTheDocument();

    // Quick Rotate IP with IPv6 selection
    await user.click(screen.getByRole('button', { name: 'Quick Rotate IP' }));
    const rotateDialog = await screen.findByRole('alertdialog');
    await user.selectOptions(within(rotateDialog).getByLabelText('IP Family'), 'ipv6');
    await user.click(within(rotateDialog).getByRole('button', { name: 'Rotate IP Now' }));
    await waitFor(() => expect(rotateSpy).toHaveBeenCalledWith(1, { family: 'ipv6' }));
    expect(await screen.findByText(/IP rotated \(IPV6\)/i)).toBeInTheDocument();

    // Reboot VM
    await user.click(screen.getByRole('button', { name: 'Reboot VM' }));
    const rebootDialog = await screen.findByRole('alertdialog');
    await user.click(within(rebootDialog).getByRole('button', { name: 'Reboot VM' }));
    await waitFor(() => expect(rebootSpy).toHaveBeenCalledTimes(1));
    expect(await screen.findByText(/VM reboot triggered/i)).toBeInTheDocument();

    // Unbind both providers (tri-state null), hit 400 error then succeed
    await user.selectOptions(screen.getByLabelText('VM / IP Provider'), '');
    await user.selectOptions(screen.getByLabelText('DNS Provider'), '');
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
});
