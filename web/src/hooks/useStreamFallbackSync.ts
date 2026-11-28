import { useEffect, useRef } from "react";
import type { SSEStreamStatus } from "../api/types";
import { isDocumentHidden } from "./eventStreamHelpers";

export const DEFAULT_SSE_FALLBACK_INTERVAL_MS = 30_000;

export function useStreamFallbackSync(options: {
  active: boolean;
  status: SSEStreamStatus;
  liveEnabled: boolean;
  onSync: () => void;
  intervalMs?: number;
}): void {
  const {
    active,
    status,
    liveEnabled,
    onSync,
    intervalMs = DEFAULT_SSE_FALLBACK_INTERVAL_MS
  } = options;
  const onSyncRef = useRef(onSync);
  const wasLiveRef = useRef(false);
  const needsBackfillRef = useRef(false);

  useEffect(() => {
    onSyncRef.current = onSync;
  }, [onSync]);

  useEffect(() => {
    if (!active) {
      return;
    }
    if (status === "paused") {
      needsBackfillRef.current = true;
      return;
    }
    if (status === "reconnecting") {
      if (wasLiveRef.current) {
        needsBackfillRef.current = true;
      }
      return;
    }
    wasLiveRef.current = true;
    if (needsBackfillRef.current) {
      needsBackfillRef.current = false;
      if (!isDocumentHidden(typeof document !== "undefined" ? document : null)) {
        onSyncRef.current();
      }
    }
  }, [active, status]);

  useEffect(() => {
    if (
      !active ||
      !liveEnabled ||
      status !== "reconnecting" ||
      typeof window === "undefined"
    ) {
      return;
    }
    const timer = window.setInterval(() => {
      if (isDocumentHidden(typeof document !== "undefined" ? document : null)) {
        return;
      }
      onSyncRef.current();
    }, intervalMs);
    return () => {
      window.clearInterval(timer);
    };
  }, [active, intervalMs, liveEnabled, status]);
}
