import { act, fireEvent, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import { TelemetryChart, computeSeriesStats, formatChartAxisTimestamp } from '../TelemetryChart';
import type { TelemetrySeriesPoint } from '../TelemetryChart';

const POINTS_1H: TelemetrySeriesPoint[] = [
  { ts: 1733072400, primary: 72, secondary: 54 }, // 17:00 UTC
  { ts: 1733073300, primary: 104, secondary: 88 }, // 17:15 UTC
  { ts: 1733074200, primary: 162, secondary: 132 }, // 17:30 UTC
  { ts: 1733075100, primary: 118, secondary: 98 }, // 17:45 UTC
];

const POINTS_24H: TelemetrySeriesPoint[] = [
  { ts: 1733082300, primary: 40 }, // 2024-12-01 19:45 UTC
  { ts: 1733111100, primary: 85 }, // 2024-12-02 03:45 UTC
  { ts: 1733139900, primary: 60 }, // 2024-12-02 11:45 UTC
  { ts: 1733168700, primary: 52 }, // 2024-12-02 19:45 UTC (24h later!)
];

describe('TelemetryChart & telemetryMath', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });
  it('renders honest Window avg reference (never 24h Baseline), clean plot without hatched peak ReferenceArea, and non-colliding 24h X-axis labels', () => {
    const { container } = render(
      <TestMemoryRouter>
        <TelemetryChart
          title="Network Throughput"
          points={POINTS_24H}
          range="24h"
          onRangeChange={vi.fn()}
          primaryLabel="RX Mbps"
          unit="Mbps"
        />
      </TestMemoryRouter>,
    );

    const avgGroup = screen.getByTestId('telemetry-chart-average');
    expect(avgGroup).toHaveTextContent('Window avg');
    expect(screen.queryByText(/24h Baseline/i)).not.toBeInTheDocument();

    // No hatched peak box cluttering the curve; chart uses semantic CSS vars (no raw hex)
    expect(container.querySelector('pattern')).toBeNull();
    const surface = container.querySelector('svg.telemetry-svg-surface');
    expect(surface).not.toBeNull();
    expect(surface!.innerHTML).not.toMatch(/#[0-9a-fA-F]{3,6}\b/);

    // 24h axis ticks must include MM-DD so start and end timestamps 24h apart never collide
    const xTicks = screen.getAllByTestId('telemetry-chart-xtick').map((el) => el.textContent);
    expect(xTicks[0]).toBe('12-01 19:45');
    expect(xTicks[xTicks.length - 1]).toBe('12-02 19:45');
    expect(xTicks[0]).not.toBe(xTicks[xTicks.length - 1]);
  });

  it('supports range switcher, legend toggles (never hiding both), keyboard scrub, and Table View', async () => {
    const user = userEvent.setup({ delay: null });
    const onRangeChange = vi.fn();

    const { container } = render(
      <TestMemoryRouter>
        <TelemetryChart
          title="Cluster Telemetry"
          points={POINTS_1H}
          range="1h"
          onRangeChange={onRangeChange}
          primaryLabel="RX"
          secondaryLabel="TX"
          formatValue={(v) => `${v.toFixed(1)} Mbps`}
        />
      </TestMemoryRouter>,
    );

    // Range switcher top-right
    await user.click(screen.getByRole('radio', { name: '24h' }));
    expect(onRangeChange).toHaveBeenCalledWith('24h');

    // Both SVG area curves initially render
    expect(container.querySelector('.telemetry-primary-area .telemetry-area-curve')).not.toBeNull();
    expect(container.querySelector('.telemetry-secondary-area .telemetry-area-curve')).not.toBeNull();

    // Legend toggle secondary off, primary remains locked on
    const txLegend = screen.getByRole('button', { name: 'TX' });
    const rxLegend = screen.getByRole('button', { name: 'RX' });
    await user.click(txLegend);
    expect(txLegend).toHaveAttribute('aria-pressed', 'false');
    expect(container.querySelector('.telemetry-secondary-area')).toBeNull();

    await user.click(rxLegend);
    expect(rxLegend).toHaveAttribute('aria-pressed', 'true');
    expect(container.querySelector('.telemetry-primary-area .telemetry-area-curve')).not.toBeNull();

    // Keyboard scrubbing on accessible role="img" container (without nested tabbable elements)
    const chartImg = screen.getByRole('img');
    expect(chartImg.querySelectorAll('[tabindex="0"]')).toHaveLength(0);

    const tooltip = screen.getByTestId('telemetry-chart-tooltip');
    expect(tooltip).toHaveTextContent('17:30 UTC · Peak');

    fireEvent.keyDown(chartImg, { key: 'Home' });
    expect(within(tooltip).getByText('17:00 UTC')).toBeInTheDocument();
    expect(within(tooltip).getByText('72.0 Mbps')).toBeInTheDocument();

    fireEvent.keyDown(chartImg, { key: 'ArrowRight' });
    expect(within(tooltip).getByText('17:15 UTC')).toBeInTheDocument();
    expect(within(tooltip).getByText('104.0 Mbps')).toBeInTheDocument();

    fireEvent.keyDown(chartImg, { key: 'End' });
    expect(within(tooltip).getByText('17:45 UTC')).toBeInTheDocument();

    // Table View toggle (scrollable region is keyboard-focusable for axe-core compliance)
    await user.click(screen.getByRole('button', { name: 'Table View' }));
    const telemetryTable = screen.getByRole('table');
    expect(telemetryTable).toBeInTheDocument();
    expect(telemetryTable.parentElement).toHaveAttribute('tabindex', '0');
    expect(screen.getByRole('columnheader', { name: 'vs Window avg' })).toBeInTheDocument();
    expect(screen.getByText('162.0 Mbps')).toBeInTheDocument();
    // Delta column renders real unit differences instead of %
    expect(screen.getByText('+48.0 Mbps')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Chart View' }));
    expect(screen.getByRole('img')).toBeInTheDocument();
  });

  it('tracks pointer continuously across intermediate timestamps without jumping the readout card', () => {
    const smoothPoints: TelemetrySeriesPoint[] = [
      { ts: 1733072400, primary: 100, secondary: 50, total: 4096 },
      { ts: 1733072700, primary: 200, secondary: 100, total: 4096 },
      { ts: 1733073000, primary: 140, secondary: 80, total: 4096 },
    ];

    const { container } = render(
      <TestMemoryRouter>
        <TelemetryChart
          title="Smooth Scrubbing"
          points={smoothPoints}
          range="1h"
          primaryLabel="RX"
          secondaryLabel="TX"
          formatValue={(v) => `${v.toFixed(0)} Mbps`}
          formatTotal={(t) => `${t} MiB`}
        />
      </TestMemoryRouter>,
    );

    const tooltip = screen.getByTestId('telemetry-chart-tooltip');
    // Peak initially active in stable readout slot with unit delta (never % vs avg) and total capacity
    expect(tooltip).toHaveTextContent('17:05 UTC · Peak');
    expect(tooltip).toHaveTextContent('200 Mbps');
    expect(tooltip).toHaveTextContent('/ 4096 MiB');
    expect(tooltip).not.toHaveTextContent('% vs avg');

    const plotHost = screen.getByTestId('telemetry-plot-surface');
    vi.spyOn(plotHost, 'getBoundingClientRect').mockReturnValue({
      left: 0,
      top: 0,
      right: 640,
      bottom: 220,
      width: 640,
      height: 220,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    });

    // Plot area with default yAxisWidth=48, margin.right=16 => plotLeft=48, plotWidth=576.
    // Pointer at 25% of plot width (48 + 0.25 * 576 = 192) => halfway between 17:00 and 17:05 (17:02:30 -> 17:02 UTC)
    fireEvent.pointerMove(plotHost, { clientX: 192, clientY: 110 });
    expect(screen.getByTestId('telemetry-chart-tooltip')).toBe(tooltip);
    expect(tooltip).toHaveTextContent('17:02 UTC');
    const matchMid = tooltip.textContent?.match(/(\d+) Mbps/);
    expect(matchMid).not.toBeNull();
    const interpolatedVal = Number(matchMid![1]);
    expect(interpolatedVal).toBeGreaterThan(100);
    expect(interpolatedVal).toBeLessThan(200);

    // Leaving pointer restores peak readout smoothly in the exact same DOM node
    fireEvent.pointerLeave(plotHost);
    expect(screen.getByTestId('telemetry-chart-tooltip')).toBe(tooltip);
    expect(tooltip).toHaveTextContent('17:05 UTC · Peak');
    expect(container.querySelectorAll('[data-testid="telemetry-chart-tooltip"]')).toHaveLength(1);
  });

  it('breaks the curve at data gaps and displays No sample when scrubbing inside a gap', () => {
    const gappedPoints: TelemetrySeriesPoint[] = [
      { ts: 1733072400, primary: 20 },
      { ts: 1733072460, primary: 30 },
      { ts: 1733072520, primary: 40 },
      { ts: 1733073120, primary: 50 },
      { ts: 1733073180, primary: 60 },
    ];

    render(
      <TestMemoryRouter>
        <TelemetryChart
          title="Gapped Series"
          points={gappedPoints}
          range="1h"
          primaryLabel="CPU"
          unit="%"
          formatValue={(v) => `${v.toFixed(1)}%`}
        />
      </TestMemoryRouter>,
    );

    const plotHost = screen.getByTestId('telemetry-plot-surface');
    vi.spyOn(plotHost, 'getBoundingClientRect').mockReturnValue({
      left: 0,
      top: 0,
      right: 640,
      bottom: 220,
      width: 640,
      height: 220,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    });

    // Midpoint of [1733072400 .. 1733073180] is 1733072790, inside the missing gap
    fireEvent.pointerMove(plotHost, { clientX: 48 + 576 * 0.5, clientY: 110 });
    expect(screen.getByTestId('telemetry-chart-tooltip')).toHaveTextContent('No sample');
  });

  it('handles sparse/NaN series cleanly without NaN SVG attributes and aligns secondary points by index', () => {
    const sparse: TelemetrySeriesPoint[] = [
      { ts: 1700000000, primary: 10 },
      { ts: 1700000060, primary: Number.NaN, secondary: 25 },
      { ts: 1700000120, primary: 50, secondary: 30 },
    ];

    const { container } = render(
      <TestMemoryRouter>
        <TelemetryChart
          title="Sparse Series"
          points={sparse}
          range="1h"
          primaryLabel="RX"
          secondaryLabel="TX"
        />
      </TestMemoryRouter>,
    );

    const svg = container.querySelector('svg.telemetry-svg-surface');
    expect(svg).not.toBeNull();
    expect(svg!.innerHTML).not.toContain('NaN');

    const secondaryCurve = container.querySelector('.telemetry-secondary-area .telemetry-area-curve');
    expect(secondaryCurve).not.toBeNull();
    // Index 1 of 3 points maps to YAxis width (48) + 0.5 * plot width (576) = 336
    expect(secondaryCurve!.getAttribute('d')).toMatch(/^M336(?:\.0)?,/);

    // Keyboard scrubbing onto index 1 (primary=NaN, secondary=25) keeps readout visible with secondary value
    fireEvent.keyDown(screen.getByRole('img'), { key: 'Home' });
    fireEvent.keyDown(screen.getByRole('img'), { key: 'ArrowRight' });
    expect(screen.getByTestId('telemetry-chart-tooltip')).toHaveTextContent('25.0');

    // Hiding the TX series keeps the anchored readout mounted with No sample rather than collapsing it
    fireEvent.click(screen.getByRole('button', { name: 'TX' }));
    expect(screen.getByTestId('telemetry-chart-tooltip')).toHaveTextContent('No sample');
  });

  it('computes honest stats and formats timestamps per range', () => {
    expect(computeSeriesStats([])).toBeNull();
    expect(computeSeriesStats([Number.NaN, Number.POSITIVE_INFINITY])).toBeNull();

    const stats = computeSeriesStats([50, 150, 100]);
    expect(stats?.avg).toBe(100);
    expect(stats?.peakIndex).toBe(1);
    expect(stats?.deltaVsAvgPct).toBe(0);

    expect(formatChartAxisTimestamp(1733074800, '1h')).toBe('17:40');
    expect(formatChartAxisTimestamp(1733074800, '6h')).toBe('17:40');
    expect(formatChartAxisTimestamp(1733074800, '24h')).toBe('12-01 17:40');
    expect(formatChartAxisTimestamp(1733074800, '7d')).toBe('12-01 17:40');
  });

  it('flips Window avg pill to the right side when the active/peak point sits in the left portion of the plot', () => {
    const leftPeakPoints: TelemetrySeriesPoint[] = [
      { ts: 1733072400, primary: 185 },
      { ts: 1733073300, primary: 112 },
      { ts: 1733074200, primary: 94 },
      { ts: 1733075100, primary: 88 },
      { ts: 1733076000, primary: 101 },
    ];

    render(
      <TestMemoryRouter>
        <TelemetryChart
          title="CPU Utilization"
          points={leftPeakPoints}
          range="1h"
          primaryLabel="CPU %"
          unit="%"
        />
      </TestMemoryRouter>,
    );

    const avgGroup = screen.getByTestId('telemetry-chart-average');
    const avgRect = avgGroup.querySelector('rect');
    expect(avgGroup).toHaveAttribute('data-align', 'right');
    expect(avgRect).not.toBeNull();
    const rightAlignedX = Number(avgRect!.getAttribute('x'));
    expect(rightAlignedX).toBeGreaterThan(200);
    expect(Number(avgRect!.getAttribute('y'))).toBeGreaterThanOrEqual(52);

    // Scrubbing to the rightmost sample returns the Window avg pill to the left edge
    fireEvent.keyDown(screen.getByRole('img'), { key: 'End' });
    const leftAlignedGroup = screen.getByTestId('telemetry-chart-average');
    const leftAlignedRect = leftAlignedGroup.querySelector('rect');
    expect(leftAlignedGroup).toHaveAttribute('data-align', 'left');
    expect(Number(leftAlignedRect!.getAttribute('x'))).toBeLessThan(rightAlignedX);
  });

  it('uses scale-aware default Y-axis ticks for sub-1 and sub-10 series instead of collapsing to 0 / 0 / 0', () => {
    const subOnePoints: TelemetrySeriesPoint[] = [
      { ts: 1733072400, primary: 0.1, secondary: 0.25 },
      { ts: 1733073300, primary: 0.2, secondary: 0.3 },
    ];
    const { rerender } = render(
      <TestMemoryRouter>
        <TelemetryChart
          title="Low Throughput"
          points={subOnePoints}
          range="1h"
          primaryLabel="RX"
          secondaryLabel="TX"
        />
      </TestMemoryRouter>,
    );

    const subOneTicks = screen.getAllByTestId('telemetry-chart-ytick').map((el) => el.textContent);
    expect(subOneTicks).toEqual(['0.35', '0.18', '0']);

    const subTenPoints: TelemetrySeriesPoint[] = [
      { ts: 1733072400, primary: 1.5 },
      { ts: 1733073300, primary: 4.0 },
    ];
    rerender(
      <TestMemoryRouter>
        <TelemetryChart title="Medium Throughput" points={subTenPoints} range="1h" primaryLabel="RX" />
      </TestMemoryRouter>,
    );
    const subTenTicks = screen.getAllByTestId('telemetry-chart-ytick').map((el) => el.textContent);
    expect(subTenTicks).toEqual(['4.7', '2.4', '0']);
  });

  it('caps explicit yAxisMax at capacity (4.0 GiB) even when RAM usage exceeds 95%', () => {
    const gib = 1024 ** 3;
    const totalRam = 4 * gib;
    const highRamPoints: TelemetrySeriesPoint[] = [
      { ts: 1733072400, primary: 3.6 * gib, total: totalRam },
      { ts: 1733072460, primary: 3.92 * gib, total: totalRam },
    ];

    render(
      <TestMemoryRouter>
        <TelemetryChart
          title="Memory Usage"
          points={highRamPoints}
          range="1h"
          primaryLabel="RAM"
          yAxisMax={totalRam}
          formatValue={(v) => `${(v / gib).toFixed(1)} GiB`}
          formatAxisTick={(v) => (v === 0 ? '0' : `${(v / gib).toFixed(1)} GiB`)}
        />
      </TestMemoryRouter>,
    );

    const ticks = screen.getAllByTestId('telemetry-chart-ytick').map((el) => el.textContent);
    expect(ticks).toEqual(['4.0 GiB', '2.0 GiB', '0']);
  });

  it('supports teal primaryColor and compact layout down to 130px height with borderless average label', () => {
    const { container } = render(
      <TestMemoryRouter>
        <TelemetryChart
          title="Disk I/O"
          points={POINTS_1H}
          range="1h"
          primaryLabel="Read"
          primaryColor="teal"
          compact
          height={130}
        />
      </TestMemoryRouter>,
    );

    const surface = screen.getByTestId('telemetry-plot-surface');
    expect(surface).toHaveStyle({ height: '130px' });

    const avgRect = screen.getByTestId('telemetry-chart-average').querySelector('rect');
    expect(avgRect).toHaveAttribute('rx', '4');
    expect(avgRect).toHaveAttribute('stroke', 'none');

    const tooltip = screen.getByTestId('telemetry-chart-tooltip');
    expect(tooltip.className).not.toContain('shadow-overlay');
    expect(container.querySelector('section')?.className).toContain('p-3.5');
  });

  it('renders variant="clean" with minimal header, muted average line, and working chart/table toggle', () => {
    render(
      <TestMemoryRouter>
        <TelemetryChart
          variant="clean"
          title="CPU"
          points={POINTS_1H}
          range="1h"
          primaryLabel="CPU %"
          headlineValue="24.5"
          headlineUnit="%"
          tableToggleLabels={{ showTable: 'View Data Table', showChart: 'View Chart' }}
        />
      </TestMemoryRouter>,
    );

    expect(screen.getByText('24.5')).toBeInTheDocument();
    expect(screen.getByTestId('telemetry-plot-surface')).toBeInTheDocument();
    expect(screen.queryByTestId('telemetry-chart-average')).not.toBeInTheDocument();
    expect(screen.queryByRole('radiogroup', { name: /time range/i })).not.toBeInTheDocument();

    const toggle = screen.getByRole('button', { name: 'View Data Table' });
    fireEvent.click(toggle);
    expect(screen.getByRole('table')).toBeInTheDocument();
    const chartBtn = screen.getByRole('button', { name: 'View Chart' });
    expect(chartBtn).toBeInTheDocument();
    expect(chartBtn).not.toHaveAttribute('aria-pressed');
  });

  it('caches getBoundingClientRect across pointermove events and throttles rapid moves via requestAnimationFrame', () => {
    const rafQueue: FrameRequestCallback[] = [];
    const rafSpy = vi.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => {
      rafQueue.push(cb);
      return rafQueue.length;
    });
    vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(() => {});

    render(
      <TestMemoryRouter>
        <TelemetryChart
          title="Scrub Perf"
          points={[
            { ts: 1733072400, primary: 10 },
            { ts: 1733072700, primary: 50 },
            { ts: 1733073000, primary: 90 },
          ]}
          range="1h"
          primaryLabel="CPU"
          unit="%"
          formatValue={(v) => `${v.toFixed(0)}%`}
        />
      </TestMemoryRouter>,
    );

    const plotHost = screen.getByTestId('telemetry-plot-surface');
    const rectSpy = vi.spyOn(plotHost, 'getBoundingClientRect').mockReturnValue({
      left: 0,
      top: 0,
      right: 640,
      bottom: 220,
      width: 640,
      height: 220,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    });

    fireEvent.pointerEnter(plotHost);
    expect(rectSpy).toHaveBeenCalledTimes(1);

    fireEvent.pointerMove(plotHost, { clientX: 120, clientY: 100 });
    fireEvent.pointerMove(plotHost, { clientX: 200, clientY: 100 });
    fireEvent.pointerMove(plotHost, { clientX: 300, clientY: 100 });
    fireEvent.pointerMove(plotHost, { clientX: 400, clientY: 100 });
    fireEvent.pointerMove(plotHost, { clientX: 624, clientY: 100 });

    expect(rectSpy).toHaveBeenCalledTimes(1);
    expect(rafSpy).toHaveBeenCalledTimes(1);

    act(() => {
      rafQueue.shift()?.(16);
    });
    expect(screen.getByTestId('telemetry-chart-tooltip')).toHaveTextContent('17:10 UTC');
    expect(rectSpy).toHaveBeenCalledTimes(1);
  });
});
