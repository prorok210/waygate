import { useEffect, useRef, useState } from 'react';
import { useReducedMotion } from '@/common/hooks/useReducedMotion';
import { useSSEConnectionState, useSSESubscribe } from '@/modules/live';

export function useOverviewLiveWash() {
  const reducedMotion = useReducedMotion();
  const { state: sseState, paused: ssePaused } = useSSEConnectionState();
  const subscribe = useSSESubscribe();

  const [washedNodeIds, setWashedNodeIds] = useState<Set<number>>(() => new Set());
  const [washedAlertIds, setWashedAlertIds] = useState<Set<number>>(() => new Set());
  const [lastTickTs, setLastTickTs] = useState<number | null>(null);
  const [mountTs] = useState<number>(() => Date.now());

  const nodeWashTimersRef = useRef<Map<number, number>>(new Map());
  const alertWashTimersRef = useRef<Map<number, number>>(new Map());

  useEffect(() => {
    const nodeTimers = nodeWashTimersRef.current;
    const alertTimers = alertWashTimersRef.current;
    return () => {
      for (const timerId of nodeTimers.values()) {
        window.clearTimeout(timerId);
      }
      nodeTimers.clear();
      for (const timerId of alertTimers.values()) {
        window.clearTimeout(timerId);
      }
      alertTimers.clear();
    };
  }, []);

  useEffect(() => {
    const unsubTick = subscribe('metric_tick', (ev) => {
      if (typeof ev.ts === 'number') {
        setLastTickTs(ev.ts);
      }
    });

    const unsubNode = subscribe('node_status', (ev) => {
      if (reducedMotion) return;
      const existingTimer = nodeWashTimersRef.current.get(ev.node_id);
      if (existingTimer !== undefined) {
        window.clearTimeout(existingTimer);
      }
      setWashedNodeIds((prev) => {
        const next = new Set(prev);
        next.add(ev.node_id);
        return next;
      });
      const timerId = window.setTimeout(() => {
        nodeWashTimersRef.current.delete(ev.node_id);
        setWashedNodeIds((prev) => {
          const next = new Set(prev);
          next.delete(ev.node_id);
          return next;
        });
      }, 600);
      nodeWashTimersRef.current.set(ev.node_id, timerId);
    });

    const unsubAlert = subscribe('alert_transition', (ev) => {
      if (reducedMotion) return;
      const alertId = ev.event.id;
      const existingTimer = alertWashTimersRef.current.get(alertId);
      if (existingTimer !== undefined) {
        window.clearTimeout(existingTimer);
      }
      setWashedAlertIds((prev) => {
        const next = new Set(prev);
        next.add(alertId);
        return next;
      });
      const timerId = window.setTimeout(() => {
        alertWashTimersRef.current.delete(alertId);
        setWashedAlertIds((prev) => {
          const next = new Set(prev);
          next.delete(alertId);
          return next;
        });
      }, 600);
      alertWashTimersRef.current.set(alertId, timerId);
    });

    return () => {
      unsubTick();
      unsubNode();
      unsubAlert();
    };
  }, [reducedMotion, subscribe]);

  return {
    reducedMotion,
    sseState: ssePaused ? ('paused' as const) : sseState,
    freshTs: lastTickTs ?? mountTs,
    washedNodeIds,
    washedAlertIds,
  };
}
