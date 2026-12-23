import { useCallback, useRef, useState } from 'react';
import { useBlocker, useLocation } from '@tanstack/react-router';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { ConfirmDialog, RouterRedirect, SegmentedControl, SubHeaderStrip, Tabs } from '@/common/ui';
import { useI18n } from '@/i18n';
import { AdminsSettingsTab } from '@/modules/admins';
import { ApiTokensSettingsTab } from '@/modules/apiTokens';
import { useOptionalAuth } from '@/modules/auth';
import { useDirtyGuard } from '@/modules/live';
import { RoutingProfilesTab } from '@/modules/routing-profiles';
import { WebhooksSettingsTab } from '@/modules/webhooks';
import {
  CoreSettingsTab,
  DnsSettingsTab,
  GeneralSettingsTab,
  SubPageSettingsTab,
  SystemTab,
  TelegramSettingsTab,
  resolveAccessSection,
  resolveClientsSection,
  resolveInfrastructureSection,
  resolveIntegrationsSection,
  resolveLegacySettingsRedirect,
  resolveSettingsTab,
} from '@/modules/settings';
import type {
  AccessSettingsSectionId,
  ClientsSettingsSectionId,
  InfrastructureSettingsSectionId,
  IntegrationsSettingsSectionId,
  SettingsTabId,
} from '@/modules/settings';

interface PendingNav {
  tab: SettingsTabId;
  section: string | null;
}

