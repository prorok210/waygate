import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { useCopyFeedback } from '@/common/hooks/useCopyFeedback';
import { Button, Check, Chevron, Copy, InlineAlertBanner, Pill, PillLabel, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatCountdown } from '../hooks/useReverseJoinToken';
import { formatJoinCommandMultiline } from '../model/joinCommandFormat';

export interface JoinCommandBoxProps {
  generated: Schemas['CreateNodeJoinTokenResponse'];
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
  const { t, lang } = useI18n();
  const isInline = variant === 'inline';
  const [manualState, setManualState] = useState<{
    tokenId: number;
    open: boolean;
    copyError: string | null;
  }>({ tokenId: generated.id, open: false, copyError: null });
  const isCurrentToken = manualState.tokenId === generated.id;
  const manualOpen = isCurrentToken && manualState.open;
  const manualCopyError = isCurrentToken ? manualState.copyError : null;

  const displayJoinCommand = formatJoinCommandMultiline(generated.join_command);
  const manualCommand = generated.manual_join_command?.trim() ?? '';
  const displayManualCommand = formatJoinCommandMultiline(manualCommand);
  const manualCopyKey = `manual:${generated.id}`;
  const { copiedKey, copy } = useCopyFeedback({
    resetMs: 2000,
    onSuccess: () => setManualState((prev) => ({ ...prev, tokenId: generated.id, copyError: null })),
    onError: () =>
      setManualState((prev) => ({
        ...prev,
        tokenId: generated.id,
        copyError: t('nodes.addDrawer.reverseCopyError'),
      })),
  });
  const manualCopied = copiedKey === manualCopyKey && !manualCopyError;

  const handleToggleManual = () => {
    setManualState((prev) => {
      const nextOpen = prev.tokenId === generated.id ? !prev.open : true;
      return { tokenId: generated.id, open: nextOpen, copyError: null };
    });
  };

  const handleCopyManual = () => {
    if (!manualCommand) return;
    if (typeof navigator === 'undefined' || typeof navigator.clipboard?.writeText !== 'function') {
      setManualState((prev) => ({
        ...prev,
        tokenId: generated.id,
        copyError: t('nodes.addDrawer.reverseCopyError'),
      }));
      return;
    }
    setManualState((prev) => ({ ...prev, tokenId: generated.id, copyError: null }));
    void copy(manualCopyKey, manualCommand);
  };

  return (
    <div
      data-testid="reverse-join-command-box"
      className={cn(
        'flex min-w-0 flex-col',
        isInline ? 'gap-3 rounded-lg border border-info/35 bg-surface p-3.5' : 'gap-4',
      )}
    >
      {error ? <InlineAlertBanner severity="error" message={error} /> : null}

      <div className={cn('flex min-w-0 flex-col', isInline ? 'gap-3' : 'gap-2.5')}>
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
                : t('nodes.addDrawer.reverseExpiresIn', { remaining: formatCountdown(remainingSec, lang) })
            }
          />
        </div>

        <pre
          translate="no"
          tabIndex={0}
          aria-label={t('nodes.addDrawer.reverseCommandLabel')}
          data-testid="reverse-join-command-text"
          className={cn(
            'type-mono-sm m-0 max-w-full overflow-x-auto rounded-md border border-line-hairline bg-input text-fg whitespace-pre-wrap [overflow-wrap:anywhere] select-all',
            isInline ? 'px-3 py-2.5' : 'px-3.5 py-3',
          )}
        >
          <code>{displayJoinCommand}</code>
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

      {manualCommand ? (
        <div className="flex min-w-0 flex-col border-t border-line-hairline pt-2.5">
          <button
            type="button"
            aria-expanded={manualOpen}
            data-testid="toggle-manual-join-command-btn"
            onClick={handleToggleManual}
            className="-mx-2 flex w-[calc(100%+1rem)] items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left transition-colors hover:bg-surface/70 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
          >
            <span className="type-meta font-medium text-fg-secondary">
              {t('nodes.addDrawer.reverseManualToggle')}
            </span>
            <Chevron
              size={14}
              className={cn(
                'shrink-0 text-fg-secondary transition-transform duration-150 ease-out',
                manualOpen && 'rotate-180',
              )}
            />
          </button>

          {manualOpen ? (
            <div className="flex min-w-0 flex-col gap-2.5 pt-2">
              <span className="type-meta text-fg-secondary">{t('nodes.addDrawer.reverseManualHint')}</span>
              {manualCopyError ? <InlineAlertBanner severity="error" message={manualCopyError} /> : null}
              <pre
                translate="no"
                tabIndex={0}
                aria-label={t('nodes.addDrawer.reverseManualCommandLabel')}
                data-testid="manual-join-command-text"
                className={cn(
                  'type-mono-sm m-0 max-w-full overflow-x-auto rounded-md border border-line-hairline bg-input text-fg whitespace-pre-wrap [overflow-wrap:anywhere] select-all',
                  isInline ? 'px-3 py-2.5' : 'px-3.5 py-3',
                )}
              >
                <code>{displayManualCommand}</code>
              </pre>
              <div className="flex justify-end">
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  className="shrink-0 whitespace-nowrap"
                  data-testid="copy-manual-join-command-btn"
                  leftIcon={manualCopied ? <Check size={14} /> : <Copy size={14} />}
                  onClick={handleCopyManual}
                >
                  {manualCopied
                    ? t('nodes.addDrawer.reverseCopiedBtn')
                    : t('nodes.addDrawer.reverseCopyManualBtn')}
                </Button>
              </div>
            </div>
          ) : null}
        </div>
      ) : null}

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
