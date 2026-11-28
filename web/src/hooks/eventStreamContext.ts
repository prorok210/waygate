import { createContext, useContext } from "react";
import type { SSEStreamStatus } from "../api/types";
import type { EventStreamHandlers } from "./eventStreamHelpers";

export interface EventStreamContextValue {
  status: SSEStreamStatus;
  liveEnabled: boolean;
  manualPaused: boolean;
  lastEventAt: number | null;
  toggleLive: () => void;
  setManualPaused: (paused: boolean) => void;
  subscribe: (handlers: EventStreamHandlers) => () => void;
}

export const NOOP_EVENT_STREAM: EventStreamContextValue = {
  status: "live",
  liveEnabled: true,
  manualPaused: false,
  lastEventAt: null,
  toggleLive: () => undefined,
  setManualPaused: () => undefined,
  subscribe: () => () => undefined
};

export const EventStreamContext = createContext<EventStreamContextValue>(NOOP_EVENT_STREAM);

export function useEventStreamContext(): EventStreamContextValue {
  return useContext(EventStreamContext);
}
