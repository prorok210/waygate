import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type FocusEvent,
  type ReactNode
} from "react";
import { createPortal } from "react-dom";
import { useI18n } from "../i18n";
import { copyTextToClipboard } from "../utils/format";
import { AlertIcon, CheckIcon, CloseIcon, CopyIcon, InfoIcon } from "./Icons";
import { ToastContext, type ToastApi } from "./toastContext";
import {
  enqueueToast,
  markToastClosing,
  prefersReducedMotion,
  removeToast,
  TOAST_EXIT_MS,
  type ToastItem,
  type ToastOptions,
  type ToastVariant
} from "./toastHelpers";

function ToastVariantIcon({ variant }: { variant: ToastVariant }) {
  switch (variant) {
    case "success":
      return <CheckIcon size={16} />;
    case "info":
      return <InfoIcon size={16} />;
    case "warning":
    case "error":
      return <AlertIcon size={16} />;
  }
}

function useToastTimer(
  id: string,
  durationMs: number | null,
  createdAt: number,
  closing: boolean,
  onRequestClose: (id: string) => void
) {
  const [paused, setPaused] = useState(false);
  const remainingRef = useRef<number>(durationMs ?? 0);
  const startedAtRef = useRef<number | null>(null);
  const pausedRef = useRef(false);

  useEffect(() => {
    remainingRef.current = durationMs ?? 0;
    startedAtRef.current = null;
  }, [durationMs, createdAt]);

  useEffect(() => {
    pausedRef.current = paused;
  }, [paused]);

  useEffect(() => {
    if (
      durationMs === null ||
      closing ||
      paused ||
      typeof window === "undefined" ||
      remainingRef.current <= 0
    ) {
      return;
    }
    startedAtRef.current = Date.now();
    const timer = window.setTimeout(() => {
      remainingRef.current = 0;
      onRequestClose(id);
    }, remainingRef.current);

    return () => {
      window.clearTimeout(timer);
      if (startedAtRef.current !== null) {
        const elapsed = Date.now() - startedAtRef.current;
        remainingRef.current = Math.max(0, remainingRef.current - elapsed);
        startedAtRef.current = null;
      }
    };
  }, [id, durationMs, createdAt, closing, paused, onRequestClose]);

  const pause = useCallback(() => setPaused(true), []);
  const resume = useCallback(() => setPaused(false), []);

  return { paused, pause, resume };
}

function ToastCard({
  toast,
  onRequestClose
}: {
  toast: ToastItem;
  onRequestClose: (id: string) => void;
}) {
  const { t } = useI18n();
  const [copied, setCopied] = useState(false);
  const copyTimerRef = useRef<number | null>(null);
  const isError = toast.variant === "error";
  const { pause, resume } = useToastTimer(
    toast.id,
    toast.durationMs,
    toast.createdAt,
    Boolean(toast.closing),
    onRequestClose
  );

  useEffect(() => {
    return () => {
      if (copyTimerRef.current !== null && typeof window !== "undefined") {
        window.clearTimeout(copyTimerRef.current);
      }
    };
  }, []);

  function handleBlurCapture(event: FocusEvent<HTMLDivElement>) {
    const nextTarget = event.relatedTarget as Node | null;
    if (!nextTarget || !event.currentTarget.contains(nextTarget)) {
      resume();
    }
  }

  function handleCopyError() {
    void copyTextToClipboard(toast.message).then((ok) => {
      if (!ok) {
        return;
      }
      setCopied(true);
      if (typeof window !== "undefined") {
        if (copyTimerRef.current !== null) {
          window.clearTimeout(copyTimerRef.current);
        }
        copyTimerRef.current = window.setTimeout(() => setCopied(false), 1800);
      }
    });
  }

  return (
    <div
      className={`wg-toast wg-toast-${toast.variant} ${toast.closing ? "is-closing" : ""}`.trim()}
      role={isError ? "alert" : "status"}
      aria-live={isError ? "assertive" : "polite"}
      aria-atomic="true"
      onMouseEnter={pause}
      onMouseLeave={resume}
      onFocusCapture={pause}
      onBlurCapture={handleBlurCapture}
    >
      <div className="wg-toast-body">
        <span className="wg-toast-icon" aria-hidden="true">
          <ToastVariantIcon variant={toast.variant} />
        </span>
        <div className="wg-toast-content">
          <div className="wg-toast-message">{toast.message}</div>
          {isError ? (
            <div className="wg-toast-actions">
              <button
                type="button"
                className="wg-btn wg-btn-sm wg-toast-copy-btn"
                onClick={handleCopyError}
              >
                {copied ? <CheckIcon size={13} /> : <CopyIcon size={13} />}
                {copied ? t("toast.copied") : t("toast.copyError")}
              </button>
            </div>
          ) : null}
        </div>
        <button
          type="button"
          className="wg-btn wg-btn-icon wg-btn-ghost wg-toast-close"
          aria-label={t("toast.dismiss")}
          onClick={() => onRequestClose(toast.id)}
        >
          <CloseIcon size={15} />
        </button>
      </div>
      {toast.durationMs !== null && !toast.closing ? (
        <div
          key={`${toast.id}-${toast.createdAt}`}
          className="wg-toast-progress"
          style={{ animationDuration: `${toast.durationMs}ms` }}
          aria-hidden="true"
        />
      ) : null}
    </div>
  );
}

