import { useCallback, useRef, useState } from 'react';
import { useBlocker, useLocation } from '@tanstack/react-router';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { ConfirmDialog, RouterRedirect, SubHeaderStrip, Tabs } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useDirtyGuard } from '@/modules/live';
import {
  CoreSettingsTab,
  DnsSettingsTab,
  GeneralSettingsTab,
  SubPageSettingsTab,
  SystemTab,
  TelegramSettingsTab,
  resolveSettingsTab,
} from '@/modules/settings';
import type { SettingsTabId } from '@/modules/settings';

export function SettingsPage() {
  const { t } = useI18n();
  const pathname = useLocation({ select: (loc) => loc.pathname });
  const [searchParams, updateParams] = useSyncedSearchParams();
  const rawTab = searchParams.get('tab');
  const isLegacyMirrorsTab = pathname === '/settings' && rawTab === 'mirrors';
  const activeTab = resolveSettingsTab(rawTab);

  const [tabDirty, setTabDirty] = useState(false);
  const [pendingTab, setPendingTab] = useState<SettingsTabId | null>(null);
  const allowLeaveRef = useRef(false);

  const handleDirtyChange = useCallback((dirty: boolean) => {
    setTabDirty(dirty);
  }, []);

  const tabTracksDirty = activeTab !== 'system' && activeTab !== 'dns';
  const isDirty = !isLegacyMirrorsTab && tabTracksDirty && tabDirty;

  useDirtyGuard({
    isDirty,
    scope: 'settings',
    message: t('settings.dirtyTabDialog.guardMessage'),
  });

  const blocker = useBlocker({
    shouldBlockFn: ({ current, next }) =>
      isDirty && !allowLeaveRef.current && current.pathname !== next.pathname,
    withResolver: true,
    enableBeforeUnload: false,
  });

  if (isLegacyMirrorsTab) {
    return <RouterRedirect to="/subscriptions?tab=mirrors&section=defaults" replace />;
  }

  const commitTab = (nextTab: SettingsTabId) => {
    setTabDirty(false);
    updateParams({ tab: nextTab, action: null }, { replace: false });
  };

  const handleTabSelect = (nextTab: SettingsTabId) => {
    if (nextTab === activeTab) return;
    if (tabTracksDirty && tabDirty) {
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
        variant="underline"
        aria-label={t('settings.tabsAria')}
        listClassName="w-full"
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
            id: 'settings-tab-dns',
            value: 'dns',
            label: t('settings.tabs.dns'),
            content: <DnsSettingsTab />,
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
            content: <SystemTab />,
          },
        ]}
      />

      <ConfirmDialog
        open={Boolean(pendingTab) || blocker.status === 'blocked'}
        onOpenChange={(open) => {
          if (!open) {
            setPendingTab(null);
            blocker.reset?.();
          }
        }}
        variant="destructive"
        title={t('settings.dirtyTabDialog.title')}
        description={t('settings.dirtyTabDialog.description')}
        confirmLabel={t('settings.dirtyTabDialog.confirmLabel')}
        cancelLabel={t('settings.dirtyTabDialog.cancelLabel')}
        onConfirm={() => {
          if (blocker.status === 'blocked') {
            allowLeaveRef.current = true;
            setTabDirty(false);
            setPendingTab(null);
            blocker.proceed();
            return;
          }
          if (!pendingTab) return;
          const next = pendingTab;
          setPendingTab(null);
          commitTab(next);
        }}
      />
    </div>
  );
}
