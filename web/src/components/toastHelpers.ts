export type ToastVariant = "success" | "info" | "warning" | "error";

export interface ToastOptions {
  id?: string;
  durationMs?: number | null;
}

export interface ToastItem {
  id: string;
  variant: ToastVariant;
  message: string;
  durationMs: number | null;
  createdAt: number;
  count: number;
  closing?: boolean;
}

export interface EnqueueToastInput {
  variant: ToastVariant;
  message: string;
  id?: string;
  durationMs?: number | null;
}

export const MAX_VISIBLE_TOASTS = 4;
export const TOAST_EXIT_MS = 180;

export const DEFAULT_TOAST_DURATIONS: Record<ToastVariant, number | null> = {
  success: 4000,
  info: 4500,
  warning: 6000,
  error: null
};

export function resolveToastDuration(
  variant: ToastVariant,
  override?: number | null
): number | null {
  if (override !== undefined) {
    return override;
  }
  return DEFAULT_TOAST_DURATIONS[variant];
}

export function enqueueToast(
  queue: readonly ToastItem[],
  input: EnqueueToastInput,
  now: number,
  generatedId: string
): { nextQueue: ToastItem[]; id: string } {
  const trimmed = input.message.trim();
  const durationMs = resolveToastDuration(input.variant, input.durationMs);
  if (!trimmed) {
    return { nextQueue: [...queue], id: input.id ?? generatedId };
  }

  const existingIndex = queue.findIndex((item) =>
    input.id
      ? item.id === input.id
      : item.variant === input.variant && item.message === trimmed
  );

  if (existingIndex >= 0) {
    const existing = queue[existingIndex];
    const nextQueue = queue.map((item, idx) =>
      idx === existingIndex
        ? {
            ...item,
            variant: input.variant,
            message: trimmed,
            durationMs,
            createdAt: now,
            count: item.count + 1,
            closing: false
          }
        : item
    );
    return { nextQueue, id: existing.id };
  }

  const nextId = input.id ?? generatedId;
  const nextItem: ToastItem = {
    id: nextId,
    variant: input.variant,
    message: trimmed,
    durationMs,
    createdAt: now,
    count: 1
  };
  const nextQueue = [...queue, nextItem];
  while (nextQueue.length > MAX_VISIBLE_TOASTS) {
    const evictIdx = nextQueue.findIndex((item) => item.variant !== "error");
    nextQueue.splice(evictIdx >= 0 ? evictIdx : 0, 1);
  }
  return { nextQueue, id: nextId };
}

export function markToastClosing(queue: readonly ToastItem[], id: string): ToastItem[] {
  return queue.map((item) => (item.id === id ? { ...item, closing: true } : item));
}

export function removeToast(queue: readonly ToastItem[], id: string): ToastItem[] {
  return queue.filter((item) => item.id !== id);
}

export function prefersReducedMotion(): boolean {
  return (
    typeof window !== "undefined" &&
    typeof window.matchMedia === "function" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches
  );
}
