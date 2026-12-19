import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import { TelemetryChart } from '../TelemetryChart';
import { DEFAULT_CHART_WIDTH } from '../TelemetryRechartsPlot';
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

describe('TelemetryChart responsive width (Recharts ResponsiveContainer)', () => {
  const originalResizeObserver = globalThis.ResizeObserver;
  const originalClientWidth = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'clientWidth');
  const originalClientHeight = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'clientHeight');

  afterEach(() => {
    MockResizeObserver.instances = [];
    if (originalResizeObserver === undefined) {
      delete (globalThis as { ResizeObserver?: typeof ResizeObserver }).ResizeObserver;
    } else {
      globalThis.ResizeObserver = originalResizeObserver;
    }
    if (originalClientWidth) {
      Object.defineProperty(HTMLElement.prototype, 'clientWidth', originalClientWidth);
    } else {
      delete (HTMLElement.prototype as { clientWidth?: number }).clientWidth;
    }
    if (originalClientHeight) {
      Object.defineProperty(HTMLElement.prototype, 'clientHeight', originalClientHeight);
    } else {
      delete (HTMLElement.prototype as { clientHeight?: number }).clientHeight;
    }
    vi.restoreAllMocks();
  });

  it('falls back to DEFAULT_CHART_WIDTH (640) via initialDimension when ResizeObserver or layout is unavailable', () => {
    delete (globalThis as { ResizeObserver?: typeof ResizeObserver }).ResizeObserver;

    const { container } = render(
      <TestMemoryRouter>
        <TelemetryChart title="Fallback Width" points={SAMPLE_POINTS} range="1h" primaryLabel="RX" />
      </TestMemoryRouter>,
    );

    const svg = container.querySelector('svg.recharts-surface');
    expect(svg).not.toBeNull();
    expect(svg).toHaveAttribute('viewBox', `0 0 ${DEFAULT_CHART_WIDTH} 220`);
    expect(container.querySelector('.telemetry-primary-area .recharts-area-curve')).not.toBeNull();
    expect(screen.getByTestId('telemetry-chart-average')).toHaveTextContent('Window avg');
  });

  it('adapts Recharts SVG width, plot geometry, and ResizeObserver lifecycle across container resizes and view toggles', async () => {
    const user = userEvent.setup({ delay: null });
    let mockWidth = 960;
    Object.defineProperty(HTMLElement.prototype, 'clientWidth', {
      configurable: true,
      get: () => mockWidth,
    });
    Object.defineProperty(HTMLElement.prototype, 'clientHeight', {
      configurable: true,
      get: () => 220,
    });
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

    const svg = container.querySelector('svg.recharts-surface')!;
    expect(svg).toHaveAttribute('viewBox', '0 0 960 220');

    const primaryCurve = container.querySelector('.telemetry-primary-area .recharts-area-curve');
    expect(primaryCurve).not.toBeNull();
    const widePathD = primaryCurve!.getAttribute('d') ?? '';
    // Midpoint of 3 points with YAxis width=48, margin.right=16: 48 + (960 - 48 - 16) / 2 = 496
    expect(widePathD).toContain('496,');

    const activeObservers = MockResizeObserver.instances.filter((obs) => !obs.disconnected);
    expect(activeObservers.length).toBeGreaterThanOrEqual(1);

    // Resizing container updates Recharts ResponsiveContainer width and curve coordinates
    mockWidth = 420;
    act(() => {
      for (const obs of activeObservers) {
        obs.trigger(420, 220);
      }
    });

    const resizedSvg = container.querySelector('svg.recharts-surface')!;
    expect(resizedSvg).toHaveAttribute('viewBox', '0 0 420 220');
    const narrowPathD =
      container.querySelector('.telemetry-primary-area .recharts-area-curve')?.getAttribute('d') ?? '';
    expect(narrowPathD).not.toBe(widePathD);

    // Switching to Table View disconnects Recharts ResizeObserver cleanly
    await user.click(screen.getByRole('button', { name: 'Table View' }));
    expect(activeObservers.every((obs) => obs.disconnected)).toBe(true);

    // Switching back to Chart View mounts a fresh observer and cleans up on unmount
    const countBeforeReturn = MockResizeObserver.instances.length;
    await user.click(screen.getByRole('button', { name: 'Chart View' }));
    const freshObservers = MockResizeObserver.instances.slice(countBeforeReturn);
    expect(freshObservers.length).toBeGreaterThanOrEqual(1);
    expect(freshObservers.some((obs) => !obs.disconnected)).toBe(true);

    unmount();
    expect(freshObservers.every((obs) => obs.disconnected)).toBe(true);
  });
});
