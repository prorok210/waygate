import { useCallback, useEffect, useRef, useState } from 'react';

export interface UseCopyFeedbackOptions {
  resetMs?: number;
  onSuccess?: (label: string) => void;
  onError?: () => void;
}

export function useCopyFeedback({ resetMs = 1600, onSuccess, onError }: UseCopyFeedbackOptions = {}) {
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) {
        clearTimeout(timerRef.current);
      }
    };
  }, []);

  const copy = useCallback(
    async (key: string, value: string, label = value) => {
      try {
        await navigator.clipboard.writeText(value);
        if (timerRef.current !== null) {
          clearTimeout(timerRef.current);
        }
        setCopiedKey(key);
        onSuccess?.(label);
        timerRef.current = setTimeout(() => {
          setCopiedKey((current) => (current === key ? null : current));
          timerRef.current = null;
        }, resetMs);
      } catch {
        onError?.();
      }
    },
    [onError, onSuccess, resetMs],
  );

  return { copiedKey, copy };
}
