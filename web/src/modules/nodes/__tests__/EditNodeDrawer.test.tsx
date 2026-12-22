import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import { ApiError } from '@/api/client';
import type { ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { EditNodeDrawer, nodesApi } from '@/modules/nodes';
import { providersApi } from '@/modules/providers';
import { createUser } from '@/test/testUtils';
import { makeNode, renderWithProviders } from '@/test/nodeTestHelpers';

const DNS_CATALOG: ProviderDescriptorDTO[] = [
  {
    kind: 'cloudflare',
    display_name: 'Cloudflare DNS',
    category: 'dns',
    source: 'builtin',
    description: 'Cloudflare DNS',
    capabilities: {
      can_manage_dns: true,
      can_manage_txt: true,
    },
    fields: [],
    node_fields: [
      { key: 'zone_id', label: 'Zone ID', type: 'text', required: true, secret: false },
      { key: 'record_name', label: 'Record Name', type: 'text', required: false, secret: false },
    ],
  },
];

const PROVIDERS: ProviderDTO[] = [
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

describe('EditNodeDrawer', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: [] });
    vi.spyOn(providersApi, 'listZones').mockResolvedValue({ items: [] });
  });

  it('renders Identity, Providers, and Network sections without duplicated Core/Xray fields', () => {
    const { wrapper } = renderWithProviders(
      <EditNodeDrawer open onOpenChange={() => {}} node={makeNode()} />,
    );
    render(wrapper);

    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: 'Edit edge-eu-01' })).toBeInTheDocument();
    expect(within(dialog).getByRole('heading', { name: 'Node Identity' })).toBeInTheDocument();
    expect(within(dialog).getByRole('heading', { name: 'Agent & Network Endpoints' })).toBeInTheDocument();

    // Core/Xray fields must NOT appear in EditNodeDrawer
    expect(within(dialog).queryByRole('button', { name: /Generate New Keypair/i })).not.toBeInTheDocument();
    expect(within(dialog).queryByLabelText(/Direct Port/i)).not.toBeInTheDocument();
    expect(within(dialog).queryByLabelText(/Transit Port/i)).not.toBeInTheDocument();
    expect(within(dialog).queryByLabelText(/Client Transport/i)).not.toBeInTheDocument();
    expect(within(dialog).queryByLabelText(/REALITY Mode/i)).not.toBeInTheDocument();
    expect(within(dialog).queryByLabelText(/REALITY SNI/i)).not.toBeInTheDocument();
    expect(within(dialog).queryByLabelText(/Behind SNI Mux/i)).not.toBeInTheDocument();
  });

  it('validates agent_addr, surfaces 409 errors as toast, and patches host/network + provider fields', async () => {
    const user = createUser();
    const onOpenChange = vi.fn();
    const patchSpy = vi
      .spyOn(nodesApi, 'patch')
      .mockRejectedValueOnce(
        new ApiError({
          status: 409,
          code: 'conflict',
          error: 'cannot clear public_ipv4 while referenced by ipv4 chain',
        }),
      )
      .mockResolvedValueOnce(
        makeNode({
          host_label_base: 'DE Edge Updated',
          public_ipv6: '2001:db8::99',
          publish_ipv6: true,
        }),
      );

    const { wrapper } = renderWithProviders(
      <EditNodeDrawer open onOpenChange={onOpenChange} node={makeNode()} />,
    );
    render(wrapper);

    const agentInput = screen.getByLabelText(/mTLS Agent Address/i);
    await user.clear(agentInput);
    await user.type(agentInput, 'not-valid-addr');
    await user.click(screen.getByTestId('edit-node-save-btn'));
    expect(await screen.findByText(/Use host:port syntax/i)).toBeInTheDocument();
    expect(patchSpy).not.toHaveBeenCalled();

    await user.clear(agentInput);
    await user.type(agentInput, '10.250.0.11:9223');

    const labelInput = screen.getByLabelText(/Host Label/i);
    await user.clear(labelInput);
    await user.type(labelInput, 'DE Edge Updated');

    const ipv6Input = screen.getByLabelText(/Public IPv6/i);
    await user.clear(ipv6Input);
    await user.type(ipv6Input, '2001:db8::99');
    await user.click(screen.getByLabelText(/Advertise IPv6 in subscriptions/i));

    // First submit surfaces 409 error toast and keeps drawer open
    await user.click(screen.getByTestId('edit-node-save-btn'));
    expect(
      await screen.findByText(/cannot clear public_ipv4 while referenced by ipv4 chain/i),
    ).toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalledWith(false);

    // Second submit succeeds and sends host/network + provider binding fields only
    await user.click(screen.getByTestId('edit-node-save-btn'));
    await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(2));
    const sentPatch = patchSpy.mock.calls[1]![1];
    expect(sentPatch).toEqual({
      name: 'edge-eu-01',
      host_label_base: 'DE Edge Updated',
      enabled: true,
      agent_addr: '10.250.0.11:9223',
      wg_ip: '10.250.0.11',
      public_ipv4: '198.51.100.11',
      public_ipv6: '2001:db8::99',
      publish_ipv6: true,
      public_domain: 'edge-eu-01.example.com',
    });
    expect(sentPatch).not.toHaveProperty('direct_port');
    expect(sentPatch).not.toHaveProperty('client_transport');
    expect(sentPatch).not.toHaveProperty('reality_mode');
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it('keeps Public IPv4/IPv6 editable while locking Public Hostname when a DNS provider is bound', async () => {
    const user = createUser();
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: PROVIDERS });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: DNS_CATALOG });
    vi.spyOn(providersApi, 'listZones').mockResolvedValue({
      items: [{ id: 'zone-1', name: 'example.com' }],
    });
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue(makeNode());

    const { wrapper } = renderWithProviders(
      <EditNodeDrawer open onOpenChange={() => {}} node={makeNode()} />,
    );
    render(wrapper);

    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByLabelText(/Public IPv4/i)).toBeEnabled();
    expect(within(dialog).getByLabelText(/Public IPv6/i)).toBeEnabled();
    expect(within(dialog).getByLabelText(/Public Hostname/i)).toBeEnabled();

    // Bind DNS provider -> Public Hostname locks, Public IPv4/IPv6 remain editable
    await waitFor(() =>
      expect(within(dialog).getByTestId('edit-node-providers-bind-provider-btn')).toBeEnabled(),
    );
    await user.click(within(dialog).getByTestId('edit-node-providers-bind-provider-btn'));
    await user.click(await screen.findByRole('menuitem', { name: /cf-dns/i }));
    expect(within(dialog).getByLabelText(/Public Hostname/i)).toBeDisabled();
    expect(within(dialog).getByLabelText(/Public IPv4/i)).toBeEnabled();
    expect(within(dialog).getByLabelText(/Public IPv6/i)).toBeEnabled();

    const ipv4Input = within(dialog).getByLabelText(/Public IPv4/i);
    await user.clear(ipv4Input);
    await user.type(ipv4Input, '203.0.113.50');

    await user.click(screen.getByTestId('edit-node-save-btn'));
    await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(1));
    expect(patchSpy).toHaveBeenCalledWith(
      1,
      expect.objectContaining({
        public_ipv4: '203.0.113.50',
        dns_provider_id: 8,
      }),
    );
  });

  it('keeps sync-dns-on-save unchecked by default on edit and only calls syncDns when checked (with warning toast on failure)', async () => {
    const user = createUser();
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: PROVIDERS });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: DNS_CATALOG });
    vi.spyOn(providersApi, 'listZones').mockResolvedValue({
      items: [{ id: 'zone-1', name: 'example.com' }],
    });
    const boundNode = makeNode({
      dns_provider_id: 8,
      dns_provider_meta: { zone_id: 'zone-1', record_name: 'edge-eu-01.example.com' },
      public_ipv4: '198.51.100.11',
      public_domain: 'edge-eu-01.example.com',
    });
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue(boundNode);
    const syncSpy = vi
      .spyOn(nodesApi, 'syncDns')
      .mockRejectedValueOnce(
        new ApiError({ status: 502, code: 'dns_sync_failed', error: 'cloudflare unavailable' }),
      );
    const onOpenChange = vi.fn();

    const { wrapper } = renderWithProviders(
      <EditNodeDrawer open onOpenChange={onOpenChange} node={boundNode} />,
    );
    const { unmount } = render(wrapper);

    const checkbox = await screen.findByTestId('edit-node-providers-sync-dns-on-save');
    expect(checkbox).not.toBeChecked();
    await user.click(screen.getByTestId('edit-node-save-btn'));
    await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(1));
    expect(syncSpy).not.toHaveBeenCalled();
    unmount();

    const { wrapper: wrapper2 } = renderWithProviders(
      <EditNodeDrawer open onOpenChange={onOpenChange} node={boundNode} />,
    );
    render(wrapper2);

    const checkbox2 = await screen.findByTestId('edit-node-providers-sync-dns-on-save');
    await user.click(checkbox2);
    await user.click(screen.getByTestId('edit-node-save-btn'));
    await waitFor(() => expect(syncSpy).toHaveBeenCalledWith(1));
    expect(await screen.findByText(/Saved, but DNS sync failed/i)).toBeInTheDocument();
  });
});
