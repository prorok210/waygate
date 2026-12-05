import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { NodeCoreStatusCell } from '../ui/NodeCoreStatusCell';
import { makeNode, renderWithProviders } from './testHelpers';

describe('NodeCoreStatusCell', () => {
  it('renders uniform StatusBadge pills for core driver and running state in cell layout', () => {
    const node = makeNode({
      id: 1,
      core_type: 'xray',
      core_configured: true,
      core_running: true,
      enabled: true,
    });

    const { wrapper } = renderWithProviders(<NodeCoreStatusCell node={node} layout="cell" />);
    render(wrapper);

    const coreLabel = screen.getByText('Xray');
    const stateLabel = screen.getByText('Running');
    const coreBadge = coreLabel.closest('.waygate-pill');
    const stateBadge = stateLabel.closest('.waygate-pill');

    expect(coreBadge).not.toBeNull();
    expect(stateBadge).not.toBeNull();
    expect(coreBadge).toHaveClass('h-5', 'bg-teal-tint', 'text-series-teal');
    expect(stateBadge).toHaveClass('h-5', 'bg-ok-tint', 'text-ok');
  });

  it('renders crit Down pill when enabled HAProxy core is stopped, and muted Down pill when disabled', () => {
    const downNode = makeNode({
      id: 2,
      core_type: 'haproxy',
      core_configured: true,
      core_running: false,
      enabled: true,
      last_seen_at: '2026-12-01T00:10:00Z',
    });

    const { wrapper: downWrapper } = renderWithProviders(
      <NodeCoreStatusCell node={downNode} layout="cell" />,
    );
    const { unmount } = render(downWrapper);

    expect(screen.getByText('HAProxy').closest('.waygate-pill')).toHaveClass(
      'h-5',
      'bg-orchid-tint',
      'text-series-orchid',
    );
    expect(screen.getByText('Down').closest('.waygate-pill')).toHaveClass('h-5', 'bg-crit-tint', 'text-crit');
    unmount();

    const disabledNode = makeNode({
      id: 3,
      core_type: 'haproxy',
      core_configured: true,
      core_running: false,
      enabled: false,
    });
    const { wrapper: disabledWrapper } = renderWithProviders(
      <NodeCoreStatusCell node={disabledNode} layout="cell" />,
    );
    render(disabledWrapper);

    expect(screen.getByText('HAProxy').closest('.waygate-pill')).toHaveClass('bg-orchid-tint');
    expect(screen.getByText('Down').closest('.waygate-pill')).toHaveClass(
      'bg-muted-tint',
      'text-fg-secondary',
    );
  });

  it('renders Not configured badge for agent-only nodes and combined badge in inline layout', () => {
    const agentOnly = makeNode({
      id: 4,
      core_type: 'none',
      core_configured: false,
      core_running: false,
    });
    const { wrapper: noneWrapper } = renderWithProviders(
      <NodeCoreStatusCell node={agentOnly} layout="cell" />,
    );
    const { unmount } = render(noneWrapper);

    expect(screen.getByText('Not configured').closest('.waygate-pill')).toHaveClass('h-5', 'bg-muted-tint');
    unmount();

    const runningXray = makeNode({
      id: 5,
      core_type: 'xray',
      core_configured: true,
      core_running: true,
    });
    const { wrapper: inlineWrapper } = renderWithProviders(
      <NodeCoreStatusCell node={runningXray} layout="inline" />,
    );
    render(inlineWrapper);

    expect(screen.getByText('Xray Running').closest('.waygate-pill')).toHaveClass('h-5', 'bg-teal-tint');
  });

  it('localizes core status labels in Russian', () => {
    const downNode = makeNode({
      id: 6,
      core_type: 'xray',
      core_configured: true,
      core_running: false,
      enabled: true,
      last_seen_at: '2026-12-01T00:10:00Z',
    });

    const { wrapper } = renderWithProviders(<NodeCoreStatusCell node={downNode} layout="cell" />, {
      lang: 'ru',
    });
    render(wrapper);

    expect(screen.getByText('Xray')).toBeInTheDocument();
    expect(screen.getByText('Остановлен')).toBeInTheDocument();
  });
});
