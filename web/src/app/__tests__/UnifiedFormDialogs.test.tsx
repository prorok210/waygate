import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { AlertRuleDTO, NodeDTO, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { MuteDrawer, RuleBuilderDrawer } from '@/modules/alerts';
import { GatewayFormDrawer } from '@/modules/gateways';
import { ChangeNodeIPDrawer } from '@/modules/ip';
import { AddNodeDrawer, nodesApi } from '@/modules/nodes';
import { EditProviderDrawer, ProviderConfigDialog, providersApi } from '@/modules/providers';
import { SubscriptionFormDrawer } from '@/modules/subscriptions';
import { UserFormDrawer } from '@/modules/users';
import { renderWithProviders, selectRadixOption } from '@/test/testUtils';

const SAMPLE_NODE: NodeDTO = {
  id: 1,
  name: 'edge-eu-01',
  agent_addr: '10.250.0.10:9223',
  behind_sni_mux: false,
  exit_sni_mux: false,
  core_type: 'xray',
  config_mode: 'managed',
  direct_port: 8443,
  cover_tls_port: 9443,
  transit_port: 8444,
  transit_transport: 'xhttp',
  public_ipv4: '198.51.100.10',
  public_ipv6: '2001:db8::10',
  publish_ipv6: false,
  public_domain: 'edge-eu-01.example.com',
  wg_ip: '10.250.0.10',
  host_label_base: 'EU Edge',
  reality_mode: 'self_steal',
  reality_public_key: 'example-public-key',
  reality_short_id: '0123456789abcdef',
  reality_sni: 'edge-eu-01.example.com',
  reality_dest: 'example.com:443',
  client_transport: 'xhttp',
  ip_provider_id: null,
  ip_provider_meta: {},
  dns_provider_id: null,
  dns_provider_meta: {},
  enabled: true,
  last_seen_at: '2026-12-01T00:00:00Z',
  last_error: '',
  last_config_hash: 'abc123',
  last_xray_version: '25.1.1',
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
};

const SAMPLE_PROVIDER: ProviderDTO = {
  id: 1,
  name: 'hetzner-main',
  kind: 'hetzner',
  category: 'vm',
  configured_keys: ['api_token'],
  public_config: {},
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
};

const SAMPLE_CATALOG: ProviderDescriptorDTO[] = [
  {
    kind: 'hetzner',
    display_name: 'Hetzner Cloud',
    description: 'Hetzner VM & IP provider',
    category: 'vm',
    source: 'builtin',
    fields: [
      {
        key: 'api_token',
        label: 'API Token',
        type: 'password',
        required: true,
        secret: true,
      },
      {
        key: 'base_url',
        label: 'API Base URL',
        type: 'text',
        required: false,
        secret: false,
        advanced: true,
        placeholder: 'https://api.hetzner.cloud/v1',
      },
    ],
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
    capabilities: {
      can_allocate_ip: true,
      can_rotate_ip: true,
      can_reboot_server: true,
      can_discover_servers: true,
      can_manage_dns: false,
      requires_manual_ip: false,
    },
  },
];

const SAMPLE_RULE: AlertRuleDTO = {
  id: 1,
  name: 'High CPU',
  metric: 'cpu_pct',
  operator: '>',
  threshold: 85,
  duration_sec: 60,
  severity: 'warning',
  enabled: true,
  is_builtin: false,
  builtin_key: null,
  muted_until: null,
};

function expectCenteredDialog(dialog: HTMLElement, size: 'md' | 'lg') {
  expect(dialog).toHaveAttribute('aria-modal', 'true');
  expect(dialog.className).toContain('top-1/2');
  expect(dialog.className).toContain('left-1/2');
  expect(dialog.className).toContain('-translate-x-1/2');
  expect(dialog.className).toContain('-translate-y-1/2');
  expect(dialog.className).toContain('z-50');
  expect(dialog.className).toContain(size === 'lg' ? 'max-w-[740px]' : 'max-w-[560px]');
  expect(dialog.className).not.toContain('inset-y-0');
  expect(dialog.className).not.toContain('right-0');
}

describe('Unified centered resource form dialogs', () => {
  beforeEach(() => {
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: [] });
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [SAMPLE_PROVIDER] });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: SAMPLE_CATALOG });
    vi.spyOn(providersApi, 'servers').mockResolvedValue({ items: [] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders all 10 create/edit forms in centered Dialogs with expected md/lg sizes', async () => {
    const cases: Array<{
      name: string;
      size: 'md' | 'lg';
      render: () => ReturnType<typeof renderWithProviders>;
    }> = [
      {
        name: 'AddNodeDrawer',
        size: 'lg',
        render: () => renderWithProviders(<AddNodeDrawer open onOpenChange={vi.fn()} />),
      },
      {
        name: 'GatewayFormDrawer',
        size: 'md',
        render: () =>
          renderWithProviders(<GatewayFormDrawer open onOpenChange={vi.fn()} editingGateway={null} />),
      },
      {
        name: 'ProviderConfigDialog (create)',
        size: 'md',
        render: () =>
          renderWithProviders(
            <ProviderConfigDialog
              mode="create"
              open
              descriptor={SAMPLE_CATALOG[0]!}
              onOpenChange={vi.fn()}
            />,
          ),
      },
      {
        name: 'EditProviderDrawer',
        size: 'md',
        render: () =>
          renderWithProviders(
            <EditProviderDrawer
              provider={SAMPLE_PROVIDER}
              descriptor={SAMPLE_CATALOG[0]}
              boundNodes={[SAMPLE_NODE]}
              onClose={vi.fn()}
            />,
          ),
      },
      {
        name: 'UserFormDrawer',
        size: 'md',
        render: () => renderWithProviders(<UserFormDrawer open onOpenChange={vi.fn()} mode="create" />),
      },
      {
        name: 'SubscriptionFormDrawer',
        size: 'md',
        render: () =>
          renderWithProviders(
            <SubscriptionFormDrawer open onOpenChange={vi.fn()} mode="create" defaultUserId={1} />,
          ),
      },
      {
        name: 'RuleBuilderDrawer',
        size: 'md',
        render: () => renderWithProviders(<RuleBuilderDrawer open onOpenChange={vi.fn()} />),
      },
      {
        name: 'MuteDrawer',
        size: 'md',
        render: () =>
          renderWithProviders(
            <MuteDrawer open onOpenChange={vi.fn()} rules={[SAMPLE_RULE]} nodes={[SAMPLE_NODE]} />,
          ),
      },
      {
        name: 'ChangeNodeIPDrawer',
        size: 'lg',
        render: () =>
          renderWithProviders(
            <ChangeNodeIPDrawer
              open
              onOpenChange={vi.fn()}
              node={SAMPLE_NODE}
              ipProvider={null}
              dnsProvider={null}
              onQuickRotate={vi.fn()}
            />,
          ),
      },
    ];

    for (const entry of cases) {
      const rendered = entry.render();
      const dialog = await screen.findByRole('dialog');
      expectCenteredDialog(dialog, entry.size);
      rendered.unmount();
    }
  });

  it('renders Select portal above a dirty centered Dialog (z-[60] > z-50) without triggering the discard guard', async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [SAMPLE_PROVIDER] });

    renderWithProviders(<AddNodeDrawer open onOpenChange={onOpenChange} />);

    const dialog = await screen.findByRole('dialog');
    expectCenteredDialog(dialog, 'lg');

    // Make the dialog dirty
    await user.type(within(dialog).getByLabelText(/Node Name/i), 'edge-dirty-select');

    // Open a Select inside the dirty Dialog and verify z-index stacking & clean option selection
    const providerTrigger = within(dialog).getByLabelText(/VM \/ IP Provider/i);
    await user.click(providerTrigger);

    const listbox = await screen.findByRole('listbox');
    const selectContent = listbox.closest('[role="listbox"]');
    expect(selectContent).not.toBeNull();
    expect(selectContent!.className).toContain('z-[60]');

    await user.click(within(listbox).getByRole('option', { name: /hetzner-main/i }));

    // Selecting an option in the portaled Select MUST NOT trigger the dirty-discard alert or close Dialog
    expect(providerTrigger).toHaveAttribute('data-value', String(SAMPLE_PROVIDER.id));
    expect(within(dialog).queryByRole('alert')).not.toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalled();

    // Explicitly clicking Cancel on the dirty Dialog DOES trigger the discard guard
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    expect(within(dialog).getByRole('alert')).toHaveTextContent('You have unsaved changes. Discard them?');
    await user.click(within(dialog).getByRole('button', { name: 'Discard Changes' }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it('supports Select inside dirty MuteDrawer centered Dialog and preserves nested ConfirmDialog in ChangeNodeIPDrawer', async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();

    const { unmount } = renderWithProviders(
      <MuteDrawer open onOpenChange={onOpenChange} rules={[SAMPLE_RULE]} nodes={[SAMPLE_NODE]} />,
    );

    const muteDialog = await screen.findByRole('dialog', { name: 'Create Alert Mute' });
    expectCenteredDialog(muteDialog, 'md');

    await user.type(within(muteDialog).getByLabelText(/Reason/i), 'Maintenance window');
    await selectRadixOption(user, within(muteDialog).getByLabelText(/Target Node/i), '1');
    expect(within(muteDialog).queryByRole('alert')).not.toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalled();
    unmount();

    renderWithProviders(
      <ChangeNodeIPDrawer
        open
        onOpenChange={vi.fn()}
        node={SAMPLE_NODE}
        ipProvider={{
          id: 5,
          name: 'hetzner-main',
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
          },
        }}
        dnsProvider={null}
        onQuickRotate={vi.fn()}
      />,
    );

    const rotateDialog = await screen.findByRole('dialog', { name: /Change IP · edge-eu-01/ });
    expectCenteredDialog(rotateDialog, 'lg');

    await user.click(within(rotateDialog).getByRole('button', { name: 'Rotate IP Now' }));
    const confirmDialog = await screen.findByRole('alertdialog');
    expect(confirmDialog).toBeInTheDocument();
    expect(confirmDialog.className).toContain('z-[70]');

    // Closing the nested ConfirmDialog via Cancel leaves the parent centered Dialog open
    await user.click(within(confirmDialog).getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    expect(screen.getByRole('dialog', { name: /Change IP · edge-eu-01/ })).toBeInTheDocument();
  });

  it('validates GatewayFormDrawer, ProviderConfigDialog, EditProviderDrawer, and ChangeNodeIPDrawer via TanStack Form + Zod schemas', async () => {
    const user = userEvent.setup();

    // 1. GatewayFormDrawer create requires rawConfig, then clears error on input
    const gwRender = renderWithProviders(
      <GatewayFormDrawer open onOpenChange={vi.fn()} editingGateway={null} />,
    );
    const gwDialog = await screen.findByRole('dialog');
    await user.click(within(gwDialog).getByRole('button', { name: 'Create Gateway' }));
    expect(
      await within(gwDialog).findByText('Proxy URI or WireGuard INI configuration is required.'),
    ).toBeInTheDocument();
    await user.type(
      within(gwDialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i),
      'vless://11111111-2222-4333-8444-555555555555@198.51.100.10:443',
    );
    expect(
      within(gwDialog).queryByText('Proxy URI or WireGuard INI configuration is required.'),
    ).not.toBeInTheDocument();
    gwRender.unmount();

    // 2. ProviderConfigDialog (create) validates required name and required dynamic API Token
    const provRender = renderWithProviders(
      <ProviderConfigDialog mode="create" open descriptor={SAMPLE_CATALOG[0]!} onOpenChange={vi.fn()} />,
    );
    const provDialog = await screen.findByRole('dialog');
    await user.click(within(provDialog).getByRole('button', { name: 'Create Provider' }));
    expect(await within(provDialog).findByText('Provider name is required.')).toBeInTheDocument();
    await user.type(within(provDialog).getByLabelText(/Provider Instance Name/i), 'hetzner-check');
    expect(within(provDialog).queryByText('Provider name is required.')).not.toBeInTheDocument();
    await user.click(within(provDialog).getByRole('button', { name: 'Create Provider' }));
    expect(await within(provDialog).findByText('API Token is required.')).toBeInTheDocument();
    provRender.unmount();

    // 3. EditProviderDrawer validates required name while keeping empty secret optional
    const editRender = renderWithProviders(
      <EditProviderDrawer
        provider={SAMPLE_PROVIDER}
        descriptor={SAMPLE_CATALOG[0]}
        boundNodes={[SAMPLE_NODE]}
        onClose={vi.fn()}
      />,
    );
    const editDialog = await screen.findByRole('dialog');
    const nameInput = within(editDialog).getByLabelText(/Provider Instance Name/i);
    await user.clear(nameInput);
    await user.click(within(editDialog).getByRole('button', { name: 'Save Changes' }));
    expect(await within(editDialog).findByText('Provider name is required.')).toBeInTheDocument();
    editRender.unmount();

    // 4. ChangeNodeIPDrawer in manual mode requires at least one target IP
    renderWithProviders(
      <ChangeNodeIPDrawer
        open
        onOpenChange={vi.fn()}
        node={SAMPLE_NODE}
        ipProvider={null}
        dnsProvider={null}
        onQuickRotate={vi.fn()}
      />,
    );
    const changeIpDialog = await screen.findByRole('dialog', { name: /Change IP · edge-eu-01/ });
    await user.click(within(changeIpDialog).getByRole('button', { name: 'Create Rotation Plan' }));
    expect(
      await within(changeIpDialog).findByText('Specify at least one new IPv4 or IPv6 address.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
  });

  it('validates agent_addr in AddNodeDrawer and resets form and probe state cleanly on close', async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();

    const { rerender } = renderWithProviders(<AddNodeDrawer open onOpenChange={onOpenChange} />);
    const dialog = await screen.findByRole('dialog');

    await user.type(within(dialog).getByLabelText(/Node Name/i), 'edge-ext-01');
    await user.type(within(dialog).getByLabelText(/mTLS Agent Address/i), '0.0.0.0:9223');
    await user.click(within(dialog).getByRole('button', { name: 'Create Node' }));

    expect((await within(dialog).findAllByText(/cannot be wildcard/i)).length).toBeGreaterThanOrEqual(1);

    // Discard dirty changes and reopen -> stale values and validation errors must be cleared
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await user.click(within(dialog).getByRole('button', { name: 'Discard Changes' }));
    expect(onOpenChange).toHaveBeenCalledWith(false);

    rerender(<AddNodeDrawer open={false} onOpenChange={onOpenChange} />);
    rerender(<AddNodeDrawer open onOpenChange={onOpenChange} />);
    const reopened = await screen.findByRole('dialog');
    expect(within(reopened).getByLabelText(/Node Name/i)).toHaveValue('');
    expect(within(reopened).queryByRole('alert')).not.toBeInTheDocument();
  });
});
