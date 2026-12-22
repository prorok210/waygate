import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import { Button, Dialog, FormField, InlineAlertBanner, Key, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { isReverseTunnelNode } from '../model/nodeValidation';

export interface NodePkiRevokeDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  node: Schemas['NodeDTO'];
  mtlsCert?: Schemas['NodeDetailDTO']['mtls_cert'];
  reason: string;
  onReasonChange: (value: string) => void;
  manualSerial: string;
  onManualSerialChange: (value: string) => void;
  error: string | null;
  result: Schemas['RevokeNodePKIResponse'] | null;
  isPending: boolean;
  onConfirm: (hasKnownSerial: boolean) => void;
  onCreateJoinToken?: () => void;
  isGeneratingJoinToken?: boolean;
  reenrollError?: string | null;
}

export function NodePkiRevokeDialog({
  open,
  onOpenChange,
  node,
  mtlsCert,
  reason,
  onReasonChange,
  manualSerial,
  onManualSerialChange,
  error,
  result,
  isPending,
  onConfirm,
  onCreateJoinToken,
  isGeneratingJoinToken = false,
  reenrollError = null,
}: NodePkiRevokeDialogProps) {
  const { t } = useI18n();
  const reverse = isReverseTunnelNode(node);

  const knownSerial = (mtlsCert?.serial || node.last_cert_serial_hex || '').trim();
  const knownExpiresAt = (mtlsCert?.not_after || node.last_cert_expires_at || '').trim();
  const hasKnownSerial = knownSerial.length > 0;

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="md"
      title={
        result ? t('nodes.mtls.revokeSuccessTitle') : t('nodes.mtls.revokeDialogTitle', { name: node.name })
      }
      description={result ? undefined : t('nodes.mtls.revokeDialogSubtitle')}
      closeLabel={t('common.dialog.closeAria')}
      footer={({ requestClose }) =>
        result ? (
          <>
            <Button type="button" variant="secondary" size="md" onClick={requestClose}>
              {t('nodes.dialogs.close')}
            </Button>
            {reverse && onCreateJoinToken ? (
              <Button
                type="button"
                variant="primary"
                size="md"
                leftIcon={<Key size={14} />}
                data-testid="post-revoke-reenroll-btn"
                loading={isGeneratingJoinToken}
                onClick={onCreateJoinToken}
              >
                {t('nodes.mtls.revokeReenrollButton')}
              </Button>
            ) : null}
          </>
        ) : (
          <>
            <Button type="button" variant="secondary" size="md" disabled={isPending} onClick={requestClose}>
              {t('nodes.dialogs.cancel')}
            </Button>
            <Button
              type="button"
              variant="danger"
              size="md"
              data-testid="confirm-revoke-pki-btn"
              loading={isPending}
              onClick={() => onConfirm(hasKnownSerial)}
            >
              {t('nodes.mtls.revokeConfirmButton')}
            </Button>
          </>
        )
      }
    >
      {result ? (
        <div className="flex flex-col gap-4" data-testid="revoke-pki-success-state">
          <InlineAlertBanner
            severity="success"
            message={t('nodes.mtls.revokeSuccessDescription', {
              serial: result.serial_hex,
              closed: result.sessions_closed,
            })}
          />
          {reverse ? (
            <p className="type-body text-fg-secondary">{t('nodes.mtls.revokeReenrollHintReverse')}</p>
          ) : (
            <div className="flex flex-col gap-2">
              <p className="type-body text-fg-secondary">{t('nodes.mtls.revokeReenrollHintDirect')}</p>
              <code
                translate="no"
                className="type-mono-sm block overflow-x-auto rounded-md border border-line-hairline bg-canvas px-3 py-2 text-fg"
              >
                {`waygated pki rotate-node --name ${node.name}`}
              </code>
            </div>
          )}
          {reenrollError ? <InlineAlertBanner severity="error" message={reenrollError} /> : null}
        </div>
      ) : (
        <div className="flex flex-col gap-4" data-testid="revoke-pki-confirm-state">
          <InlineAlertBanner severity="error" message={t('nodes.mtls.revokeWarning')} />

          <dl className="grid grid-cols-1 gap-2 rounded-md border border-line-hairline bg-canvas/50 p-3.5 text-[0.8125rem] sm:grid-cols-2">
            <div className="flex flex-col gap-0.5">
              <dt className="type-meta text-fg-muted">{t('nodes.mtls.revokeNodeLabel')}</dt>
              <dd translate="no" className="type-mono-sm truncate font-medium text-fg">
                {node.name}
              </dd>
            </div>
            <div className="flex flex-col gap-0.5">
              <dt className="type-meta text-fg-muted">{t('nodes.mtls.revokeSerialLabel')}</dt>
              <dd
                translate="no"
                data-testid="revoke-pki-known-serial"
                className="type-mono-sm truncate font-medium text-fg"
                title={knownSerial || undefined}
              >
                {hasKnownSerial ? knownSerial : t('nodes.mtls.revokeSerialUnknown')}
              </dd>
            </div>
            {knownExpiresAt ? (
              <div className="flex flex-col gap-0.5 sm:col-span-2">
                <dt className="type-meta text-fg-muted">{t('nodes.mtls.revokeExpiresLabel')}</dt>
                <dd className="type-mono-sm text-fg-secondary tabular-nums">
                  {formatUtcTimestamp(knownExpiresAt)}
                </dd>
              </div>
            ) : null}
          </dl>

          {!hasKnownSerial ? (
            <FormField
              id="revoke-pki-serial"
              label={t('nodes.mtls.revokeManualSerialLabel')}
              required
              helperText={t('nodes.mtls.revokeManualSerialHint')}
            >
              <TextInput
                id="revoke-pki-serial"
                data-testid="revoke-pki-serial-input"
                value={manualSerial}
                onChange={(e) => onManualSerialChange(e.target.value)}
                placeholder={t('nodes.mtls.revokeManualSerialPlaceholder')}
                autoComplete="off"
                spellCheck={false}
              />
            </FormField>
          ) : null}

          <FormField
            id="revoke-pki-reason"
            label={t('nodes.mtls.revokeReasonLabel')}
            helperText={t('nodes.mtls.revokeReasonHint')}
          >
            <TextInput
              id="revoke-pki-reason"
              data-testid="revoke-pki-reason-input"
              value={reason}
              onChange={(e) => onReasonChange(e.target.value)}
              placeholder={t('nodes.mtls.revokeReasonPlaceholder')}
              maxLength={256}
              autoComplete="off"
            />
          </FormField>

          {error ? <InlineAlertBanner severity="error" message={error} /> : null}
        </div>
      )}
    </Dialog>
  );
}