export function ToastViewport({
  toasts,
  onRequestClose
}: {
  toasts: readonly ToastItem[];
  onRequestClose: (id: string) => void;
}) {
  const { t } = useI18n();
  if (toasts.length === 0) {
    return null;
  }

  return (
    <div className="wg-toast-viewport" role="region" aria-label={t("toast.regionLabel")}>
      {toasts.map((toast) => (
        <ToastCard key={toast.id} toast={toast} onRequestClose={onRequestClose} />
      ))}
    </div>
  );
}

function clearExitTimer(timers: Map<string, number>, id: string) {
  const existingTimer = timers.get(id);
  if (existingTimer !== undefined && typeof window !== "undefined") {
    window.clearTimeout(existingTimer);
  }
  timers.delete(id);
}

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const queueRef = useRef<ToastItem[]>([]);
  const seqRef = useRef(0);
  const exitTimersRef = useRef<Map<string, number>>(new Map());

  useEffect(() => {
    const timers = exitTimersRef.current;
    return () => {
      for (const timer of timers.values()) {
        if (typeof window !== "undefined") {
          window.clearTimeout(timer);
        }
      }
      timers.clear();
    };
  }, []);

  const commitQueue = useCallback((nextQueue: ToastItem[]) => {
    queueRef.current = nextQueue;
    setToasts(nextQueue);
  }, []);

  const dismiss = useCallback(
    (id: string) => {
      clearExitTimer(exitTimersRef.current, id);

      if (prefersReducedMotion() || typeof window === "undefined") {
        commitQueue(removeToast(queueRef.current, id));
        return;
      }

      if (!queueRef.current.some((item) => item.id === id)) {
        return;
      }

      commitQueue(markToastClosing(queueRef.current, id));
      const timer = window.setTimeout(() => {
        exitTimersRef.current.delete(id);
        commitQueue(removeToast(queueRef.current, id));
      }, TOAST_EXIT_MS);
      exitTimersRef.current.set(id, timer);
    },
    [commitQueue]
  );

  const show = useCallback(
    (variant: ToastVariant, message: string, options?: ToastOptions): string => {
      const generatedId = `toast-${++seqRef.current}`;
      const res = enqueueToast(
        queueRef.current,
        {
          variant,
          message,
          id: options?.id,
          durationMs: options?.durationMs
        },
        Date.now(),
        generatedId
      );

      if (!message.trim()) {
        return res.id;
      }

      clearExitTimer(exitTimersRef.current, res.id);
      const nextIds = new Set(res.nextQueue.map((item) => item.id));
      for (const timerId of Array.from(exitTimersRef.current.keys())) {
        if (!nextIds.has(timerId)) {
          clearExitTimer(exitTimersRef.current, timerId);
        }
      }

      commitQueue(res.nextQueue);
      return res.id;
    },
    [commitQueue]
  );

  const clear = useCallback(() => {
    if (typeof window !== "undefined") {
      for (const timer of exitTimersRef.current.values()) {
        window.clearTimeout(timer);
      }
    }
    exitTimersRef.current.clear();
    commitQueue([]);
  }, [commitQueue]);

  const api = useMemo<ToastApi>(
    () => ({
      show,
      success: (message, options) => show("success", message, options),
      info: (message, options) => show("info", message, options),
      warning: (message, options) => show("warning", message, options),
      error: (message, options) => show("error", message, options),
      dismiss,
      clear
    }),
    [clear, dismiss, show]
  );

  const viewport = <ToastViewport toasts={toasts} onRequestClose={dismiss} />;

  return (
    <ToastContext.Provider value={api}>
      {children}
      {typeof document !== "undefined" && document.body
        ? createPortal(viewport, document.body)
        : null}
    </ToastContext.Provider>
  );
}
