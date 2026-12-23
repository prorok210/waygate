import { useNavigate } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { Button, Check, Dialog, LiveDot } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useJoinEnrollmentWait } from '../hooks/useJoinEnrollmentWait';
import { JoinCommandBox } from './JoinCommandBox';

export interface NodeJoinCommandDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  generated: Schemas['CreateNodeJoinTokenResponse'] | null;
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
  const navigate = useNavigate();
  const targetName = generated?.node_name?.trim() ?? '';
  const enrolledNode = useJoinEnrollmentWait(open && Boolean(generated), generated?.id ?? null, targetName);

  return (
    <Dialog
      open={open && Boolean(generated)}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('nodes.addDrawer.joinCommandDialogTitle')}
      description={
        targetName
          ? t('nodes.addDrawer.joinCommandDialogSubtitleNamed', { name: targetName })
          : t('nodes.addDrawer.joinCommandDialogSubtitle')
      }
      closeLabel={t('common.dialog.closeAria')}
      footer={({ requestClose }) => (
        <>
          {enrolledNode ? (
            <Button
              type="button"
              variant="primary"
              size="md"
              data-testid="open-enrolled-node-btn"
              onClick={() => {
                requestClose();
                void navigate({ to: '/nodes/$id', params: { id: String(enrolledNode.nodeId) } });
              }}
            >
              {t('nodes.addDrawer.openEnrolledNode')}
            </Button>
          ) : (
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
          )}
          <Button
            type="button"
            variant={enrolledNode ? 'secondary' : 'primary'}
            size="md"
            onClick={requestClose}
          >
            {t('nodes.addDrawer.done')}
          </Button>
        </>
      )}
    >
      {generated ? (
        <div className="flex flex-col gap-4">
          <div className="flex flex-wrap items-center gap-2 text-[0.75rem] font-medium">
            <span className="inline-flex items-center gap-1 rounded-full bg-ok-tint px-2.5 py-0.5 text-ok">
              <Check size={12} />
              <span>{t('nodes.addDrawer.wizardStepConfigure')}</span>
            </span>
            <span className="text-fg-muted">→</span>
            <span
              className={
                enrolledNode
                  ? 'inline-flex items-center gap-1 rounded-full bg-ok-tint px-2.5 py-0.5 text-ok'
                  : 'rounded-full bg-accent-tint px-2.5 py-0.5 text-accent-signal'
              }
            >
              {t('nodes.addDrawer.wizardStepWait')}
            </span>
          </div>

          {enrolledNode ? (
            <div
              role="status"
              data-testid="join-enrollment-success"
              className="flex items-center gap-2.5 rounded-md border border-ok/40 bg-ok-tint/35 px-3.5 py-3"
            >
              <span className="grid size-6 shrink-0 place-items-center rounded-full bg-ok-tint text-ok">
                <Check size={14} />
              </span>
              <div className="flex min-w-0 flex-col">
                <span className="type-table font-semibold text-fg">
                  {t('nodes.addDrawer.enrolledSuccessTitle')}
                </span>
                <span className="type-meta text-fg-secondary">
                  {t('nodes.addDrawer.enrolledSuccessDesc', { name: enrolledNode.name })}
                </span>
              </div>
            </div>
          ) : !isExpired ? (
            <div
              role="status"
              data-testid="join-enrollment-waiting"
              className="flex items-center gap-2.5 rounded-md border border-line-hairline bg-elevated/55 px-3.5 py-2.5"
            >
              <LiveDot tone="info" live size="sm" />
              <span className="type-meta text-fg-secondary">
                {targetName
                  ? t('nodes.addDrawer.waitingForEnrollmentNamed', { name: targetName })
                  : t('nodes.addDrawer.waitingForEnrollment')}
              </span>
            </div>
          ) : null}

          <JoinCommandBox
            generated={generated}
            appliedPresetTags={appliedPresetTags}
            remainingSec={remainingSec}
            isExpired={isExpired}
            copied={copied}
            error={error}
            variant="dialog"
            onCopy={onCopy}
          />
        </div>
      ) : null}
    </Dialog>
  );
}
