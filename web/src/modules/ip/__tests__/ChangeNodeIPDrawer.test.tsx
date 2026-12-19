import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '@/api/client';
import type { IPRotationDTO, NodeBoundProviderDTO, NodeDTO, ProviderDTO } from '@/api/types';
import { renderWithProviders, selectRadixOption } from '@/test/testUtils';
import { ChangeNodeIPDrawer, RotationStepper, ipApi } from '../index';

const NODE: NodeDTO = {
  id: 3,
  name: 'exit-us-03',
  agent_addr: '10.250.0.13:9223',
  behind_sni_mux: false,
  exit_sni_mux: false,
  core_type: 'xray',
  config_mode: 'managed',
  direct_port: 8443,
  cover_tls_port: 9443,
  transit_port: 8444,
  transit_transport: 'xhttp',
  public_ipv4: '203.0.113.77',
  public_ipv6: '2001:db8::77',
  publish_ipv6: true,
  public_domain: 'exit-us-03.example.com',
  wg_ip: '10.250.0.13',
  host_label_base: 'US',
  reality_mode: 'self_steal',
  reality_public_key: 'pk',
  reality_short_id: '01234567',
  reality_sni: 'exit-us-03.example.com',
  reality_dest: 'example.com:443',
  client_transport: 'xhttp',
  ip_provider_id: 5,
  ip_provider_meta: { server_id: '501', ip_type: 'primary' },
  dns_provider_id: 8,
  dns_provider_meta: { record_name: 'edge.exit-us-03.example.com' },
  enabled: true,
  last_seen_at: '2026-12-01T00:00:00Z',
  last_error: '',
  last_config_hash: 'abc123',
  last_xray_version: '25.5.1',
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
};

const QUICK_PROVIDER: NodeBoundProviderDTO = {
  id: 5,
  name: 'hetzner-eu',
  kind: 'hetzner',
  category: 'vm',
  configured_keys: ['api_token'],
  meta: {},
  capabilities: {
    can_allocate_ip: true,
    can_rotate_ip: true,
    can_reboot_server: true,
    can_discover_servers: true,
    can_manage_dns: false,
    requires_manual_ip: false,
    rotation_flow: ['Power off server', 'Assign new Primary IP', 'Power on server'],
  },
};

const ALLOC_PROVIDER: NodeBoundProviderDTO = {
  ...QUICK_PROVIDER,
  id: 6,
  name: 'example-vm-alloc',
  kind: 'example-vm',
  capabilities: {
    can_allocate_ip: true,
    can_rotate_ip: false,
    can_reboot_server: true,
    can_discover_servers: true,
    can_manage_dns: false,
    requires_manual_ip: false,
  },
};

const DNS_PROVIDER: NodeBoundProviderDTO = {
  id: 8,
  name: 'cf-dns',
  kind: 'cloudflare',
  category: 'dns',
  configured_keys: ['api_token'],
  meta: {},
  capabilities: {
    can_allocate_ip: false,
    can_rotate_ip: false,
    can_reboot_server: false,
    can_discover_servers: false,
    can_manage_dns: true,
    requires_manual_ip: false,
  },
};

