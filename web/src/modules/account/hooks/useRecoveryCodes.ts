import { useEffect, useState } from 'react';
import { buildRecoveryCodesFileContent } from '../model/accountUtils';

export function useRecoveryCodes(codes: readonly string[]) {
  const [copiedAll, setCopiedAll] = useState(false);
  const [downloaded, setDownloaded] = useState(false);

  useEffect(() => {
    if (!copiedAll) return;
    const timer = window.setTimeout(() => setCopiedAll(false), 2000);
    return () => window.clearTimeout(timer);
  }, [copiedAll]);

  const handleCopyAll = async () => {
    if (codes.length === 0) return;
    try {
      await navigator.clipboard.writeText(codes.join('\n'));
      setCopiedAll(true);
    } catch {
      // Clipboard unavailable in restricted browser context
    }
  };

  const handleDownload = () => {
    if (codes.length === 0) return;
    const content = buildRecoveryCodesFileContent(codes);
    const blob = new Blob([content], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement('a');
    anchor.href = url;
    anchor.download = 'waygate-recovery-codes.txt';
    anchor.style.display = 'none';
    document.body.appendChild(anchor);
    anchor.click();
    anchor.remove();
    URL.revokeObjectURL(url);
    setDownloaded(true);
  };

  return {
    copiedAll,
    downloaded,
    handleCopyAll,
    handleDownload,
  };
}
