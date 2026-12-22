import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { NodeTransportBadges } from '../ui/NodeTransportBadges';
import { makeNode, renderWithProviders } from '@/test/nodeTestHelpers';

describe('NodeTransportBadges', () => {
  it('renders structured two-line client and transit rows for Xray managed nodes without managed noise', () => {
    const node = makeNode({
      core_type: 'xray',
      client_transport: 'xhttp',
      transit_transport: 'xhttp',
      config_mode: 'managed',
    });

    const { wrapper } = renderWithProviders(<NodeTransportBadges node={node} />);
    render(wrapper);

    const root = screen.getByTestId('node-transport-badges');
    const clientRow = screen.getByTestId('node-transport-client');
    const transitRow = screen.getByTestId('node-transport-transit');
    const clientValue = screen.getByTestId('node-transport-client-value');
    const transitValue = screen.getByTestId('node-transport-transit-value');

    expect(root).toHaveClass('flex', 'flex-col', 'items-start');
    expect(clientRow).toHaveTextContent('client');
    expect(clientRow).toHaveTextContent('xhttp');
    expect(clientValue).toHaveTextContent('xhttp');
    expect(clientValue).toHaveClass('bg-accent-tint', 'text-accent-signal');
    expect(clientValue).not.toHaveClass('truncate');
    expect(clientValue.querySelector('.truncate')).toHaveTextContent('xhttp');
    expect(screen.getByText('client').className).not.toContain('opacity-75');

    expect(transitRow).toHaveTextContent('transit');
    expect(transitRow).toHaveTextContent('xhttp');
    expect(transitValue).toHaveTextContent('xhttp');
    expect(transitValue).toHaveClass('bg-accent-tint', 'text-accent-signal');
    expect(screen.getByText('transit').className).not.toContain('opacity-75');

    expect(screen.queryByTestId('node-transport-l4')).not.toBeInTheDocument();
    expect(screen.queryByTestId('node-config-override')).not.toBeInTheDocument();
    expect(screen.queryByText(/managed/i)).not.toBeInTheDocument();
  });

  it('uses unified color per protocol across client and transit rows', () => {
    const visionNode = makeNode({
      core_type: 'xray',
      client_transport: 'vision',
      transit_transport: 'vision',
      config_mode: 'managed',
    });

    const { wrapper: visionWrapper } = renderWithProviders(<NodeTransportBadges node={visionNode} />);
    const { unmount } = render(visionWrapper);

    expect(screen.getByTestId('node-transport-client-value')).toHaveClass('bg-info-tint', 'text-info');
    expect(screen.getByTestId('node-transport-transit-value')).toHaveClass('bg-info-tint', 'text-info');
    expect(screen.queryByText(/managed/i)).not.toBeInTheDocument();
    unmount();

    const wsNode = makeNode({
      core_type: 'xray',
      client_transport: 'ws',
      transit_transport: 'xhttp',
      config_mode: 'managed',
    });
    const { wrapper: wsWrapper } = renderWithProviders(<NodeTransportBadges node={wsNode} />);
    render(wsWrapper);

    expect(screen.getByTestId('node-transport-client-value')).toHaveClass(
      'bg-violet-tint',
      'text-series-violet',
    );
    expect(screen.getByTestId('node-transport-transit-value')).toHaveClass(
      'bg-accent-tint',
      'text-accent-signal',
    );
  });

  it('renders L4 · passthrough tag for HAProxy nodes and hides managed config_mode', () => {
    const node = makeNode({
      core_type: 'haproxy',
      config_mode: 'managed',
    });

    const { wrapper } = renderWithProviders(<NodeTransportBadges node={node} />);
    render(wrapper);

    expect(screen.getByTestId('node-transport-l4')).toHaveTextContent('L4 · passthrough');
    expect(screen.getByTestId('node-transport-l4')).toHaveClass('h-5', 'rounded-sm');
    expect(screen.queryByTestId('node-transport-client')).not.toBeInTheDocument();
    expect(screen.queryByTestId('node-transport-transit')).not.toBeInTheDocument();
    expect(screen.queryByTestId('node-config-override')).not.toBeInTheDocument();
    expect(screen.queryByText(/managed/i)).not.toBeInTheDocument();
  });

  it('omits template and raw config_mode clutter badges across configured and unconfigured nodes', () => {
    const templateNode = makeNode({
      core_type: 'xray',
      config_mode: 'template',
    });
    const { wrapper: templateWrapper } = renderWithProviders(<NodeTransportBadges node={templateNode} />);
    const { unmount } = render(templateWrapper);

    expect(screen.queryByTestId('node-config-override')).not.toBeInTheDocument();
    expect(screen.queryByText('template')).not.toBeInTheDocument();
    unmount();

    const rawHaproxyNode = makeNode({
      core_type: 'haproxy',
      config_mode: 'raw',
    });
    const { wrapper: rawWrapper } = renderWithProviders(<NodeTransportBadges node={rawHaproxyNode} />);
    const { unmount: unmountRaw } = render(rawWrapper);

    expect(screen.getByTestId('node-transport-l4')).toHaveTextContent('L4 · passthrough');
    expect(screen.queryByTestId('node-config-override')).not.toBeInTheDocument();
    unmountRaw();

    const unconfiguredNode = makeNode({
      core_type: 'none',
      core_configured: false,
      config_mode: 'template',
    });
    const { wrapper: noneWrapper } = renderWithProviders(<NodeTransportBadges node={unconfiguredNode} />);
    render(noneWrapper);

    expect(screen.getByTestId('node-transport-unconfigured')).toHaveTextContent('—Agent only');
    expect(screen.queryByTestId('node-config-override')).not.toBeInTheDocument();
  });

  it('localizes transport labels and agent-only sr-only text in Russian', () => {
    const xrayNode = makeNode({
      core_type: 'xray',
      client_transport: 'vision',
      transit_transport: 'xhttp',
      config_mode: 'managed',
    });

    const { wrapper: xrayWrapper } = renderWithProviders(<NodeTransportBadges node={xrayNode} />, {
      lang: 'ru',
    });
    const { unmount } = render(xrayWrapper);

    expect(screen.getByTestId('node-transport-client')).toHaveTextContent('клиент');
    expect(screen.getByTestId('node-transport-transit')).toHaveTextContent('транзит');
    unmount();

    const agentOnlyNode = makeNode({
      core_type: 'none',
      core_configured: false,
    });
    const { wrapper: noneWrapper } = renderWithProviders(<NodeTransportBadges node={agentOnlyNode} />, {
      lang: 'ru',
    });
    render(noneWrapper);

    expect(screen.getByTestId('node-transport-unconfigured')).toHaveTextContent('—Только агент');
  });

  it('renders up to 3 distinct client transports inline and reveals full inbound breakdown in HoverPopover', async () => {
    const user = userEvent.setup({ delay: null });
    const node = makeNode({
      core_type: 'xray',
      client_transport: 'xhttp',
      transit_transport: 'xhttp',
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

    const { wrapper } = renderWithProviders(<NodeTransportBadges node={node} />);
    render(wrapper);

    const trigger = screen.getByTestId('node-transport-extra-inbounds');
    expect(trigger).toHaveTextContent('xhttp');
    expect(trigger).toHaveTextContent('vision');
    expect(trigger).toHaveTextContent('ws');
    expect(screen.queryByTestId('node-transport-extra-overflow')).not.toBeInTheDocument();

    await user.click(trigger);

    const popover = await screen.findByTestId('node-transport-extra-inbounds-popover');
    expect(within(popover).getByText('Client Inbounds')).toBeInTheDocument();
    expect(within(popover).getByText('default')).toBeInTheDocument();
    expect(within(popover).getByText(':8443')).toBeInTheDocument();
    expect(within(popover).getByText('vision-2443')).toBeInTheDocument();
    expect(within(popover).getByText(':2443')).toBeInTheDocument();
    expect(within(popover).getByText('cdn-ws')).toBeInTheDocument();
    expect(within(popover).getByText(':2053')).toBeInTheDocument();
  });

  it('shows seamless +N overflow pill when more than 3 inbounds or duplicate protocols exist', () => {
    const node = makeNode({
      core_type: 'xray',
      client_transport: 'xhttp',
      transit_transport: 'xhttp',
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
        {
          tag: 'grpc-2083',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'grpc',
          security_mode: 'tls',
          listen_port: 2083,
          listen_scope: 'public',
          published_port: 443,
          behind_sni_mux: false,
          supports_l4_passthrough: true,
          sni_routable: true,
          wire_tag_prefix: 'client-in-grpc-2083',
        },
      ],
    });

    const { wrapper } = renderWithProviders(<NodeTransportBadges node={node} />);
    render(wrapper);

    expect(screen.getByTestId('node-transport-extra-inbounds')).toHaveTextContent('xhttp');
    expect(screen.getByTestId('node-transport-extra-inbounds')).toHaveTextContent('vision');
    expect(screen.getByTestId('node-transport-extra-overflow')).toHaveTextContent('+2');
  });

  it('collapses extra transports into a single +N capsule in compact table mode while keeping full popover', async () => {
    const user = userEvent.setup({ delay: null });
    const node = makeNode({
      core_type: 'xray',
      client_transport: 'xhttp',
      transit_transport: 'xhttp',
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

    const { wrapper } = renderWithProviders(<NodeTransportBadges node={node} compact />);
    render(wrapper);

    const trigger = screen.getByTestId('node-transport-extra-inbounds');
    expect(trigger).toHaveTextContent('xhttp');
    expect(trigger).not.toHaveTextContent('vision');
    expect(trigger).not.toHaveTextContent('ws');
    expect(screen.getByTestId('node-transport-extra-overflow')).toHaveTextContent('+2');

    await user.click(trigger);
    const popover = await screen.findByTestId('node-transport-extra-inbounds-popover');
    expect(within(popover).getByText('vision-2443')).toBeInTheDocument();
    expect(within(popover).getByText('cdn-ws')).toBeInTheDocument();
  });

  it('shows dash when Xray primary inbound is disabled with zero named inbounds, and named transport without default when only named exist', () => {
    const exitOnly = makeNode({
      core_type: 'xray',
      client_transport: 'xhttp',
      transit_transport: 'xhttp',
      core_config: { primary_inbound_enabled: false, transit_transport: 'ws' },
      client_inbounds: [],
    });
    const { wrapper: emptyWrapper } = renderWithProviders(<NodeTransportBadges node={exitOnly} />);
    const { unmount } = render(emptyWrapper);
    expect(screen.getByTestId('node-transport-client-value')).toHaveTextContent('—');
    expect(screen.getByTestId('node-transport-transit-value')).toHaveTextContent('ws');
    unmount();

    const namedOnly = makeNode({
      core_type: 'xray',
      client_transport: 'xhttp',
      core_config: { primary_inbound_enabled: false },
      client_inbounds: [
        {
          tag: 'vision-2443',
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
      ],
    });
    const { wrapper: namedWrapper } = renderWithProviders(<NodeTransportBadges node={namedOnly} showPorts />);
    render(namedWrapper);
    expect(screen.getByTestId('node-transport-client-value')).toHaveTextContent('vision');
    expect(screen.getByTestId('node-transport-client')).toHaveTextContent(':2443');
    expect(screen.queryByTestId('node-transport-extra-inbounds')).not.toBeInTheDocument();
  });
});
