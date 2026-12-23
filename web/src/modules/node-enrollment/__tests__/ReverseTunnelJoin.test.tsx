import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { AddNodeDrawer, ReverseTunnelJoinSection } from '@/modules/node-enrollment';
import {
  EditNodeDrawer,
  NodeConnectionBadge,
  NodeDetailNotices,
  NodesTable,
  getNodeAgentStatus,
  getNodeAttentionMessage,
  getNodeHealthDisplay,
  nodeNeedsAttention,
  nodesApi,
} from '@/modules/nodes';
import { providersApi } from '@/modules/providers';
import { mockMatchMedia } from '@/test/testUtils';
import { formatJoinCommandMultiline } from '../model/joinCommandFormat';
import { makeNode, makeNodeDetail, renderWithProviders } from '@/test/nodeTestHelpers';

describe('Reverse tunnel UI & onboarding', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [] });
  });

  it('defaults AddNodeDrawer to reverse tunnel when tunnel_enabled is true and generates/revokes join command', async () => {
    const user = userEvent.setup({ delay: null });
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
        "curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | sudo WAYGATE_JOIN_TOKEN='wgj_test_token' sh -s -- --server 'tls://tunnel.example.com:9443' --ca-sha256 '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef' --name 'edge-rev-01'",
      manual_join_command:
        "WAYGATE_JOIN_TOKEN='wgj_test_token' waygate-agent join --server 'tls://tunnel.example.com:9443' --ca-sha256 '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef' --name 'edge-rev-01'",
      tunnel_enabled: true,
      expires_at: new Date(Date.now() + 15 * 60_000).toISOString(),
      created_at: new Date().toISOString(),
    });
    const revokeSpy = vi.spyOn(nodesApi, 'revokeJoinToken').mockResolvedValue({ ok: true });

    const onOpenChange = vi.fn();
    const { wrapper } = renderWithProviders(<AddNodeDrawer open onOpenChange={onOpenChange} />);
    render(wrapper);

    expect(await screen.findByTestId('reverse-tunnel-join-section')).toBeInTheDocument();

    await user.type(screen.getByLabelText(/Node Name/i), 'edge-rev-01');
    await user.click(screen.getByTestId('generate-join-command-btn'));

    expect(createSpy).toHaveBeenCalledWith({
      node_name: 'edge-rev-01',
      ttl_minutes: 15,
      enabled: true,
    });
    // Generating closes the creation dialog and opens the dedicated Node Join Command modal
    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(await screen.findByRole('heading', { name: 'Node Join Command' })).toBeInTheDocument();
    expect(screen.getByTestId('reverse-join-command-box')).toBeInTheDocument();
    expect(screen.getByTestId('reverse-join-command-text')).toHaveTextContent('install-agent.sh');
    expect(screen.getByTestId('reverse-join-command-text')).not.toHaveTextContent('--token');
    const manualToggle = screen.getByTestId('toggle-manual-join-command-btn');
    expect(manualToggle).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByTestId('manual-join-command-text')).not.toBeInTheDocument();
    await user.click(manualToggle);
    expect(manualToggle).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByTestId('manual-join-command-text')).toHaveTextContent('waygate-agent join');
    expect(screen.getByTestId('manual-join-command-text')).not.toHaveTextContent('--token');
    expect(screen.queryByTestId('reverse-tunnel-join-section')).not.toBeInTheDocument();

    await user.click(screen.getByTestId('revoke-join-token-btn'));
    expect(revokeSpy).toHaveBeenCalledWith(42);
    expect(screen.queryByTestId('reverse-join-command-box')).not.toBeInTheDocument();

    // Switching to Direct connection reveals legacy agent_addr form.
    await user.click(screen.getByRole('radio', { name: /Direct connection/i }));
    expect(screen.getByLabelText(/mTLS Agent Address/i)).toBeInTheDocument();
  });

  it('keeps One-Command node settings & providers collapsed by default and surfaces configured presets on generate', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'listJoinTokens').mockResolvedValue({
      items: [],
      total: 0,
      tunnel_enabled: true,
      server_url: 'tls://tunnel.example.com:9443',
      ca_sha256: '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
    });
    const createSpy = vi.spyOn(nodesApi, 'createJoinToken').mockResolvedValue({
      id: 43,
      token: 'wgj_preset_token',
      node_name: 'edge-rev-02',
      server_url: 'tls://tunnel.example.com:9443',
      ca_sha256: '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
      join_command:
        "curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | sudo WAYGATE_JOIN_TOKEN='wgj_preset_token' sh -s -- --server 'tls://tunnel.example.com:9443' --ca-sha256 '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef'",
      manual_join_command:
        "WAYGATE_JOIN_TOKEN='wgj_preset_token' waygate-agent join --server 'tls://tunnel.example.com:9443' --ca-sha256 '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef'",
      tunnel_enabled: true,
      expires_at: new Date(Date.now() + 15 * 60_000).toISOString(),
      created_at: new Date().toISOString(),
    });

    const { wrapper } = renderWithProviders(<AddNodeDrawer open onOpenChange={() => {}} />);
    render(wrapper);

    const toggle = await screen.findByTestId('node-settings-toggle');
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByLabelText(/^Host Label/i)).not.toBeInTheDocument();

    await user.type(screen.getByLabelText(/Node Name/i), 'edge-rev-02');
    await user.click(toggle);
    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    await user.type(screen.getByLabelText(/^Host Label/i), 'DE Reverse');
    await user.type(screen.getByLabelText(/Public Hostname/i), 'rev-de.example.com');
    await user.type(screen.getByLabelText(/Public IPv4/i), '198.51.100.44');
    await user.type(screen.getByLabelText(/Public IPv6/i), '2001:db8::44');

    expect(toggle).toHaveTextContent('4 configured');

    // Switching One-command -> Direct -> One-command preserves shared fields and expanded state.
    await user.click(screen.getByRole('radio', { name: /Direct connection/i }));
    expect(screen.getByLabelText(/Node Name/i)).toHaveValue('edge-rev-02');
    expect(screen.getByLabelText(/^Host Label/i)).toHaveValue('DE Reverse');
    expect(screen.getByLabelText(/Public Hostname/i)).toHaveValue('rev-de.example.com');
    expect(screen.getByLabelText(/Public IPv4/i)).toHaveValue('198.51.100.44');
    expect(screen.getByLabelText(/Public IPv6/i)).toHaveValue('2001:db8::44');
    await user.click(screen.getByRole('radio', { name: /One-command join/i }));

    // Dirty guard protects filled One-command presets on Cancel until user confirms or keeps editing.
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByRole('alert')).toHaveTextContent(/unsaved changes/i);
    await user.click(screen.getByRole('button', { name: 'Keep Editing' }));

    await user.click(screen.getByTestId('generate-join-command-btn'));
    expect(createSpy).toHaveBeenCalledWith({
      node_name: 'edge-rev-02',
      ttl_minutes: 15,
      host_label_base: 'DE Reverse',
      public_domain: 'rev-de.example.com',
      public_ipv4: '198.51.100.44',
      public_ipv6: '2001:db8::44',
      enabled: true,
    });
    const summary = await screen.findByTestId('reverse-join-preset-summary');
    expect(summary).toHaveTextContent('Label: DE Reverse');
    expect(summary).toHaveTextContent('Domain: rev-de.example.com');
    expect(summary).toHaveTextContent('IPv4: 198.51.100.44');
    expect(summary).toHaveTextContent('IPv6: 2001:db8::44');
  });

  it('auto-fills empty Public IPv4, Public IPv6, and Private IP from Check Agent even when a DNS provider is bound', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'listJoinTokens').mockResolvedValue({
      items: [],
      total: 0,
      tunnel_enabled: false,
      server_url: '',
      ca_sha256: '',
    });
    vi.spyOn(providersApi, 'list').mockResolvedValue({
      items: [
        {
          id: 2,
          name: 'cf-dns',
          kind: 'cloudflare',
          category: 'dns',
          configured_keys: ['api_token'],
          public_config: {},
          created_at: '2026-12-01T00:00:00Z',
          updated_at: '2026-12-01T00:00:00Z',
        },
      ],
    });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({
      items: [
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
          node_fields: [],
        },
      ],
    });
    vi.spyOn(providersApi, 'listZones').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'probeAgent').mockResolvedValue({
      agent_addr: '10.250.0.77:9223',
      reachable: true,
      agent_version: '0.3.2',
      hostname: 'edge-host',
      os: 'linux',
      arch: 'amd64',
      distro: 'Ubuntu 24.04',
      core_type: 'none',
      core_configured: false,
      core_running: false,
      installed_cores: [],
      detected_ipv4: '198.51.100.77',
      detected_ipv6: '2001:db8::77',
      detected_wg_ip: '10.250.0.77',
    });

    const { wrapper } = renderWithProviders(<AddNodeDrawer open onOpenChange={() => {}} />);
    render(wrapper);

    await waitFor(() => expect(screen.getByTestId('add-node-bind-provider-btn')).toBeEnabled());
    await user.click(screen.getByTestId('add-node-bind-provider-btn'));
    await user.click(await screen.findByRole('menuitem', { name: /cf-dns/i }));

    await user.type(screen.getByLabelText(/mTLS Agent Address/i), '10.250.0.77:9223');
    await user.click(screen.getByRole('button', { name: 'Check Agent' }));

    const probeBox = await screen.findByTestId('agent-probe-result');
    expect(probeBox).toHaveTextContent('Public IPv4');
    expect(probeBox).toHaveTextContent('Public IPv6');
    expect(probeBox).toHaveTextContent('Private / Overlay IP');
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

  it('allows editing and saving a reverse-tunnel node with empty agent_addr in EditNodeDrawer', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: [] });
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

    const { wrapper } = renderWithProviders(<EditNodeDrawer open onOpenChange={() => {}} node={revNode} />);
    render(wrapper);

    // Reverse nodes show read-only agent_id rather than requiring agent_addr.
    expect(screen.getByDisplayValue('agent-0123456789abcdef')).toBeDisabled();

    await user.type(screen.getByLabelText(/Public IPv4/i), '198.51.100.21');
    await user.click(screen.getByTestId('edit-node-save-btn'));

    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(
        21,
        expect.objectContaining({
          name: 'rev-edge-edit',
          public_ipv4: '198.51.100.21',
        }),
      ),
    );
    expect(patchSpy.mock.calls[0]?.[1]).not.toHaveProperty('agent_addr');
  });

  it('handles unavailable or rejected clipboard gracefully without falsely showing Copied', async () => {
    const user = userEvent.setup({ delay: null });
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
      join_command:
        "curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | sudo WAYGATE_JOIN_TOKEN='wgj_clip_test' sh -s -- --server 'tls://tunnel.example.com:9443' --ca-sha256 '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef'",
      manual_join_command:
        "WAYGATE_JOIN_TOKEN='wgj_clip_test' waygate-agent join --server 'tls://tunnel.example.com:9443' --ca-sha256 '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef'",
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
      const generateBtn = screen.getByTestId('generate-join-command-btn');
      await waitFor(() => expect(generateBtn).toBeEnabled());
      await user.click(generateBtn);
      await screen.findByTestId('reverse-join-command-box');
      await user.click(screen.getByTestId('copy-join-command-btn'));
      expect(await screen.findByText(/Clipboard is unavailable/i)).toBeInTheDocument();
      expect(screen.getByTestId('copy-join-command-btn')).toHaveTextContent(/Copy command/i);

      await user.click(screen.getByTestId('toggle-manual-join-command-btn'));
      await user.click(screen.getByTestId('copy-manual-join-command-btn'));
      expect(screen.getByTestId('copy-manual-join-command-btn')).toHaveTextContent(/Copy manual command/i);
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

    // Desktop row: renders compact Error trigger with full localized message accessible and copyable in popover.
    const table = screen.getByRole('table');
    const blankRow = within(table).getByText('rev-offline-blank').closest('tr');
    expect(blankRow).not.toBeNull();
    expect(within(blankRow!).getByTestId('node-error-trigger-31')).toHaveAttribute(
      'aria-label',
      'Error: Node error: Tunnel Disconnected',
    );

    const errRow = within(table).getByText('rev-offline-err').closest('tr');
    expect(errRow).not.toBeNull();
    expect(within(errRow!).getByTestId('node-error-trigger-32')).toHaveAttribute(
      'aria-label',
      'Error: Node error: yamux keepalive timeout',
    );

    unmount();

    // Mobile card: renders non-empty localized fallback in status pill when last_error is empty.
    const restoreMedia = mockMatchMedia(true);
    try {
      const { wrapper: mobileWrapper } = renderWithProviders(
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
      const { unmount: unmountMobile } = render(mobileWrapper);
      const mobileBlankCard = screen.getByTestId('mobile-node-card-31');
      expect(within(mobileBlankCard).getByRole('status')).toHaveTextContent('Tunnel Disconnected');
      const mobileErrCard = screen.getByTestId('mobile-node-card-32');
      expect(within(mobileErrCard).getByRole('status')).toHaveTextContent('yamux keepalive timeout');
      unmountMobile();
    } finally {
      restoreMedia();
    }

    // NodeDetailNotices (EN): renders InlineAlertBanner with localized fallback instead of empty message.
    const { wrapper: headerWrapper } = renderWithProviders(
      <NodeDetailNotices detail={makeNodeDetail({ node: disconnectedNoErr })} />,
    );
    const { unmount: unmountHeader } = render(headerWrapper);
    const alertBanner = screen.getByRole('alert');
    expect(alertBanner).toHaveTextContent('Tunnel Disconnected');
    unmountHeader();

    // NodeDetailNotices (RU): renders localized Russian fallback message.
    const { wrapper: ruHeaderWrapper } = renderWithProviders(
      <NodeDetailNotices detail={makeNodeDetail({ node: disconnectedNoErr })} />,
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
      <NodeDetailNotices detail={makeNodeDetail({ node: directWhitespaceErr })} />,
    );
    render(directHeaderWrapper);
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('renders plain user-facing reverse-tunnel onboarding copy without internal implementation jargon in EN and RU', () => {
    const generated = {
      id: 91,
      token: 'wgj_copy_check',
      node_name: 'edge-eu-01',
      server_url: 'tls://tunnel.example.com:9443',
      ca_sha256: '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
      join_command:
        "curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | sudo WAYGATE_JOIN_TOKEN='wgj_copy_check' sh -s -- --server 'tls://tunnel.example.com:9443' --ca-sha256 '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef'",
      manual_join_command:
        "WAYGATE_JOIN_TOKEN='wgj_copy_check' waygate-agent join --server 'tls://tunnel.example.com:9443' --ca-sha256 '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef'",
      tunnel_enabled: true,
      expires_at: new Date(Date.now() + 15 * 60_000).toISOString(),
      created_at: new Date().toISOString(),
    };

    const props = {
      tunnelEnabled: true,
      loadingStatus: false,
      nodeName: 'edge-eu-01',
      onNodeNameChange: () => {},
      ttlMinutes: '15',
      onTtlMinutesChange: () => {},
      generated,
      remainingSec: 600,
      isExpired: false,
      copied: false,
      error: null,
      isGenerating: false,
      isRevoking: false,
      onGenerate: () => {},
      onRevoke: () => {},
      onCopy: () => {},
    };

    for (const lang of ['en', 'ru'] as const) {
      const { wrapper } = renderWithProviders(<ReverseTunnelJoinSection {...props} />, { lang });
      const { unmount } = render(wrapper);
      const section = screen.getByTestId('reverse-tunnel-join-section');
      const toggle = screen.getByTestId('toggle-manual-join-command-btn');
      const text = `${section.textContent ?? ''} ${toggle.textContent ?? ''}`;

      expect(text).not.toMatch(/yamux/i);
      expect(text).not.toMatch(/mTLS 1\.3/i);
      expect(text).not.toMatch(/SHA-256/i);
      expect(text).not.toMatch(/\bCSR\b/);

      if (lang === 'en') {
        expect(text).toContain('encrypted reverse tunnel');
        expect(text).toContain('Single-use token. The node generates its key locally');
        expect(text).toContain('Already installed the agent?');
      } else {
        expect(text).toContain('зашифрованному обратному туннелю');
        expect(text).toContain('Одноразовый токен. Узел локально создаст ключ');
        expect(text).toContain('Агент уже установлен?');
      }
      unmount();
    }
  });

  it('formats long join commands across POSIX backslash-continued lines without breaking quoted values', () => {
    const installCmd =
      "curl -fsSL https://example.com/install-agent.sh | sudo WAYGATE_JOIN_TOKEN='wgj_test_token' sh -s -- --server 'tls://tunnel.example.com:9443' --ca-sha256 '0123456789abcdef' --name 'edge eu 01'";
    const formattedInstall = formatJoinCommandMultiline(installCmd);
    const installLines = formattedInstall.split('\n');
    expect(installLines.length).toBeGreaterThanOrEqual(4);
    expect(installLines.slice(0, -1).every((line) => line.endsWith(' \\'))).toBe(true);
    expect(formattedInstall).toContain("--name 'edge eu 01'");
    expect(formattedInstall).toContain("WAYGATE_JOIN_TOKEN='wgj_test_token'");
    expect(formattedInstall.replace(/ \\\n\s+/g, ' ')).toBe(installCmd);

    const manualCmd =
      "WAYGATE_JOIN_TOKEN='wgj_test_token' waygate-agent join --server 'tls://tunnel.example.com:9443' --ca-sha256 '0123456789abcdef'";
    const formattedManual = formatJoinCommandMultiline(manualCmd);
    expect(formattedManual.split('\n').length).toBeGreaterThanOrEqual(3);
    expect(formattedManual.replace(/ \\\n\s+/g, ' ')).toBe(manualCmd);
  });
});
