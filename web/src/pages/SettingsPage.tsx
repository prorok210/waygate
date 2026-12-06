import { useCallback, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { ConfirmDialog, SubHeaderStrip, Tabs } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useDirtyGuard } from '@/modules/live';
import { MirrorsSettingsTab } from '@/modules/mirrors';
import { nodesQueries } from '@/modules/nodes';
import {
  CoreSettingsTab,
  ExternalMirrorUrlsCard,
  GeneralSettingsTab,
  SubPageSettingsTab,
  SystemBackupTab,
  TelegramSettingsTab,
  resolveSettingsTab,
} from '@/modules/settings';
import type { SettingsTabId } from '@/modules/settings';

export function SettingsPage() {
  const { t } = useI18n();
  const [searchParams, updateParams] = useSyncedSearchParams();
  const activeTab = resolveSettingsTab(searchParams.get('tab'));

  const nodesQuery = useQuery({
    ...nodesQueries.list(undefined),
    enabled: activeTab === 'mirrors',
  });

  const [tabDirty, setTabDirty] = useState(false);
  const [pendingTab, setPendingTab] = useState<SettingsTabId | null>(null);

  const handleDirtyChange = useCallback((dirty: boolean) => {
    setTabDirty(dirty);
  }, []);

  useDirtyGuard({
    isDirty: activeTab !== 'system' && tabDirty,
    message: t('settings.dirtyTabDialog.guardMessage'),
  });

  const commitTab = (nextTab: SettingsTabId) => {
    setTabDirty(false);
    updateParams({ tab: nextTab }, { replace: false });
  };

  const handleTabSelect = (nextTab: SettingsTabId) => {
    if (nextTab === activeTab) return;
    if (activeTab !== 'system' && tabDirty) {
      setPendingTab(nextTab);
      return;
    }
    commitTab(nextTab);
  };

  return (
    <div className="flex flex-col gap-5 pb-8">
      <SubHeaderStrip title={t('settings.title')} freshness={t('settings.subtitle')} />

      <Tabs
        value={activeTab}
        onValueChange={handleTabSelect}
        variant="pill"
        aria-label={t('settings.tabsAria')}
        listClassName="w-full md:w-fit"
        items={[
          {
            id: 'settings-tab-general',
            value: 'general',
            label: t('settings.tabs.general'),
            content: <GeneralSettingsTab onDirtyChange={handleDirtyChange} />,
          },
          {
            id: 'settings-tab-core',
            value: 'core',
            label: t('settings.tabs.core'),
            content: <CoreSettingsTab onDirtyChange={handleDirtyChange} />,
          },
          {
            id: 'settings-tab-sub-page',
            value: 'sub-page',
            label: t('settings.tabs.subPage'),
            content: <SubPageSettingsTab onDirtyChange={handleDirtyChange} />,
          },
          {
            id: 'settings-tab-mirrors',
            value: 'mirrors',
            label: t('settings.tabs.mirrors'),
            content: (
              <MirrorsSettingsTab
                nodes={nodesQuery.data?.items ?? []}
                externalSection={<ExternalMirrorUrlsCard onDirtyChange={handleDirtyChange} />}
              />
            ),
          },
          {
            id: 'settings-tab-telegram',
            value: 'telegram',
            label: t('settings.tabs.telegram'),
            content: <TelegramSettingsTab onDirtyChange={handleDirtyChange} />,
          },
          {
            id: 'settings-tab-system',
            value: 'system',
            label: t('settings.tabs.system'),
            content: <SystemBackupTab />,
          },
        ]}
      />

      <ConfirmDialog
        open={Boolean(pendingTab)}
        onOpenChange={(open) => {
          if (!open) setPendingTab(null);
        }}
        variant="destructive"
        title={t('settings.dirtyTabDialog.title')}
        description={t('settings.dirtyTabDialog.description')}
        confirmLabel={t('settings.dirtyTabDialog.confirmLabel')}
        cancelLabel={t('settings.dirtyTabDialog.cancelLabel')}
        onConfirm={() => {
          if (!pendingTab) return;
          const next = pendingTab;
          setPendingTab(null);
          commitTab(next);
        }}
      />
    </div>
  );
}
