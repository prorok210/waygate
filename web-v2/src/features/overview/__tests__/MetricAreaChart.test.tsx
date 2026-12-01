import { fireEvent, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import type { MetricPointDTO } from '../../../api/types';
import { MetricAreaChart } from '../MetricAreaChart';

const POINTS: MetricPointDTO[] = [
  {
    ts: 1733072400, // 17:00 UTC
    cpu_pct: 18,
    mem_used_bytes: 1024 ** 3,
    mem_total_bytes: 4 * 1024 ** 3,
    net_rx_bps: 72_000_000,
    net_tx_bps: 54_000_000,
    disk_used_pct: 32,
    load1: 0.4,
    xray_up_ratio: 1,
    active_users: 20,
  },
  {
    ts: 1733073300, // 17:15 UTC
    cpu_pct: 24,
    mem_used_bytes: 1.4 * 1024 ** 3,
    mem_total_bytes: 4 * 1024 ** 3,
    net_rx_bps: 104_000_000,
    net_tx_bps: 88_000_000,
    disk_used_pct: 34,
    load1: 0.6,
    xray_up_ratio: 1,
    active_users: 31,
  },
  {
    ts: 1733074200, // 17:30 UTC
    cpu_pct: 64,
    mem_used_bytes: 2.6 * 1024 ** 3,
    mem_total_bytes: 4 * 1024 ** 3,
    net_rx_bps: 162_000_000,
    net_tx_bps: 132_000_000,
    disk_used_pct: 35,
    load1: 1.4,
    xray_up_ratio: 0.8,
    active_users: 54,
  },
  {
    ts: 1733075100, // 17:45 UTC
    cpu_pct: 38,
    mem_used_bytes: 1.9 * 1024 ** 3,
    mem_total_bytes: 4 * 1024 ** 3,
    net_rx_bps: 118_000_000,
    net_tx_bps: 98_000_000,
    disk_used_pct: 35,
    load1: 0.8,
    xray_up_ratio: 1,
    active_users: 42,
  },
];

describe('MetricAreaChart', () => {
  it('renders 45deg hatch band, 24h Baseline, primary & secondary SVG paths, and xray strip', () => {
    render(
      <MemoryRouter>
        <MetricAreaChart title="Cluster Telemetry" points={POINTS} range="1h" onRangeChange={vi.fn()} />
      </MemoryRouter>,
    );

    expect(screen.getByTestId('metric-chart-peak-hatch')).toBeInTheDocument();
    expect(screen.getByTestId('metric-chart-baseline')).toHaveTextContent('24h Baseline');
    expect(screen.getByTestId('metric-chart-primary-line')).toBeInTheDocument();
    expect(screen.getByTestId('metric-chart-secondary-line')).toBeInTheDocument();
    expect(screen.getByLabelText('Xray uptime across sample window')).toBeInTheDocument();
  });

  it('switches metric tabs, time ranges, and toggles legend series without hiding both', async () => {
    const user = userEvent.setup();
    const onMetricChange = vi.fn();
    const onRangeChange = vi.fn();

    render(
      <MemoryRouter>
        <MetricAreaChart
          points={POINTS}
          range="1h"
          onRangeChange={onRangeChange}
          onMetricChange={onMetricChange}
        />
      </MemoryRouter>,
    );

    await user.click(screen.getByRole('tab', { name: 'CPU %' }));
    expect(onMetricChange).toHaveBeenCalledWith('cpu');

    await user.click(screen.getByRole('button', { name: '24h' }));
    expect(onRangeChange).toHaveBeenCalledWith('24h');

    // Toggle secondary series off
    const secondaryLegend = screen.getByRole('button', { name: 'RAM %' });
    expect(secondaryLegend).toHaveAttribute('aria-pressed', 'true');
    await user.click(secondaryLegend);
    expect(secondaryLegend).toHaveAttribute('aria-pressed', 'false');
    expect(screen.queryByTestId('metric-chart-secondary-line')).not.toBeInTheDocument();

    // Primary remains locked on when secondary is already off
    const primaryLegend = screen.getByRole('button', { name: 'CPU %' });
    await user.click(primaryLegend);
    expect(primaryLegend).toHaveAttribute('aria-pressed', 'true');
  });

  it('supports keyboard scrubbing (ArrowLeft, ArrowRight, Home, End) and accessible Table View toggle', async () => {
    const user = userEvent.setup();
    render(
      <MemoryRouter>
        <MetricAreaChart points={POINTS} />
      </MemoryRouter>,
    );

    const svg = screen.getByRole('img');
    const tooltip = screen.getByTestId('metric-chart-tooltip');
    expect(tooltip).toHaveTextContent('17:30 UTC · Peak');

    fireEvent.keyDown(svg, { key: 'Home' });
    expect(within(tooltip).getByText('17:00 UTC')).toBeInTheDocument();
    expect(within(tooltip).getByText('72.0 Mbps')).toBeInTheDocument();

    fireEvent.keyDown(svg, { key: 'ArrowRight' });
    expect(within(tooltip).getByText('17:15 UTC')).toBeInTheDocument();

    fireEvent.keyDown(svg, { key: 'End' });
    expect(within(tooltip).getByText('17:45 UTC')).toBeInTheDocument();

    fireEvent.keyDown(svg, { key: 'ArrowLeft' });
    expect(tooltip).toHaveTextContent('17:30 UTC · Peak');

    // Toggle accessible Table View
    const tableToggle = screen.getByRole('button', { name: 'Table View' });
    await user.click(tableToggle);
    expect(screen.getByRole('table')).toBeInTheDocument();
    expect(screen.getByText('162.0 Mbps')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Chart View' }));
    expect(screen.getByRole('img')).toBeInTheDocument();
  });

  it('renders honest empty state for 0 points and unique SVG defs IDs across multiple charts', () => {
    const { container } = render(
      <MemoryRouter>
        <div>
          <MetricAreaChart title="CPU" points={POINTS} metric="cpu" tabs={[]} />
          <MetricAreaChart title="RAM" points={POINTS} metric="ram" tabs={[]} />
          <MetricAreaChart title="Empty" points={[]} tabs={[]} />
        </div>
      </MemoryRouter>,
    );

    expect(screen.getByText('No telemetry points recorded for this window')).toBeInTheDocument();

    const patternIds = Array.from(container.querySelectorAll('pattern')).map((el) => el.id);
    expect(patternIds).toHaveLength(2);
    expect(new Set(patternIds).size).toBe(2);
  });

  it('keeps primary curve visible when switching from 2-series with primary hidden to 1-series Active Users', async () => {
    const user = userEvent.setup();
    render(
      <MemoryRouter>
        <MetricAreaChart points={POINTS} />
      </MemoryRouter>,
    );

    const primaryLegend = screen.getByRole('button', { name: 'RX / Primary' });
    await user.click(primaryLegend);
    expect(primaryLegend).toHaveAttribute('aria-pressed', 'false');
    expect(screen.queryByTestId('metric-chart-primary-line')).not.toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'Active Users' }));
    expect(screen.getByTestId('metric-chart-primary-line')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Active Users' })).toHaveAttribute('aria-pressed', 'true');
  });

  it('never renders NaN in SVG paths when mem_used_bytes is NaN', () => {
    const firstPt = POINTS[0]!;
    const badPoints: MetricPointDTO[] = [{ ...firstPt, mem_used_bytes: Number.NaN }, ...POINTS.slice(1)];

    render(
      <MemoryRouter>
        <MetricAreaChart points={badPoints} metric="ram" tabs={[]} />
      </MemoryRouter>,
    );

    const d = screen.getByTestId('metric-chart-primary-line').getAttribute('d') ?? '';
    expect(d).not.toContain('NaN');
  });

  it('moves DOM focus with roving tabIndex on ArrowLeft/ArrowRight/Home/End and supports pointerDown scrub + dynamic baseline pill', () => {
    const highThroughputPoints: MetricPointDTO[] = POINTS.map((pt, idx) => ({
      ...pt,
      net_rx_bps: idx === 2 ? 14_000_000_000 : 12_345_600_000,
    }));

    render(
      <MemoryRouter>
        <MetricAreaChart points={highThroughputPoints} />
      </MemoryRouter>,
    );

    const throughputTab = screen.getByRole('tab', { name: 'Throughput' });
    const cpuTab = screen.getByRole('tab', { name: 'CPU %' });
    const usersTab = screen.getByRole('tab', { name: 'Active Users' });

    throughputTab.focus();
    fireEvent.keyDown(throughputTab, { key: 'ArrowRight' });
    expect(cpuTab).toHaveFocus();
    expect(cpuTab).toHaveAttribute('aria-selected', 'true');

    fireEvent.keyDown(cpuTab, { key: 'End' });
    expect(usersTab).toHaveFocus();

    fireEvent.keyDown(usersTab, { key: 'Home' });
    expect(throughputTab).toHaveFocus();

    fireEvent.keyDown(throughputTab, { key: 'ArrowLeft' });
    expect(usersTab).toHaveFocus();

    fireEvent.keyDown(usersTab, { key: 'Home' });
    expect(throughputTab).toHaveFocus();

    const baselineRect = screen.getByTestId('metric-chart-baseline').querySelector('rect');
    expect(Number(baselineRect?.getAttribute('width'))).toBeGreaterThan(186);

    const svg = screen.getByRole('img');
    vi.spyOn(svg, 'getBoundingClientRect').mockReturnValue({
      x: 0,
      y: 0,
      left: 0,
      top: 0,
      right: 640,
      bottom: 220,
      width: 640,
      height: 220,
      toJSON: () => ({}),
    });
    fireEvent.pointerDown(svg, { clientX: 46 });
    expect(within(screen.getByTestId('metric-chart-tooltip')).getByText('17:00 UTC')).toBeInTheDocument();
  });
});
