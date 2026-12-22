import { describe, expect, it } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { NodeXraySpecView } from '../ui/NodeCoreSpecCards';
import { makeNode, renderWithProviders } from '@/test/nodeTestHelpers';

describe('NodeXraySpecView TLS / None / XHTTP Split read-only cards', () => {
  it('renders TLS 1.3 cert path, SNI, ALPN, Reject Unknown SNI, CDN host, XHTTP host, and explicit Split pill in detail drawer', async () => {
    const user = userEvent.setup({ delay: null });
    const node = makeNode({
      id: 1,
      public_domain: 'origin.example.com',
      core_config: {
        client_transport: 'xhttp',
        security_mode: 'tls',
        tls_cert_file: '/etc/ssl/certs/waygate.pem',
        tls_key_file: '/etc/ssl/private/waygate.key',
        tls_sni: 'tls.example.com',
        tls_alpn: ['h2', 'http/1.1'],
        tls_reject_unknown_sni: true,
        cdn_host: 'edge-cdn.example.com',
        cdn_port: 443,
        xhttp_host: 'cdn-host.example.com',
        xhttp_download: {
          enabled: true,
          target_mode: 'explicit',
          address: 'dl-cdn.example.com',
          port: 443,
          security: 'tls',
        },
      },
    });

    const { wrapper } = renderWithProviders(<NodeXraySpecView node={node} nodes={[node]} />);
    render(wrapper);

    expect(screen.getByRole('heading', { level: 3, name: 'Client Inbounds' })).toBeInTheDocument();
    expect(
      screen.getByRole('heading', { level: 3, name: 'Inter-Node Transit & Node Identity' }),
    ).toBeInTheDocument();
    expect(screen.getByText('TLS 1.3')).toBeInTheDocument();
    expect(screen.getByText('tls.example.com')).toBeInTheDocument();

    await user.click(screen.getByTestId('node-spec-inbound-details-primary'));
    const drawer = await screen.findByTestId('node-inbound-detail-drawer');
    expect(within(drawer).getByText('TLS 1.3')).toBeInTheDocument();
    expect(within(drawer).getByText('/etc/ssl/certs/waygate.pem')).toBeInTheDocument();
    expect(within(drawer).getByText('tls.example.com')).toBeInTheDocument();
    expect(within(drawer).getByText('h2, http/1.1')).toBeInTheDocument();
    expect(within(drawer).getByText('edge-cdn.example.com:443')).toBeInTheDocument();
    expect(within(drawer).getByText('cdn-host.example.com')).toBeInTheDocument();
    expect(within(drawer).getByText(/dl-cdn\.example\.com:443/)).toBeInTheDocument();
    expect(within(drawer).queryByText('REALITY Mode')).not.toBeInTheDocument();
  });

  it('renders None (Loopback) bind address, external CDN fallback, and managed-node XHTTP Split target name', async () => {
    const user = userEvent.setup({ delay: null });
    const primaryNode = makeNode({
      id: 1,
      name: 'cf-tunnel-01',
      public_domain: 'tunnel.example.com',
      direct_port: 8443,
      core_config: {
        client_transport: 'xhttp',
        security_mode: 'none',
        none_listen_addr: '::1',
        tls_alpn: ['h2'],
        xhttp_download: {
          enabled: true,
          target_mode: 'node',
          node_id: 2,
        },
      },
    });
    const downloadNode = makeNode({
      id: 2,
      name: 'dl-edge-de-02',
      public_domain: 'dl-de.example.com',
    });

    const { wrapper } = renderWithProviders(
      <NodeXraySpecView node={primaryNode} nodes={[primaryNode, downloadNode]} />,
    );
    render(wrapper);

    expect(screen.getByText('None (Loopback)')).toBeInTheDocument();

    await user.click(screen.getByTestId('node-spec-inbound-details-primary'));
    const drawer = await screen.findByTestId('node-inbound-detail-drawer');
    expect(within(drawer).getByText('[::1]:8443')).toBeInTheDocument();
    expect(within(drawer).getByText('tunnel.example.com:443')).toBeInTheDocument();
    expect(within(drawer).getByText(/Node dl-edge-de-02/)).toBeInTheDocument();
  });

  it('falls back tls_sni to domain cdn_host and omits direct_port when cdn_port is unset in TLS mode', async () => {
    const user = userEvent.setup({ delay: null });
    const node = makeNode({
      id: 3,
      public_domain: '',
      direct_port: 8443,
      core_config: {
        client_transport: 'xhttp',
        security_mode: 'tls',
        tls_cert_file: '/etc/ssl/certs/waygate.pem',
        tls_key_file: '/etc/ssl/private/waygate.key',
        cdn_host: 'cdn-only.example.com',
      },
    });

    const { wrapper } = renderWithProviders(<NodeXraySpecView node={node} nodes={[node]} />);
    render(wrapper);

    expect(screen.getByText('cdn-only.example.com')).toBeInTheDocument();
    await user.click(screen.getByTestId('node-spec-inbound-details-primary'));
    const drawer = await screen.findByTestId('node-inbound-detail-drawer');
    expect(within(drawer).getAllByText('cdn-only.example.com')).toHaveLength(2);
    expect(within(drawer).queryByText('cdn-only.example.com:8443')).not.toBeInTheDocument();
  });

  it('shows all client inbounds cleanly and opens full low-level details in the read-only drawer', async () => {
    const user = userEvent.setup({ delay: null });
    const node = makeNode({
      id: 1,
      client_transport: 'xhttp',
      transit_transport: 'xhttp',
      core_config: {
        client_transport: 'xhttp',
        transit_transport: 'xhttp',
        client_inbounds: [
          {
            tag: 'vision-2443',
            label: 'Vision Backup',
            enabled: true,
            port: 2443,
            transport: 'vision',
            security_mode: 'reality',
          },
          {
            tag: 'cdn-ws',
            label: 'CDN WS',
            enabled: true,
            port: 2053,
            transport: 'ws',
            security_mode: 'tls',
            ws_path: '/ws',
            cdn_host: 'edge.example.com',
            cdn_port: 443,
          },
        ],
      },
      client_inbounds: [
        {
          tag: '',
          is_default: true,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'xhttp',
          security_mode: 'reality',
          listen_port: 8443,
          listen_scope: 'loopback',
          published_port: 443,
          behind_sni_mux: true,
          supports_l4_passthrough: true,
          sni_routable: true,
          wire_tag_prefix: 'client',
        },
        {
          tag: 'vision-2443',
          label: 'Vision Backup',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'vision',
          security_mode: 'reality',
          listen_port: 2443,
          listen_scope: 'public',
          published_port: 2443,
          behind_sni_mux: false,
          supports_l4_passthrough: true,
          sni_routable: true,
          wire_tag_prefix: 'client-in-vision-2443',
        },
        {
          tag: 'cdn-ws',
          label: 'CDN WS',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'ws',
          security_mode: 'tls',
          listen_port: 2053,
          listen_scope: 'public',
          published_port: 443,
          behind_sni_mux: false,
          supports_l4_passthrough: true,
          sni_routable: true,
          wire_tag_prefix: 'client-in-cdn-ws',
        },
      ],
    });

    const { wrapper } = renderWithProviders(<NodeXraySpecView node={node} nodes={[node]} />);
    render(wrapper);

    expect(screen.queryByText('Transport & Protocol')).not.toBeInTheDocument();
    expect(screen.queryByText('REALITY & Inbound Ports')).not.toBeInTheDocument();
    expect(screen.getByTestId('node-spec-inbound-primary')).toBeInTheDocument();
    expect(screen.getByTestId('node-spec-inbound-vision-2443')).toBeInTheDocument();
    expect(screen.getByTestId('node-spec-inbound-cdn-ws')).toBeInTheDocument();
    expect(screen.getByText('Auto (exit nodes)')).toBeInTheDocument();

    await user.click(screen.getByTestId('node-spec-inbound-details-cdn-ws'));
    const wsDrawer = await screen.findByTestId('node-inbound-detail-drawer');
    expect(within(wsDrawer).getByText('edge.example.com:443')).toBeInTheDocument();
    expect(within(wsDrawer).getByText('/ws')).toBeInTheDocument();

    await user.keyboard('{Escape}');
    await user.click(screen.getByTestId('node-spec-inbound-details-primary'));
    const drawer = await screen.findByTestId('node-inbound-detail-drawer');
    expect(within(drawer).getByText('Self-steal')).toBeInTheDocument();
    expect(within(drawer).getByText('/xhttp')).toBeInTheDocument();
    expect(within(drawer).getByText('stream-one')).toBeInTheDocument();
  });
});
