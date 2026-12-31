import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { AuthProvider } from '@/modules/auth';
import { ipApi } from '@/modules/ip';
import { NodeIPAndProvidersTab, NodeProvidersCard, nodesApi, useProviderZones } from '@/modules/nodes';
import { providersApi } from '@/modules/providers';
import { createUser, mockMatchMedia, selectRadixOption } from '@/test/testUtils';
import { makeNode, makeNodeDetail, renderWithProviders } from '@/test/nodeTestHelpers';

const CATALOG: Schemas['ProviderDescriptorDTO'][] = [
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
    fields: [{ key: 'api_token', label: 'API Token', type: 'password', required: true, secret: true }],
    node_fields: [
      {
        key: 'zone_id',
        label: 'Zone ID',
        type: 'text',
        required: false,
        secret: false,
        placeholder: 'zone-example-001',
      },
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

const PROVIDERS: Schemas['ProviderDTO'][] = [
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

const BOUND_DNS_PROVIDER: NonNullable<Schemas['NodeDetailDTO']['dns_provider']> = {
  id: 8,
  name: 'cf-dns',
  kind: 'cloudflare',
  category: 'dns',
  configured_keys: ['api_token'],
  capabilities: {
    can_manage_dns: true,
    can_manage_txt: true,
  },
  meta: {},
};

describe('NodeIPAndProvidersTab', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: PROVIDERS });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: CATALOG });
    vi.spyOn(providersApi, 'listZones').mockResolvedValue({ items: [] });
    vi.spyOn(ipApi, 'listChecks').mockResolvedValue({ items: [] });
  });

  it('triggers Run IP Check, invokes onEditNode from Edit IP, and displays empty DNS/detection states', async () => {
    const user = createUser();
    const onEditNode = vi.fn();
    const runChecksSpy = vi
      .spyOn(ipApi, 'runChecks')
      .mockRejectedValueOnce(new Error('probe timeout'))
      .mockResolvedValueOnce({ items: [] });

    const { wrapper } = renderWithProviders(
      <NodeIPAndProvidersTab detail={makeNodeDetail()} onEditNode={onEditNode} />,
    );
    render(wrapper);

    expect(screen.getByText(/No DNS provider bound to this node yet/i)).toBeInTheDocument();
    expect(screen.getByText(/No IP health checks recorded yet/i)).toBeInTheDocument();
    expect(screen.getByText('Not detected yet')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Change IP' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reboot' })).not.toBeInTheDocument();
    expect(screen.queryByTestId('node-edit-ip-btn')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Run IP Check' }));
    expect(await screen.findByText('IP check failed')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Run IP Check' }));
    await waitFor(() => expect(runChecksSpy).toHaveBeenCalledTimes(2));
    expect(await screen.findByText('IP health check completed')).toBeInTheDocument();
  });

  it('renders clean in-sync IP cards with host_interface metadata and omits redundant in-sync clutter badges', () => {
    const detail = makeNodeDetail({
      node: makeNode({
        public_ipv4: '198.51.100.11',
        public_ipv6: '2001:db8::11',
        detected_ipv4: '198.51.100.11',
        detected_ipv6: '2001:db8::11',
        detected_ip_source: 'host_interface',
        detected_ip_at: '2026-12-01T00:10:00Z',
        ipv4_drift: false,
        ipv6_drift: false,
      }),
    });

    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={detail} />);
    render(wrapper);

    expect(screen.getByText(/Detected via Host interface/i)).toBeInTheDocument();
    expect(screen.getByTestId('node-ip-card-ipv4')).toHaveTextContent('198.51.100.11');
    expect(screen.getByTestId('node-ip-card-ipv6')).toHaveTextContent('2001:db8::11');
    expect(screen.queryByText('Host IP in sync')).not.toBeInTheDocument();
    expect(screen.queryByText('Host IP drifted')).not.toBeInTheDocument();
    expect(screen.queryByText('Not detected yet')).not.toBeInTheDocument();
    expect(screen.queryByTestId('host-ip-drift-banner')).not.toBeInTheDocument();
  });

  it('surfaces IPv4+IPv6 drift via tunnel_peer and applies detected IP with optional DNS sync', async () => {
    const user = createUser();
    const driftedDetail = makeNodeDetail({
      node: makeNode({
        public_ipv4: '198.51.100.11',
        public_ipv6: '2001:db8::11',
        publish_ipv6: true,
        detected_ipv4: '203.0.113.55',
        detected_ipv6: '2001:db8::55',
        detected_ip_source: 'tunnel_peer',
        detected_ip_at: '2026-12-01T00:15:00Z',
        ipv4_drift: true,
        ipv6_drift: true,
        dns_provider_id: 8,
        dns_provider_meta: { zone_id: 'zone-1', record_name: 'edge-eu-01.example.com' },
      }),
      dns_provider: BOUND_DNS_PROVIDER,
    });

    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue(
      makeNode({
        public_ipv4: '203.0.113.55',
        public_ipv6: '2001:db8::55',
        publish_ipv6: true,
        detected_ipv4: '203.0.113.55',
        detected_ipv6: '2001:db8::55',
        ipv4_drift: false,
        ipv6_drift: false,
        dns_provider_id: 8,
        dns_provider_meta: { zone_id: 'zone-1', record_name: 'edge-eu-01.example.com' },
      }),
    );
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
            previous_content: '198.51.100.11',
            content: '203.0.113.55',
            ttl: 120,
            proxied: false,
          },
        ],
      })
      .mockRejectedValueOnce(
        new ApiError({ status: 502, code: 'dns_sync_failed', error: 'cloudflare rate limit' }),
      );

    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={driftedDetail} />);
    const { unmount } = render(wrapper);

    expect(screen.getByText('Host IP drifted')).toBeInTheDocument();
    expect(screen.getByText(/Detected via Tunnel peer/i)).toBeInTheDocument();
    const banner = screen.getByTestId('host-ip-drift-banner');
    expect(banner).toHaveTextContent('IPv4: 198.51.100.11 → 203.0.113.55');
    expect(banner).toHaveTextContent('IPv6: 2001:db8::11 → 2001:db8::55');

    const syncToggle = screen.getByRole('switch', { name: 'Sync DNS after applying' });
    expect(syncToggle).toBeChecked();

    await user.click(screen.getByTestId('apply-detected-ip-btn'));
    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(1, {
        public_ipv4: '203.0.113.55',
        public_ipv6: '2001:db8::55',
      }),
    );
    await waitFor(() => expect(syncSpy).toHaveBeenCalledWith(1));
    expect(await screen.findByText('Detected IP applied')).toBeInTheDocument();
    unmount();

    // Toggling off "Sync DNS after applying" skips syncDns completely
    const { wrapper: wrapper2 } = renderWithProviders(<NodeIPAndProvidersTab detail={driftedDetail} />);
    const { unmount: unmount2 } = render(wrapper2);
    const syncToggle2 = screen.getByRole('switch', { name: 'Sync DNS after applying' });
    await user.click(syncToggle2);
    expect(syncToggle2).not.toBeChecked();

    await user.click(screen.getByTestId('apply-detected-ip-btn'));
    await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(2));
    expect(syncSpy).toHaveBeenCalledTimes(1);
    unmount2();

    // When DNS sync fails after applying IP, warns operator clearly
    const { wrapper: wrapper3 } = renderWithProviders(<NodeIPAndProvidersTab detail={driftedDetail} />);
    render(wrapper3);
    await user.click(screen.getByTestId('apply-detected-ip-btn'));
    await waitFor(() => expect(syncSpy).toHaveBeenCalledTimes(2));
    expect(await screen.findByText(/Saved, but DNS sync failed/i)).toBeInTheDocument();
  });

  it('renders IP checks table and supports unbinding DNS provider to null with error recovery', async () => {
    const user = createUser();
    const detailWithProvider = makeNodeDetail({
      node: makeNode({ dns_provider_id: 8 }),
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

    const patchSpy = vi
      .spyOn(nodesApi, 'patch')
      .mockRejectedValueOnce(new ApiError({ status: 400, code: 'bad_request', error: 'invalid meta' }))
      .mockResolvedValueOnce(makeNode({ dns_provider_id: null }));

    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={detailWithProvider} />);
    const { unmount } = render(wrapper);

    expect(screen.getByTestId('bound-provider-summary-8')).toHaveTextContent('cf-dns');

    const checksSection = screen.getByRole('region', { name: 'Latest IP Health Checks' });
    const checksTable = await within(checksSection).findByRole('table');
    expect(within(checksTable).getByText('198.51.100.11:443')).toBeInTheDocument();
    expect(within(checksTable).getByText('[2001:db8::10]:443')).toBeInTheDocument();
    expect(within(checksTable).getByText('connection timed out')).toBeInTheDocument();

    await user.click(screen.getByTestId('node-providers-edit-btn'));
    await user.click(screen.getByTestId('node-detail-providers-unbind-dns-provider'));
    await user.click(screen.getByTestId('node-providers-save-btn'));
    expect(await screen.findByText('invalid meta')).toBeInTheDocument();

    await user.click(screen.getByTestId('node-providers-save-btn'));
    await waitFor(() =>
      expect(patchSpy).toHaveBeenLastCalledWith(1, {
        dns_provider_id: null,
        dns_provider_meta: {},
      }),
    );
    unmount();

    const restoreMedia = mockMatchMedia(true);
    try {
      const { wrapper: mobileWrapper } = renderWithProviders(
        <NodeIPAndProvidersTab detail={detailWithProvider} />,
      );
      render(mobileWrapper);
      const mobileSection = screen.getByRole('region', { name: 'Latest IP Health Checks' });
      const checksMobile = await within(mobileSection).findByTestId('datatable-mobile-cards');
      expect(within(checksMobile).getByText('198.51.100.11:443')).toBeInTheDocument();
      expect(within(checksMobile).getByText('[2001:db8::10]:443')).toBeInTheDocument();
    } finally {
      restoreMedia();
    }
  });

  it('binds Cloudflare DNS provider inline and saves zone, record_name, and proxied metadata', async () => {
    const user = createUser();
    vi.spyOn(providersApi, 'listZones').mockResolvedValue({
      items: [{ id: 'zone-example-001', name: 'example.com', status: 'active' }],
    });
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue(
      makeNode({
        dns_provider_id: 8,
        dns_provider_meta: { zone_id: 'zone-example-001', record_name: 'de-01.example.com' },
      }),
    );

    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={makeNodeDetail()} />);
    render(wrapper);

    await user.click(screen.getByTestId('node-providers-edit-btn'));
    await user.click(await screen.findByTestId('node-detail-providers-bind-provider-btn'));
    await user.click(await screen.findByRole('menuitem', { name: /cf-dns/i }));

    const dnsEditor = await screen.findByTestId('node-detail-providers-dns-dns-editor');
    await selectRadixOption(user, await within(dnsEditor).findByLabelText(/DNS Zone/i), 'zone-example-001');
    const subdomainInput = within(dnsEditor).getByLabelText(/Subdomain/i);
    await user.clear(subdomainInput);
    await user.type(subdomainInput, 'de-01');

    await user.click(screen.getByTestId('node-providers-save-btn'));
    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(1, {
        dns_provider_id: 8,
        dns_provider_meta: expect.objectContaining({
          zone_id: 'zone-example-001',
          record_name: 'de-01.example.com',
        }),
      }),
    );
  });

  it('unifies DNS provider binding metadata inside inset strips with humanized labels and zone names', async () => {
    const detail = makeNodeDetail({
      node: makeNode({
        dns_provider_id: 8,
        dns_provider_meta: {
          zone_id: 'zone-example-001',
          zone_name: 'example.com',
          record_name: 'edge-eu-01.example.com',
          proxied: 'false',
          ttl: '60',
          pool_id: 'pool-7',
        },
      }),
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

    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={detail} />);
    const { unmount } = render(wrapper);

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
    unmount();

    const restoreMedia = mockMatchMedia(true);
    try {
      const { wrapper: mobileWrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={detail} />);
      render(mobileWrapper);
      const mobileSection = screen.getByRole('region', { name: 'Latest IP Health Checks' });
      expect(
        within(await within(mobileSection).findByTestId('datatable-mobile-cards')).getByText(
          '[2001:db8::]:8443',
        ),
      ).toBeInTheDocument();
    } finally {
      restoreMedia();
    }
  });

  it('renders empty-meta inset strip and resolved dnsZones names in NodeProvidersCard', () => {
    const descriptorByKind = new Map(CATALOG.map((item) => [item.kind, item]));

    const { wrapper } = renderWithProviders(
      <div className="flex flex-col gap-4">
        <NodeProvidersCard
          node={makeNode({
            dns_provider_id: 8,
            dns_provider_meta: { zone_id: 'zone-example-001', record_name: 'node8.example.com' },
          })}
          boundDnsProvider={{
            ...BOUND_DNS_PROVIDER,
            meta: { zone_id: 'zone-example-001', record_name: 'node8.example.com' },
          }}
          editing={false}
          saving={false}
          allProviders={PROVIDERS}
          descriptorByKind={descriptorByKind}
          dnsProviderId="8"
          dnsMeta={{ zone_id: 'zone-example-001', record_name: 'node8.example.com' }}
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
          onDnsProviderChange={vi.fn()}
          onDnsMetaChange={vi.fn()}
        />
        <NodeProvidersCard
          node={makeNode({ dns_provider_id: 9, dns_provider_meta: {} })}
          boundDnsProvider={{ ...BOUND_DNS_PROVIDER, id: 9, name: 'cf-empty', meta: {} }}
          editing={false}
          saving={false}
          allProviders={[]}
          descriptorByKind={descriptorByKind}
          dnsProviderId="9"
          dnsMeta={{}}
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
          onDnsProviderChange={vi.fn()}
          onDnsMetaChange={vi.fn()}
        />
      </div>,
    );
    render(wrapper);

    const boundStrip = screen.getByTestId('bound-provider-meta-8');
    expect(boundStrip).toHaveClass('rounded-md', 'bg-input/60');
    expect(boundStrip).toHaveTextContent('Zone ID:');
    expect(boundStrip).toHaveTextContent('example.com');
    expect(boundStrip).toHaveTextContent('(zone-example-001)');
    expect(boundStrip).toHaveTextContent('Record Name:');
    expect(boundStrip).toHaveTextContent('node8.example.com');

    const emptyStrip = screen.getByTestId('bound-provider-meta-9');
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
    expect(healthyTable.className).toContain('min-w-[1008px]');
    const healthyHeaderClasses = within(healthyTable)
      .getAllByRole('columnheader')
      .map((th) => th.className);
    expect(healthyHeaderClasses[2]).toContain('w-[248px]');
    expect(healthyHeaderClasses[2]).toContain('xl:w-[296px]');
    unmount();

    vi.spyOn(ipApi, 'listChecks').mockResolvedValueOnce({ items: longErrorChecks });
    const { wrapper: errorWrapper } = renderWithProviders(
      <NodeIPAndProvidersTab detail={makeNodeDetail({ latest_ip_checks: longErrorChecks })} />,
    );
    const { unmount: unmountError } = render(errorWrapper);

    const errorRegion = screen.getByRole('region', { name: 'Latest IP Health Checks' });
    const errorTable = await within(errorRegion).findByRole('table');
    expect(errorTable.className).toContain('table-fixed');
    expect(errorTable.className).toContain('min-w-[1008px]');

    const errorHeaderClasses = within(errorTable)
      .getAllByRole('columnheader')
      .map((th) => th.className);
    expect(errorHeaderClasses).toEqual(healthyHeaderClasses);

    const desktopDetailText = within(errorTable).getByText(
      'tcp connect failed: dial tcp6 [2001:db8:a:1ffd::1]:443: connect: no route to host',
    );
    expect(desktopDetailText.className).toContain('break-words');
    expect(desktopDetailText.className).toContain('[overflow-wrap:anywhere]');
    unmountError();

    const restoreMedia = mockMatchMedia(true);
    try {
      vi.spyOn(ipApi, 'listChecks').mockResolvedValueOnce({ items: longErrorChecks });
      const { wrapper: mobileErrorWrapper } = renderWithProviders(
        <NodeIPAndProvidersTab detail={makeNodeDetail({ latest_ip_checks: longErrorChecks })} />,
      );
      render(mobileErrorWrapper);
      const mobileRegion = screen.getByRole('region', { name: 'Latest IP Health Checks' });
      const mobileCards = await within(mobileRegion).findByTestId('datatable-mobile-cards');
      const mobileDetailText = within(mobileCards).getByText(
        'tcp connect failed: dial tcp6 [2001:db8:a:1ffd::1]:443: connect: no route to host',
      );
      expect(mobileDetailText.className).toContain('break-words');
      expect(mobileDetailText.className).toContain('[overflow-wrap:anywhere]');
    } finally {
      restoreMedia();
    }
  });

  it('wraps full 45-char IPv6 endpoints cleanly inside the widened Endpoint cell without overflow', async () => {
    const fullIpv6Checks: Schemas['IPCheckDTO'][] = [
      {
        id: 301,
        node_id: 42,
        node_name: 'edge-eu-01',
        family: 'ipv6',
        ip: '2001:db8:85a3:1234:5678:8a2e:0370:7334',
        port: 443,
        ok: true,
        rtt_ms: 22,
        detail: 'TLS handshake verified',
        checked_at: '2026-12-03T10:15:00Z',
      },
    ];
    vi.spyOn(ipApi, 'listChecks').mockResolvedValueOnce({ items: fullIpv6Checks });
    const { wrapper } = renderWithProviders(
      <NodeIPAndProvidersTab detail={makeNodeDetail({ latest_ip_checks: fullIpv6Checks })} />,
    );
    render(wrapper);

    const region = screen.getByRole('region', { name: 'Latest IP Health Checks' });
    const table = await within(region).findByRole('table');
    const endpointSpan = within(table).getByText('[2001:db8:85a3:1234:5678:8a2e:0370:7334]:443');
    expect(endpointSpan).toHaveAttribute('title', '[2001:db8:85a3:1234:5678:8a2e:0370:7334]:443');
    expect(endpointSpan.className).not.toContain('md:whitespace-nowrap');
    expect(endpointSpan.className).toContain('overflow-hidden');
    expect(endpointSpan.className).toContain('break-words');
    expect(endpointSpan.className).toContain('[overflow-wrap:anywhere]');
  });

  it('syncs DNS via confirmation dialog, shows created/updated/unchanged result banner, and handles errors with retry', async () => {
    const user = createUser();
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
        new ApiError({ status: 502, code: 'dns_sync_failed', error: 'upstream timeout' }),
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
    const user = createUser();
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
      .mockRejectedValueOnce(new ApiError({ status: 502, code: 'dns_sync_failed', error: 'dns api down' }));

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

  it('does not call POST /api/v1/providers/zones when a Viewer inspects a DNS-bound node or triggers refresh', async () => {
    const user = createUser();
    const listZonesSpy = vi.spyOn(providersApi, 'listZones').mockResolvedValue({ items: [] });

    function AutoLoadZonesProbe() {
      const { refresh } = useProviderZones(
        { id: BOUND_DNS_PROVIDER.id, kind: BOUND_DNS_PROVIDER.kind },
        true,
        CATALOG[0],
      );
      return (
        <button type="button" data-testid="probe-refresh-zones" onClick={refresh}>
          Refresh zones
        </button>
      );
    }

    const { wrapper } = renderWithProviders(
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 9, username: 'dns-viewer', role: 'viewer', totp_enabled: false }}
      >
        <AutoLoadZonesProbe />
        <NodeIPAndProvidersTab
          detail={makeNodeDetail({
            node: makeNode({
              dns_provider_id: 8,
              dns_provider_meta: { zone_id: 'zone-1', record_name: 'edge-eu-01.example.com' },
              public_ipv4: '198.51.100.11',
            }),
            dns_provider: BOUND_DNS_PROVIDER,
          })}
        />
      </AuthProvider>,
    );
    render(wrapper);

    expect(await screen.findByText('cf-dns')).toBeInTheDocument();
    await user.click(screen.getByTestId('probe-refresh-zones'));
    expect(listZonesSpy).not.toHaveBeenCalled();
  });

  it('orders NodeIPStatusCard before NodeProvidersCard before Latest IP Health Checks card and widens IPv6 endpoint column (#345)', async () => {
    const detail = makeNodeDetail({
      node: makeNode({
        dns_provider_id: 8,
        dns_provider_meta: { zone_id: 'zone-1', record_name: 'edge-eu-01.example.com' },
        public_ipv4: '198.51.100.11',
        public_ipv6: '2001:db8:abcd:ef01::1',
      }),
      dns_provider: BOUND_DNS_PROVIDER,
      latest_ip_checks: [
        {
          id: 501,
          node_id: 1,
          node_name: 'edge-eu-01',
          family: 'ipv6',
          ip: '2001:db8:abcd:ef01::1',
          port: 443,
          ok: true,
          rtt_ms: 17,
          detail: '',
          checked_at: '2026-12-01T00:10:00Z',
        },
      ],
    });
    vi.spyOn(ipApi, 'listChecks').mockResolvedValueOnce({ items: detail.latest_ip_checks });

    const { wrapper } = renderWithProviders(<NodeIPAndProvidersTab detail={detail} />);
    render(wrapper);

    const ipStatusCard = screen.getByRole('region', { name: 'Public IP & Host Detection' });
    const providersCard = screen.getByTestId('node-providers-card');
    const latestChecksCard = screen.getByRole('region', { name: 'Latest IP Health Checks' });

    expect(
      ipStatusCard.compareDocumentPosition(providersCard) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      providersCard.compareDocumentPosition(latestChecksCard) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(ipStatusCard.contains(latestChecksCard)).toBe(false);
    expect(latestChecksCard).toHaveClass('waygate-card');

    const checksTable = await within(latestChecksCard).findByRole('table');
    const endpointHeader = within(checksTable).getByRole('columnheader', { name: 'Endpoint' });
    expect(endpointHeader.className).toContain('w-[248px]');
    expect(endpointHeader.className).toContain('xl:w-[296px]');
    const endpointText = within(checksTable).getByText('[2001:db8:abcd:ef01::1]:443');
    expect(endpointText.className).not.toContain('md:whitespace-nowrap');
    expect(endpointText.className).toContain('overflow-hidden');
    for (const th of within(checksTable).getAllByRole('columnheader')) {
      expect(th.className).not.toContain('text-right');
      expect(th.className).not.toContain('text-center');
    }
    for (const td of within(within(checksTable).getAllByRole('row')[1]!).getAllByRole('cell')) {
      expect(td.className).not.toContain('text-right');
      expect(td.className).not.toContain('text-center');
    }
  });
});
