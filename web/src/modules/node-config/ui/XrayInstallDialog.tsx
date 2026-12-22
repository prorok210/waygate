import { useState } from 'react';
import type { FormEvent } from 'react';
import type { Schemas, CoreInstallDelivery } from '@/api/types';
import { Button, Chevron, Dialog, Download, FormField, Pill, StatusBadge, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  type CoreReleaseCatalogState,
  type InstallableCoreType,
  buildInstallNodeCoreRequest,
  getInstallableCoreLabel,
  validateCoreInstallSha256,
  validateCoreInstallSourceUrl,
  validateCoreInstallVersion,
  versionsMatch,
} from '@/modules/nodes';
import { CoreInstallAdvancedSection } from './CoreInstallAdvancedSection';
import { CoreInstallErrorBanner } from './CoreInstallErrorBanner';
import { CoreInstallReleasePicker } from './CoreInstallReleasePicker';

export interface XrayInstallDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  nodeName: string;
  coreType?: InstallableCoreType;
  installedVersion?: string;
  managed?: boolean;
  submitting?: boolean;
  submitError?: unknown;
  releaseCatalog?: CoreReleaseCatalogState;
  onSubmit: (request: Schemas['InstallNodeCoreRequest']) => void | Promise<void>;
  onClearError?: () => void;
}

interface XrayInstallFormBodyProps {
  coreType: InstallableCoreType;
  installedVersion?: string;
  managed: boolean;
  submitting: boolean;
  submitError?: unknown;
  releaseCatalog?: CoreReleaseCatalogState;
  onSubmit: (request: Schemas['InstallNodeCoreRequest']) => void | Promise<void>;
  onCancel: () => void;
  onClearError?: () => void;
  onDirtyChange: (dirty: boolean) => void;
}

