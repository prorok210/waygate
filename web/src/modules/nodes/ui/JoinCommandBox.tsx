import type { CreateNodeJoinTokenResponse } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, Check, Copy, InlineAlertBanner, Pill, PillLabel, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatCountdown } from '../hooks/useReverseJoinToken';

export interface JoinCommandBoxProps {
  generated: CreateNodeJoinTokenResponse;
  appliedPresetTags?: readonly string[];
  remainingSec: number;
  isExpired: boolean;
  copied: boolean;
  error?: string | null;
  variant?: 'dialog' | 'inline';
  onCopy: () => void;
}

export function JoinCommandBox({
  generated,
  appliedPresetTags = [],
  remainingSec,
  isExpired,
  copied,
  error = null,
  variant = 'dialog',
  onCopy,
}: JoinCommandBoxProps) {
  const { t } = useI18n();
  const isInline = variant === 'inline';

  return (
    <div
      data-testid="reverse-join-command-box"
      className={cn(
        'flex flex-col',
        isInline ? 'gap-3 rounded-lg border border-info/35 bg-surface p-3.5' : 'gap-4',
      )}
    >
      {error ? <InlineAlertBanner severity="error" message={error} /> : null}

      <div className={cn('flex flex-col', isInline ? 'gap-3' : 'gap-2.5')}>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className={isInline ? 'type-meta font-semibold text-fg' : 'type-table text-fg'}>
            {t('nodes.addDrawer.reverseCommandLabel')}
          </span>
          <StatusBadge
            tone={isExpired ? 'crit' : 'info'}
            size="sm"
            label={
              isExpired
                ? t('nodes.addDrawer.reverseExpired')
                : t('nodes.addDrawer.reverseExpiresIn', { remaining: formatCountdown(remainingSec) })
            }
          />
        </div>

        <pre
          translate="no"
          tabIndex={0}
          aria-label={t('nodes.addDrawer.reverseCommandLabel')}
          data-testid="reverse-join-command-text"
          className={cn(
            'type-mono-sm m-0 overflow-x-auto rounded-md border border-line-hairline bg-input text-fg select-all',
            isInline ? 'px-3 py-2.5' : 'px-3.5 py-3',
          )}
        >
          <code>{generated.join_command}</code>
        </pre>

        <div className="flex flex-wrap items-center justify-between gap-3">
          <span className="type-meta min-w-0 flex-1 text-fg-secondary">
            {t('nodes.addDrawer.reverseOneTimeNote')}
          </span>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            className="shrink-0 whitespace-nowrap"
            data-testid="copy-join-command-btn"
            leftIcon={copied ? <Check size={14} /> : <Copy size={14} />}
            onClick={onCopy}
          >
            {copied ? t('nodes.addDrawer.reverseCopiedBtn') : t('nodes.addDrawer.reverseCopyBtn')}
          </Button>
        </div>
      </div>

      {appliedPresetTags.length > 0 ? (
        <div
          data-testid="reverse-join-preset-summary"
          className={cn(
            'flex flex-col rounded-md border border-line-hairline',
            isInline ? 'gap-1.5 bg-elevated/45 px-3 py-2' : 'gap-2 bg-surface/60 p-3',
          )}
        >
          <span className="type-meta text-fg-secondary">{t('nodes.addDrawer.reversePresetAppliedNote')}</span>
          <div className="flex flex-wrap gap-1.5">
            {appliedPresetTags.map((tag) => (
              <Pill
                key={tag}
                size="sm"
                className={
                  isInline ? 'border-line-rim bg-surface text-fg' : 'border-line-rim bg-elevated/70 text-fg'
                }
              >
                <PillLabel>{tag}</PillLabel>
              </Pill>
            ))}
          </div>
        </div>
      ) : null}
    </div>
  );
}
