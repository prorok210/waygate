import { useEffect, useState } from 'react';

export function useCopySecret(secret: string) {
  const [copied, setCopied] = useState(false);
  const [copyFailed, setCopyFailed] = useState(false);

  useEffect(() => {
    if (!copied) return;
    const timer = window.setTimeout(() => setCopied(false), 1800);
    return () => window.clearTimeout(timer);
  }, [copied]);

  const handleCopy = async () => {
    if (!secret) return;
    setCopyFailed(false);
    try {
      await navigator.clipboard.writeText(secret);
      setCopied(true);
    } catch {
      setCopyFailed(true);
    }
  };

  return {
    copied,
    copyFailed,
    resetCopied: () => {
      setCopied(false);
      setCopyFailed(false);
    },
    handleCopy,
  };
}
