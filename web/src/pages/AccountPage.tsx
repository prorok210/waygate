import { useState } from 'react';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { ConfirmDialog, StatusBadge, SubHeaderStrip, Tabs, getPillLabelClass } from '@/common/ui';
import { useI18n } from '@/i18n';
import { ChangePasswordCard, SessionsTab, TotpSecurityCard, resolveAccountTab } from '@/modules/account';
import type { AccountTabId } from '@/modules/account';
import { useAuth } from '@/modules/auth';
import { useDirtyGuard } from '@/modules/live';

export function AccountPage() {
  const { admin } = useAuth();
  const { t } = useI18n();
  const [searchParams, updateParams] = useSyncedSearchParams();
  const activeTab = resolveAccountTab(searchParams.get('tab'));

  const [passwordDirty, setPasswordDirty] = useState(false);
  const [pendingTab, setPendingTab] = useState<AccountTabId | null>(null);

  useDirtyGuard({
    isDirty: activeTab === 'security' && passwordDirty,
    message: t('account.dirtyTabDialog.guardMessage'),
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
              <span
                translate="no"
                className="waygate-pill mono inline-flex h-6 items-center rounded-full border border-line-hairline bg-elevated px-2.5 text-[0.75rem] leading-none font-medium text-fg"
              >
                <span className={getPillLabelClass(admin.username)}>{admin.username}</span>
              </span>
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
        variant="pill"
        aria-label={t('account.tabsAria')}
        listClassName="max-w-full self-start overflow-x-auto"
        items={[
          {
            id: 'account-tab-security',
            value: 'security',
            label: t('account.tabs.security'),
            content: (
              <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
                <div className="lg:col-span-6">
                  <TotpSecurityCard />
                </div>
                <div className="lg:col-span-6">
                  <ChangePasswordCard onDirtyChange={setPasswordDirty} />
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
        open={Boolean(pendingTab)}
        onOpenChange={(open) => {
          if (!open) setPendingTab(null);
        }}
        variant="destructive"
        title={t('account.dirtyTabDialog.title')}
        description={t('account.dirtyTabDialog.description')}
        confirmLabel={t('account.dirtyTabDialog.confirmLabel')}
        cancelLabel={t('account.dirtyTabDialog.cancelLabel')}
        onConfirm={() => {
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
