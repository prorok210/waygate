import { useEffect, useState } from 'react';
import { AlertDialog } from 'radix-ui';
import { Button, CloseButton } from '../../components/ui';
import { Copy, StatusOk, StatusWarn } from '../../components/icons';
import { cn } from '../../lib/cn';

export interface RecoveryCodesModalProps {
  open: boolean;
  codes: string[];
  onClose: () => void;
}

function RecoveryCodesModalBody({ codes, onClose }: Omit<RecoveryCodesModalProps, 'open'>) {
  const [acked, setAcked] = useState(false);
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
    const content = [
      'Waygate Control Plane — Two-Factor Recovery Codes',
      'Each recovery code can be used once if you lose access to your authenticator app.',
      '',
      ...codes,
      '',
    ].join('\n');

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

  return (
    <>
      <AlertDialog.Overlay className="fixed inset-0 z-50 bg-[rgba(4,4,8,0.78)] backdrop-blur-[2px]" />
      <AlertDialog.Content
        onEscapeKeyDown={(event) => {
          if (!acked) {
            event.preventDefault();
          }
        }}
        className={cn(
          'fixed top-1/2 left-1/2 z-50 w-[calc(100vw-24px)] max-w-[460px] -translate-x-1/2 -translate-y-1/2',
          'max-h-[calc(100vh-32px)] overflow-y-auto overscroll-contain',
          'rounded-[20px] border border-white/14 bg-[#171721] p-6 shadow-[0_16px_40px_rgba(0,0,0,0.68)]',
          'focus-visible:outline-none',
        )}
      >
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-start gap-3">
            <span
              aria-hidden="true"
              className="mt-0.5 grid size-8 shrink-0 place-items-center rounded-full border border-[#FBBF24]/40 bg-[#2D2514] text-[#FBBF24]"
            >
              <StatusWarn size={16} />
            </span>
            <div className="flex flex-col gap-1">
              <AlertDialog.Title className="type-heading-display text-[#F8FAFC]">
                Save Your Recovery Codes
              </AlertDialog.Title>
              <AlertDialog.Description className="type-body text-[#A0A4B8]">
                These {codes.length} single-use recovery codes are shown once. Store them offline before
                continuing.
              </AlertDialog.Description>
            </div>
          </div>
          <CloseButton
            aria-label="Close recovery codes modal"
            disabled={!acked}
            onClick={() => {
              if (acked) {
                onClose();
              }
            }}
          />
        </div>

        <div
          aria-label="Single-use recovery codes"
          className="mt-4 grid grid-cols-1 gap-2 rounded-[12px] border border-white/8 bg-[#0D0D14] p-3 sm:grid-cols-2"
        >
          {codes.map((code, index) => (
            <div
              key={`${index}-${code}`}
              className="flex items-center justify-between gap-2 rounded-[8px] border border-white/6 bg-[#111118] px-2.5 py-1.5"
            >
              <span className="type-meta text-[#8B8FA3]">#{index + 1}</span>
              <code translate="no" className="type-mono-sm text-[#F8FAFC]">
                {code}
              </code>
            </div>
          ))}
        </div>

        <div className="mt-4 flex flex-wrap items-center gap-2">
          <Button
            variant="secondary"
            size="sm"
            leftIcon={copiedAll ? <StatusOk size={14} className="text-[#34D399]" /> : <Copy size={14} />}
            onClick={() => void handleCopyAll()}
          >
            {copiedAll ? 'Copied All' : 'Copy All'}
          </Button>
          <Button variant="secondary" size="sm" onClick={handleDownload}>
            {downloaded ? 'Downloaded .txt' : 'Download waygate-recovery-codes.txt'}
          </Button>
          <span className="sr-only" aria-live="polite">
            {copiedAll ? 'All 8 recovery codes copied to clipboard.' : ''}
          </span>
        </div>

        <label className="waygate-touch-target mt-4 flex cursor-pointer items-center gap-2.5 rounded-[12px] border border-white/10 bg-[#0D0D14] px-3 py-2.5">
          <input
            type="checkbox"
            checked={acked}
            onChange={(event) => setAcked(event.target.checked)}
            className="size-4 shrink-0 accent-[#7B61FF]"
          />
          <span className="type-table text-[#F8FAFC]">
            I have saved these 8 recovery codes in a secure offline location
          </span>
        </label>

        <div className="mt-6 flex items-center justify-end">
          <Button variant="primary" size="md" disabled={!acked} onClick={onClose}>
            Done
          </Button>
        </div>
      </AlertDialog.Content>
    </>
  );
}

export function RecoveryCodesModal({ open, codes, onClose }: RecoveryCodesModalProps) {
  return (
    <AlertDialog.Root
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) {
          // Dismissal is blocked until user checks acknowledgment and clicks Done
          return;
        }
      }}
    >
      <AlertDialog.Portal>
        {open ? <RecoveryCodesModalBody codes={codes} onClose={onClose} /> : null}
      </AlertDialog.Portal>
    </AlertDialog.Root>
  );
}
