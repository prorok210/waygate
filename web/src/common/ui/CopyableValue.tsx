import { cn } from '@/common/cn';
import { useCopyFeedback } from '@/common/hooks/useCopyFeedback';
import { useOverlayLabels } from '@/common/overlayLabels';
import { Check, Copy } from './icons';
import { useOptionalToast } from './ToastContext';

export interface CopyableValueProps {
  /** Exact value copied to clipboard. Renders `—` when blank. */
  value: string;
  /** Optional formatted/shortened text displayed instead of raw value. */
  display?: string;
  /** Label shown in the copy confirmation toast (defaults to `value`). */
  label?: string;
  /**
   * Alignment and icon placement:
   * - `start` (default): left-aligned text with copy icon on the right (tables, lists, inline chips)
   * - `end`: right-aligned text with copy icon on the left (key-value spec rows)
   */
  align?: 'start' | 'end';
  /** Prevent click from bubbling to parent clickable rows (default `true`). */
  stopPropagation?: boolean;
  /** Optional `data-testid` on the `<button>` element. */
  testId?: string;
  /** Optional `data-testid` on the inner text `<span>` element. */
  valueTestId?: string;
  className?: string;
  valueClassName?: string;
}

export function CopyableValue({
  value,
  display,
  label,
  align = 'start',
  stopPropagation = true,
  testId,
  valueTestId,
  className,
  valueClassName,
}: CopyableValueProps) {
  const labels = useOverlayLabels();
  const toastCtx = useOptionalToast();
  const { copiedKey, copy } = useCopyFeedback({
    onSuccess: (toastLabel) =>
      toastCtx?.toast({ severity: 'success', title: labels.formatCopied(toastLabel) }),
    onError: () => toastCtx?.toast({ severity: 'error', title: labels.copyFailed }),
  });

  const trimmed = value.trim();
  if (!trimmed) {
    return <span className="type-mono-sm text-fg-muted">—</span>;
  }

  const shown = display ?? trimmed;
  const isCopied = copiedKey === trimmed;
  const toastLabel = label ?? trimmed;

  const iconEl = (
    <span
      aria-hidden="true"
      className={cn(
        'inline-flex shrink-0 items-center transition-opacity',
        isCopied
          ? 'text-ok opacity-100'
          : 'text-fg-muted opacity-0 group-hover/copy:opacity-100 group-focus-visible/copy:opacity-100',
      )}
    >
      {isCopied ? <Check size={11} /> : <Copy size={11} />}
    </span>
  );

  return (
    <button
      type="button"
      data-testid={testId}
      translate="no"
      title={`${labels.copy}: ${trimmed}`}
      aria-label={`${labels.copy} ${shown}`}
      onClick={(event) => {
        if (stopPropagation) event.stopPropagation();
        void copy(trimmed, trimmed, toastLabel);
      }}
      className={cn(
        'waygate-touch-target group/copy type-mono-sm inline-flex min-h-9 max-w-full min-w-0 cursor-pointer items-center gap-1 rounded-sm py-0.5 whitespace-nowrap transition-colors hover:bg-elevated/70 hover:text-accent-signal focus-visible:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring md:min-h-0',
        align === 'end' ? '-mr-1 justify-end pr-1 pl-1.5 text-right' : '-mx-1 px-1 text-left',
        className,
      )}
    >
      {align === 'end' ? iconEl : null}
      <span data-testid={valueTestId} className={cn('truncate', valueClassName)}>
        {shown}
      </span>
      {align === 'start' ? iconEl : null}
    </button>
  );
}
