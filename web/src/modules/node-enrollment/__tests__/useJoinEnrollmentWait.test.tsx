import { act, renderHook } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { ReactNode } from 'react';
import type { Schemas, SSEEventMap, SSEEventType } from '@/api/types';
import { SSEControlsContext, type SSEControlsValue } from '@/modules/live';
import { useJoinEnrollmentWait } from '../hooks/useJoinEnrollmentWait';

function makeMockSSE() {
  const listeners = new Map<SSEEventType, Set<(payload: SSEEventMap[SSEEventType]) => void>>();
  const controls: SSEControlsValue = {
    pause: vi.fn(),
    resume: vi.fn(),
    setPaused: vi.fn(),
    togglePaused: vi.fn(),
    reconnectNow: vi.fn(),
    subscribe: (eventType, handler) => {
      const set = listeners.get(eventType) ?? new Set();
      set.add(handler as (payload: SSEEventMap[SSEEventType]) => void);
      listeners.set(eventType, set);
      return () => {
        set.delete(handler as (payload: SSEEventMap[SSEEventType]) => void);
      };
    },
  };
  const emit = <K extends SSEEventType>(eventType: K, payload: SSEEventMap[K]) => {
    for (const cb of listeners.get(eventType) ?? []) {
      cb(payload);
    }
  };
  const wrapper = ({ children }: { children: ReactNode }) => (
    <SSEControlsContext.Provider value={controls}>{children}</SSEControlsContext.Provider>
  );
  return { wrapper, emit };
}

function makeNodeStatus(overrides: Partial<Schemas['SSENodeStatusEvent']>): Schemas['SSENodeStatusEvent'] {
  return {
    ts: 1796083260,
    action: 'created',
    node_id: 99,
    name: 'edge-join-99',
    enabled: true,
    xray_up: false,
    last_seen_at: '2026-12-01T00:00:00Z',
    last_xray_version: '',
    last_error: '',
    ...overrides,
  };
}

describe('useJoinEnrollmentWait', () => {
  it('waits for matching node_status event and ignores unrelated names', () => {
    const sse = makeMockSSE();
    const { result, rerender } = renderHook(
      ({ open, tokenId, name }) => useJoinEnrollmentWait(open, tokenId, name),
      {
        initialProps: { open: true, tokenId: 42 as number | null, name: 'edge-join-99' },
        wrapper: sse.wrapper,
      },
    );

    expect(result.current).toBeNull();

    act(() => {
      sse.emit('node_status', makeNodeStatus({ node_id: 12, name: 'other-node' }));
    });
    expect(result.current).toBeNull();

    act(() => {
      sse.emit('node_status', makeNodeStatus({ action: 'deleted', node_id: 99, name: 'edge-join-99' }));
    });
    expect(result.current).toBeNull();

    act(() => {
      sse.emit(
        'node_status',
        makeNodeStatus({ action: 'updated', node_id: 99, name: 'edge-join-99', last_seen_at: null }),
      );
    });
    expect(result.current).toBeNull();

    act(() => {
      sse.emit('node_status', makeNodeStatus({ node_id: 99, name: 'EDGE-JOIN-99' }));
    });
    expect(result.current).toEqual({ nodeId: 99, name: 'EDGE-JOIN-99' });

    // Resets cleanly for a new tokenId
    rerender({ open: true, tokenId: 43, name: 'edge-join-99' });
    expect(result.current).toBeNull();
  });

  it('matches first created node when expectedName is empty', () => {
    const sse = makeMockSSE();
    const { result } = renderHook(() => useJoinEnrollmentWait(true, 55, ''), {
      wrapper: sse.wrapper,
    });

    act(() => {
      sse.emit('node_status', makeNodeStatus({ action: 'updated', node_id: 10, name: 'existing' }));
    });
    expect(result.current).toBeNull();

    act(() => {
      sse.emit('node_status', makeNodeStatus({ action: 'created', node_id: 11, name: 'fresh-auto' }));
    });
    expect(result.current).toEqual({ nodeId: 11, name: 'fresh-auto' });
  });
});
