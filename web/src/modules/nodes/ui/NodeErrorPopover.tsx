import { Link } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import { useCopyFeedback } from '@/common/hooks/useCopyFeedback';
import { Button, Check, Copy, HoverPopover, StatusCrit, useToast } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface NodeErrorEntry {
  id: string;
  title: string;
  message: string;
  actionLink?: {
    label: string;
    to: string;
    search?: Record<string, string>;
  };
}

export interface NodeErrorPopoverProps {
  nodeId: number;
  entries: readonly NodeErrorEntry[];
}

export function NodeErrorPopover({ nodeId, entries }: NodeErrorPopoverProps) {
  const { t } = useI18n();
  const { toast } = useToast();
  const { copiedKey: copiedId, copy } = useCopyFeedback({
    onSuccess: (label) => toast({ severity: 'success', title: t('common.copied', { label }) }),
    onError: () => toast({ severity: 'error', title: t('common.copyFailed') }),
  });

  if (entries.length === 0) return null;

  const summaryLabel =
    entries.length === 1
      ? t('nodes.nodeErrorChip')
      : t('nodes.nodeErrorsCountChip', { count: entries.length });

  const combinedAria = entries.map((entry) => `${entry.title}: ${entry.message}`).join('; ');

  return (
    <HoverPopover
      contentTestId={`node-error-popover-${nodeId}`}
      contentClassName="w-[360px] max-w-[90vw] p-3"
      onContentClick={(event) => event.stopPropagation()}
      trigger={
        <button
          type="button"
          data-testid={`node-error-trigger-${nodeId}`}
          aria-label={`${summaryLabel}: ${combinedAria}`}
          onClick={(event) => event.stopPropagation()}
          className="inline-flex h-5 shrink-0 items-center gap-1 rounded-sm bg-crit-tint px-1.5 text-[0.75rem] leading-none font-medium whitespace-nowrap text-crit transition-opacity hover:opacity-85"
        >
          <StatusCrit size={12} aria-hidden="true" />
          <span>{summaryLabel}</span>
        </button>
      }
    >
      <div className="flex flex-col divide-y divide-line-divider">
        {entries.map((entry, idx) => {
          const isCopied = copiedId === entry.id;
          return (
            <div
              key={entry.id}
              className={cn('flex flex-col gap-2', idx > 0 && 'pt-2.5', idx < entries.length - 1 && 'pb-2.5')}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="inline-flex items-center gap-1.5 text-[0.75rem] font-semibold text-crit">
                  <StatusCrit size={13} aria-hidden="true" />
                  <span>{entry.title}</span>
                </span>
                <div className="flex items-center gap-1">
                  {entry.actionLink ? (
                    <Link
                      to={entry.actionLink.to}
                      search={entry.actionLink.search}
                      className="type-meta rounded-sm px-1.5 py-0.5 font-medium text-accent-signal hover:underline"
                    >
                      {entry.actionLink.label}
                    </Link>
                  ) : null}
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    data-testid={`node-error-copy-${nodeId}-${entry.id}`}
                    leftIcon={isCopied ? <Check size={13} className="text-ok" /> : <Copy size={13} />}
                    onClick={() => void copy(entry.id, entry.message, entry.title)}
                  >
                    {isCopied ? t('common.copiedShort') : t('common.copy')}
                  </Button>
                </div>
              </div>
              <pre
                translate="no"
                className="type-mono-sm m-0 max-h-36 overflow-auto rounded-md border border-line-hairline bg-input px-2.5 py-2 whitespace-pre-wrap break-words text-crit select-all"
              >
                <code>{entry.message}</code>
              </pre>
            </div>
          );
        })}
      </div>
    </HoverPopover>
  );
}
