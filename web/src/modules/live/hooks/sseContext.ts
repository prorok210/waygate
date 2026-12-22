import { createContext, useContext } from 'react';
import type { SSEConnectionState } from '@/api/sseClient';
import type { SSEEventMap, SSEEventType } from '@/api/types';

export type SSESubscribeFn = <K extends SSEEventType>(
  eventType: K,
  handler: (payload: SSEEventMap[K]) => void,
) => () => void;

export interface SSEConnectionStateValue {
  state: SSEConnectionState;
  paused: boolean;
  consecutiveErrors: number;
}

export interface SSEControlsValue {
  pause: () => void;
  resume: () => void;
  setPaused: (paused: boolean) => void;
  togglePaused: () => void;
  reconnectNow: () => void;
  subscribe: SSESubscribeFn;
}

export type SSEContextValue = SSEConnectionStateValue & SSEControlsValue;

export const SSEConnectionStateContext = createContext<SSEConnectionStateValue | null>(null);
export const SSEControlsContext = createContext<SSEControlsValue | null>(null);

export function useSSEConnectionState(): SSEConnectionStateValue {
  const ctx = useContext(SSEConnectionStateContext);
  if (!ctx) {
    throw new Error('useSSEConnectionState must be used within an SSEProvider');
  }
  return ctx;
}

export function useSSEControls(): SSEControlsValue {
  const ctx = useContext(SSEControlsContext);
  if (!ctx) {
    throw new Error('useSSEControls must be used within an SSEProvider');
  }
  return ctx;
}

export function useSSESubscribe(): SSESubscribeFn {
  return useSSEControls().subscribe;
}

export function useSSE(): SSEContextValue {
  const connectionState = useSSEConnectionState();
  const controls = useSSEControls();
  return {
    ...connectionState,
    ...controls,
  };
}
