import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  AddNodeDrawer,
  NodeChainsAndTopologyTab,
  NodeConnectionBadge,
  NodeDetailHeader,
  NodesTable,
  getNodeAgentStatus,
  getNodeAttentionMessage,
  getNodeHealthDisplay,
  nodeNeedsAttention,
  nodesApi,
} from '@/modules/nodes';
import { providersApi } from '@/modules/providers';
import { makeNode, makeNodeDetail, renderWithProviders } from './testHelpers';

describe('Reverse tunnel UI & onboarding', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [] });
  });

  it('defaults AddNodeDrawer to reverse tunnel when tunnel_enabled is true and generates/revokes join command', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'listJoinTokens').mockResolvedValue({
      items: [],
      total: 0,
      tunnel_enabled: true,
      server_url: 'tls://tunnel.example.com:9443',
      ca_sha256: '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
    });
    const createSpy = vi.spyOn(nodesApi, 'createJoinToken').mockResolvedValue({
      id: 42,
      token: 'wgj_test_token',
      node_name: 'edge-rev-01',
      server_url: 'tls://tunnel.example.com:9443',
      ca_sha256: '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
      join_command:
        'waygate-agent join --server tls://tunnel.example.com:9443 --token wgj_test_token --ca-sha256 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef --name edge-rev-01',
      tunnel_enabled: true,
      expires_at: new Date(Date.now() + 15 * 60_000).toISOString(),
      created_at: new Date().toISOString(),
    });
    const revokeSpy = vi.spyOn(nodesApi, 'revokeJoinToken').mockResolvedValue({ ok: true });

    const { wrapper } = renderWithProviders(<AddNodeDrawer open onOpenChange={() => {}} />);
    render(wrapper);

    expect(await screen.findByTestId('reverse-tunnel-join-section')).toBeInTheDocument();

    await user.type(screen.getByLabelText(/Node Name/i), 'edge-rev-01');
    await user.click(screen.getByTestId('generate-join-command-btn'));

    expect(createSpy).toHaveBeenCalledWith({ node_name: 'edge-rev-01', ttl_minutes: 15 });
    expect(await screen.findByTestId('reverse-join-command-box')).toBeInTheDocument();
    expect(screen.getByTestId('reverse-join-command-text')).toHaveTextContent('waygate-agent join');

    await user.click(screen.getByTestId('revoke-join-token-btn'));
    expect(revokeSpy).toHaveBeenCalledWith(42);
    expect(screen.queryByTestId('reverse-join-command-box')).not.toBeInTheDocument();

    // Switching to Direct connection reveals legacy agent_addr form.
    await user.click(screen.getByRole('radio', { name: /Direct connection/i }));
    expect(screen.getByLabelText(/mTLS Agent Address/i)).toBeInTheDocument();
  });

  it('toggles between CLI and Cloud-Init output in AddNodeDrawer and copies the active snippet', async () => {
    const user = userEvent.setup();
    const caSha = '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';
    vi.spyOn(nodesApi, 'listJoinTokens').mockResolvedValue({
      items: [],
      total: 0,
      tunnel_enabled: true,
      server_url: 'tls://tunnel.example.com:9443',
      ca_sha256: caSha,
    });
    vi.spyOn(nodesApi, 'createJoinToken').mockResolvedValue({
      id: 99,
      token: 'wgj_cloud_init_test_token',
      node_name: 'edge-ci-01',
      server_url: 'tls://tunnel.example.com:9443',
      ca_sha256: caSha,
      join_command: `waygate-agent join --server tls://tunnel.example.com:9443 --token wgj_cloud_init_test_token --ca-sha256 ${caSha} --name edge-ci-01`,
      tunnel_enabled: true,
      expires_at: new Date(Date.now() + 15 * 60_000).toISOString(),
      created_at: new Date().toISOString(),
    });

    const writeText = vi.fn().mockResolvedValue(undefined);
    const origClipboard = navigator.clipboard;
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    });

    try {
      const { wrapper } = renderWithProviders(<AddNodeDrawer open onOpenChange={() => {}} />);
      render(wrapper);

      expect(await screen.findByTestId('reverse-tunnel-join-section')).toBeInTheDocument();
      await user.type(screen.getByLabelText(/Node Name/i), 'edge-ci-01');
      await user.click(screen.getByTestId('generate-join-command-btn'));

      await screen.findByTestId('reverse-join-command-box');
      expect(screen.getByTestId('reverse-join-command-text')).toHaveAttribute('data-format', 'cli');
      expect(screen.getByTestId('reverse-join-command-text')).toHaveTextContent('waygate-agent join');

      // Copy in CLI mode writes CLI command.
      await user.click(screen.getByTestId('copy-join-command-btn'));
      expect(writeText).toHaveBeenLastCalledWith(
        `waygate-agent join --server tls://tunnel.example.com:9443 --token wgj_cloud_init_test_token --ca-sha256 ${caSha} --name edge-ci-01`,
      );
      expect(await screen.findByTestId('copy-join-command-btn')).toHaveTextContent('Copied');

      // Switch to Cloud-Init: resets Copied state, renders pre-filled #cloud-config without --token CLI arg.
      await user.click(screen.getByRole('radio', { name: 'Cloud-Init' }));
      const codeEl = screen.getByTestId('reverse-join-command-text');
      expect(codeEl).toHaveAttribute('data-format', 'cloud-init');
      expect(codeEl.textContent).toMatch(/^#cloud-config\n/);
      expect(codeEl.textContent).toContain("WAYGATE_JOIN_TOKEN='wgj_cloud_init_test_token'");
      expect(codeEl.textContent).toContain("--server 'tls://tunnel.example.com:9443'");
      expect(codeEl.textContent).toContain(`--ca-sha256 '${caSha}'`);
      expect(codeEl.textContent).toContain("--name 'edge-ci-01'");
      expect(codeEl.textContent).not.toContain('--token ');
      expect(screen.getByTestId('copy-join-command-btn')).toHaveTextContent('Copy cloud-init');

      // Copy in Cloud-Init mode writes the #cloud-config YAML.
      await user.click(screen.getByTestId('copy-join-command-btn'));
      const copiedYaml = writeText.mock.calls.at(-1)?.[0] as string;
      expect(copiedYaml).toMatch(/^#cloud-config\n/);
      expect(copiedYaml).toContain("WAYGATE_JOIN_TOKEN='wgj_cloud_init_test_token'");
      expect(await screen.findByTestId('copy-join-command-btn')).toHaveTextContent('Copied');

      // Switching back to CLI restores CLI command and copy label.
      await user.click(screen.getByRole('radio', { name: 'CLI' }));
      expect(screen.getByTestId('reverse-join-command-text')).toHaveAttribute('data-format', 'cli');
      expect(screen.getByTestId('copy-join-command-btn')).toHaveTextContent('Copy command');
    } finally {
      Object.defineProperty(navigator, 'clipboard', { configurable: true, value: origClipboard });
    }
  });

  it('ignores stale clipboard resolution when switching from CLI to Cloud-Init mid-copy', async () => {
    const user = userEvent.setup();
    const caSha = '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';
    vi.spyOn(nodesApi, 'listJoinTokens').mockResolvedValue({
      items: [],
      total: 0,
      tunnel_enabled: true,
      server_url: 'tls://tunnel.example.com:9443',
      ca_sha256: caSha,
    });
    vi.spyOn(nodesApi, 'createJoinToken').mockResolvedValue({
      id: 101,
      token: 'wgj_stale_copy_test',
      node_name: 'edge-race-01',
      server_url: 'tls://tunnel.example.com:9443',
      ca_sha256: caSha,
      join_command: `waygate-agent join --server tls://tunnel.example.com:9443 --token wgj_stale_copy_test --ca-sha256 ${caSha}`,
      tunnel_enabled: true,
      expires_at: new Date(Date.now() + 15 * 60_000).toISOString(),
      created_at: new Date().toISOString(),
    });

    let resolveCopy!: () => void;
    const writeText = vi.fn().mockImplementation(
      () =>
        new Promise<void>((resolve) => {
          resolveCopy = resolve;
        }),
    );
    const origClipboard = navigator.clipboard;
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    });

    try {
      const { wrapper } = renderWithProviders(<AddNodeDrawer open onOpenChange={() => {}} />);
      render(wrapper);

      await screen.findByTestId('reverse-tunnel-join-section');
      await user.click(screen.getByTestId('generate-join-command-btn'));
      await screen.findByTestId('reverse-join-command-box');

      // Start CLI copy (remains pending), then switch to Cloud-Init before it resolves.
      await user.click(screen.getByTestId('copy-join-command-btn'));
      await user.click(screen.getByRole('radio', { name: 'Cloud-Init' }));
      expect(screen.getByTestId('copy-join-command-btn')).toHaveTextContent('Copy cloud-init');

      resolveCopy();
      await Promise.resolve();
      await Promise.resolve();
      expect(screen.getByTestId('copy-join-command-btn')).toHaveTextContent('Copy cloud-init');
    } finally {
      Object.defineProperty(navigator, 'clipboard', { configurable: true, value: origClipboard });
    }
  });

  it('computes agent status and renders NodeConnectionBadge for reverse connected/disconnected and direct nodes', () => {
    const connectedRev = makeNode({
      id: 10,
      name: 'rev-connected',
      connection_mode: 'reverse',
      agent_addr: '',
      last_seen_at: null,
      tunnel: { connected: true, transport: 'wss', remote_addr: '198.51.100.10', uptime_sec: 7260 },
    });
    expect(getNodeAgentStatus(connectedRev).status).toBe('online');

    const disconnectedRev = makeNode({
      id: 11,
      name: 'rev-offline',
      connection_mode: 'reverse',
      agent_addr: '',
      last_seen_at: '2026-12-05T10:00:00Z',
      tunnel: { connected: false, uptime_sec: 0 },
    });
    expect(getNodeAgentStatus(disconnectedRev).status).toBe('offline');

    const { wrapper } = renderWithProviders(
      <div>
        <NodeConnectionBadge node={connectedRev} />
        <NodeConnectionBadge node={disconnectedRev} />
      </div>,
    );
    render(wrapper);

    expect(screen.getByTestId('node-conn-mode-10')).toHaveTextContent(/Reverse · WSS/);
    expect(screen.getByTestId('node-tunnel-uptime-10')).toHaveTextContent('Up 2h 1m');
    expect(screen.getByTestId('node-conn-mode-11')).toHaveTextContent(/Tunnel Disconnected/);
    expect(getNodeHealthDisplay(disconnectedRev).status).toBe('unreachable');
    expect(nodeNeedsAttention(disconnectedRev)).toBe(true);
    expect(nodeNeedsAttention(connectedRev)).toBe(false);
  });

  it('allows editing and saving a reverse-tunnel node with empty agent_addr in NodeChainsAndTopologyTab', async () => {
    const user = userEvent.setup();
    const revNode = makeNode({
      id: 21,
      name: 'rev-edge-edit',
      connection_mode: 'reverse',
      agent_id: 'agent-0123456789abcdef',
      agent_addr: '',
      public_ipv4: '',
      tunnel: { connected: true, transport: 'mtls', remote_addr: '198.51.100.21', uptime_sec: 120 },
    });
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue({
      ...revNode,
      public_ipv4: '198.51.100.21',
    });

    const { wrapper } = renderWithProviders(<NodeChainsAndTopologyTab node={revNode} chains={[]} />);
    render(wrapper);

    // Reverse nodes show read-only agent_id rather than requiring agent_addr.
    expect(screen.getByDisplayValue('agent-0123456789abcdef')).toBeDisabled();

    await user.type(screen.getByLabelText(/Public IPv4/i), '198.51.100.21');
    await user.click(screen.getByRole('button', { name: /Save Settings/i }));

    expect(patchSpy).toHaveBeenCalledWith(
      21,
      expect.objectContaining({
        name: 'rev-edge-edit',
        public_ipv4: '198.51.100.21',
      }),
    );
    expect(patchSpy.mock.calls[0]?.[1]).not.toHaveProperty('agent_addr');
  });

  it('handles unavailable or rejected clipboard gracefully without falsely showing Copied', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'listJoinTokens').mockResolvedValue({
      items: [],
      total: 0,
      tunnel_enabled: true,
      server_url: 'tls://tunnel.example.com:9443',
      ca_sha256: '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
    });
    vi.spyOn(nodesApi, 'createJoinToken').mockResolvedValue({
      id: 77,
      token: 'wgj_clip_test',
      node_name: '',
      server_url: 'tls://tunnel.example.com:9443',
      ca_sha256: '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
      join_command: 'waygate-agent join --server tls://tunnel.example.com:9443 --token wgj_clip_test',
      tunnel_enabled: true,
      expires_at: new Date(Date.now() + 15 * 60_000).toISOString(),
      created_at: new Date().toISOString(),
    });
    const origClipboard = navigator.clipboard;
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText: vi.fn().mockRejectedValue(new Error('denied')) },
    });
    try {
      const { wrapper } = renderWithProviders(<AddNodeDrawer open onOpenChange={() => {}} />);
      render(wrapper);
      expect(await screen.findByTestId('reverse-tunnel-join-section')).toBeInTheDocument();
      await user.click(screen.getByTestId('generate-join-command-btn'));
      await screen.findByTestId('reverse-join-command-box');
      await user.click(screen.getByTestId('copy-join-command-btn'));
      expect(await screen.findByText(/Clipboard is unavailable/i)).toBeInTheDocument();
      expect(screen.getByTestId('copy-join-command-btn')).toHaveTextContent(/Copy command/i);
    } finally {
      Object.defineProperty(navigator, 'clipboard', { configurable: true, value: origClipboard });
    }
  });

  it('renders localized disconnected fallback instead of an empty error badge/banner when a reverse node is offline with blank last_error', () => {
    const disconnectedNoErr = makeNode({
      id: 31,
      name: 'rev-offline-blank',
      connection_mode: 'reverse',
      agent_addr: '',
      last_seen_at: '2026-12-05T10:00:00Z',
      last_error: '',
      tunnel: { connected: false, transport: 'wss', uptime_sec: 0 },
    });
    const disconnectedWithErr = makeNode({
      id: 32,
      name: 'rev-offline-err',
      connection_mode: 'reverse',
      agent_addr: '',
      last_seen_at: '2026-12-05T10:00:00Z',
      last_error: 'yamux keepalive timeout',
      tunnel: { connected: false, transport: 'mtls', uptime_sec: 0 },
    });

    const { wrapper: tableWrapper } = renderWithProviders(
      <NodesTable
        nodes={[disconnectedNoErr, disconnectedWithErr]}
        loading={false}
        error={null}
        onRetry={() => {}}
        counts={{ total: 2, online: 0, enabled: 2, disabled: 0, attention: 2 }}
        filter="all"
        onFilterChange={() => {}}
        coreFilter="all"
        onCoreFilterChange={() => {}}
        search=""
        onSearchChange={() => {}}
        isFiltered={false}
        onClearFilters={() => {}}
        onAddNode={() => {}}
        pendingActionNodeId={null}
        onSync={() => {}}
        onRestart={() => {}}
        onToggleEnabled={() => {}}
        onDelete={() => {}}
      />,
    );
    const { unmount } = render(tableWrapper);

    // Desktop row: renders localized fallback when last_error is empty, and preserves explicit last_error.
    const table = screen.getByRole('table');
    const blankRow = within(table).getByText('rev-offline-blank').closest('tr');
    expect(blankRow).not.toBeNull();
    expect(within(blankRow!).getByText('Tunnel Disconnected')).toBeInTheDocument();

    const errRow = within(table).getByText('rev-offline-err').closest('tr');
    expect(errRow).not.toBeNull();
    expect(within(errRow!).getByText('yamux keepalive timeout')).toBeInTheDocument();

    // Mobile card: renders non-empty localized fallback in status pill when last_error is empty.
    const mobileBlankCard = screen.getByTestId('mobile-node-card-31');
    expect(within(mobileBlankCard).getByRole('status')).toHaveTextContent('Tunnel Disconnected');

    const mobileErrCard = screen.getByTestId('mobile-node-card-32');
    expect(within(mobileErrCard).getByRole('status')).toHaveTextContent('yamux keepalive timeout');

    unmount();

    // NodeDetailHeader (EN): renders InlineAlertBanner with localized fallback instead of empty message.
    const { wrapper: headerWrapper } = renderWithProviders(
      <NodeDetailHeader detail={makeNodeDetail({ node: disconnectedNoErr })} />,
    );
    const { unmount: unmountHeader } = render(headerWrapper);
    const alertBanner = screen.getByRole('alert');
    expect(alertBanner).toHaveTextContent('Tunnel Disconnected');
    unmountHeader();

    // NodeDetailHeader (RU): renders localized Russian fallback message.
    const { wrapper: ruHeaderWrapper } = renderWithProviders(
      <NodeDetailHeader detail={makeNodeDetail({ node: disconnectedNoErr })} />,
      { lang: 'ru' },
    );
    const { unmount: unmountRuHeader } = render(ruHeaderWrapper);
    expect(screen.getByRole('alert')).toHaveTextContent('Туннель отключён');
    unmountRuHeader();

    // Direct node with whitespace-only last_error must NOT trigger attention or render "Tunnel Disconnected".
    const directWhitespaceErr = makeNode({
      id: 33,
      name: 'direct-ws-err',
      connection_mode: 'direct',
      agent_addr: '10.250.0.33:9223',
      last_seen_at: '2026-12-05T10:00:00Z',
      last_error: '   ',
    });
    expect(nodeNeedsAttention(directWhitespaceErr)).toBe(false);
    expect(getNodeAttentionMessage(directWhitespaceErr, 'Tunnel Disconnected')).toBe('');
    const { wrapper: directHeaderWrapper } = renderWithProviders(
      <NodeDetailHeader detail={makeNodeDetail({ node: directWhitespaceErr })} />,
    );
    render(directHeaderWrapper);
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });
});
