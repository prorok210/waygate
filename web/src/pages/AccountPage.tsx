import { useRef, useState } from 'react';
import { useBlocker } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { ConfirmDialog, Pill, StatusBadge, SubHeaderStrip, Tabs } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { I18nKey } from '@/i18n';
import {
  ChangePasswordCard,
  PasskeysCard,
  SessionsTab,
  TotpSecurityCard,
  resolveAccountTab,
} from '@/modules/account';
import type { AccountTabId } from '@/modules/account';
import { useAuth } from '@/modules/auth';
import { useDirtyGuard } from '@/modules/live';

function roleI18nKey(role: Schemas['AdminRole']): I18nKey {
  switch (role) {
    case 'owner':
      return 'common.roles.owner';
    case 'operator':
      return 'common.roles.operator';
    case 'viewer':
      return 'common.roles.viewer';
  }
}

export function AccountPage() {
  const { admin } = useAuth();
  const { t } = useI18n();
  const [searchParams, updateParams] = useSyncedSearchParams();
  const activeTab = resolveAccountTab(searchParams.get('tab'));

  const [passwordDirty, setPasswordDirty] = useState(false);
  const [pendingTab, setPendingTab] = useState<AccountTabId | null>(null);
  const allowLeaveRef = useRef(false);
  const isDirty = activeTab === 'security' && passwordDirty;

  useDirtyGuard({
    isDirty,
    scope: 'account',
    message: t('account.dirtyTabDialog.guardMessage'),
  });

  const blocker = useBlocker({
    shouldBlockFn: ({ current, next }) =>
      isDirty && !allowLeaveRef.current && current.pathname !== next.pathname,
    withResolver: true,
    enableBeforeUnload: false,
  });

  const commitTab = (nextTab: AccountTabId) => {
    updateParams({ tab: nextTab }, { replace: false });
  };

  const handleTabSelect = (nextTab: AccountTabId) => {
    if (nextTab === activeTab) return;
    if (activeTab === 'security' && passwordDirty) {
      setPendingTab(nextTab);
      return;
    }
    commitTab(nextTab);
  };

  return (
    <div className="flex flex-col gap-5 pb-8">
      <SubHeaderStrip
        title={t('account.title')}
        freshness={t('account.subtitle')}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {admin ? (
              <Pill size="md" translate="no" className="mono bg-capsule text-fg-secondary">
                {admin.username}
              </Pill>
            ) : null}
            {admin ? (
              <Pill size="md" className="bg-accent-tint text-accent-signal" data-testid="account-role-badge">
                {t(roleI18nKey(admin.role))}
              </Pill>
            ) : null}
            <StatusBadge
              variant={admin?.totp_enabled ? 'active' : 'muted'}
              label={admin?.totp_enabled ? t('account.twoFaEnabled') : t('account.twoFaDisabled')}
            />
          </div>
        }
      />

      <Tabs
        value={activeTab}
        onValueChange={handleTabSelect}
        variant="underline"
        aria-label={t('account.tabsAria')}
        listClassName="w-full"
        items={[
          {
            id: 'account-tab-security',
            value: 'security',
            label: t('account.tabs.security'),
            content: (
              <div className="grid grid-cols-1 items-stretch gap-4 lg:grid-cols-12">
                <div className="flex flex-col lg:col-span-6">
                  <TotpSecurityCard />
                </div>
                <div className="flex flex-col lg:col-span-6">
                  <ChangePasswordCard onDirtyChange={setPasswordDirty} />
                </div>
                <div className="flex flex-col lg:col-span-12">
                  <PasskeysCard />
                </div>
              </div>
            ),
          },
          {
            id: 'account-tab-sessions',
            value: 'sessions',
            label: t('account.tabs.sessions'),
            content: <SessionsTab />,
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
        title={t('account.dirtyTabDialog.title')}
        description={t('account.dirtyTabDialog.description')}
        confirmLabel={t('account.dirtyTabDialog.confirmLabel')}
        cancelLabel={t('account.dirtyTabDialog.cancelLabel')}
        onConfirm={() => {
          if (blocker.status === 'blocked') {
            allowLeaveRef.current = true;
            setPasswordDirty(false);
            setPendingTab(null);
            blocker.proceed();
            return;
          }
          if (!pendingTab) return;
          const target = pendingTab;
          setPasswordDirty(false);
          setPendingTab(null);
          commitTab(target);
        }}
      />
    </div>
  );
}
