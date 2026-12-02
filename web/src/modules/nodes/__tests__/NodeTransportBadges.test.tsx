import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { NodeTransportBadges } from '../ui/NodeTransportBadges';
import { makeNode, renderWithProviders } from './testHelpers';

describe('NodeTransportBadges', () => {
  it('renders Client and Transit pills for Xray managed nodes without rendering managed text', () => {
    const node = makeNode({
      core_type: 'xray',
      client_transport: 'xhttp',
      transit_transport: 'xhttp',
      config_mode: 'managed',
    });

    const { wrapper } = renderWithProviders(<NodeTransportBadges node={node} />);
    render(wrapper);

    const clientBadge = screen.getByTestId('node-transport-client');
    const transitBadge = screen.getByTestId('node-transport-transit');

    expect(clientBadge).toHaveTextContent('client');
    expect(clientBadge).toHaveTextContent('xhttp');
    expect(clientBadge).toHaveClass('bg-violet-tint', 'text-accent-signal');
    expect(screen.getByText('client').className).not.toContain('opacity-75');

    expect(transitBadge).toHaveTextContent('transit');
    expect(transitBadge).toHaveTextContent('xhttp');
    expect(transitBadge).toHaveClass('bg-input');
    expect(screen.getByText('transit').className).not.toContain('opacity-75');

    expect(screen.queryByTestId('node-transport-l4')).not.toBeInTheDocument();
    expect(screen.queryByTestId('node-config-override')).not.toBeInTheDocument();
    expect(screen.queryByText(/managed/i)).not.toBeInTheDocument();
  });

  it('applies info tint for vision client transport and orchid tint for vision transit transport', () => {
    const node = makeNode({
      core_type: 'xray',
      client_transport: 'vision',
      transit_transport: 'vision',
      config_mode: 'managed',
    });

    const { wrapper } = renderWithProviders(<NodeTransportBadges node={node} />);
    render(wrapper);

    const clientBadge = screen.getByTestId('node-transport-client');
    const transitBadge = screen.getByTestId('node-transport-transit');

    expect(clientBadge).toHaveTextContent('vision');
    expect(clientBadge).toHaveClass('bg-info-tint', 'text-info');

    expect(transitBadge).toHaveTextContent('vision');
    expect(transitBadge).toHaveClass('bg-orchid-tint', 'text-series-orchid');
    expect(screen.queryByText(/managed/i)).not.toBeInTheDocument();
  });

  it('renders L4 · passthrough pill for HAProxy nodes and hides managed config_mode', () => {
    const node = makeNode({
      core_type: 'haproxy',
      config_mode: 'managed',
    });

    const { wrapper } = renderWithProviders(<NodeTransportBadges node={node} />);
    render(wrapper);

    expect(screen.getByTestId('node-transport-l4')).toHaveTextContent('L4 · passthrough');
    expect(screen.queryByTestId('node-transport-client')).not.toBeInTheDocument();
    expect(screen.queryByTestId('node-transport-transit')).not.toBeInTheDocument();
    expect(screen.queryByTestId('node-config-override')).not.toBeInTheDocument();
    expect(screen.queryByText(/managed/i)).not.toBeInTheDocument();
  });

  it('renders config override pill for template and raw config modes only', () => {
    const templateNode = makeNode({
      core_type: 'xray',
      config_mode: 'template',
    });
    const { wrapper: templateWrapper } = renderWithProviders(<NodeTransportBadges node={templateNode} />);
    const { unmount } = render(templateWrapper);

    expect(screen.getByTestId('node-config-override')).toHaveTextContent('template');
    unmount();

    const rawHaproxyNode = makeNode({
      core_type: 'haproxy',
      config_mode: 'raw',
    });
    const { wrapper: rawWrapper } = renderWithProviders(<NodeTransportBadges node={rawHaproxyNode} />);
    render(rawWrapper);

    expect(screen.getByTestId('node-transport-l4')).toHaveTextContent('L4 · passthrough');
    expect(screen.getByTestId('node-config-override')).toHaveTextContent('raw');
  });

  it('localizes transport key prefixes in Russian', () => {
    const node = makeNode({
      core_type: 'xray',
      client_transport: 'vision',
      transit_transport: 'xhttp',
      config_mode: 'managed',
    });

    const { wrapper } = renderWithProviders(<NodeTransportBadges node={node} />, { lang: 'ru' });
    render(wrapper);

    expect(screen.getByTestId('node-transport-client')).toHaveTextContent('клиент');
    expect(screen.getByTestId('node-transport-transit')).toHaveTextContent('транзит');
  });
});
