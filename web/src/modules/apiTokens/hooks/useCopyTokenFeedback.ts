import { useEffect, useState } from 'react';

export function useCopyTokenFeedback(token: string) {
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!copied) return;
    const timer = window.setTimeout(() => setCopied(false), 1800);
    return () => window.clearTimeout(timer);
  }, [copied]);

  const handleCopy = async () => {
    if (!token) return;
    try {
      await navigator.clipboard.writeText(token);
      setCopied(true);
    } catch {
      // Clipboard unavailable
    }
  };

  return {
    copied,
    resetCopied: () => setCopied(false),
    handleCopy,
  };
}
