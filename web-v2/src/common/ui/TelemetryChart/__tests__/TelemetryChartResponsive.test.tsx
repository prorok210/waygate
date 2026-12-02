import { act, fireEvent, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import { TelemetryChart } from '../TelemetryChart';
import { PAD_LEFT, PAD_RIGHT, SVG_WIDTH } from '../TelemetrySvgPlot';
import type { TelemetrySeriesPoint } from '../telemetryMath';

const SAMPLE_POINTS: TelemetrySeriesPoint[] = [
  { ts: 1733072400, primary: 40, secondary: 20 },
  { ts: 1733073300, primary: 80, secondary: 50 },
  { ts: 1733074200, primary: 60, secondary: 35 },
];

class MockResizeObserver {
  static instances: MockResizeObserver[] = [];

  readonly callback: ResizeObserverCallback;
  observed: Element[] = [];
  disconnected = false;

  constructor(callback: ResizeObserverCallback) {
    this.callback = callback;
    MockResizeObserver.instances.push(this);
  }

  observe(target: Element) {
    this.observed.push(target);
  }

  unobserve(target: Element) {
    this.observed = this.observed.filter((el) => el !== target);
  }

  disconnect() {
    this.disconnected = true;
  }

  trigger(width: number, height = 220) {
    const target = this.observed[0];
    if (!target) return;
    const entry = {
      target,
      contentRect: {
        width,
        height,
        top: 0,
        left: 0,
        right: width,
        bottom: height,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      },
    } as ResizeObserverEntry;
    this.callback([entry], this as unknown as ResizeObserver);
  }
}

describe('TelemetryChart responsive width', () => {
  const originalResizeObserver = globalThis.ResizeObserver;

  afterEach(() => {
    MockResizeObserver.instances = [];
    if (originalResizeObserver === undefined) {
      delete (globalThis as { ResizeObserver?: typeof ResizeObserver }).ResizeObserver;
    } else {
      globalThis.ResizeObserver = originalResizeObserver;
    }
    vi.restoreAllMocks();
  });

  it('falls back to SVG_WIDTH (640) when ResizeObserver is unavailable', () => {
    delete (globalThis as { ResizeObserver?: typeof ResizeObserver }).ResizeObserver;

    const { container } = render(
      <TestMemoryRouter>
        <TelemetryChart title="Fallback Width" points={SAMPLE_POINTS} range="1h" primaryLabel="RX" />
      </TestMemoryRouter>,
    );

    const svg = container.querySelector('svg');
    expect(svg).toHaveAttribute('viewBox', `0 0 ${SVG_WIDTH} 220`);

    const avgLine = screen.getByTestId('telemetry-chart-average').querySelector('line');
    expect(avgLine).toHaveAttribute('x2', String(SVG_WIDTH - PAD_RIGHT));
  });

  it('adapts SVG viewBox, grid lines, plot geometry, and scrub coordinates to container width via ResizeObserver', async () => {
    const user = userEvent.setup();
    globalThis.ResizeObserver = MockResizeObserver as unknown as typeof ResizeObserver;

    const { container, unmount } = render(
      <TestMemoryRouter>
        <TelemetryChart
          title="Wide Telemetry"
          points={SAMPLE_POINTS}
          range="1h"
          primaryLabel="RX"
          secondaryLabel="TX"
          formatValue={(v) => `${v.toFixed(1)} Mbps`}
        />
      </TestMemoryRouter>,
    );

    expect(MockResizeObserver.instances).toHaveLength(1);
    const observer = MockResizeObserver.instances[0]!;

    act(() => {
      observer.trigger(960);
    });

    const svg = container.querySelector('svg')!;
    expect(svg).toHaveAttribute('viewBox', '0 0 960 220');

    const expectedX2 = String(960 - PAD_RIGHT);
    const avgLine = screen.getByTestId('telemetry-chart-average').querySelector('line');
    expect(avgLine).toHaveAttribute('x2', expectedX2);

    const primaryLine = screen.getByTestId('telemetry-chart-primary-line');
    const pathD = primaryLine.getAttribute('d') ?? '';
    const plotWidth = 960 - PAD_LEFT - PAD_RIGHT;
    const midpointX = (PAD_LEFT + plotWidth / 2).toFixed(1);
    expect(pathD).toContain(`${midpointX},`);

    // Pointer scrubbing at the right edge of a 960px SVG selects the final point
    vi.spyOn(svg, 'getBoundingClientRect').mockReturnValue({
      left: 0,
      top: 0,
      width: 960,
      height: 220,
      right: 960,
      bottom: 220,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    });
    fireEvent.pointerMove(svg, { clientX: 940 });
    const tooltip = screen.getByTestId('telemetry-chart-tooltip');
    expect(within(tooltip).getByText('60.0 Mbps')).toBeInTheDocument();

    // Very narrow container clamps svgWidth to minimum 320
    act(() => {
      observer.trigger(200);
    });
    expect(svg).toHaveAttribute('viewBox', '0 0 320 220');

    // Switching to Table View disconnects the ResizeObserver cleanly
    await user.click(screen.getByRole('button', { name: 'Table View' }));
    expect(observer.disconnected).toBe(true);

    // Switching back to Chart View attaches a fresh observer
    await user.click(screen.getByRole('button', { name: 'Chart View' }));
    expect(MockResizeObserver.instances).toHaveLength(2);
    const secondObserver = MockResizeObserver.instances[1]!;
    expect(secondObserver.disconnected).toBe(false);

    unmount();
    expect(secondObserver.disconnected).toBe(true);
  });
});
