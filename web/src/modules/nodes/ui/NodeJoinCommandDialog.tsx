import type { CreateNodeJoinTokenResponse } from '@/api/types';
import { Button, Check, Copy, Dialog, InlineAlertBanner, Pill, PillLabel, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatCountdown } from '../hooks/useReverseJoinToken';

export interface NodeJoinCommandDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  generated: CreateNodeJoinTokenResponse | null;
  appliedPresetTags?: readonly string[];
  remainingSec: number;
  isExpired: boolean;
  copied: boolean;
  error: string | null;
  isRevoking: boolean;
  onCopy: () => void;
  onRevoke: () => void;
}

export function NodeJoinCommandDialog({
  open,
  onOpenChange,
  generated,
  appliedPresetTags = [],
  remainingSec,
  isExpired,
  copied,
  error,
  isRevoking,
  onCopy,
  onRevoke,
}: NodeJoinCommandDialogProps) {
  const { t } = useI18n();
  const targetName = generated?.node_name?.trim() ?? '';

  return (
    <Dialog
      open={open && Boolean(generated)}
      onOpenChange={onOpenChange}
      size="md"
      title={t('nodes.addDrawer.joinCommandDialogTitle')}
      description={
        targetName
          ? t('nodes.addDrawer.joinCommandDialogSubtitleNamed', { name: targetName })
          : t('nodes.addDrawer.joinCommandDialogSubtitle')
      }
      closeLabel={t('common.dialog.closeAria')}
      footer={({ requestClose }) => (
        <>
          <Button
            type="button"
            variant="danger-outline"
            size="md"
            data-testid="revoke-join-token-btn"
            loading={isRevoking}
            onClick={onRevoke}
          >
            {t('nodes.addDrawer.reverseRevokeBtn')}
          </Button>
          <Button type="button" variant="primary" size="md" onClick={requestClose}>
            {t('nodes.addDrawer.done')}
          </Button>
        </>
      )}
    >
      {generated ? (
        <div data-testid="reverse-join-command-box" className="flex flex-col gap-4">
          {error ? <InlineAlertBanner severity="error" message={error} /> : null}

          <div className="flex flex-col gap-2.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="type-table text-fg">{t('nodes.addDrawer.reverseCommandLabel')}</span>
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
              className="type-mono-sm m-0 overflow-x-auto rounded-md border border-line-hairline bg-input px-3.5 py-3 text-fg select-all"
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
              className="flex flex-col gap-2 rounded-md border border-line-hairline bg-surface/60 p-3"
            >
              <span className="type-meta text-fg-secondary">
                {t('nodes.addDrawer.reversePresetAppliedNote')}
              </span>
              <div className="flex flex-wrap gap-1.5">
                {appliedPresetTags.map((tag) => (
                  <Pill key={tag} size="sm" className="border-line-rim bg-elevated/70 text-fg">
                    <PillLabel>{tag}</PillLabel>
                  </Pill>
                ))}
              </div>
            </div>
          ) : null}
        </div>
      ) : null}
    </Dialog>
  );
}
