import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '@/api/client';
import type { ChainDTO, GatewayDTO, NodeDTO, UpstreamProtocol } from '@/api/types';
import { clearProbePreferences, writeProbePreferences } from '@/common/probePreferences';
import { chainsApi } from '@/modules/chains';
import { gatewaysApi } from '@/modules/gateways';
import { nodesApi } from '@/modules/nodes';
import { GatewaysPage } from '@/pages/GatewaysPage';
import { renderWithProviders, selectRadixOption } from '@/test/testUtils';

function makeNode(overrides: Partial<NodeDTO> = {}): NodeDTO {
  return {
    id: 1,
    name: 'edge-eu-01',
    agent_addr: '10.250.0.1:9223',
    behind_sni_mux: false,
    client_transport: 'xhttp',
    config_mode: 'managed',
    core_config: {},
    core_type: 'xray',
    cover_tls_port: 9443,
    created_at: '2026-12-01T00:00:00Z',
    direct_port: 8443,
    dns_provider_id: null,
    dns_provider_meta: {},
    enabled: true,
    exit_sni_mux: false,
    host_label_base: 'edge-eu-01',
    ip_provider_id: null,
    ip_provider_meta: {},
    last_config_hash: 'h1',
    last_error: '',
    last_seen_at: '2026-12-01T00:00:00Z',
    last_xray_version: '25.1.1',
    public_domain: 'edge.example.com',
    public_ipv4: '192.0.2.10',
    public_ipv6: '',
    publish_ipv6: false,
    reality_dest: 'example.com:443',
    reality_mode: 'self_steal',
    reality_public_key: 'pub',
    reality_short_id: '0123456789abcdef',
    reality_sni: 'edge.example.com',
    transit_port: 8444,
    transit_transport: 'xhttp',
    updated_at: '2026-12-01T00:00:00Z',
    wg_ip: '10.250.0.1',
    ...overrides,
  };
}

function makeChain(overrides: Partial<ChainDTO> = {}): ChainDTO {
  return {
    id: 7,
    name: 'relay-gw-chain',
    label: 'Relay GW',
    entry_port: 443,
    egress_mode: 'gateway',
    gateway_id: 1,
    enabled: true,
    hops: [],
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    ...overrides,
  };
}

function makeGateway(
  id: number,
  protocol: UpstreamProtocol,
  overrides: Partial<GatewayDTO> = {},
): GatewayDTO {
  return {
    id,
    name: `gw-${protocol}-${id}`,
    protocol,
    summary: {
      host: `198.51.100.${10 + id}`,
      port: 443,
      protocol,
      security: protocol === 'vless' ? 'reality' : 'tls',
      transport: 'tcp',
      sni: 'up.example.com',
    },
    last_probe_at: null,
    last_probe_ok: null,
    last_probe_rtt_ms: 0,
    last_probe_egress_ip: '',
    last_probe_error: '',
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    ...overrides,
  };
}