const DNS_PROVIDERS: ProviderDTO[] = [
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

describe('ChangeNodeIPDrawer & RotationStepper', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('supports automatic quick rotate with rotation_flow and ConfirmDialog, plus switching to manual staged mode without provider_id', async () => {
    const user = userEvent.setup({ delay: null });
    const onQuickRotate = vi.fn().mockResolvedValue({
      ok: true,
      node_id: 3,
      family: 'ipv6',
      old_ip: '2001:db8::77',
      new_ip: '2001:db8::99',
      dns_updated: true,
      dns_domain: 'edge.exit-us-03.example.com',
      reconciled: true,
      steps_completed: ['allocate', 'assign', 'dns', 'reconcile'],
      node: NODE,
    });
    const planSpy = vi.spyOn(ipApi, 'planRotation').mockResolvedValue({
      id: 40,
      node_id: 3,
      node_name: 'exit-us-03',
      provider_id: null,
      state: 'planned',
      old_ipv4: '203.0.113.77',
      new_ipv4: '203.0.113.109',
      old_ipv6: '',
      new_ipv6: '',
      error: '',
      plan: null,
      rollback: null,
      created_at: '2026-12-02T00:00:00Z',
      updated_at: '2026-12-02T00:00:00Z',
    });

    const onOpenChange = vi.fn();
    const { rerender } = renderWithProviders(
      <ChangeNodeIPDrawer
        open
        onOpenChange={onOpenChange}
        node={NODE}
        ipProvider={QUICK_PROVIDER}
        dnsProvider={DNS_PROVIDER}
        dnsProviders={DNS_PROVIDERS}
        onQuickRotate={onQuickRotate}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('Power off server')).toBeInTheDocument();

    // Switch to manual mode and test validation + plan payload omits provider_id
    await user.click(within(dialog).getByRole('radio', { name: 'Specify IP Manually' }));
    expect(within(dialog).getByLabelText(/DNS Domain/i)).toHaveValue('edge.exit-us-03.example.com');

    await user.click(within(dialog).getByRole('button', { name: 'Create Rotation Plan' }));
    expect(
      await within(dialog).findByText('Specify at least one new IPv4 or IPv6 address.'),
    ).toBeInTheDocument();

    await user.type(within(dialog).getByLabelText(/New IPv4/i), 'invalid-ip');
    await user.click(within(dialog).getByRole('button', { name: 'Create Rotation Plan' }));
    expect(await within(dialog).findByText('Enter a valid IPv4 address.')).toBeInTheDocument();

    await user.clear(within(dialog).getByLabelText(/New IPv4/i));
    await user.type(within(dialog).getByLabelText(/New IPv4/i), '203.0.113.109');
    await user.click(within(dialog).getByRole('button', { name: 'Create Rotation Plan' }));

    await waitFor(() =>
      expect(planSpy).toHaveBeenCalledWith({
        node_id: 3,
        dns_provider_id: 8,
        domain: 'edge.exit-us-03.example.com',
        new_ipv4: '203.0.113.109',
      }),
    );

    // Reopen and execute quick rotate on IPv6
    rerender(
      <ChangeNodeIPDrawer
        open={false}
        onOpenChange={onOpenChange}
        node={NODE}
        ipProvider={QUICK_PROVIDER}
        dnsProvider={DNS_PROVIDER}
        dnsProviders={DNS_PROVIDERS}
        onQuickRotate={onQuickRotate}
      />,
    );
    rerender(
      <ChangeNodeIPDrawer
        open
        onOpenChange={onOpenChange}
        node={NODE}
        ipProvider={QUICK_PROVIDER}
        dnsProvider={DNS_PROVIDER}
        dnsProviders={DNS_PROVIDERS}
        onQuickRotate={onQuickRotate}
      />,
    );

    const dialog2 = await screen.findByRole('dialog');
    await selectRadixOption(user, within(dialog2).getByLabelText(/IP Family/i), 'ipv6');
    await user.click(within(dialog2).getByRole('button', { name: 'Rotate IP Now' }));
    const confirmDialog = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog).getByRole('button', { name: 'Execute Rotate' }));

    await waitFor(() => expect(onQuickRotate).toHaveBeenCalledWith('ipv6'));
    expect(await within(dialog2).findByText('2001:db8::99')).toBeInTheDocument();
  });

  it('supports staged provider allocation when can_rotate_ip is false and can_allocate_ip is true', async () => {
    const user = userEvent.setup({ delay: null });
    const planSpy = vi.spyOn(ipApi, 'planRotation').mockResolvedValue({
      id: 41,
      node_id: 3,
      node_name: 'exit-us-03',
      provider_id: 6,
      state: 'planned',
      old_ipv4: '203.0.113.77',
      new_ipv4: '',
      old_ipv6: '',
      new_ipv6: '',
      error: '',
      plan: null,
      rollback: null,
      created_at: '2026-12-02T00:00:00Z',
      updated_at: '2026-12-02T00:00:00Z',
    });

    renderWithProviders(
      <ChangeNodeIPDrawer
        open
        onOpenChange={vi.fn()}
        node={NODE}
        ipProvider={ALLOC_PROVIDER}
        dnsProvider={DNS_PROVIDER}
        dnsProviders={DNS_PROVIDERS}
        onQuickRotate={vi.fn()}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByLabelText(/Allocate new IPv4 via provider/i)).toBeChecked();
    await user.click(within(dialog).getByRole('button', { name: 'Create Rotation Plan' }));

    await waitFor(() =>
      expect(planSpy).toHaveBeenCalledWith({
        node_id: 3,
        provider_id: 6,
        dns_provider_id: 8,
        domain: 'edge.exit-us-03.example.com',
        allocate_ipv4: true,
      }),
    );
  });

  it('walks RotationStepper Gate -> Cutover -> Verify and clears stale actionError when rotation prop changes', async () => {
    const user = userEvent.setup({ delay: null });
    const rot14: IPRotationDTO = {
      id: 14,
      node_id: 3,
      node_name: 'exit-us-03',
      provider_id: null,
      state: 'planned',
      old_ipv4: '203.0.113.77',
      new_ipv4: '203.0.113.105',
      old_ipv6: '',
      new_ipv6: '',
      error: '',
      plan: { step: 'plan' },
      rollback: null,
      created_at: '2026-12-02T00:00:00Z',
      updated_at: '2026-12-02T00:00:00Z',
    };
    const rot15: IPRotationDTO = { ...rot14, id: 15, state: 'verifying' };

    vi.spyOn(ipApi, 'gateRotation').mockRejectedValueOnce(
      new ApiError({ status: 400, code: 'gate_failed', error: 'DNS mismatch detected' }),
    );
    const verifySpy = vi.spyOn(ipApi, 'verifyRotation').mockResolvedValue({
      ...rot15,
      state: 'completed',
    });

    const { rerender } = renderWithProviders(<RotationStepper rotation={rot14} showNodeLink={false} />);

    expect(screen.queryByRole('link', { name: /Inspect exit-us-03 IP settings/i })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Run Pre-Cutover Gate' }));
    const section14 = screen.getByRole('region', { name: 'IP Rotation #14 stepper' });
    expect(await within(section14).findByText('DNS mismatch detected')).toBeInTheDocument();

    rerender(<RotationStepper rotation={rot15} showNodeLink={false} />);
    const section15 = screen.getByRole('region', { name: 'IP Rotation #15 stepper' });
    await waitFor(() =>
      expect(within(section15).queryByText('DNS mismatch detected')).not.toBeInTheDocument(),
    );

    await user.click(screen.getByRole('button', { name: 'Verify New IP & Complete' }));
    await waitFor(() => expect(verifySpy).toHaveBeenCalledWith(15));
  });
});
