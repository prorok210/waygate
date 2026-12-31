import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { clearProbePreferences, writeProbePreferences } from '@/common/probePreferences';
import { chainsApi } from '@/modules/chains';
import { gatewaysApi } from '@/modules/gateways';
import { nodesApi } from '@/modules/nodes';
import { GatewaysPage } from '@/pages/GatewaysPage';
import { mockMatchMedia, renderWithProviders, selectRadixOption } from '@/test/testUtils';

function makeNode(overrides: Partial<Schemas['NodeDTO']> = {}): Schemas['NodeDTO'] {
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
    ipv4_drift: false,
    ipv6_drift: false,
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

function makeChain(overrides: Partial<Schemas['ChainDTO']> = {}): Schemas['ChainDTO'] {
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
  protocol: Schemas['UpstreamProtocol'],
  overrides: Partial<Schemas['GatewayDTO']> = {},
): Schemas['GatewayDTO'] {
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
    const protocols: Schemas['UpstreamProtocol'][] = [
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

    const desktopView = renderWithProviders(<GatewaysPage />, { initialEntries: ['/gateways'] });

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

    // Every protocol badge renders its own distinct inline SVG icon (no generic fallback Lucide classes)
    const table = screen.getByRole('table');
    const protocolSvgs = Array.from(table.querySelectorAll('tbody tr td:nth-child(3) svg'));
    expect(protocolSvgs).toHaveLength(7);
    const pathsSignature = protocolSvgs.map((svg) => svg.innerHTML);
    expect(new Set(pathsSignature).size).toBe(7);
    for (const svg of protocolSvgs) {
      expect(svg.getAttribute('class') ?? '').not.toContain('lucide-');
    }
    desktopView.unmount();

    const restoreMedia = mockMatchMedia(true);
    try {
      renderWithProviders(<GatewaysPage />, { initialEntries: ['/gateways'] });
      expect(await screen.findByTestId('gateway-mobile-card-1')).toBeInTheDocument();
    } finally {
      restoreMedia();
    }
  });

  it('maps 400 SSRF / insecure TLS validation errors inline and handles 409 delete guard', async () => {
    const user = userEvent.setup({ delay: null });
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

    expect(await screen.findByText('Cannot Delete Gateway')).toBeInTheDocument();
    const chainLink = screen.getByRole('link', { name: /relay-gw-chain/i });
    expect(chainLink).toBeInTheDocument();
    expect(chainLink).toHaveAttribute('href', '/chains/7');
  });

  it('runs one-click probe using Settings probe preferences without opening a modal for both ok:true and ok:false', async () => {
    const user = userEvent.setup({ delay: null });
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
    const probeOkCell = within(table).getByText(/\d+ ms ✓/);
    expect(probeOkCell).toBeInTheDocument();
    expect(probeOkCell).toHaveAttribute('title', expect.stringContaining('203.0.113.77'));

    await user.click(probeBtn);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(await screen.findByText('Probe Failed · gw-vless-1')).toBeInTheDocument();
    expect(within(table).getByText('Probe Failed')).toBeInTheDocument();
    expect(within(table).getByText(/tls handshake timeout/i)).toBeInTheDocument();
  });

  it('renders always-visible inline search and custom protocol Select without toolbar Reset or raw selects', async () => {
    const user = userEvent.setup({ delay: null });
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
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    await selectRadixOption(user, screen.getByLabelText('Filter by protocol'), 'all');
    expect(within(table).getByText('gw-vless-1')).toBeInTheDocument();
  });

  it('opens Add Gateway in From URI mode by default, syncs bidirectionally with Manual Config, and supports direct manual submit', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: [] });
    const createSpy = vi.spyOn(gatewaysApi, 'create').mockResolvedValue(makeGateway(10, 'socks'));

    renderWithProviders(<GatewaysPage />, { initialEntries: ['/gateways'] });

    await user.click(await screen.findByRole('button', { name: /Add Gateway/i }));
    const dialog = await screen.findByRole('dialog');

    // Default mode is From URI: raw config textarea is visible immediately and IngressConfigForm is hidden
    expect(within(dialog).getByRole('radio', { name: 'From URI' })).toHaveAttribute('aria-checked', 'true');
    expect(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i)).toBeVisible();
    expect(within(dialog).queryByLabelText(/Host \/ IP/i)).not.toBeInTheDocument();

    // Paste a SOCKS5 URI with fragment and switch to Manual Config -> fields are populated
    await user.type(
      within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i),
      'socks5://198.51.100.40:1080#my-socks-gw',
    );
    await user.click(within(dialog).getByRole('radio', { name: 'Manual Config' }));
    expect(within(dialog).getByLabelText(/Host \/ IP/i)).toHaveValue('198.51.100.40');
    expect(within(dialog).getByLabelText(/^Port/i)).toHaveValue('1080');

    // Edit port in Manual Config and submit directly without needing an intermediate Apply click
    const portInput = within(dialog).getByLabelText(/^Port/i);
    await user.clear(portInput);
    await user.type(portInput, '1081');
    await user.click(within(dialog).getByRole('button', { name: 'Create Gateway' }));

    await waitFor(() =>
      expect(createSpy).toHaveBeenCalledWith({
        name: 'my-socks-gw',
        raw_config: 'socks5://198.51.100.40:1081',
      }),
    );
  });

  it('runs pre-save Probe inside GatewayFormDrawer for create (dry-run) and edit (saved vs replacement) modes', async () => {
    const user = userEvent.setup({ delay: null });
    writeProbePreferences({ nodeId: 1, probeUrl: 'https://probe.example.com/ip' });
    const existingGw = makeGateway(5, 'vless');
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: [existingGw] });

    const probeRawSpy = vi
      .spyOn(gatewaysApi, 'probeRaw')
      .mockResolvedValueOnce({
        ok: true,
        rtt_ms: 33,
        egress_ip: '203.0.113.88',
        probed_at: '2026-12-01T00:10:00Z',
      })
      .mockResolvedValueOnce({
        ok: false,
        rtt_ms: 1400,
        error: 'tls handshake timeout',
        probed_at: '2026-12-01T00:11:00Z',
      });
    const probeSavedSpy = vi.spyOn(gatewaysApi, 'probe').mockResolvedValue({
      ok: true,
      rtt_ms: 19,
      egress_ip: '198.51.100.15',
      probed_at: '2026-12-01T00:12:00Z',
    });

    renderWithProviders(<GatewaysPage />, { initialEntries: ['/gateways'] });

    // 1. Create mode: empty probe shows validation error; valid URI calls probeRaw
    await user.click(await screen.findByRole('button', { name: /Add Gateway/i }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Probe' }));
    expect(
      within(dialog).getByText('Proxy URI or WireGuard INI configuration is required.'),
    ).toBeInTheDocument();
    expect(probeRawSpy).not.toHaveBeenCalled();

    const rawBox = within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i);
    await user.type(rawBox, 'socks5://203.0.113.88:1080');
    await user.click(within(dialog).getByRole('button', { name: 'Probe' }));

    await waitFor(() =>
      expect(probeRawSpy).toHaveBeenCalledWith({
        raw_config: 'socks5://203.0.113.88:1080',
        node_id: 1,
        probe_url: 'https://probe.example.com/ip',
      }),
    );
    const resultCard = await within(dialog).findByTestId('gateway-probe-result');
    expect(resultCard).toHaveTextContent('Probe Succeeded');
    expect(resultCard).toHaveTextContent('33 ms');
    expect(resultCard).toHaveTextContent('203.0.113.88');

    // Editing raw config clears stale probe result; next probe can report ok:false inline
    await user.type(rawBox, '#edited');
    expect(within(dialog).queryByTestId('gateway-probe-result')).not.toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Probe' }));
    const failCard = await within(dialog).findByTestId('gateway-probe-error');
    expect(failCard).toHaveTextContent('tls handshake timeout');

    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await user.click(within(dialog).getByRole('button', { name: 'Discard Changes' }));

    // 2. Read-only detail -> Edit transition: clicking gateway row opens read-only drawer, then Edit opens edit dialog where blank replacement config probes saved gateway ID
    const table = await screen.findByRole('table');
    const gwRow = within(table).getByText('gw-vless-5').closest('tr')!;
    expect(within(gwRow).getByRole('button', { name: 'Edit' })).toBeInTheDocument();
    expect(within(gwRow).getByRole('button', { name: 'Probe' })).toBeInTheDocument();
    expect(within(gwRow).getByRole('button', { name: 'Delete' })).toBeInTheDocument();
    await user.click(within(gwRow).getByText('gw-vless-5'));
    expect(await screen.findByTestId('gateway-detail-drawer')).toBeInTheDocument();
    await user.click(screen.getByTestId('gateway-detail-edit-button'));
    const editDialog = await screen.findByRole('dialog');
    await user.click(within(editDialog).getByRole('button', { name: 'Probe' }));

    await waitFor(() =>
      expect(probeSavedSpy).toHaveBeenCalledWith(5, {
        node_id: 1,
        probe_url: 'https://probe.example.com/ip',
      }),
    );
    expect(await within(editDialog).findByTestId('gateway-probe-result')).toHaveTextContent('198.51.100.15');
  });

  it('allows switching Manual Config -> From URI freely across protocols/transports, preserves raw URI unedited, and resets dirty on clear', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: [] });
    const rawWithExtras =
      'vless://11111111-2222-4333-8444-555555555555@198.51.100.40:443?type=xhttp&security=tls&sni=up.example.com&mode=packet-up#edge-raw';
    const probeRawSpy = vi.spyOn(gatewaysApi, 'probeRaw').mockResolvedValue({
      ok: true,
      rtt_ms: 22,
      egress_ip: '198.51.100.40',
      probed_at: '2026-12-01T00:15:00Z',
    });
    const createSpy = vi.spyOn(gatewaysApi, 'create').mockResolvedValue(makeGateway(22, 'vless'));

    renderWithProviders(<GatewaysPage />, { initialEntries: ['/gateways'] });

    const addButtons = await screen.findAllByRole('button', { name: /Add Gateway/i });
    await user.click(addButtons[0]!);
    const dialog = await screen.findByRole('dialog');

    // Switching protocols / transport in Manual Config without filling Host/Port must switch back to From URI cleanly without error
    await user.click(within(dialog).getByRole('radio', { name: 'Manual Config' }));
    await user.click(within(dialog).getByRole('radio', { name: 'WireGuard' }));
    await user.click(within(dialog).getByRole('radio', { name: 'VLESS' }));
    await selectRadixOption(user, within(dialog).getByLabelText('Transport'), 'ws');
    await user.click(within(dialog).getByRole('radio', { name: 'From URI' }));
    expect(within(dialog).getByRole('radio', { name: 'From URI' })).toHaveAttribute('aria-checked', 'true');
    expect(within(dialog).queryByText('Target host is required.')).not.toBeInTheDocument();
    expect(within(dialog).queryByText(/Incomplete manual fields/i)).not.toBeInTheDocument();

    const rawBox = within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i);
    await user.click(rawBox);
    await user.paste(rawWithExtras);

    // Switch to Manual Config without editing fields -> partial sync notice shown, Probe still uses exact rawWithExtras
    await user.click(within(dialog).getByRole('radio', { name: 'Manual Config' }));
    expect(within(dialog).getByText(/will be omitted if you edit fields here/i)).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Probe' }));
    await waitFor(() => expect(probeRawSpy).toHaveBeenCalledWith({ raw_config: rawWithExtras }));

    // Clear Host field: Probe validates inline, while switching back to From URI never traps the user
    const hostInput = within(dialog).getByLabelText(/Host \/ IP/i);
    await user.clear(hostInput);
    await user.click(within(dialog).getByRole('button', { name: 'Probe' }));
    expect(within(dialog).getByText('Target host is required.')).toBeInTheDocument();

    await user.click(within(dialog).getByRole('radio', { name: 'From URI' }));
    expect(within(dialog).getByRole('radio', { name: 'From URI' })).toHaveAttribute('aria-checked', 'true');
    expect(within(dialog).getByText(/Incomplete manual fields were not converted/i)).toBeInTheDocument();
    expect(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i)).toHaveValue(rawWithExtras);

    // Clear URI & name -> Cancel closes cleanly without dirty confirm
    await user.clear(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i));
    await user.clear(within(dialog).getByLabelText(/Display Name/i));
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByText(/You have unsaved changes/i)).not.toBeInTheDocument();

    // Open again, verify unedited Manual submit preserves rawWithExtras verbatim
    const addButtons2 = await screen.findAllByRole('button', { name: /Add Gateway/i });
    await user.click(addButtons2[0]!);
    const dialog2 = await screen.findByRole('dialog');
    const rawBox2 = within(dialog2).getByLabelText(/Raw Proxy URI or WireGuard INI/i);
    await user.click(rawBox2);
    await user.paste(rawWithExtras);
    await user.click(within(dialog2).getByRole('radio', { name: 'Manual Config' }));
    await user.click(within(dialog2).getByRole('button', { name: 'Create Gateway' }));
    await waitFor(() =>
      expect(createSpy).toHaveBeenCalledWith({
        name: undefined,
        raw_config: rawWithExtras,
      }),
    );
  });

  it('formats IPv6 gateway endpoints with RFC 3986 brackets in table, mobile card, edit drawer, and update toast', async () => {
    const user = userEvent.setup({ delay: null });
    const ipv6Gateway = makeGateway(9, 'vless', {
      name: 'gw-ipv6-edge',
      summary: {
        host: '2001:db8::55',
        port: 443,
        protocol: 'vless',
        security: 'reality',
        transport: 'tcp',
        sni: 'edge.example.com',
      },
    });
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: [ipv6Gateway] });
    vi.spyOn(gatewaysApi, 'patch').mockResolvedValue({
      ...ipv6Gateway,
      name: 'gw-ipv6-renamed',
    });

    const desktopView = renderWithProviders(<GatewaysPage />, { initialEntries: ['/gateways'] });

    const table = await screen.findByRole('table');
    expect(within(table).getByText('[2001:db8::55]:443')).toBeInTheDocument();

    await user.click(within(table).getByText('gw-ipv6-edge'));
    const detailDrawer = await screen.findByTestId('gateway-detail-drawer');
    expect(within(detailDrawer).getByText('[2001:db8::55]:443')).toBeInTheDocument();
    await user.click(screen.getByTestId('gateway-detail-edit-button'));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('[2001:db8::55]:443')).toBeInTheDocument();

    const nameInput = within(dialog).getByLabelText(/Display Name/i);
    await user.clear(nameInput);
    await user.type(nameInput, 'gw-ipv6-renamed');
    await user.click(within(dialog).getByRole('button', { name: /Save/i }));

    expect(await screen.findByText('VLESS · [2001:db8::55]:443')).toBeInTheDocument();
    desktopView.unmount();

    const restoreMedia = mockMatchMedia(true);
    try {
      renderWithProviders(<GatewaysPage />, { initialEntries: ['/gateways'] });
      const mobileCard = await screen.findByTestId('gateway-mobile-card-9');
      expect(within(mobileCard).getByText('[2001:db8::55]:443')).toBeInTheDocument();
    } finally {
      restoreMedia();
    }
  });
});
