import { useState } from 'react';
import type { FormEvent } from 'react';
import type { CoreInstallDelivery, InstallNodeCoreRequest } from '@/api/types';
import {
  Button,
  Dialog,
  Download,
  FormField,
  InlineAlertBanner,
  SegmentedControl,
  StatusBadge,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  buildInstallNodeCoreRequest,
  classifyCoreInstallError,
  validateCoreInstallSha256,
  validateCoreInstallSourceUrl,
  validateCoreInstallVersion,
  versionsMatch,
} from '../model/coreInstall';

export interface XrayInstallDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  nodeName: string;
  installedVersion?: string;
  managed?: boolean;
  submitting?: boolean;
  submitError?: unknown;
  onSubmit: (request: InstallNodeCoreRequest) => void | Promise<void>;
  onClearError?: () => void;
}

interface XrayInstallFormBodyProps {
  installedVersion?: string;
  managed: boolean;
  submitting: boolean;
  submitError?: unknown;
  onSubmit: (request: InstallNodeCoreRequest) => void | Promise<void>;
  onCancel: () => void;
  onClearError?: () => void;
  onDirtyChange: (dirty: boolean) => void;
}

function XrayInstallFormBody({
  installedVersion,
  managed,
  submitting,
  submitError,
  onSubmit,
  onCancel,
  onClearError,
  onDirtyChange,
}: XrayInstallFormBodyProps) {
  const { t } = useI18n();
  const [version, setVersion] = useState('');
  const [sha256, setSha256] = useState('');
  const [delivery, setDelivery] = useState<CoreInstallDelivery>('direct');
  const [sourceUrl, setSourceUrl] = useState('');
  const [reinstall, setReinstall] = useState(false);
  const [submittedOnce, setSubmittedOnce] = useState(false);
  const [touched, setTouched] = useState({ version: false, sha256: false, sourceUrl: false });

  const markDirty = (
    nextVersion: string,
    nextSha256: string,
    nextSourceUrl: string,
    nextReinstall: boolean,
    nextDelivery: CoreInstallDelivery,
  ) => {
    const isDirty =
      nextVersion.trim().length > 0 ||
      nextSha256.trim().length > 0 ||
      nextSourceUrl.trim().length > 0 ||
      nextReinstall ||
      nextDelivery !== 'direct';
    onDirtyChange(isDirty);
  };

  const versionErrCode = validateCoreInstallVersion(version);
  const sha256ErrCode = validateCoreInstallSha256(sha256);
  const sourceUrlErrCode = validateCoreInstallSourceUrl(sourceUrl);

  const showVersionError = submittedOnce || touched.version;
  const showSha256Error = submittedOnce || touched.sha256;
  const showSourceUrlError = submittedOnce || touched.sourceUrl;

  const versionError =
    showVersionError && versionErrCode
      ? versionErrCode === 'required'
        ? t('nodes.coreInstall.validation.versionRequired')
        : versionErrCode === 'too_long'
          ? t('nodes.coreInstall.validation.versionTooLong')
          : t('nodes.coreInstall.validation.versionInvalid')
      : undefined;

  const sha256Error =
    showSha256Error && sha256ErrCode
      ? sha256ErrCode === 'required'
        ? t('nodes.coreInstall.validation.sha256Required')
        : t('nodes.coreInstall.validation.sha256Invalid')
      : undefined;

  const sourceUrlError =
    showSourceUrlError && sourceUrlErrCode ? t('nodes.coreInstall.validation.sourceUrlInvalid') : undefined;

  const matchesInstalledVersion = Boolean(installedVersion && versionsMatch(version, installedVersion));

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setSubmittedOnce(true);
    if (versionErrCode || sha256ErrCode || sourceUrlErrCode) {
      return;
    }
    const payload = buildInstallNodeCoreRequest({
      version,
      sha256,
      delivery,
      sourceUrl,
      reinstall,
    });
    void onSubmit(payload);
  };

  const renderSubmitError = () => {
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
                  onClick: () => {
                    setReinstall(true);
                    markDirty(version, sha256, sourceUrl, true, delivery);
                    onClearError?.();
                  },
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
  };

  const deliveryOptions: ReadonlyArray<{ value: CoreInstallDelivery; label: string }> = [
    { value: 'direct', label: t('nodes.coreInstall.dialog.deliveryDirect') },
    { value: 'proxy_via_cp', label: t('nodes.coreInstall.dialog.deliveryProxyViaCp') },
  ];

  return (
    <form id="xray-install-form" onSubmit={handleSubmit} noValidate className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line-hairline bg-surface px-3 py-2">
        <span className="type-meta text-fg-secondary">
          {t('nodes.coreInstall.dialog.currentVersionLabel')}
        </span>
        <div className="flex flex-wrap items-center gap-2">
          {installedVersion ? (
            <StatusBadge tone="teal" size="sm" label={`Xray ${installedVersion}`} />
          ) : (
            <StatusBadge tone="warn" size="sm" label={t('nodes.coreInstall.dialog.notInstalledValue')} />
          )}
          {managed ? (
            <StatusBadge tone="info" size="sm" label={t('nodes.coreInstall.managedByAgent')} />
          ) : null}
        </div>
      </div>

      {renderSubmitError()}

      <FormField
        id="xray-install-version"
        label={t('nodes.coreInstall.dialog.versionLabel')}
        required
        helperText={t('nodes.coreInstall.dialog.versionHelper')}
        error={versionError}
      >
        <TextInput
          id="xray-install-version"
          name="version"
          monospace
          autoComplete="off"
          placeholder={t('nodes.coreInstall.dialog.versionPlaceholder')}
          value={version}
          hasError={Boolean(versionError)}
          disabled={submitting}
          onChange={(e) => {
            const next = e.target.value;
            setVersion(next);
            markDirty(next, sha256, sourceUrl, reinstall, delivery);
            onClearError?.();
          }}
          onBlur={() => setTouched((prev) => ({ ...prev, version: true }))}
        />
      </FormField>

      <FormField
        id="xray-install-sha256"
        label={t('nodes.coreInstall.dialog.sha256Label')}
        required
        helperText={t('nodes.coreInstall.dialog.sha256Helper')}
        error={sha256Error}
      >
        <TextInput
          id="xray-install-sha256"
          name="sha256"
          monospace
          autoComplete="off"
          placeholder={t('nodes.coreInstall.dialog.sha256Placeholder')}
          value={sha256}
          hasError={Boolean(sha256Error)}
          disabled={submitting}
          onChange={(e) => {
            const next = e.target.value;
            setSha256(next);
            markDirty(version, next, sourceUrl, reinstall, delivery);
            onClearError?.();
          }}
          onBlur={() => setTouched((prev) => ({ ...prev, sha256: true }))}
        />
      </FormField>

      <div className="flex flex-col gap-1.5">
        <span className="type-table text-fg">{t('nodes.coreInstall.dialog.deliveryLabel')}</span>
        <SegmentedControl<CoreInstallDelivery>
          aria-label={t('nodes.coreInstall.dialog.deliveryAriaLabel')}
          size="md"
          value={delivery}
          disabled={submitting}
          onValueChange={(next) => {
            setDelivery(next);
            markDirty(version, sha256, sourceUrl, reinstall, next);
            onClearError?.();
          }}
          options={deliveryOptions}
        />
        <p className="type-meta text-fg-secondary">
          {delivery === 'proxy_via_cp'
            ? t('nodes.coreInstall.dialog.deliveryProxyHelper')
            : t('nodes.coreInstall.dialog.deliveryDirectHelper')}
        </p>
      </div>

      <FormField
        id="xray-install-source-url"
        label={t('nodes.coreInstall.dialog.sourceUrlLabel')}
        optional
        optionalLabel={t('nodes.coreInstall.dialog.sourceUrlOptional')}
        helperText={t('nodes.coreInstall.dialog.sourceUrlHelper')}
        error={sourceUrlError}
      >
        <TextInput
          id="xray-install-source-url"
          name="source_url"
          type="url"
          monospace
          autoComplete="off"
          placeholder={t('nodes.coreInstall.dialog.sourceUrlPlaceholder')}
          value={sourceUrl}
          hasError={Boolean(sourceUrlError)}
          disabled={submitting}
          onChange={(e) => {
            const next = e.target.value;
            setSourceUrl(next);
            markDirty(version, sha256, next, reinstall, delivery);
            onClearError?.();
          }}
          onBlur={() => setTouched((prev) => ({ ...prev, sourceUrl: true }))}
        />
      </FormField>

      <div className="flex flex-col gap-1.5 rounded-md border border-line-hairline bg-surface px-3 py-2.5">
        <label
          htmlFor="xray-install-reinstall"
          className="inline-flex cursor-pointer items-center gap-2.5 select-none"
        >
          <input
            id="xray-install-reinstall"
            name="reinstall"
            type="checkbox"
            checked={reinstall}
            disabled={submitting}
            onChange={(e) => {
              const checked = e.target.checked;
              setReinstall(checked);
              markDirty(version, sha256, sourceUrl, checked, delivery);
              onClearError?.();
            }}
            className="h-4 w-4 rounded-sm border border-line-control bg-input accent-accent-signal"
          />
          <span className="type-table text-fg">{t('nodes.coreInstall.dialog.reinstallLabel')}</span>
        </label>
        {matchesInstalledVersion && !reinstall ? (
          <p data-testid="xray-install-same-version-hint" className="type-meta pl-6 text-warn">
            {t('nodes.coreInstall.dialog.reinstallSameVersionHint', { version: installedVersion! })}
          </p>
        ) : null}
      </div>

      <div className="flex flex-wrap items-center justify-end gap-2 border-t border-line-hairline pt-4">
        <Button variant="secondary" size="md" type="button" disabled={submitting} onClick={onCancel}>
          {t('nodes.dialogs.cancel')}
        </Button>
        <Button
          variant="primary"
          size="md"
          type="submit"
          data-testid="xray-install-submit-btn"
          leftIcon={<Download size={15} />}
          loading={submitting}
        >
          {submitting
            ? t('nodes.coreInstall.dialog.submitting')
            : installedVersion
              ? t('nodes.coreInstall.dialog.submitUpgrade')
              : t('nodes.coreInstall.dialog.submitInstall')}
        </Button>
      </div>
    </form>
  );
}

