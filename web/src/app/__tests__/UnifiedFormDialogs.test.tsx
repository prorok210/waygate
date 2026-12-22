import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { AlertRuleDTO, NodeDTO, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { MuteDrawer, RuleBuilderDrawer } from '@/modules/alerts';
import { GatewayFormDrawer } from '@/modules/gateways';
import { AddNodeDrawer } from '@/modules/node-enrollment';
import { nodesApi } from '@/modules/nodes';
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
  ipv4_drift: false,
  ipv6_drift: false,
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
  id: 2,
  name: 'cf-dns-main',
  kind: 'cloudflare',
  category: 'dns',
  configured_keys: ['api_token'],
  public_config: {},
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
};

const SAMPLE_CATALOG: ProviderDescriptorDTO[] = [
  {
    kind: 'cloudflare',
    display_name: 'Cloudflare DNS',
    description: 'Manage DNS A/AAAA and TXT records via Cloudflare API',
    category: 'dns',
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
        placeholder: 'https://api.cloudflare.com/client/v4',
      },
    ],
    node_fields: [
      {
        key: 'zone_id',
        label: 'Zone ID',
        type: 'text',
        required: false,
        secret: false,
        placeholder: 'zone-example-1',
      },
      {
        key: 'record_name',
        label: 'Record Name',
        type: 'text',
        required: false,
        secret: false,
        placeholder: 'edge-eu-01.example.com',
      },
    ],
    capabilities: {
      can_manage_dns: true,
      can_manage_txt: true,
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
    vi.spyOn(providersApi, 'listZones').mockResolvedValue({ items: [] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders all 8 create/edit forms in centered Dialogs with expected md/lg sizes', async () => {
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
    ];

    for (const entry of cases) {
      const rendered = entry.render();
      const dialog = await screen.findByRole('dialog');
      expectCenteredDialog(dialog, entry.size);
      rendered.unmount();
    }
  });

  it('renders Select portal above a dirty centered Dialog (z-[60] > z-50) without triggering the discard guard', async () => {
    const user = userEvent.setup({ delay: null });
    const onOpenChange = vi.fn();
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [SAMPLE_PROVIDER] });

    renderWithProviders(<AddNodeDrawer open onOpenChange={onOpenChange} />);

    const dialog = await screen.findByRole('dialog');
    expectCenteredDialog(dialog, 'lg');

    // Make the dialog dirty
    await user.type(within(dialog).getByLabelText(/Node Name/i), 'edge-dirty-select');

    // Open Bind provider menu inside the dirty Dialog and verify z-index stacking & clean item selection
    await user.click(within(dialog).getByTestId('node-settings-toggle'));
    await user.click(within(dialog).getByTestId('add-node-bind-provider-btn'));

    const menu = await screen.findByRole('menu');
    expect(menu.className).toContain('z-[60]');

    await user.click(within(menu).getByRole('menuitem', { name: /cf-dns-main/i }));

    // Selecting an item in the portaled menu MUST NOT trigger the dirty-discard alert or close Dialog
    expect(within(dialog).getByTestId('add-node-bound-dns-provider')).toHaveTextContent('cf-dns-main');
    expect(within(dialog).queryByRole('alert')).not.toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalled();

    // Explicitly clicking Cancel on the dirty Dialog DOES trigger the discard guard
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    expect(within(dialog).getByRole('alert')).toHaveTextContent('You have unsaved changes. Discard them?');
    await user.click(within(dialog).getByRole('button', { name: 'Discard Changes' }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it('supports Select inside dirty MuteDrawer centered Dialog without triggering the discard guard', async () => {
    const user = userEvent.setup({ delay: null });
    const onOpenChange = vi.fn();

    renderWithProviders(
      <MuteDrawer open onOpenChange={onOpenChange} rules={[SAMPLE_RULE]} nodes={[SAMPLE_NODE]} />,
    );

    const muteDialog = await screen.findByRole('dialog', { name: 'Create Alert Mute' });
    expectCenteredDialog(muteDialog, 'md');

    await user.type(within(muteDialog).getByLabelText(/Reason/i), 'Maintenance window');
    await selectRadixOption(user, within(muteDialog).getByLabelText(/Target Node/i), '1');
    expect(within(muteDialog).queryByRole('alert')).not.toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalled();
  });

  it('validates GatewayFormDrawer, ProviderConfigDialog, and EditProviderDrawer via TanStack Form + Zod schemas', async () => {
    const user = userEvent.setup({ delay: null });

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

    // 2. ProviderConfigDialog (create) allows optional name and validates required dynamic API Token
    const provRender = renderWithProviders(
      <ProviderConfigDialog mode="create" open descriptor={SAMPLE_CATALOG[0]!} onOpenChange={vi.fn()} />,
    );
    const provDialog = await screen.findByRole('dialog');
    await user.click(within(provDialog).getByRole('button', { name: 'Create Provider' }));
    expect(within(provDialog).queryByText('Provider name is required.')).not.toBeInTheDocument();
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
  });

  it('validates agent_addr in AddNodeDrawer and resets form and probe state cleanly on close', async () => {
    const user = userEvent.setup({ delay: null });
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
