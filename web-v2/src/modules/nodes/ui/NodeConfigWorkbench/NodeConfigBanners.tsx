import type { NodeConfigMode } from '@/api/types';
import { InlineAlertBanner } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { WorkbenchActionAlert } from '../../hooks/useNodeConfigWorkbench';
import { formatByteBudget } from '../../model/configSyntax';

export interface NodeConfigBannersProps {
  hasRemoteUpdate: boolean;
  onReloadLatest: () => void;
  revealSecrets: boolean;
  actionAlert: WorkbenchActionAlert | null;
  retrySyncPending: boolean;
  onRetrySync: () => void;
  templateOverBudget: boolean;
  bodyOverBudget: boolean;
  templateBytes: number;
  maxTemplateBytes: number;
  totalBodyBytes: number;
  maxBodyBytes: number;
  objectFieldErrors: Record<string, string>;
  integerFieldErrors: Record<string, string>;
  hasRedactedTemplateLock: boolean;
  snapshotHasMaskedCustomTemplate: boolean;
  isTemplateEmpty: boolean;
  draftMode: NodeConfigMode;
}

export function NodeConfigBanners({
  hasRemoteUpdate,
  onReloadLatest,
  revealSecrets,
  actionAlert,
  retrySyncPending,
  onRetrySync,
  templateOverBudget,
  bodyOverBudget,
  templateBytes,
  maxTemplateBytes,
  totalBodyBytes,
  maxBodyBytes,
  objectFieldErrors,
  integerFieldErrors,
  hasRedactedTemplateLock,
  snapshotHasMaskedCustomTemplate,
  isTemplateEmpty,
  draftMode,
}: NodeConfigBannersProps) {
  const { t } = useI18n();
  const objectErrKeys = Object.keys(objectFieldErrors);
  const intErrKeys = Object.keys(integerFieldErrors);

  return (
    <>
      {hasRemoteUpdate ? (
        <InlineAlertBanner
          severity="warning"
          code="REMOTE_UPDATE"
          message={t('nodes.workbench.remoteUpdateMessage')}
          action={{ label: t('nodes.workbench.reloadLatest'), onClick: onReloadLatest }}
        />
      ) : null}

      {revealSecrets ? (
        <InlineAlertBanner
          severity="warning"
          code="SECRETS_REVEALED"
          message={t('nodes.workbench.secretsRevealedMessage')}
        />
      ) : null}

      {actionAlert ? (
        <InlineAlertBanner
          severity={actionAlert.severity}
          code={actionAlert.code}
          message={actionAlert.message}
          action={
            actionAlert.canRetrySync
              ? {
                  label: t('nodes.workbench.retrySync'),
                  loading: retrySyncPending,
                  onClick: onRetrySync,
                }
              : undefined
          }
        />
      ) : null}

      {templateOverBudget || bodyOverBudget ? (
        <InlineAlertBanner
          severity="error"
          code="BYTE_BUDGET_EXCEEDED"
          message={
            templateOverBudget
              ? t('nodes.workbench.templateOverBudget', {
                  budget: formatByteBudget(templateBytes, maxTemplateBytes),
                })
              : t('nodes.workbench.bodyOverBudget', {
                  budget: formatByteBudget(totalBodyBytes, maxBodyBytes),
                })
          }
        />
      ) : null}

      {objectErrKeys.length > 0 ? (
        <InlineAlertBanner
          severity="error"
          code="INVALID_CORE_FIELD_JSON"
          message={t('nodes.workbench.invalidCoreFieldJson', { fields: objectErrKeys.join(', ') })}
        />
      ) : null}

      {intErrKeys.length > 0 ? (
        <InlineAlertBanner
          severity="error"
          code="INVALID_CORE_FIELD_INTEGER"
          message={t('nodes.workbench.invalidCoreFieldInt', { fields: intErrKeys.join(', ') })}
        />
      ) : null}

      {hasRedactedTemplateLock ? (
        <InlineAlertBanner
          severity="warning"
          code="SECRETS_REDACTED"
          message={
            snapshotHasMaskedCustomTemplate
              ? t('nodes.workbench.secretsRedactedSnapshot')
              : t('nodes.workbench.secretsRedactedBuffer')
          }
        />
      ) : null}

      {draftMode === 'template' ? (
        <InlineAlertBanner
          severity="info"
          code="LEGACY_TEMPLATE_MODE"
          message={t('nodes.workbench.legacyTemplateNotice')}
        />
      ) : null}

      {isTemplateEmpty ? (
        <InlineAlertBanner
          severity="error"
          code="EMPTY_CONFIG_TEMPLATE"
          message={t('nodes.workbench.emptyTemplateError', {
            kind: draftMode === 'raw' ? 'content' : 'template',
            mode: draftMode,
          })}
        />
      ) : null}
    </>
  );
}
