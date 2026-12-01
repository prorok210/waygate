import { useRef, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useAuth } from '../../app/AuthContext';
import { ConfirmDialog, StatusBadge, SubHeaderStrip } from '../../components/ui';
import { useDirtyGuard } from '../../hooks/useDirtyGuard';
import { cn } from '../../lib/cn';
import { ChangePasswordCard } from './ChangePasswordCard';
import { SessionsTab } from './SessionsTab';
import { TotpSecurityCard } from './TotpSecurityCard';

type AccountTabId = 'security' | 'sessions';

const ACCOUNT_TABS: ReadonlyArray<{ id: AccountTabId; label: string }> = [
  { id: 'security', label: 'Password & 2FA' },
  { id: 'sessions', label: 'Active Sessions' },
];

function resolveAccountTab(raw: string | null): AccountTabId {
  return raw === 'sessions' ? 'sessions' : 'security';
}

export function AccountPage() {
  const { admin } = useAuth();
  const [searchParams, setSearchParams] = useSearchParams();
  const activeTab = resolveAccountTab(searchParams.get('tab'));

  const [passwordDirty, setPasswordDirty] = useState(false);
  const [pendingTab, setPendingTab] = useState<AccountTabId | null>(null);
  const tabRefs = useRef<Record<AccountTabId, HTMLButtonElement | null>>({
    security: null,
    sessions: null,
  });

  useDirtyGuard({
    isDirty: activeTab === 'security' && passwordDirty,
    message: 'You have unsaved password changes. Leave without saving?',
  });

  const commitTab = (nextTab: AccountTabId) => {
    const nextParams = new URLSearchParams(searchParams);
    nextParams.set('tab', nextTab);
    setSearchParams(nextParams, { replace: false });
  };

  const handleTabSelect = (nextTab: AccountTabId) => {
    if (nextTab === activeTab) return;
    if (activeTab === 'security' && passwordDirty) {
      setPendingTab(nextTab);
      return;
    }
    commitTab(nextTab);
  };

  const handleTabKeyDown = (event: React.KeyboardEvent, index: number) => {
    let targetIndex: number | null = null;
    if (event.key === 'ArrowRight') {
      targetIndex = (index + 1) % ACCOUNT_TABS.length;
    } else if (event.key === 'ArrowLeft') {
      targetIndex = (index - 1 + ACCOUNT_TABS.length) % ACCOUNT_TABS.length;
    } else if (event.key === 'Home') {
      targetIndex = 0;
    } else if (event.key === 'End') {
      targetIndex = ACCOUNT_TABS.length - 1;
    }

    if (targetIndex === null) return;
    event.preventDefault();
    const targetTab = ACCOUNT_TABS[targetIndex];
    if (!targetTab) return;
    tabRefs.current[targetTab.id]?.focus();
    handleTabSelect(targetTab.id);
  };

  return (
    <div className="flex flex-col gap-5 pb-8">
      <SubHeaderStrip
        breadcrumbs={[{ label: 'System' }, { label: 'Account Security' }]}
        title="Account Security"
        freshness="Manage your password, two-factor authentication, and active browser sessions."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {admin ? (
              <span
                translate="no"
                className="type-mono-sm inline-flex h-6 items-center rounded-full border border-white/10 bg-[#171721] px-2.5 text-[#F8FAFC]"
              >
                {admin.username}
              </span>
            ) : null}
            <StatusBadge
              variant={admin?.totp_enabled ? 'active' : 'muted'}
              label={admin?.totp_enabled ? '2FA Enabled' : '2FA Disabled'}
            />
          </div>
        }
      />

      <div
        role="tablist"
        aria-label="Account security sections"
        className="inline-flex max-w-full items-center gap-1 self-start overflow-x-auto rounded-full border border-white/8 bg-[#0E0E15] p-1"
      >
        {ACCOUNT_TABS.map((tab, index) => {
          const isActive = tab.id === activeTab;
          return (
            <button
              key={tab.id}
              ref={(el) => {
                tabRefs.current[tab.id] = el;
              }}
              type="button"
              role="tab"
              id={`account-tab-${tab.id}`}
              aria-selected={isActive}
              aria-controls={`account-panel-${tab.id}`}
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

      {activeTab === 'security' ? (
        <div
          role="tabpanel"
          id="account-panel-security"
          aria-labelledby="account-tab-security"
          className="grid grid-cols-1 gap-4 lg:grid-cols-12"
        >
          <div className="lg:col-span-6">
            <TotpSecurityCard />
          </div>
          <div className="lg:col-span-6">
            <ChangePasswordCard onDirtyChange={setPasswordDirty} />
          </div>
        </div>
      ) : (
        <div role="tabpanel" id="account-panel-sessions" aria-labelledby="account-tab-sessions">
          <SessionsTab />
        </div>
      )}

      <ConfirmDialog
        open={Boolean(pendingTab)}
        onOpenChange={(open) => {
          if (!open) setPendingTab(null);
        }}
        variant="destructive"
        title="Unsaved Password Changes"
        description="You have unsaved password changes. Discard them and switch tabs?"
        confirmLabel="Discard & Switch"
        cancelLabel="Keep Editing"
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