export function SettingsPage() {
  const { t } = useI18n();
  const { isOwner } = useOptionalAuth();
  const pathname = useLocation({ select: (loc) => loc.pathname });
  const [searchParams, updateParams] = useSyncedSearchParams();
  const rawTab = searchParams.get('tab');
  const rawSection = searchParams.get('section');
  const legacyRedirect =
    pathname === '/settings' ? resolveLegacySettingsRedirect(rawTab, searchParams) : null;
  const activeTab = resolveSettingsTab(rawTab);
  const clientsSection = resolveClientsSection(rawSection);
  const infraSection = resolveInfrastructureSection(rawSection);
  const integrationsSection = resolveIntegrationsSection(rawSection);
  const accessSection = resolveAccessSection(rawSection, isOwner);

  const [tabDirty, setTabDirty] = useState(false);
  const [pendingNav, setPendingNav] = useState<PendingNav | null>(null);
  const allowLeaveRef = useRef(false);

  const handleDirtyChange = useCallback((dirty: boolean) => {
    setTabDirty(dirty);
  }, []);

  const tabTracksDirty =
    activeTab === 'general' ||
    activeTab === 'clients' ||
    (activeTab === 'integrations' && integrationsSection === 'telegram');
  const isDirty = !legacyRedirect && tabTracksDirty && tabDirty;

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

  if (legacyRedirect) {
    return <RouterRedirect to={legacyRedirect} replace />;
  }

  const commitNav = (target: PendingNav) => {
    setTabDirty(false);
    updateParams({ tab: target.tab, section: target.section, action: null }, { replace: false });
  };

  const resolveCurrentSection = (tab: SettingsTabId): string | null => {
    if (tab === 'clients') return clientsSection;
    if (tab === 'infrastructure') return infraSection;
    if (tab === 'integrations') return integrationsSection;
    if (tab === 'access') return accessSection;
    return null;
  };

  const resolveTargetSection = (target: PendingNav): string | null => {
    if (target.tab === 'clients') return resolveClientsSection(target.section);
    if (target.tab === 'infrastructure') return resolveInfrastructureSection(target.section);
    if (target.tab === 'integrations') return resolveIntegrationsSection(target.section);
    if (target.tab === 'access') return resolveAccessSection(target.section, isOwner);
    return null;
  };

  const requestNav = (target: PendingNav) => {
    const sameTab = target.tab === activeTab;
    const sameSection = resolveTargetSection(target) === resolveCurrentSection(activeTab);
    if (sameTab && sameSection) return;
    if (tabTracksDirty && tabDirty) {
      setPendingNav(target);
      return;
    }
    commitNav(target);
  };

  const handleTabSelect = (nextTab: SettingsTabId) => {
    if (nextTab === activeTab) return;
    requestNav({ tab: nextTab, section: null });
  };

  const accessOptions = [
    ...(isOwner || accessSection === 'admins'
      ? [{ value: 'admins' as const, label: t('settings.tabs.admins') }]
      : []),
    ...(isOwner || accessSection === 'api-tokens'
      ? [{ value: 'api-tokens' as const, label: t('settings.tabs.apiTokens') }]
      : []),
    { value: 'system' as const, label: t('settings.tabs.system') },
  ];

  const items = [
    {
      id: 'settings-tab-general',
      value: 'general' as const,
      label: t('settings.tabs.general'),
      content: <GeneralSettingsTab onDirtyChange={handleDirtyChange} />,
    },
    {
      id: 'settings-tab-clients',
      value: 'clients' as const,
      label: t('settings.tabs.clients'),
      content: (
        <div className="flex flex-col gap-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <SegmentedControl<ClientsSettingsSectionId>
              aria-label={t('settings.sections.clientsAria')}
              value={clientsSection}
              onValueChange={(next) => requestNav({ tab: 'clients', section: next })}
              options={[
                { value: 'sub-page', label: t('settings.tabs.subPage') },
                { value: 'templates', label: t('settings.tabs.templates') },
              ]}
            />
          </div>
          {clientsSection === 'templates' ? (
            <CoreSettingsTab onDirtyChange={handleDirtyChange} />
          ) : (
            <SubPageSettingsTab onDirtyChange={handleDirtyChange} />
          )}
        </div>
      ),
    },
    {
      id: 'settings-tab-infrastructure',
      value: 'infrastructure' as const,
      label: t('settings.tabs.infrastructure'),
      content: (
        <div className="flex flex-col gap-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <SegmentedControl<InfrastructureSettingsSectionId>
              aria-label={t('settings.sections.infrastructureAria')}
              value={infraSection}
              onValueChange={(next) => requestNav({ tab: 'infrastructure', section: next })}
              options={[
                { value: 'dns', label: t('settings.tabs.dns') },
                { value: 'routing', label: t('settings.tabs.routing') },
              ]}
            />
          </div>
          {infraSection === 'routing' ? <RoutingProfilesTab /> : <DnsSettingsTab />}
        </div>
      ),
    },
    {
      id: 'settings-tab-integrations',
      value: 'integrations' as const,
      label: t('settings.tabs.integrations'),
      content: (
        <div className="flex flex-col gap-4">
          {isOwner || integrationsSection === 'webhooks' ? (
            <div className="flex flex-wrap items-center justify-between gap-3">
              <SegmentedControl<IntegrationsSettingsSectionId>
                aria-label={t('settings.sections.integrationsAria')}
                value={integrationsSection}
                onValueChange={(next) => requestNav({ tab: 'integrations', section: next })}
                options={[
                  { value: 'telegram', label: t('settings.tabs.telegram') },
                  { value: 'webhooks', label: t('settings.tabs.webhooks') },
                ]}
              />
            </div>
          ) : null}
          {integrationsSection === 'webhooks' ? (
            <WebhooksSettingsTab />
          ) : (
            <TelegramSettingsTab onDirtyChange={handleDirtyChange} />
          )}
        </div>
      ),
    },
    {
      id: 'settings-tab-access',
      value: 'access' as const,
      label: t('settings.tabs.access'),
      content: (
        <div className="flex flex-col gap-4">
          {accessOptions.length > 1 ? (
            <div className="flex flex-wrap items-center justify-between gap-3">
              <SegmentedControl<AccessSettingsSectionId>
                aria-label={t('settings.sections.accessAria')}
                value={accessSection}
                onValueChange={(next) => requestNav({ tab: 'access', section: next })}
                options={accessOptions}
              />
            </div>
          ) : null}
          {accessSection === 'admins' ? (
            <AdminsSettingsTab embedded />
          ) : accessSection === 'api-tokens' ? (
            <ApiTokensSettingsTab />
          ) : (
            <SystemTab />
          )}
        </div>
      ),
    },
  ];

  return (
    <div className="flex flex-col gap-5 pb-8">
      <SubHeaderStrip title={t('settings.title')} freshness={t('settings.subtitle')} />

      <Tabs
        value={activeTab}
        onValueChange={handleTabSelect}
        variant="underline"
        aria-label={t('settings.tabsAria')}
        listClassName="w-full md:flex-nowrap"
        items={items}
      />

      <ConfirmDialog
        open={Boolean(pendingNav) || blocker.status === 'blocked'}
        onOpenChange={(open) => {
          if (!open) {
            setPendingNav(null);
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
            setPendingNav(null);
            blocker.proceed();
            return;
          }
          if (!pendingNav) return;
          const next = pendingNav;
          setPendingNav(null);
          commitNav(next);
        }}
      />
    </div>
  );
}
