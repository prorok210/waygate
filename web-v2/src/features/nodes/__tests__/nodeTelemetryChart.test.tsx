import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { NodeTelemetryChart } from '../NodeTelemetryChart';
import type { TelemetrySeriesPoint } from '../NodeTelemetryChart';

const POINTS: TelemetrySeriesPoint[] = [
  { ts: 1700000000, primary: 14.2, secondary: 8.1 },
  { ts: 1700000600, primary: 22.8, secondary: 12.4 },
  { ts: 1700001200, primary: 48.5, secondary: 19.0 },
  { ts: 1700001800, primary: 31.0, secondary: 15.2 },
];

describe('NodeTelemetryChart', () => {
  it('renders Direction D SVG chart with 45-deg hatch pattern, 24h Baseline, range switch, keyboard scrub, and table fallback', async () => {
    const user = userEvent.setup();
    const onRangeChange = vi.fn();

    const { container } = render(
      <NodeTelemetryChart
        title="Network Throughput"
        unit="Mbps"
        points={POINTS}
        range="24h"
        onRangeChange={onRangeChange}
        primaryLabel="RX Mbps"
        secondaryLabel="TX Mbps"
      />,
    );

    // 45-degree hatch pattern and 24h Baseline label
    const pattern = container.querySelector('pattern[patternTransform="rotate(45)"]');
    expect(pattern).not.toBeNull();
    expect(screen.getByText('24h Baseline')).toBeInTheDocument();

    // Switch range
    await user.click(screen.getByRole('button', { name: '7d' }));
    expect(onRangeChange).toHaveBeenCalledWith('7d');

    // Keyboard scrub Left Arrow moves from last point (31.0) to peak point (48.5)
    const region = screen.getByRole('region', { name: /Network Throughput interactive area chart/i });
    region.focus();
    await user.keyboard('{ArrowLeft}');
    expect(screen.getByText(/48\.5 Mbps/)).toBeInTheDocument();

    // Toggle accessible table fallback
    await user.click(screen.getByRole('button', { name: 'View Data Table' }));
    expect(screen.getByRole('table')).toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: /RX Mbps/i })).toBeInTheDocument();
  });

  it('never emits NaN SVG attributes and aligns sparse secondary series by original point index', () => {
    const sparsePoints: TelemetrySeriesPoint[] = [
      { ts: 1700000000, primary: 10 },
      { ts: 1700000060, primary: Number.NaN, secondary: 25 },
      { ts: 1700000120, primary: 50, secondary: 30 },
    ];

    const { container } = render(
      <NodeTelemetryChart
        title="Sparse Telemetry"
        unit="Mbps"
        points={sparsePoints}
        range="1h"
        onRangeChange={vi.fn()}
        primaryLabel="RX"
        secondaryLabel="TX"
      />,
    );

    const svg = container.querySelector('svg');
    expect(svg).not.toBeNull();
    expect(svg!.innerHTML).not.toContain('NaN');

    // Secondary path must start at index 1 (x = 44 + (1/2)*540 = 314.0), not index 0 (44.0)
    const secondaryPath = container.querySelector('path[stroke="#4FD1C5"]');
    expect(secondaryPath).not.toBeNull();
    expect(secondaryPath!.getAttribute('d')).toMatch(/^M 314\.0 /);
  });

  it('handles all-NaN primary series without emitting NaN attributes', () => {
    const allNan: TelemetrySeriesPoint[] = [
      { ts: 1700000000, primary: Number.NaN },
      { ts: 1700000060, primary: Number.POSITIVE_INFINITY },
    ];

    const { container } = render(
      <NodeTelemetryChart
        title="All NaN"
        unit="%"
        points={allNan}
        range="1h"
        onRangeChange={vi.fn()}
        primaryLabel="CPU"
      />,
    );

    const svg = container.querySelector('svg');
    expect(svg).not.toBeNull();
    expect(svg!.innerHTML).not.toContain('NaN');
  });
});