function XrayInstallFormBody({
  coreType,
  installedVersion,
  managed,
  submitting,
  submitError,
  releaseCatalog,
  onSubmit,
  onCancel,
  onClearError,
  onDirtyChange,
}: XrayInstallFormBodyProps) {
  const { t } = useI18n();
  const [userVersion, setUserVersion] = useState<string | null>(null);
  const [userSha256, setUserSha256] = useState<string | null>(null);
  const [delivery, setDelivery] = useState<CoreInstallDelivery>('direct');
  const [sourceUrl, setSourceUrl] = useState('');
  const [forceManual, setForceManual] = useState(false);
  const [forceReinstall, setForceReinstall] = useState(false);
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const [submittedOnce, setSubmittedOnce] = useState(false);
  const [touched, setTouched] = useState({ version: false, sha256: false, sourceUrl: false });

  const isSingbox = coreType === 'singbox';
  const coreLabel = getInstallableCoreLabel(coreType);
  const hasCatalog = Boolean(releaseCatalog);
  const catalogItems = releaseCatalog?.items ?? [];
  const isLoadingCatalog = Boolean(releaseCatalog?.loading) && !forceManual;
  const isCatalogOnline =
    hasCatalog &&
    !releaseCatalog?.loading &&
    !releaseCatalog?.error &&
    catalogItems.length > 0 &&
    !forceManual;
  const isManualMode = !isLoadingCatalog && !isCatalogOnline;

  const defaultRelease = isCatalogOnline
    ? (catalogItems.find((item) => item.latest && !item.prerelease) ?? catalogItems[0])
    : undefined;
  const selectedVersion =
    userVersion !== null ? userVersion : isCatalogOnline ? (defaultRelease?.version ?? '') : '';
  const matchedRelease = isCatalogOnline
    ? (catalogItems.find((item) => versionsMatch(item.version, selectedVersion)) ?? defaultRelease)
    : undefined;
  const effectiveVersion = isCatalogOnline ? (matchedRelease?.version ?? selectedVersion) : selectedVersion;
  const effectiveSha256 =
    userSha256 !== null ? userSha256 : isCatalogOnline ? (matchedRelease?.sha256 ?? '') : '';

  const syncDirty = (
    nextVersion: string | null,
    nextSha256: string | null,
    nextSourceUrl: string,
    nextDelivery: CoreInstallDelivery,
  ) => {
    setForceReinstall(false);
    onDirtyChange(
      Boolean(nextVersion?.trim()) ||
        Boolean(nextSha256?.trim()) ||
        Boolean(nextSourceUrl.trim()) ||
        nextDelivery !== 'direct',
    );
    onClearError?.();
  };

  const versionErrCode = validateCoreInstallVersion(effectiveVersion);
  const sha256ErrCode = validateCoreInstallSha256(effectiveSha256);
  const sourceUrlErrCode = validateCoreInstallSourceUrl(sourceUrl, coreType);
  const versionError =
    (submittedOnce || touched.version) && versionErrCode
      ? versionErrCode === 'required'
        ? t('nodes.coreInstall.validation.versionRequired', { core: coreLabel })
        : versionErrCode === 'too_long'
          ? t('nodes.coreInstall.validation.versionTooLong')
          : t('nodes.coreInstall.validation.versionInvalid')
      : undefined;
  const sha256Error =
    (submittedOnce || touched.sha256) && sha256ErrCode
      ? sha256ErrCode === 'required'
        ? t('nodes.coreInstall.validation.sha256Required')
        : t('nodes.coreInstall.validation.sha256Invalid')
      : undefined;
  const sourceUrlError =
    (submittedOnce || touched.sourceUrl) && sourceUrlErrCode
      ? isSingbox
        ? t('nodes.coreInstall.validation.singboxSourceUrlInvalid')
        : t('nodes.coreInstall.validation.sourceUrlInvalid')
      : undefined;

  const isSameVersion = Boolean(installedVersion && versionsMatch(effectiveVersion, installedVersion));

  const submitWithReinstall = (reinstallFlag: boolean) => {
    setSubmittedOnce(true);
    if (versionErrCode || sha256ErrCode || sourceUrlErrCode) {
      if (sha256ErrCode || sourceUrlErrCode) setAdvancedOpen(true);
      return;
    }
    void onSubmit(
      buildInstallNodeCoreRequest({
        coreType,
        version: effectiveVersion,
        sha256: effectiveSha256,
        delivery,
        sourceUrl,
        reinstall: reinstallFlag,
      }),
    );
  };

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    submitWithReinstall(isSameVersion || forceReinstall);
  };

  const handleReinstallAnyway = () => {
    setForceReinstall(true);
    onClearError?.();
    if (!versionErrCode && !sha256ErrCode && !sourceUrlErrCode) {
      submitWithReinstall(true);
    }
  };

  const ver = effectiveVersion.trim();
  const submitLabel = submitting
    ? t('nodes.coreInstall.dialog.submitting')
    : (isSameVersion || forceReinstall) && ver
      ? t('nodes.coreInstall.dialog.submitReinstallVersion', { core: coreLabel, version: ver })
      : installedVersion
        ? ver
          ? t('nodes.coreInstall.dialog.submitUpgradeVersion', { core: coreLabel, version: ver })
          : t('nodes.coreInstall.dialog.submitUpgrade', { core: coreLabel })
        : ver
          ? t('nodes.coreInstall.dialog.submitInstallVersion', { core: coreLabel, version: ver })
          : t('nodes.coreInstall.dialog.submitInstall', { core: coreLabel });

  const deliverySummary =
    delivery === 'proxy_via_cp'
      ? t('nodes.coreInstall.dialog.deliveryProxyViaCp')
      : t('nodes.coreInstall.dialog.deliveryDirect');

  const advancedFields = (
    <CoreInstallAdvancedSection
      coreType={coreType}
      coreLabel={coreLabel}
      sha256={effectiveSha256}
      sha256Error={sha256Error}
      showSha256Field={isManualMode || sourceUrl.trim().length > 0}
      delivery={delivery}
      sourceUrl={sourceUrl}
      sourceUrlError={sourceUrlError}
      submitting={submitting}
      onSha256Change={(next) => {
        setUserSha256(next);
        syncDirty(userVersion, next, sourceUrl, delivery);
      }}
      onSha256Blur={() => setTouched((prev) => ({ ...prev, sha256: true }))}
      onDeliveryChange={(next) => {
        setDelivery(next);
        syncDirty(userVersion, userSha256, sourceUrl, next);
      }}
      onSourceUrlChange={(next) => {
        setSourceUrl(next);
        syncDirty(userVersion, userSha256, next, delivery);
      }}
      onSourceUrlBlur={() => setTouched((prev) => ({ ...prev, sourceUrl: true }))}
    />
  );

  return (
    <form id="xray-install-form" onSubmit={handleSubmit} noValidate className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line-hairline bg-surface px-3 py-2">
        <span className="type-meta text-fg-secondary">
          {t('nodes.coreInstall.dialog.currentVersionLabel')}
        </span>
        <div className="flex flex-wrap items-center gap-2">
          {installedVersion ? (
            <StatusBadge
              tone={isSingbox ? 'violet' : 'teal'}
              size="sm"
              label={`${coreLabel} ${installedVersion}`}
            />
          ) : (
            <StatusBadge tone="warn" size="sm" label={t('nodes.coreInstall.dialog.notInstalledValue')} />
          )}
          {managed ? (
            <StatusBadge tone="info" size="sm" label={t('nodes.coreInstall.managedByAgent')} />
          ) : null}
          {releaseCatalog?.arch ? (
            <Pill size="xs" className="border-line-hairline bg-input font-mono text-fg-muted">
              {`linux/${releaseCatalog.arch}`}
            </Pill>
          ) : null}
        </div>
      </div>

      <CoreInstallErrorBanner
        coreType={coreType}
        submitError={submitError}
        onReinstallAnyway={handleReinstallAnyway}
      />

      {hasCatalog && releaseCatalog && !forceManual ? (
        <CoreInstallReleasePicker
          isSingbox={isSingbox}
          installedVersion={installedVersion}
          submitting={submitting}
          releaseCatalog={releaseCatalog}
          effectiveVersion={effectiveVersion}
          onSelectVersion={(next) => {
            setUserVersion(next);
            setUserSha256(null);
            syncDirty(next, null, sourceUrl, delivery);
          }}
          onSwitchToManual={() => {
            setForceManual(true);
            setAdvancedOpen(true);
          }}
          onIncludePrereleaseChange={(checked) => {
            releaseCatalog.onIncludePrereleaseChange(checked);
            setUserVersion(null);
            setUserSha256(null);
          }}
        />
      ) : null}

      {isManualMode ? (
        <FormField
          id="xray-install-version"
          label={
            isSingbox
              ? t('nodes.coreInstall.dialog.singboxVersionLabel')
              : t('nodes.coreInstall.dialog.versionLabel')
          }
          required
          helperText={
            isSingbox
              ? t('nodes.coreInstall.dialog.singboxVersionHelper')
              : t('nodes.coreInstall.dialog.versionHelper')
          }
          error={versionError}
        >
          <TextInput
            id="xray-install-version"
            name="version"
            monospace
            autoComplete="off"
            placeholder={
              isSingbox
                ? t('nodes.coreInstall.dialog.singboxVersionPlaceholder')
                : t('nodes.coreInstall.dialog.versionPlaceholder')
            }
            value={effectiveVersion}
            hasError={Boolean(versionError)}
            disabled={submitting}
            onChange={(e) => {
              const next = e.target.value;
              setUserVersion(next);
              syncDirty(next, userSha256, sourceUrl, delivery);
            }}
            onBlur={() => setTouched((prev) => ({ ...prev, version: true }))}
          />
        </FormField>
      ) : null}

      {isCatalogOnline ? (
        <div className="flex flex-col overflow-hidden rounded-md border border-line-hairline bg-surface">
          <button
            type="button"
            data-testid="core-install-advanced-toggle"
            aria-expanded={advancedOpen}
            onClick={() => setAdvancedOpen((prev) => !prev)}
            className="flex cursor-pointer items-center justify-between gap-2 px-3 py-2.5 text-left transition-colors hover:bg-elevated-hover focus-visible:outline-2 focus-visible:outline-focus-ring"
          >
            <span className="type-table font-medium text-fg">
              {t('nodes.coreInstall.dialog.advancedOptions')}
            </span>
            <span className="inline-flex items-center gap-2">
              <span className="type-meta text-fg-muted">{deliverySummary}</span>
              <Chevron
                direction={advancedOpen ? 'up' : 'down'}
                size={14}
                className="shrink-0 text-fg-muted"
              />
            </span>
          </button>
          {advancedOpen ? <div className="border-t border-line-hairline p-3.5">{advancedFields}</div> : null}
        </div>
      ) : (
        advancedFields
      )}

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
          {submitLabel}
        </Button>
      </div>
    </form>
  );
}

