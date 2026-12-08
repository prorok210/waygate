import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { RingGauge } from '../RingGauge';

describe('RingGauge', () => {
  it('renders centered split-weight label and slices', () => {
    render(
      <RingGauge
        centerValue={8}
        centerLabel="Fleet"
        slices={[
          { id: 'xray', label: 'Xray Nodes', value: 4, color: 'violet' },
          { id: 'haproxy', label: 'HAProxy Relay', value: 2, color: 'teal' },
          { id: 'gateways', label: 'Gateways', value: 2, color: 'orchid' },
        ]}
      />,
    );

    expect(screen.getByText('8')).toBeInTheDocument();
    expect(screen.getByText('Fleet')).toBeInTheDocument();
    expect(screen.getByTestId('ring-slice-xray')).toBeInTheDocument();
    expect(screen.getByTestId('ring-slice-haproxy')).toBeInTheDocument();
    expect(screen.getByTestId('ring-slice-gateways')).toBeInTheDocument();
  });

  it('enforces <= 5 slices by folding overflow into Other', () => {
    render(
      <RingGauge
        centerValue={21}
        centerLabel="Items"
        slices={[
          { id: 'a', label: 'Alpha', value: 6, color: 'violet' },
          { id: 'b', label: 'Beta', value: 5, color: 'teal' },
          { id: 'c', label: 'Gamma', value: 4, color: 'orchid' },
          { id: 'd', label: 'Delta', value: 3, color: 'ok' },
          { id: 'e', label: 'Epsilon', value: 2, color: 'warn' },
          { id: 'f', label: 'Zeta', value: 1, color: 'crit' },
        ]}
      />,
    );

    const legendButtons = screen.getAllByRole('button');
    expect(legendButtons).toHaveLength(5);
    expect(screen.getByRole('button', { name: /Other/i })).toHaveTextContent('3');
    expect(screen.getByTestId('ring-slice-other')).toBeInTheDocument();
  });

  it('handles zero total cleanly without NaN and highlights hovered/focused legend slice', () => {
    const { rerender, container } = render(
      <RingGauge
        centerValue={0}
        centerLabel="Fleet"
        slices={[
          { id: 'xray', label: 'Xray Nodes', value: 0, color: 'violet' },
          { id: 'haproxy', label: 'HAProxy Relay', value: 0, color: 'teal' },
        ]}
      />,
    );

    expect(container.innerHTML).not.toContain('NaN');
    expect(screen.getByRole('img')).toHaveAttribute('aria-label', expect.stringContaining('0 Fleet'));
    expect(screen.getAllByText('0').length).toBeGreaterThanOrEqual(1);

    rerender(
      <RingGauge
        centerValue={4}
        centerLabel="Fleet"
        slices={[
          { id: 'xray', label: 'Xray Nodes', value: 3, color: 'violet' },
          { id: 'haproxy', label: 'HAProxy Relay', value: 1, color: 'teal' },
        ]}
      />,
    );

    const haproxyBtn = screen.getByRole('button', { name: /HAProxy Relay/i });
    fireEvent.focus(haproxyBtn);
    expect(screen.getByTestId('ring-slice-haproxy')).toHaveAttribute('opacity', '1');
    expect(screen.getByTestId('ring-slice-xray')).toHaveAttribute('opacity', '0.35');
  });

  it('invokes onSliceClick when a legend slice button is clicked', () => {
    const onSliceClick = vi.fn();
    render(
      <RingGauge
        centerValue={3}
        centerLabel="Nodes"
        slices={[
          { id: 'in_sync', label: 'In Sync', value: 2, color: 'ok' },
          { id: 'unreachable', label: 'Unreachable', value: 1, color: 'crit' },
        ]}
        onSliceClick={onSliceClick}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: /In Sync/i }));
    expect(onSliceClick).toHaveBeenCalledWith(expect.objectContaining({ id: 'in_sync', value: 2 }));
  });

  it('renders single-metric instrument dial mode with rounded stroke caps, subtitle, and autoEscalate tones', () => {
    const { rerender } = render(
      <RingGauge
        percent={44}
        centerValue="44%"
        centerLabel="CPU"
        subtitle="4 cores"
        tone="teal"
        autoEscalate
        sizeVariant="lg"
      />,
    );

    expect(screen.getByText('44%')).toBeInTheDocument();
    expect(screen.getByText('CPU')).toBeInTheDocument();
    expect(screen.getByText('4 cores')).toBeInTheDocument();
    expect(screen.queryByRole('list')).not.toBeInTheDocument();

    const arc = screen.getByTestId('ring-dial-arc');
    expect(arc).toHaveAttribute('data-tone', 'teal');
    expect(arc).toHaveAttribute('stroke-linecap', 'round');

    rerender(
      <RingGauge
        percent={80}
        centerValue="80%"
        centerLabel="RAM"
        tone="teal"
        autoEscalate
        sizeVariant="md"
      />,
    );
    expect(screen.getByTestId('ring-dial-arc')).toHaveAttribute('data-tone', 'warn');

    rerender(
      <RingGauge
        percent={95}
        centerValue="95%"
        centerLabel="Disk"
        tone="teal"
        autoEscalate
        sizeVariant="sm"
      />,
    );
    expect(screen.getByTestId('ring-dial-arc')).toHaveAttribute('data-tone', 'crit');
  });
});
