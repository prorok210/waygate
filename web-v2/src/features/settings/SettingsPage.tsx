import { useCallback, useRef, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { ConfirmDialog, SubHeaderStrip } from '../../components/ui';
import { useDirtyGuard } from '../../hooks/useDirtyGuard';
import { cn } from '../../lib/cn';
import { CoreSettingsTab } from './CoreSettingsTab';
import { GeneralSettingsTab } from './GeneralSettingsTab';
import { SubPageSettingsTab } from './SubPageSettingsTab';
import { SystemBackupTab } from './SystemBackupTab';
import { TelegramSettingsTab } from './TelegramSettingsTab';

type SettingsTabId = 'general' | 'core' | 'sub-page' | 'telegram' | 'system';

const SETTINGS_TABS: ReadonlyArray<{ id: SettingsTabId; label: string }> = [
  { id: 'general', label: 'General & Routing' },
  { id: 'core', label: 'Core & Templates' },
  { id: 'sub-page', label: 'Subscription Page' },
  { id: 'telegram', label: 'Telegram Bot' },
  { id: 'system', label: 'System & Backup' },
];

function resolveSettingsTab(raw: string | null): SettingsTabId {
  switch (raw) {
    case 'core':
    case 'sub-page':
    case 'telegram':
    case 'system':
      return raw;
    default:
      return 'general';
  }
}

export function SettingsPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const activeTab = resolveSettingsTab(searchParams.get('tab'));

  const [tabDirty, setTabDirty] = useState(false);
  const [pendingTab, setPendingTab] = useState<SettingsTabId | null>(null);

  const tabRefs = useRef<Record<SettingsTabId, HTMLButtonElement | null>>({
    general: null,
    core: null,
    'sub-page': null,
    telegram: null,
    system: null,
  });

  const handleDirtyChange = useCallback((dirty: boolean) => {
    setTabDirty(dirty);
  }, []);

  useDirtyGuard({
    isDirty: activeTab !== 'system' && tabDirty,
    message: 'You have unsaved settings changes. Leave without saving?',
  });

  const commitTab = (nextTab: SettingsTabId) => {
    setTabDirty(false);
    const nextParams = new URLSearchParams(searchParams);
    nextParams.set('tab', nextTab);
    setSearchParams(nextParams, { replace: false });
  };

  const handleTabSelect = (nextTab: SettingsTabId) => {
    if (nextTab === activeTab) return;
    if (activeTab !== 'system' && tabDirty) {
      setPendingTab(nextTab);
      return;
    }
    commitTab(nextTab);
  };

  const handleTabKeyDown = (event: React.KeyboardEvent, index: number) => {
    let targetIndex: number | null = null;
    if (event.key === 'ArrowRight') {
      targetIndex = (index + 1) % SETTINGS_TABS.length;
    } else if (event.key === 'ArrowLeft') {
      targetIndex = (index - 1 + SETTINGS_TABS.length) % SETTINGS_TABS.length;
    } else if (event.key === 'Home') {
      targetIndex = 0;
    } else if (event.key === 'End') {
      targetIndex = SETTINGS_TABS.length - 1;
    }

    if (targetIndex === null) return;
    event.preventDefault();
    const targetTab = SETTINGS_TABS[targetIndex];
    if (!targetTab) return;
    tabRefs.current[targetTab.id]?.focus();
    handleTabSelect(targetTab.id);
  };

  return (
    <div className="flex flex-col gap-5 pb-8">
      <SubHeaderStrip
        breadcrumbs={[{ label: 'System' }, { label: 'Settings' }]}
        title="System Settings"
        freshness="Control plane configuration, client templates, landing page, Telegram notifications, and snapshots."
      />

      <div
        role="tablist"
        aria-label="System settings sections"
        className="inline-flex w-full flex-wrap items-center gap-1 rounded-[16px] border border-white/8 bg-[#0E0E15] p-1 md:w-fit md:rounded-full"
      >
        {SETTINGS_TABS.map((tab, index) => {
          const isActive = tab.id === activeTab;
          return (
            <button
              key={tab.id}
              ref={(el) => {
                tabRefs.current[tab.id] = el;
              }}
              type="button"
              role="tab"
              id={`settings-tab-${tab.id}`}
              aria-selected={isActive}
              aria-controls={`settings-panel-${tab.id}`}
              tabIndex={isActive ? 0 : -1}
              onClick={() => handleTabSelect(tab.id)}
              onKeyDown={(event) => handleTabKeyDown(event, index)}
              className={cn(
                'waygate-touch-target inline-flex min-h-9 shrink-0 items-center rounded-full border px-4 text-[0.8125rem] font-medium whitespace-nowrap',
                'transition-[background-color,color,border-color] duration-150 ease-out',
                isActive
                  ? 'waygate-pill-active border-[#9D86FF]/35 text-[#F8FAFC]'
                  : 'border-transparent text-[#A0A4B8] hover:text-[#F8FAFC]',
              )}
            >
              {tab.label}
            </button>
          );
        })}
      </div>

      <div role="tabpanel" id={`settings-panel-${activeTab}`} aria-labelledby={`settings-tab-${activeTab}`}>
        {activeTab === 'general' ? (
          <GeneralSettingsTab onDirtyChange={handleDirtyChange} />
        ) : activeTab === 'core' ? (
          <CoreSettingsTab onDirtyChange={handleDirtyChange} />
        ) : activeTab === 'sub-page' ? (
          <SubPageSettingsTab onDirtyChange={handleDirtyChange} />
        ) : activeTab === 'telegram' ? (
          <TelegramSettingsTab onDirtyChange={handleDirtyChange} />
        ) : (
          <SystemBackupTab />
        )}
      </div>

      <ConfirmDialog
        open={Boolean(pendingTab)}
        onOpenChange={(open) => {
          if (!open) setPendingTab(null);
        }}
        variant="destructive"
        title="Unsaved Settings"
        description="You have unsaved changes on this tab. Discard them and switch tabs?"
        confirmLabel="Discard & Switch"
        cancelLabel="Keep Editing"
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
