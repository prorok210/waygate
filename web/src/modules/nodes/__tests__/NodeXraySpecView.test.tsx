import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import { NodeXraySpecView } from '../ui/NodeCoreSpecCards';
import { makeNode, renderWithProviders } from './testHelpers';

describe('NodeXraySpecView TLS / None / XHTTP Split read-only cards', () => {
  it('renders TLS 1.3 cert path, SNI, ALPN, Reject Unknown SNI, CDN host, XHTTP host, and explicit Split pill', () => {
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

    expect(screen.getByText('Security & Inbound Ports')).toBeInTheDocument();
    expect(screen.getByText('TLS 1.3')).toBeInTheDocument();
    expect(screen.getByText('/etc/ssl/certs/waygate.pem')).toBeInTheDocument();
    expect(screen.getByText('tls.example.com')).toBeInTheDocument();
    expect(screen.getByText('h2, http/1.1')).toBeInTheDocument();
    expect(screen.getByText('edge-cdn.example.com:443')).toBeInTheDocument();
    expect(screen.getByText('cdn-host.example.com')).toBeInTheDocument();
    expect(screen.getByText('dl-cdn.example.com:443')).toBeInTheDocument();
    expect(screen.queryByText('REALITY Mode')).not.toBeInTheDocument();
  });

  it('renders None (Loopback) bind address, external CDN fallback, and managed-node XHTTP Split target name', () => {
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
    expect(screen.getByText('[::1]:8443')).toBeInTheDocument();
    expect(screen.getByText('tunnel.example.com:443')).toBeInTheDocument();
    expect(screen.getByText('Node dl-edge-de-02')).toBeInTheDocument();
  });

  it('falls back tls_sni to domain cdn_host and omits direct_port when cdn_port is unset in TLS mode', () => {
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

    expect(screen.getAllByText('cdn-only.example.com')).toHaveLength(2);
    expect(screen.queryByText('cdn-only.example.com:8443')).not.toBeInTheDocument();
  });
});
