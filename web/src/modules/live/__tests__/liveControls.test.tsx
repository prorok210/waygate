import { act, renderHook, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { emitSyncWarning } from '@/api/client';
import { LiveStatusPill, hasDirtyGuardForNode, useDirtyGuard, useSyncWarningToast } from '@/modules/live';
import { renderWithProviders } from '@/test/testUtils';

function SyncWarningHost() {
  useSyncWarningToast();
  return <div>host</div>;
}

describe('LiveStatusPill', () => {
  it('renders Live state and invokes onTogglePaused when Pause is clicked', async () => {
    const user = userEvent.setup({ delay: null });
    const onTogglePaused = vi.fn();

    renderWithProviders(<LiveStatusPill state="live" paused={false} onTogglePaused={onTogglePaused} />);

    expect(screen.getByText('Live')).toBeInTheDocument();
    const pauseBtn = screen.getByRole('button', { name: 'Pause live updates' });
    expect(pauseBtn).toHaveAttribute('aria-pressed', 'false');

    await user.click(pauseBtn);
    expect(onTogglePaused).toHaveBeenCalledTimes(1);
  });

  it('renders Paused state with localized RU copy when lang is ru', async () => {
    const user = userEvent.setup({ delay: null });
    const onTogglePaused = vi.fn();

    renderWithProviders(<LiveStatusPill state="paused" paused onTogglePaused={onTogglePaused} />, {
      lang: 'ru',
    });

    expect(screen.getByText('Пауза')).toBeInTheDocument();
    const resumeBtn = screen.getByRole('button', { name: 'Возобновить онлайн-обновление' });
    expect(resumeBtn).toHaveAttribute('aria-pressed', 'true');

    await user.click(resumeBtn);
    expect(onTogglePaused).toHaveBeenCalledTimes(1);
  });

  it('shows Reconnect button in polling state and calls onReconnect', async () => {
    const user = userEvent.setup({ delay: null });
    const onReconnect = vi.fn();

    renderWithProviders(<LiveStatusPill state="polling" onReconnect={onReconnect} />);

    expect(screen.getByText('Polling (15s)')).toBeInTheDocument();
    const reconnectBtn = screen.getByRole('button', { name: 'Reconnect live stream' });
    await user.click(reconnectBtn);
    expect(onReconnect).toHaveBeenCalledTimes(1);
  });
});

describe('useSyncWarningToast', () => {
  it('emits deduplicated warning toast on X-Waygate-Sync-Warning notifications', () => {
    renderWithProviders(<SyncWarningHost />);

    act(() => {
      emitSyncWarning('edge-eu-01 failed to reload xray');
    });
    expect(screen.getByText('Node Sync Warning')).toBeInTheDocument();
    expect(screen.getByText('edge-eu-01 failed to reload xray')).toBeInTheDocument();

    act(() => {
      emitSyncWarning('edge-eu-02 timed out during sync');
    });
    expect(screen.getAllByText('Node Sync Warning')).toHaveLength(1);
    expect(screen.getByText('edge-eu-02 timed out during sync')).toBeInTheDocument();
    expect(screen.queryByText('edge-eu-01 failed to reload xray')).not.toBeInTheDocument();
  });

  it('localizes the sync warning toast title in Russian', () => {
    renderWithProviders(<SyncWarningHost />, { lang: 'ru' });

    act(() => {
      emitSyncWarning('edge-eu-01: timeout');
    });
    expect(screen.getByText('Предупреждение синхронизации узлов')).toBeInTheDocument();
    expect(screen.getByText('edge-eu-01: timeout')).toBeInTheDocument();
  });
});

describe('useDirtyGuard', () => {
  it('prevents unload when dirty and flags non-clobbering remote updates', () => {
    const { result, rerender } = renderHook(({ isDirty }) => useDirtyGuard({ isDirty, nodeId: 7 }), {
      initialProps: { isDirty: false },
    });

    expect(hasDirtyGuardForNode(7)).toBe(false);
    expect(result.current.hasRemoteUpdate).toBe(false);

    rerender({ isDirty: true });

    const beforeUnloadEvent = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(beforeUnloadEvent);
    expect(beforeUnloadEvent.defaultPrevented).toBe(true);

    act(() => {
      expect(hasDirtyGuardForNode(7)).toBe(true);
    });

    expect(result.current.hasRemoteUpdate).toBe(true);
    expect(result.current.remoteUpdatedAt).not.toBeNull();

    act(() => {
      result.current.clearRemoteUpdate();
    });
    expect(result.current.hasRemoteUpdate).toBe(false);
  });
});
