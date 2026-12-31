import { describe, expect, it } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { NodeSingboxSpecView } from '../ui/NodeSingboxSpecView';
import { makeChain, makeNode, renderWithProviders } from '@/test/nodeTestHelpers';

describe('NodeSingboxSpecView unified table & detail drawer', () => {
  it('renders structured Client Inbounds columns, labels, chain pills, and localized bottom spec cards', async () => {
    const user = userEvent.setup({ delay: null });
    const node = makeNode({
      id: 5,
      name: 'edge-nl-05',
      core_type: 'singbox',
      core_configured: true,
      core_running: true,
      public_domain: 'edge-nl-05.example.com',
      reality_public_key: 'example-reality-public-key-edge-nl-05-00005',
      installed_cores: [
        {
          type: 'singbox',
          available: true,
          version: '1.12.0',
          service_active: true,
          managed: true,
          build_tags: { known: true, has_v2ray_api: true, has_clash_api: true },
        },
      ],
      core_config: {
        log_level: 'warn',
        transit_port: 8444,
        transit_transport: 'vision',
        domain_strategy: 'auto',
        block_private_ips: 'auto',
        sniff: true,
        client_inbounds: [
          {
            tag: 'hy2-8443',
            label: 'Hysteria2 Edge',
            enabled: true,
            protocol: 'hysteria2',
            port: 8443,
            security_mode: 'tls',
            tls_cert_file: '/etc/sing-box/cert.pem',
            tls_key_file: '/etc/sing-box/key.pem',
            tls_sni: 'edge-nl-05.example.com',
            masquerade: 'file:///var/lib/cover-site',
            port_hopping: '20000-20020',
            up_mbps: 200,
            down_mbps: 500,
          },
          {
            tag: 'tuic-9443',
            label: 'TUIC v5 Backup',
            enabled: true,
            protocol: 'tuic',
            port: 9443,
            security_mode: 'tls',
            tls_cert_file: '/etc/sing-box/cert.pem',
            tls_key_file: '/etc/sing-box/key.pem',
            tls_sni: 'edge-nl-05.example.com',
            congestion_control: 'bbr',
            zero_rtt_handshake: true,
          },
        ],
      },
      client_inbounds: [
        {
          tag: 'hy2-8443',
          label: 'Hysteria2 Edge',
          is_default: true,
          enabled: true,
          protocol: 'hysteria2',
          network: 'udp',
          transport: 'hysteria2',
          security_mode: 'tls',
          listen_port: 8443,
          listen_scope: 'public',
          published_port: 8443,
          behind_sni_mux: false,
          supports_l4_passthrough: false,
          sni_routable: false,
          wire_tag_prefix: 'client-in-hy2-8443',
        },
        {
          tag: 'tuic-9443',
          label: 'TUIC v5 Backup',
          is_default: false,
          enabled: true,
          protocol: 'tuic',
          network: 'udp',
          transport: 'tuic',
          security_mode: 'tls',
          listen_port: 9443,
          listen_scope: 'public',
          published_port: 9443,
          behind_sni_mux: false,
          supports_l4_passthrough: false,
          sni_routable: false,
          wire_tag_prefix: 'client-in-tuic-9443',
        },
      ],
    });

    const hyChain = makeChain({
      id: 4,
      name: 'nl-hy2-direct',
      label: 'NL Hysteria2 Direct',
      client_inbound_tag: 'hy2-8443',
      hops: [
        {
          id: 41,
          hop_order: 0,
          kind: 'node',
          node_id: 5,
          node_name: 'edge-nl-05',
          gateway_id: null,
          gateway_name: '',
          transit_family: 'wg0',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
      ],
    });

    const { wrapper } = renderWithProviders(
      <NodeSingboxSpecView node={node} chains={[hyChain]} nodes={[node]} />,
    );
    render(wrapper);

    expect(screen.getByRole('heading', { level: 3, name: 'Client Inbounds' })).toBeInTheDocument();
    expect(
      screen.getByRole('heading', { level: 3, name: 'Inter-Node Transit & Node Identity' }),
    ).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 3, name: 'Advanced Tuning' })).toBeInTheDocument();

    const card = screen.getByTestId('node-singbox-inbounds-spec-card');
    expect(within(card).getByText('Inbound')).toBeInTheDocument();
    expect(within(card).getByText('Port')).toBeInTheDocument();
    expect(within(card).getByText('Protocol')).toBeInTheDocument();
    expect(within(card).getByText('Security')).toBeInTheDocument();
    expect(within(card).getByText('SNI')).toBeInTheDocument();
    expect(within(card).getByText('Chains')).toBeInTheDocument();

    const hyRow = screen.getByTestId('singbox-spec-inbound-hy2-8443');
    expect(within(hyRow).getByText('Hysteria2 Edge')).toBeInTheDocument();
    expect(within(hyRow).getByText('20000-20020')).toBeInTheDocument();
    expect(within(hyRow).getByText('TLS 1.3')).toBeInTheDocument();
    expect(within(hyRow).getByText('edge-nl-05.example.com')).toBeInTheDocument();
    const chainLink = within(hyRow).getByRole('link', { name: 'nl-hy2-direct' });
    expect(chainLink).toHaveAttribute('href', '/chains/4');

    const tuicRow = screen.getByTestId('singbox-spec-inbound-tuic-9443');
    expect(within(tuicRow).getByText('TUIC v5 Backup')).toBeInTheDocument();
    expect(within(tuicRow).getByText(/bbr/)).toBeInTheDocument();
    expect(within(tuicRow).getByText(/0-RTT/)).toBeInTheDocument();
    expect(within(tuicRow).getByText('No chains')).toBeInTheDocument();

    const specView = screen.getByTestId('node-singbox-spec-view');
    expect(specView).toHaveTextContent('example-reality-…-00005');
    expect(specView).toHaveTextContent('Auto (exit nodes)');
    expect(specView).toHaveTextContent('127.0.0.1:10085 · 127.0.0.1:9090');

    await user.click(screen.getByTestId('singbox-spec-inbound-hy2-8443'));
    const hyDrawer = await screen.findByTestId('node-singbox-inbound-detail-drawer');
    expect(within(hyDrawer).getByText('20000-20020')).toBeInTheDocument();
    expect(within(hyDrawer).getByText('file:///var/lib/cover-site')).toBeInTheDocument();
    expect(within(hyDrawer).getByText('/etc/sing-box/cert.pem')).toBeInTheDocument();
    expect(within(hyDrawer).getByText('200 Mbps')).toBeInTheDocument();
    expect(within(hyDrawer).getByText('500 Mbps')).toBeInTheDocument();
    expect(within(hyDrawer).getByRole('link', { name: 'nl-hy2-direct' })).toHaveAttribute(
      'href',
      '/chains/4',
    );

    await user.keyboard('{Escape}');
    await user.click(screen.getByTestId('singbox-spec-inbound-tuic-9443'));
    const tuicDrawer = await screen.findByTestId('node-singbox-inbound-detail-drawer');
    expect(within(tuicDrawer).getByText('bbr')).toBeInTheDocument();
    expect(within(tuicDrawer).getByText('Enabled')).toBeInTheDocument();
  });

  it('renders VLESS REALITY, None (Loopback), AnyTLS rows, and empty-inbounds state cleanly', async () => {
    const user = userEvent.setup({ delay: null });
    const emptyNode = makeNode({
      id: 6,
      core_type: 'singbox',
      core_config: { log_level: 'warn', transit_port: 8444, client_inbounds: [] },
    });

    const emptyView = renderWithProviders(<NodeSingboxSpecView node={emptyNode} />);
    const { unmount } = render(emptyView.wrapper);
    expect(screen.getByTestId('node-singbox-inbounds-spec-empty')).toBeInTheDocument();
    unmount();

    const richNode = makeNode({
      id: 7,
      core_type: 'singbox',
      public_domain: 'sb-edge.example.com',
      reality_sni: 'reality.example.com',
      core_config: {
        log_level: 'info',
        transit_port: 8444,
        transit_transport: 'grpc',
        transit_grpc_service_name: 'TransitSvc',
        client_inbounds: [
          {
            tag: 'anytls-10443',
            enabled: true,
            protocol: 'anytls',
            port: 10443,
            security_mode: 'tls',
            tls_cert_file: '/etc/sing-box/cert.pem',
            tls_key_file: '/etc/sing-box/key.pem',
            padding_scheme: ['stop=8', '0=30-30'],
            idle_session_check_interval: '30s',
            idle_session_timeout: '45s',
            min_idle_session: 4,
          },
          {
            tag: 'vless-vision',
            enabled: true,
            protocol: 'vless',
            transport: 'vision',
            port: 443,
            security_mode: 'reality',
            reality_mode: 'self_steal',
            cover_tls_port: 9443,
            short_ids: ['a1b2c3d4'],
          },
          {
            tag: 'vless-ws-none',
            enabled: true,
            protocol: 'vless',
            transport: 'ws',
            port: 2053,
            listen: '::1',
            security_mode: 'none',
            cdn_host: 'cdn.example.com',
            cdn_port: 443,
            ws_path: '/ws',
          },
        ],
      },
    });

    const { wrapper } = renderWithProviders(<NodeSingboxSpecView node={richNode} nodes={[richNode]} />);
    render(wrapper);

    expect(screen.getByText('TransitSvc')).toBeInTheDocument();
    expect(
      within(screen.getByTestId('singbox-spec-inbound-vless-vision')).getByText('REALITY'),
    ).toBeInTheDocument();
    expect(
      within(screen.getByTestId('singbox-spec-inbound-vless-ws-none')).getByText('None (Loopback)'),
    ).toBeInTheDocument();

    await user.click(screen.getByTestId('singbox-spec-inbound-vless-ws-none'));
    const noneDrawer = await screen.findByTestId('node-singbox-inbound-detail-drawer');
    expect(within(noneDrawer).getByText('[::1]:2053')).toBeInTheDocument();
    expect(within(noneDrawer).getByText('cdn.example.com:443')).toBeInTheDocument();
    expect(within(noneDrawer).getByText('/ws')).toBeInTheDocument();

    await user.keyboard('{Escape}');
    await user.click(screen.getByTestId('singbox-spec-inbound-anytls-10443'));
    const anytlsDrawer = await screen.findByTestId('node-singbox-inbound-detail-drawer');
    const paddingBlock = within(anytlsDrawer).getByTestId('singbox-padding-scheme-block');
    expect(paddingBlock).toHaveTextContent('stop=8');
    expect(paddingBlock).toHaveTextContent('0=30-30');
    expect(within(anytlsDrawer).getByText('45s')).toBeInTheDocument();
  });

  it('displays node-level REALITY mode, SNI, and cover port or external dest in the transit spec card', () => {
    const selfStealNode = makeNode({
      id: 12,
      core_type: 'singbox',
      reality_mode: 'self_steal',
      reality_sni: 'self.example.com',
      cover_tls_port: 9443,
      core_config: { transit_port: 8444, client_inbounds: [] },
    });
    const first = renderWithProviders(<NodeSingboxSpecView node={selfStealNode} />);
    const { unmount } = render(first.wrapper);
    expect(screen.getByText('Self-steal')).toBeInTheDocument();
    expect(screen.getByText('self.example.com')).toBeInTheDocument();
    expect(screen.getByText(':9443')).toBeInTheDocument();
    unmount();

    const externalNode = makeNode({
      id: 13,
      core_type: 'singbox',
      reality_mode: 'external',
      reality_sni: 'ext.example.com',
      reality_dest: 'ext.example.com:443',
      cover_tls_port: 0,
      core_config: { transit_port: 8444, client_inbounds: [] },
    });
    const second = renderWithProviders(<NodeSingboxSpecView node={externalNode} />);
    render(second.wrapper);
    expect(screen.getByText('External')).toBeInTheDocument();
    expect(screen.getByText('ext.example.com')).toBeInTheDocument();
    expect(screen.getByText('ext.example.com:443')).toBeInTheDocument();
    expect(screen.queryByText(':9443')).not.toBeInTheDocument();
  });
});
