import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import { ApiError } from '@/api/client';
import type { ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { AddNodeDrawer, nodesApi } from '@/modules/nodes';
import { providersApi } from '@/modules/providers';
import { createUser } from '@/test/testUtils';
import { makeNode, renderWithProviders } from './testHelpers';

const DNS_CATALOG: ProviderDescriptorDTO[] = [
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
    fields: [],
    node_fields: [
      { key: 'zone_id', label: 'Zone ID', type: 'text', required: true, secret: false },
      { key: 'record_name', label: 'Record Name', type: 'text', required: false, secret: false },
    ],
  },
];

const DNS_PROVIDERS: ProviderDTO[] = [
  {
    id: 8,
    name: 'cf-dns',
    kind: 'cloudflare',
    category: 'dns',
    configured_keys: ['api_token', 'zone_id'],
    public_config: { zone_id: 'zone-1' },
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
];

describe('AddNodeDrawer DNS sync-on-save', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: DNS_PROVIDERS });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: DNS_CATALOG });
    vi.spyOn(providersApi, 'listZones').mockResolvedValue({
      items: [{ id: 'zone-1', name: 'example.com' }],
    });
    vi.spyOn(nodesApi, 'listJoinTokens').mockResolvedValue({
      items: [],
      total: 0,
      tunnel_enabled: true,
      server_url: 'wss://cp.example.com',
      ca_sha256: 'abc123',
    });
  });

  it('defaults sync-dns-on-save to checked in direct mode, hides it in reverse mode, and warns on sync failure after create', async () => {
    const user = createUser();
    const onOpenChange = vi.fn();
    const createSpy = vi.spyOn(nodesApi, 'create').mockResolvedValue(
      makeNode({
        id: 77,
        name: 'edge-dns-77',
        public_ipv4: '198.51.100.77',
        public_domain: 'edge-dns-77.example.com',
        dns_provider_id: 8,
      }),
    );
    const syncSpy = vi
      .spyOn(nodesApi, 'syncDns')
      .mockRejectedValueOnce(
        new ApiError({ status: 502, code: 'ip_rotation_failed', error: 'cloudflare rate limited' }),
      );

    const { wrapper } = renderWithProviders(<AddNodeDrawer open onOpenChange={onOpenChange} />);
    render(wrapper);

    const dialog = screen.getByRole('dialog');
    // Reverse mode must NOT show sync-dns-on-save checkbox.
    await waitFor(() => expect(within(dialog).getByTestId('add-node-bind-provider-btn')).toBeEnabled());
    await user.click(within(dialog).getByTestId('add-node-bind-provider-btn'));
    await user.click(await screen.findByRole('menuitem', { name: /cf-dns/i }));
    expect(within(dialog).queryByTestId('add-node-sync-dns-on-save')).not.toBeInTheDocument();

    // Switch to direct mode -> checkbox appears, checked by default (disabled until domain + IP set).
    await user.click(within(dialog).getByText(/Direct connection/i));
    const checkbox = await within(dialog).findByTestId('add-node-sync-dns-on-save');
    expect(checkbox).toBeDisabled();

    await user.type(within(dialog).getByLabelText(/Node Name/i), 'edge-dns-77');
    await user.type(within(dialog).getByLabelText(/mTLS Agent Address/i), '10.250.0.77:9223');

    await user.click(within(dialog).getByTestId('node-settings-toggle'));
    await user.type(within(dialog).getByLabelText(/Public IPv4/i), '198.51.100.77');
    await user.type(within(dialog).getByLabelText(/Subdomain/i), 'edge-dns-77');

    await waitFor(() => expect(checkbox).toBeEnabled());
    expect(checkbox).toBeChecked();

    await user.click(within(dialog).getByRole('button', { name: 'Create Node' }));
    await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(syncSpy).toHaveBeenCalledWith(77));
    expect(await screen.findByText(/Node created, but DNS sync failed/i)).toBeInTheDocument();
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it('does not trigger syncDns when manual domain does not match effective values and checkbox is disabled', async () => {
    const user = createUser();
    const onOpenChange = vi.fn();
    const createSpy = vi.spyOn(nodesApi, 'create').mockResolvedValue(
      makeNode({
        id: 78,
        name: 'edge-dns-78',
        public_ipv4: '198.51.100.78',
        public_domain: '',
        dns_provider_id: 8,
      }),
    );
    const syncSpy = vi.spyOn(nodesApi, 'syncDns');

    const { wrapper } = renderWithProviders(<AddNodeDrawer open onOpenChange={onOpenChange} />);
    render(wrapper);

    const dialog = screen.getByRole('dialog');
    await user.click(within(dialog).getByText(/Direct connection/i));
    await user.type(within(dialog).getByLabelText(/Node Name/i), 'edge-dns-78');
    await user.type(within(dialog).getByLabelText(/mTLS Agent Address/i), '10.250.0.78:9223');

    await user.click(within(dialog).getByTestId('node-settings-toggle'));
    await user.type(within(dialog).getByLabelText(/Public IPv4/i), '198.51.100.78');
    await user.type(within(dialog).getByLabelText(/Public Hostname/i), 'outside.other.test');

    // Bind Cloudflare DNS whose zones only contain example.com -> effectivePublicDomain becomes ''
    await waitFor(() => expect(within(dialog).getByTestId('add-node-bind-provider-btn')).toBeEnabled());
    await user.click(within(dialog).getByTestId('add-node-bind-provider-btn'));
    await user.click(await screen.findByRole('menuitem', { name: /cf-dns/i }));

    const checkbox = await within(dialog).findByTestId('add-node-sync-dns-on-save');
    expect(checkbox).toBeDisabled();
    expect(checkbox).not.toBeChecked();

    await user.click(within(dialog).getByRole('button', { name: 'Create Node' }));
    await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(1));
    expect(syncSpy).not.toHaveBeenCalled();
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});
