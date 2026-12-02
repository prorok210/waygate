import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { AlertRuleDTO, NodeDTO, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { MuteDrawer, RuleBuilderDrawer } from '@/modules/alerts';
import { GatewayFormDrawer } from '@/modules/gateways';
import { OneClickRotateDrawer, PlanRotationDrawer } from '@/modules/ip';
import { AddNodeDrawer, nodesApi } from '@/modules/nodes';
import { AddProviderDrawer, RotateProviderCredentialsDrawer, providersApi } from '@/modules/providers';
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
        key: 'ip_mode',
        label: 'IP Mode',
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
        name: 'AddProviderDrawer',
        size: 'md',
        render: () => renderWithProviders(<AddProviderDrawer open onOpenChange={vi.fn()} />),
      },
      {
        name: 'RotateProviderCredentialsDrawer',
        size: 'md',
        render: () =>
          renderWithProviders(
            <RotateProviderCredentialsDrawer
              provider={SAMPLE_PROVIDER}
              nodes={[SAMPLE_NODE]}
              onRebindNode={vi.fn().mockResolvedValue(SAMPLE_NODE)}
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
        name: 'OneClickRotateDrawer',
        size: 'md',
        render: () =>
          renderWithProviders(
            <OneClickRotateDrawer open onOpenChange={vi.fn()} nodes={[SAMPLE_NODE]} onRotateIp={vi.fn()} />,
          ),
      },
      {
        name: 'PlanRotationDrawer',
        size: 'lg',
        render: () =>
          renderWithProviders(
            <PlanRotationDrawer
              open
              onOpenChange={vi.fn()}
              nodes={[SAMPLE_NODE]}
              providers={[SAMPLE_PROVIDER]}
              providerCatalog={SAMPLE_CATALOG}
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

    renderWithProviders(<AddNodeDrawer open onOpenChange={onOpenChange} />);

    const dialog = await screen.findByRole('dialog');
    expectCenteredDialog(dialog, 'lg');

    // Make the dialog dirty
    await user.type(within(dialog).getByLabelText(/Node Name/i), 'edge-dirty-select');

    // Open a Select inside the dirty Dialog and verify z-index stacking & clean option selection
    const transportTrigger = within(dialog).getByLabelText(/Client Transport/i);
    await user.click(transportTrigger);

    const listbox = await screen.findByRole('listbox');
    const selectContent = listbox.closest('[role="listbox"]');
    expect(selectContent).not.toBeNull();
    expect(selectContent!.className).toContain('z-[60]');

    await user.click(within(listbox).getByRole('option', { name: /ws/i }));

    // Selecting an option in the portaled Select MUST NOT trigger the dirty-discard alert or close Dialog
    expect(transportTrigger).toHaveAttribute('data-value', 'ws');
    expect(within(dialog).queryByRole('alert')).not.toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalled();

    // Explicitly clicking Cancel on the dirty Dialog DOES trigger the discard guard
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    expect(within(dialog).getByRole('alert')).toHaveTextContent('You have unsaved changes. Discard them?');
    await user.click(within(dialog).getByRole('button', { name: 'Discard Changes' }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it('supports Select inside dirty MuteDrawer centered Dialog and preserves nested ConfirmDialog in OneClickRotateDrawer', async () => {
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
      <OneClickRotateDrawer
        open
        onOpenChange={vi.fn()}
        nodes={[SAMPLE_NODE]}
        initialNodeId={1}
        onRotateIp={vi.fn()}
      />,
    );

    const rotateDialog = await screen.findByRole('dialog', { name: 'One-Click Node IP Rotate' });
    expectCenteredDialog(rotateDialog, 'md');

    await user.click(within(rotateDialog).getByRole('button', { name: 'Rotate Node IP' }));
    const confirmDialog = await screen.findByRole('alertdialog');
    expect(confirmDialog).toBeInTheDocument();
    expect(confirmDialog.className).toContain('z-[70]');

    // Closing the nested ConfirmDialog via Cancel leaves the parent centered Dialog open
    await user.click(within(confirmDialog).getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    expect(screen.getByRole('dialog', { name: 'One-Click Node IP Rotate' })).toBeInTheDocument();
  });
});
