import { Button, InlineAlertBanner, Refresh, Select, Skeleton } from '@/common/ui';
import type { SelectOption } from '@/common/ui';
import { useI18n } from '@/i18n';
import { type CoreReleaseCatalogState, versionsMatch } from '../model/coreInstall';

function formatReleaseDate(iso: string): string {
  const datePart = iso.split('T')[0];
  return datePart || iso;
}

export interface CoreInstallReleasePickerProps {
  isSingbox: boolean;
  installedVersion?: string;
  submitting: boolean;
  releaseCatalog: CoreReleaseCatalogState;
  effectiveVersion: string;
  onSelectVersion: (next: string) => void;
  onSwitchToManual: () => void;
  onIncludePrereleaseChange: (next: boolean) => void;
}

export function CoreInstallReleasePicker({
  isSingbox,
  installedVersion,
  submitting,
  releaseCatalog,
  effectiveVersion,
  onSelectVersion,
  onSwitchToManual,
  onIncludePrereleaseChange,
}: CoreInstallReleasePickerProps) {
  const { t } = useI18n();

  if (releaseCatalog.loading) {
    return (
      <div data-testid="core-releases-loading" className="flex flex-col gap-2">
        <div className="flex items-center justify-between gap-2">
          <span className="type-meta text-fg-secondary">{t('nodes.coreInstall.dialog.loadingReleases')}</span>
          <Button variant="ghost" size="sm" type="button" onClick={onSwitchToManual}>
            {t('nodes.coreInstall.dialog.switchToManual')}
          </Button>
        </div>
        <Skeleton variant="text" className="h-9 w-full" />
        <Skeleton variant="text" className="h-12 w-full" />
      </div>
    );
  }

  if (releaseCatalog.error) {
    return (
      <InlineAlertBanner
        severity="warning"
        title={t('nodes.coreInstall.dialog.githubUnavailableTitle')}
        message={t('nodes.coreInstall.dialog.githubUnavailableMessage')}
        action={{
          label: t('nodes.coreInstall.dialog.retryReleases'),
          onClick: releaseCatalog.onRefresh,
        }}
      />
    );
  }

  const releaseOptions: SelectOption[] = releaseCatalog.items.map((item) => {
    const titleParts = [item.version];
    if (item.latest && !item.prerelease) {
      titleParts.push(t('nodes.coreInstall.dialog.latestBadge'));
    } else if (item.prerelease) {
      titleParts.push(t('nodes.coreInstall.dialog.prereleaseBadge'));
    }
    const descParts = [formatReleaseDate(item.published_at)];
    if (installedVersion && versionsMatch(item.version, installedVersion)) {
      descParts.push(t('nodes.coreInstall.dialog.installedBadge'));
    }
    return {
      value: item.version,
      label: titleParts.join(' · '),
      description: descParts.join(' · '),
    };
  });

  const versionLabel = isSingbox
    ? t('nodes.coreInstall.dialog.singboxVersionLabel')
    : t('nodes.coreInstall.dialog.versionLabel');

  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex items-center justify-between gap-2">
        <label htmlFor="core-release-select" className="type-table text-fg">
          {versionLabel}
        </label>
        <Button
          variant="ghost"
          size="sm"
          type="button"
          leftIcon={<Refresh size={13} />}
          disabled={submitting}
          onClick={releaseCatalog.onRefresh}
        >
          {t('nodes.coreInstall.dialog.refreshReleases')}
        </Button>
      </div>
      <Select
        id="core-release-select"
        name="release_version"
        aria-label={versionLabel}
        value={effectiveVersion}
        options={releaseOptions}
        disabled={submitting}
        className="font-mono"
        onValueChange={onSelectVersion}
      />
      <div className="flex flex-wrap items-center justify-between gap-2 pt-0.5">
        <label className="inline-flex cursor-pointer items-center gap-2 select-none">
          <input
            type="checkbox"
            checked={releaseCatalog.includePrerelease}
            disabled={submitting}
            onChange={(e) => onIncludePrereleaseChange(e.target.checked)}
            className="h-3.5 w-3.5 rounded-sm border border-line-control bg-input accent-accent-signal"
          />
          <span className="type-meta text-fg-secondary">{t('nodes.coreInstall.dialog.showPrerelease')}</span>
        </label>
        {releaseCatalog.repo ? (
          <span className="type-mono-sm text-fg-muted">{releaseCatalog.repo}</span>
        ) : null}
      </div>
    </div>
  );
}