export function XrayInstallDialog({
  open,
  onOpenChange,
  nodeName,
  coreType = 'xray',
  installedVersion,
  managed = false,
  submitting = false,
  submitError,
  releaseCatalog,
  onSubmit,
  onClearError,
}: XrayInstallDialogProps) {
  const { t } = useI18n();
  const [dirty, setDirty] = useState(false);
  const [prevOpen, setPrevOpen] = useState(open);

  if (prevOpen !== open) {
    setPrevOpen(open);
    if (!open && dirty) setDirty(false);
  }

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && submitting) return;
    if (!nextOpen) {
      setDirty(false);
      onClearError?.();
    }
    onOpenChange(nextOpen);
  };

  const title =
    coreType === 'singbox'
      ? installedVersion
        ? t('nodes.coreInstall.dialog.singboxUpgradeTitle', { name: nodeName })
        : t('nodes.coreInstall.dialog.singboxInstallTitle', { name: nodeName })
      : installedVersion
        ? t('nodes.coreInstall.dialog.upgradeTitle', { name: nodeName })
        : t('nodes.coreInstall.dialog.installTitle', { name: nodeName });

  return (
    <Dialog
      open={open}
      onOpenChange={handleOpenChange}
      title={title}
      description={
        coreType === 'singbox'
          ? t('nodes.coreInstall.dialog.singboxDescription')
          : t('nodes.coreInstall.dialog.description')
      }
      size="md"
      dirty={dirty && !submitting}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      closeLabel={t('common.dialog.closeAria')}
    >
      {open ? (
        <XrayInstallFormBody
          key={`${coreType}-${installedVersion ?? 'fresh'}`}
          coreType={coreType}
          installedVersion={installedVersion}
          managed={managed}
          submitting={submitting}
          submitError={submitError}
          releaseCatalog={releaseCatalog}
          onSubmit={onSubmit}
          onCancel={() => handleOpenChange(false)}
          onClearError={onClearError}
          onDirtyChange={setDirty}
        />
      ) : null}
    </Dialog>
  );
}