describe('GatewaysPage (S07)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    window.localStorage.clear();
    clearProbePreferences();
    vi.spyOn(chainsApi, 'list').mockResolvedValue({
      items: [makeChain({ id: 7, name: 'relay-gw-chain', gateway_id: 1 })],
    });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [makeNode()] });
  });

  it('renders all 7 IngressProtocolBadge protocols, Not Probed state, and compact mobile summary cards', async () => {
    const protocols: UpstreamProtocol[] = [
      'vless',
      'shadowsocks',
      'vmess',
      'trojan',
      'wireguard',
      'socks',
      'http',
    ];
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({
      items: protocols.map((p, idx) => makeGateway(idx + 1, p)),
    });

    renderWithProviders(<GatewaysPage />, { initialEntries: ['/gateways'] });

    expect(await screen.findByRole('heading', { name: 'External Gateways' })).toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Infrastructure views' })).not.toBeInTheDocument();
    expect((await screen.findAllByText('Not Probed')).length).toBeGreaterThanOrEqual(7);
    expect(screen.getAllByText('VLESS').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Shadowsocks (SS)').length).toBeGreaterThan(0);
    expect(screen.getAllByText('VMess').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Trojan').length).toBeGreaterThan(0);
    expect(screen.getAllByText('WireGuard').length).toBeGreaterThan(0);
    expect(screen.getAllByText('SOCKS5').length).toBeGreaterThan(0);
    expect(screen.getAllByText('HTTP').length).toBeGreaterThan(0);
    expect(screen.getByTestId('gateway-mobile-card-1')).toBeInTheDocument();
  });

  it('maps 400 SSRF / insecure TLS validation errors inline and handles 409 delete guard', async () => {
    const user = userEvent.setup();
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({
      items: [makeGateway(1, 'vless')],
    });
    vi.spyOn(gatewaysApi, 'create').mockRejectedValue(
      new ApiError({
        status: 400,
        code: 'bad_request',
        error: 'upstream target cannot point to a private or cluster node IP',
      }),
    );
    vi.spyOn(gatewaysApi, 'remove').mockRejectedValue(
      new ApiError({
        status: 409,
        code: 'conflict',
        error: 'gateway is referenced by chain relay-gw-chain',
      }),
    );

    renderWithProviders(<GatewaysPage />, { initialEntries: ['/gateways'] });

    await user.click(await screen.findByRole('button', { name: /Add Gateway/i }));
    await user.type(
      screen.getByLabelText(/Raw Proxy URI or WireGuard INI/i),
      'vless://11111111-2222-4333-8444-555555555555@127.0.0.1:443?allowInsecure=1',
    );
    await user.click(screen.getByRole('button', { name: 'Create Gateway' }));

    expect(
      await screen.findByText(/upstream target cannot point to a private or cluster node IP/i),
    ).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByText(/You have unsaved changes\. Discard them\?/i)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Discard Changes' }));

    const deleteBtns = screen.getAllByRole('button', { name: 'Delete' });
    await user.click(deleteBtns[0]!);
    const alertDialog = await screen.findByRole('alertdialog');
    await user.click(within(alertDialog).getByRole('button', { name: 'Delete Gateway' }));

    expect(await screen.findByText(/409 Conflict/i)).toBeInTheDocument();
    const chainLink = screen.getByRole('link', { name: /relay-gw-chain/i });
    expect(chainLink).toBeInTheDocument();
    expect(chainLink).toHaveAttribute('href', '/chains?chain=7');
  });

  it('runs one-click probe using Settings probe preferences without opening a modal for both ok:true and ok:false', async () => {
    const user = userEvent.setup();
    writeProbePreferences({ nodeId: 1, probeUrl: 'https://probe.example.com/trace' });
    let currentGw = makeGateway(1, 'vless');
    vi.spyOn(gatewaysApi, 'list').mockImplementation(async () => ({
      items: [currentGw],
    }));

    const probeSpy = vi
      .spyOn(gatewaysApi, 'probe')
      .mockImplementationOnce(async () => {
        const res = {
          ok: true,
          rtt_ms: 48,
          egress_ip: '203.0.113.77',
          probed_at: '2026-12-01T00:05:00Z',
        };
        currentGw = {
          ...currentGw,
          last_probe_at: res.probed_at,
          last_probe_ok: true,
          last_probe_rtt_ms: res.rtt_ms,
          last_probe_egress_ip: res.egress_ip,
          last_probe_error: '',
        };
        return res;
      })
      .mockImplementationOnce(async () => {
        const res = {
          ok: false,
          rtt_ms: 1502,
          error: 'tls handshake timeout',
          probed_at: '2026-12-01T00:06:00Z',
        };
        currentGw = {
          ...currentGw,
          last_probe_at: res.probed_at,
          last_probe_ok: false,
          last_probe_rtt_ms: res.rtt_ms,
          last_probe_egress_ip: '',
          last_probe_error: res.error,
        };
        return res;
      });

    renderWithProviders(<GatewaysPage />, { initialEntries: ['/gateways'] });

    const table = await screen.findByRole('table');
    const settingsLink = screen.getByTestId('gateways-probe-settings-link');
    expect(settingsLink).toHaveTextContent('Probe node: edge-eu-01');
    expect(settingsLink).toHaveAttribute('href', '/settings?tab=general');

    const probeBtn = within(table).getByRole('button', { name: 'Probe' });
    await user.click(probeBtn);

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await waitFor(() =>
      expect(probeSpy).toHaveBeenCalledWith(1, {
        node_id: 1,
        probe_url: 'https://probe.example.com/trace',
      }),
    );
    expect(await screen.findByText('Probe Succeeded · gw-vless-1')).toBeInTheDocument();
    expect(within(table).getByText('Healthy')).toBeInTheDocument();
    expect(within(table).getByText(/203\.0\.113\.77/)).toBeInTheDocument();

    await user.click(probeBtn);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(await screen.findByText('Probe Failed · gw-vless-1')).toBeInTheDocument();
    expect(within(table).getByText('Probe Failed')).toBeInTheDocument();
    expect(within(table).getByText(/tls handshake timeout/i)).toBeInTheDocument();
  });

  it('renders always-visible inline search, custom protocol Select, and conditional ghost Reset with zero raw selects', async () => {
    const user = userEvent.setup();
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({
      items: [makeGateway(1, 'vless'), makeGateway(2, 'trojan')],
    });

    renderWithProviders(<GatewaysPage />, { initialEntries: ['/gateways'] });

    const table = await screen.findByRole('table');
    expect(screen.queryByRole('button', { name: /^Filters/i })).not.toBeInTheDocument();
    expect(document.querySelector('select')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    await selectRadixOption(user, screen.getByLabelText('Filter by protocol'), 'trojan');
    expect(within(table).queryByText('gw-vless-1')).not.toBeInTheDocument();
    expect(within(table).getByText('gw-trojan-2')).toBeInTheDocument();

    const resetBtn = screen.getByRole('button', { name: 'Reset' });
    expect(resetBtn).toHaveAttribute('data-variant', 'ghost');
    await user.click(resetBtn);
    expect(within(table).getByText('gw-vless-1')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();
  });
});
