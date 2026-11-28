import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { SSEStreamStatus } from "../api/types";
import type { EventStreamContextValue } from "./eventStreamContext";
import {
  createEventStreamController,
  type EventStreamController,
  type EventStreamHandlers,
  type EventStreamState
} from "./eventStreamHelpers";

export interface UseEventStreamOptions extends EventStreamHandlers {
  url: string;
  enabled: boolean;
  baseReconnectMs?: number;
  maxReconnectMs?: number;
}

export interface UseEventStreamResult extends EventStreamContextValue {
  close: () => void;
}

function initialStreamStatus(enabled: boolean): SSEStreamStatus {
  if (!enabled || typeof EventSource === "undefined") {
    return "paused";
  }
  return "reconnecting";
}

export function useEventStream(options: UseEventStreamOptions): UseEventStreamResult {
  const {
    url,
    enabled,
    baseReconnectMs,
    maxReconnectMs,
    onMetricTick,
    onNodeStatus,
    onAlertTransition
  } = options;
  const [streamState, setStreamState] = useState<EventStreamState>(() => ({
    status: initialStreamStatus(enabled),
    manualPaused: false,
    liveEnabled: true,
    visibilityPaused: false,
    connected: false,
    lastEventAt: null
  }));

  const callbacksRef = useRef<EventStreamHandlers>({
    onMetricTick,
    onNodeStatus,
    onAlertTransition
  });
  const subscribersRef = useRef<Set<EventStreamHandlers>>(new Set());
  const controllerRef = useRef<EventStreamController | null>(null);

  useEffect(() => {
    callbacksRef.current = { onMetricTick, onNodeStatus, onAlertTransition };
  }, [onMetricTick, onNodeStatus, onAlertTransition]);

  useEffect(() => {
    const controller = createEventStreamController({
      url,
      enabled,
      baseReconnectMs,
      maxReconnectMs,
      onStateChange: (next) => {
        setStreamState(next);
      },
      onMetricTick: (ev) => {
        callbacksRef.current.onMetricTick?.(ev);
        for (const sub of subscribersRef.current) {
          sub.onMetricTick?.(ev);
        }
      },
      onNodeStatus: (ev) => {
        callbacksRef.current.onNodeStatus?.(ev);
        for (const sub of subscribersRef.current) {
          sub.onNodeStatus?.(ev);
        }
      },
      onAlertTransition: (ev) => {
        callbacksRef.current.onAlertTransition?.(ev);
        for (const sub of subscribersRef.current) {
          sub.onAlertTransition?.(ev);
        }
      }
    });
    controllerRef.current = controller;
    controller.start();
    return () => {
      controller.dispose();
      if (controllerRef.current === controller) {
        controllerRef.current = null;
      }
    };
  }, [url, enabled, baseReconnectMs, maxReconnectMs]);

  const toggleLive = useCallback(() => {
    controllerRef.current?.toggleManualPaused();
  }, []);

  const setManualPaused = useCallback((paused: boolean) => {
    controllerRef.current?.setManualPaused(paused);
  }, []);

  const close = useCallback(() => {
    controllerRef.current?.setEnabled(false);
  }, []);

  const subscribe = useCallback((handlers: EventStreamHandlers) => {
    subscribersRef.current.add(handlers);
    return () => {
      subscribersRef.current.delete(handlers);
    };
  }, []);

  return useMemo(
    () => ({
      status: streamState.status,
      liveEnabled: streamState.liveEnabled,
      manualPaused: streamState.manualPaused,
      lastEventAt: streamState.lastEventAt,
      toggleLive,
      setManualPaused,
      close,
      subscribe
    }),
    [streamState, toggleLive, setManualPaused, close, subscribe]
  );
}