export function XrayInstallDialog({
  open,
  onOpenChange,
  nodeName,
  installedVersion,
  managed = false,
  submitting = false,
  submitError,
  onSubmit,
  onClearError,
}: XrayInstallDialogProps) {
  const { t } = useI18n();
  const [dirty, setDirty] = useState(false);
  const [prevOpen, setPrevOpen] = useState(open);

  if (prevOpen !== open) {
    setPrevOpen(open);
    if (!open && dirty) {
      setDirty(false);
    }
  }

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && submitting) return;
    if (!nextOpen) {
      setDirty(false);
      onClearError?.();
    }
    onOpenChange(nextOpen);
  };

  const title = installedVersion
    ? t('nodes.coreInstall.dialog.upgradeTitle', { name: nodeName })
    : t('nodes.coreInstall.dialog.installTitle', { name: nodeName });

  return (
    <Dialog
      open={open}
      onOpenChange={handleOpenChange}
      title={title}
      description={t('nodes.coreInstall.dialog.description')}
      size="md"
      dirty={dirty && !submitting}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      closeLabel={t('common.dialog.closeAria')}
    >
      {open ? (
        <XrayInstallFormBody
          installedVersion={installedVersion}
          managed={managed}
          submitting={submitting}
          submitError={submitError}
          onSubmit={onSubmit}
          onCancel={() => handleOpenChange(false)}
          onClearError={onClearError}
          onDirtyChange={setDirty}
        />
      ) : null}
    </Dialog>
  );
}
