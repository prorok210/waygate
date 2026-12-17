import { InlineAlertBanner } from '@/common/ui';
import { useI18n } from '@/i18n';
import { classifyCoreInstallError } from '../model/coreInstall';

export interface CoreInstallErrorBannerProps {
  submitError?: unknown;
  reinstall: boolean;
  onEnableReinstall: () => void;
}

export function CoreInstallErrorBanner({
  submitError,
  reinstall,
  onEnableReinstall,
}: CoreInstallErrorBannerProps) {
  const { t } = useI18n();
  const classified = classifyCoreInstallError(submitError);
  if (!classified) return null;

  if (classified.kind === 'install_in_progress') {
    return (
      <InlineAlertBanner
        severity="warning"
        code="install_in_progress"
        title={t('nodes.coreInstall.errors.installInProgressTitle')}
        message={t('nodes.coreInstall.errors.installInProgressMessage')}
      />
    );
  }

  if (classified.kind === 'version_already_installed') {
    return (
      <InlineAlertBanner
        severity="warning"
        code="version_already_installed"
        title={t('nodes.coreInstall.errors.versionAlreadyInstalledTitle')}
        message={t('nodes.coreInstall.errors.versionAlreadyInstalledMessage')}
        action={
          !reinstall
            ? {
                label: t('nodes.coreInstall.dialog.enableReinstallAction'),
                onClick: onEnableReinstall,
              }
            : undefined
        }
      />
    );
  }

  if (classified.kind === 'sha256_mismatch') {
    return (
      <InlineAlertBanner
        severity="error"
        code="sha256_mismatch"
        title={t('nodes.coreInstall.errors.sha256MismatchTitle')}
        message={t('nodes.coreInstall.errors.sha256MismatchMessage')}
      />
    );
  }

  if (classified.kind === 'unsupported_operation') {
    return (
      <InlineAlertBanner
        severity="error"
        code="unsupported_operation"
        title={t('nodes.coreInstall.errors.unsupportedTitle')}
        message={t('nodes.coreInstall.errors.unsupportedMessage')}
      />
    );
  }

  if (classified.kind === 'payload_too_large') {
    return (
      <InlineAlertBanner
        severity="error"
        code="payload_too_large"
        title={t('nodes.coreInstall.errors.payloadTooLargeTitle')}
        message={t('nodes.coreInstall.errors.payloadTooLargeMessage')}
      />
    );
  }

  return (
    <InlineAlertBanner
      severity="error"
      code={classified.code}
      title={t('nodes.coreInstall.errors.genericTitle')}
      message={classified.message || t('nodes.coreInstall.errors.genericFallback')}
    />
  );
}
