import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { LiveDot } from '../LiveDot';
import { LiveMeterBar } from '../LiveMeterBar';
import { resolveLiveMeterTone } from '../liveMeterTone';

describe('LiveDot & LiveMeterBar', () => {
  it('renders LiveDot with tone and animated pulse classes when live', () => {
    const { container } = render(
      <div>
        <LiveDot tone="ok" live size="md" />
        <LiveDot tone="crit" live={false} />
      </div>,
    );

    const dots = container.querySelectorAll('.wg-live-dot');
    expect(dots).toHaveLength(2);
    expect(dots[0]).toHaveClass('wg-live-dot-ok', 'wg-live-dot-pulse', 'size-2');
    expect(dots[0]).toHaveAttribute('data-live', 'true');
    expect(dots[0]).toHaveAttribute('aria-hidden', 'true');

    expect(dots[1]).toHaveClass('wg-live-dot-crit', 'size-[7px]');
    expect(dots[1]).not.toHaveClass('wg-live-dot-pulse');
    expect(dots[1]).not.toHaveAttribute('data-live');
  });

  it('escalates meter tone at 75% (warn) and 90% (crit) when autoEscalate is enabled', () => {
    expect(resolveLiveMeterTone(45, 'info', true)).toBe('info');
    expect(resolveLiveMeterTone(75, 'info', true)).toBe('warn');
    expect(resolveLiveMeterTone(90, 'purple', true)).toBe('crit');
    expect(resolveLiveMeterTone(95, 'purple', false)).toBe('purple');
    expect(resolveLiveMeterTone(null, 'ok', true)).toBe('ok');
  });

  it('renders LiveMeterBar header, fill width, and live sheen class when active', () => {
    const { container } = render(
      <div className="flex flex-col gap-2">
        <LiveMeterBar
          label="CPU"
          valueText="34.2%"
          secondaryText="L 0.64"
          percent={34.2}
          tone="info"
          autoEscalate
          live
        />
        <LiveMeterBar label="Disk" valueText="92.0%" percent={92} tone="ok" autoEscalate live />
        <LiveMeterBar label="Idle" valueText="0.0%" percent={0} tone="ok" live />
      </div>,
    );

    expect(screen.getByText('CPU')).toBeInTheDocument();
    expect(screen.getByText('34.2%')).toBeInTheDocument();
    expect(screen.getByText('L 0.64')).toBeInTheDocument();

    const tracks = container.querySelectorAll('.wg-live-bar-track');
    expect(tracks[0]).toHaveAttribute('data-tone', 'info');
    expect(tracks[1]).toHaveAttribute('data-tone', 'crit');
    expect(tracks[2]).toHaveAttribute('data-tone', 'ok');

    const fills = container.querySelectorAll('.wg-live-bar-fill');
    expect(fills[0]).toHaveClass('bg-info', 'wg-live-bar-live');
    expect(fills[0]).toHaveStyle({ width: '34.2%' });
    expect(fills[1]).toHaveClass('bg-crit', 'wg-live-bar-live');
    expect(fills[2]).not.toHaveClass('wg-live-bar-live');
  });
});
