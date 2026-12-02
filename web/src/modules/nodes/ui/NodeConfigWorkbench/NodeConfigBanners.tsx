import type { NodeConfigMode } from '@/api/types';
import { formatApiError } from '@/common/formatApiError';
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
  const { t, lang } = useI18n();
  const objectErrKeys = Object.keys(objectFieldErrors);
  const intErrKeys = Object.keys(integerFieldErrors);

  const renderBanner = (
    severity: 'warning' | 'error' | 'info' | 'success',
    code: string | undefined,
    message: string,
    extra?: {
      details?: readonly string[];
      action?: { label: string; onClick: () => void; loading?: boolean };
    },
  ) => {
    const formatted = formatApiError({
      code,
      message,
      details: extra?.details,
      lang,
    });
    return (
      <InlineAlertBanner
        severity={severity}
        title={formatted.title}
        code={formatted.displayCode}
        message={formatted.message}
        details={formatted.details}
        action={extra?.action}
      />
    );
  };

  return (
    <>
      {hasRemoteUpdate
        ? renderBanner('warning', 'REMOTE_UPDATE', t('nodes.workbench.remoteUpdateMessage'), {
            action: { label: t('nodes.workbench.reloadLatest'), onClick: onReloadLatest },
          })
        : null}

      {revealSecrets
        ? renderBanner('warning', 'SECRETS_REVEALED', t('nodes.workbench.secretsRevealedMessage'))
        : null}

      {actionAlert
        ? renderBanner(actionAlert.severity, actionAlert.code, actionAlert.message, {
            details: actionAlert.details,
            action: actionAlert.canRetrySync
              ? {
                  label: t('nodes.workbench.retrySync'),
                  loading: retrySyncPending,
                  onClick: onRetrySync,
                }
              : undefined,
          })
        : null}

      {templateOverBudget || bodyOverBudget
        ? renderBanner(
            'error',
            'BYTE_BUDGET_EXCEEDED',
            templateOverBudget
              ? t('nodes.workbench.templateOverBudget', {
                  budget: formatByteBudget(templateBytes, maxTemplateBytes),
                })
              : t('nodes.workbench.bodyOverBudget', {
                  budget: formatByteBudget(totalBodyBytes, maxBodyBytes),
                }),
          )
        : null}

      {objectErrKeys.length > 0
        ? renderBanner(
            'error',
            'INVALID_CORE_FIELD_JSON',
            t('nodes.workbench.invalidCoreFieldJson', { fields: objectErrKeys.join(', ') }),
          )
        : null}

      {intErrKeys.length > 0
        ? renderBanner(
            'error',
            'INVALID_CORE_FIELD_INTEGER',
            t('nodes.workbench.invalidCoreFieldInt', { fields: intErrKeys.join(', ') }),
          )
        : null}

      {hasRedactedTemplateLock
        ? renderBanner(
            'warning',
            'SECRETS_REDACTED',
            snapshotHasMaskedCustomTemplate
              ? t('nodes.workbench.secretsRedactedSnapshot')
              : t('nodes.workbench.secretsRedactedBuffer'),
          )
        : null}

      {draftMode === 'template'
        ? renderBanner('info', 'LEGACY_TEMPLATE_MODE', t('nodes.workbench.legacyTemplateNotice'))
        : null}

      {isTemplateEmpty
        ? renderBanner(
            'error',
            'EMPTY_CONFIG_TEMPLATE',
            t('nodes.workbench.emptyTemplateError', {
              kind: draftMode === 'raw' ? 'content' : 'template',
              mode: draftMode,
            }),
          )
        : null}
    </>
  );
}
