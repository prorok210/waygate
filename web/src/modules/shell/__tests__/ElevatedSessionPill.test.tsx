import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { I18nProvider } from '@/i18n';
import { ElevatedSessionPill } from '../ui/ElevatedSessionPill';

describe('ElevatedSessionPill', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('renders remaining elevation time, calls onLockNow on click, and hides after expiry', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const now = Date.parse('2026-12-23T02:00:00Z');
    vi.setSystemTime(now);
    const expiresAt = new Date(now + 125_000).toISOString();
    const onLockNow = vi.fn().mockResolvedValue(undefined);
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });

    render(
      <I18nProvider>
        <ElevatedSessionPill elevatedUntil={expiresAt} onLockNow={onLockNow} />
      </I18nProvider>,
    );

    const pill = screen.getByTestId('elevated-session-pill');
    expect(pill).toHaveTextContent('Elevated (3m)');
    expect(pill).toHaveTextContent('Lock now');

    await user.click(pill);
    expect(onLockNow).toHaveBeenCalledTimes(1);

    act(() => {
      vi.advanceTimersByTime(130_000);
    });
    expect(screen.queryByTestId('elevated-session-pill')).toBeNull();
  });

  it('renders nothing when elevation timestamp is absent or already expired', () => {
    const { rerender } = render(
      <I18nProvider>
        <ElevatedSessionPill elevatedUntil={null} onLockNow={vi.fn()} />
      </I18nProvider>,
    );
    expect(screen.queryByTestId('elevated-session-pill')).toBeNull();

    rerender(
      <I18nProvider>
        <ElevatedSessionPill elevatedUntil="2020-01-01T00:00:00Z" onLockNow={vi.fn()} />
      </I18nProvider>,
    );
    expect(screen.queryByTestId('elevated-session-pill')).toBeNull();
  });
});
