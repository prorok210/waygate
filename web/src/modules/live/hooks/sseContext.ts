import { createContext, useContext } from 'react';
import type { SSEConnectionState } from '@/api/sseClient';
import type { SSEEventMap, SSEEventType } from '@/api/types';

export interface SSEContextValue {
  state: SSEConnectionState;
  paused: boolean;
  lastEventAt: number | null;
  consecutiveErrors: number;
  pause: () => void;
  resume: () => void;
  setPaused: (paused: boolean) => void;
  togglePaused: () => void;
  reconnectNow: () => void;
  subscribe: <K extends SSEEventType>(eventType: K, handler: (payload: SSEEventMap[K]) => void) => () => void;
}

export const SSEContext = createContext<SSEContextValue | null>(null);

export function useSSE(): SSEContextValue {
  const ctx = useContext(SSEContext);
  if (!ctx) {
    throw new Error('useSSE must be used within an SSEProvider');
  }
  return ctx;
}
