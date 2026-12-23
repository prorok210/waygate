import { useCallback, useContext, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { QueryClientContext } from '@tanstack/react-query';
import type { SSEConnectionState } from '@/api/sseClient';
import type { Schemas } from '@/api/types';
import { InlineAlertBanner } from '@/common/ui';
import type { ToastInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { countUnmutedFiringAlerts } from '@/modules/alerts';
import {
  ApplyChangesModal,
  PendingChangesBar,
  useApplyChangesModalTrigger,
  useClusterPending,
} from '@/modules/cluster';
import { SSEConnectionStateContext, SSEControlsContext } from '@/modules/live';
import { useShellLiveData } from '../hooks/useShellLiveData';
import { useSidebarExpanded } from '../hooks/useSidebarExpanded';
import type { CommandPaletteAction, CommandPaletteEntity } from '../model/shellTypes';
import { CommandPalette } from './CommandPalette';
import { FloatingIconRail } from './FloatingIconRail';
import { NotificationsDrawer } from './NotificationsDrawer';
import { TopPillNavBar } from './TopPillNavBar';

export interface AppShellProps {
  admin: Schemas['AdminIdentity'] | null;
  sseState: SSEConnectionState;
  ssePaused?: boolean;
  onTogglePauseSSE?: () => void;
  onReconnectSSE: () => void;
  firingAlerts?: Schemas['AlertEventDTO'][];
  activeMutes?: Schemas['AlertMuteDTO'][];
  onMuteAlert1h?: (alertEvent: Schemas['AlertEventDTO']) => void;
  onInspectAlert?: (alertEvent: Schemas['AlertEventDTO']) => void;
  onSignOut: () => void;
  commandEntities?: CommandPaletteEntity[];
  commandActions?: CommandPaletteAction[];
  defaultSidebarExpanded?: boolean;
  liveSync?: boolean;
  pendingChanges?: Schemas['ClusterPendingChangesResponse'] | null;
  onToast?: (input: ToastInput) => void;
  children: ReactNode;
}

interface AppShellInternalProps extends AppShellProps {
  notificationsOpen: boolean;
  onNotificationsOpenChange: React.Dispatch<React.SetStateAction<boolean>>;
  commandOpen: boolean;
  onCommandOpenChange: React.Dispatch<React.SetStateAction<boolean>>;
  applyModalOpen: boolean;
  onApplyModalOpenChange: (open: boolean) => void;
  loadingPending?: boolean;
  applyingPending?: boolean;
  applyPendingError?: string | null;
  onConfirmApplyPending?: () => void;
  commandLoading?: boolean;
  mutingAlertIds?: ReadonlySet<number>;
  mutedAlertIds?: ReadonlySet<number>;
  muteError?: string | null;
  onDismissMuteError?: () => void;
}

function AppShellLayout({
  admin,
  sseState,
  ssePaused,
  onTogglePauseSSE,
  onReconnectSSE,
  firingAlerts = [],
  activeMutes = [],
  onMuteAlert1h,
  onInspectAlert,
  onSignOut,
  commandEntities = [],
  commandActions,
  defaultSidebarExpanded = true,
  pendingChanges,
  notificationsOpen,
  onNotificationsOpenChange,
  commandOpen,
  onCommandOpenChange,
  applyModalOpen,
  onApplyModalOpenChange,
  loadingPending = false,
  applyingPending = false,
  applyPendingError = null,
  onConfirmApplyPending,
  commandLoading,
  mutingAlertIds,
  mutedAlertIds,
  muteError,
  onDismissMuteError,
  children,
}: AppShellInternalProps) {
  const { t } = useI18n();
  const sseStateCtx = useContext(SSEConnectionStateContext);
  const sseControlsCtx = useContext(SSEControlsContext);
  const sidebar = useSidebarExpanded(defaultSidebarExpanded);
  const [mobileDrawerOpen, setMobileDrawerOpen] = useState(false);
  const bellButtonRef = useRef<HTMLButtonElement | null>(null);
  const mobileMenuButtonRef = useRef<HTMLButtonElement | null>(null);

  const effectiveSseState = sseStateCtx ? sseStateCtx.state : sseState;
  const effectivePaused = ssePaused ?? (sseStateCtx ? sseStateCtx.paused : sseState === 'paused');
  const effectiveTogglePause = onTogglePauseSSE ?? sseControlsCtx?.togglePaused;
  const effectiveReconnect = onReconnectSSE ?? sseControlsCtx?.reconnectNow;

  // Bell & Rail indicator exclude muted firing alerts
  const activeAlertsCount = countUnmutedFiringAlerts(firingAlerts, activeMutes, mutedAlertIds);
  const isViewer = admin?.role === 'viewer';

  return (
    <div id="app-shell" className="flex min-h-screen flex-col bg-canvas text-fg">
      <a href="#main-content" className="skip-link">
        {t('nav.skipToContent')}
      </a>

      <TopPillNavBar
        admin={admin}
        sseState={effectiveSseState}
        ssePaused={effectivePaused}
        onTogglePauseSSE={effectiveTogglePause}
        onReconnectSSE={effectiveReconnect}
        activeAlertsCount={activeAlertsCount}
        notificationsOpen={notificationsOpen}
        onToggleNotifications={() => onNotificationsOpenChange((prev) => !prev)}
        bellButtonRef={bellButtonRef}
        onOpenCommandPalette={() => onCommandOpenChange(true)}
        onOpenMobileDrawer={() => setMobileDrawerOpen(true)}
        mobileDrawerOpen={mobileDrawerOpen}
        mobileMenuButtonRef={mobileMenuButtonRef}
        onSignOut={onSignOut}
      />

      <div className="flex min-w-0 flex-1">
        <FloatingIconRail
          adminRole={admin?.role}
          expanded={sidebar.expanded}
          onExpandedChange={sidebar.setExpanded}
          mobileDrawerOpen={mobileDrawerOpen}
          onMobileDrawerOpenChange={setMobileDrawerOpen}
          mobileMenuButtonRef={mobileMenuButtonRef}
          activeAlertsCount={activeAlertsCount}
          sseState={effectiveSseState}
          ssePaused={effectivePaused}
          onTogglePauseSSE={effectiveTogglePause}
          onReconnectSSE={effectiveReconnect}
        />

        <div className="flex min-w-0 flex-1 flex-col">
          {!isViewer ? (
            <PendingChangesBar
              pending={pendingChanges}
              applying={applyingPending}
              onOpenModal={() => onApplyModalOpenChange(true)}
            />
          ) : null}

          <main
            id="main-content"
            tabIndex={-1}
            className="w-full min-w-0 flex-1 px-4 pt-5 pb-24 focus-visible:outline-none sm:px-6 lg:px-8 lg:pb-10"
          >
            {isViewer ? (
              <div data-testid="viewer-readonly-banner" className="mb-4">
                <InlineAlertBanner
                  severity="info"
                  title={t('nav.viewerBannerTitle')}
                  message={t('nav.viewerBannerDescription')}
                />
              </div>
            ) : null}
            {children}
          </main>
        </div>
      </div>

      <NotificationsDrawer
        open={notificationsOpen}
        onClose={() => onNotificationsOpenChange(false)}
        anchorRef={bellButtonRef}
        sseState={effectiveSseState}
        ssePaused={effectivePaused}
        firingAlerts={firingAlerts}
        activeMutes={activeMutes}
        onMuteAlert1h={isViewer ? undefined : onMuteAlert1h}
        onInspectAlert={onInspectAlert}
        mutingAlertIds={mutingAlertIds}
        mutedAlertIds={mutedAlertIds}
        muteError={muteError}
        onDismissMuteError={onDismissMuteError}
      />

      <CommandPalette
        open={commandOpen}
        onOpenChange={onCommandOpenChange}
        adminRole={admin?.role}
        entities={commandEntities}
        quickActions={commandActions}
        loading={commandLoading}
      />

      <ApplyChangesModal
        open={applyModalOpen}
        onOpenChange={onApplyModalOpenChange}
        pending={pendingChanges}
        loading={loadingPending}
        applying={applyingPending}
        applyError={applyPendingError}
        onConfirmApply={() => onConfirmApplyPending?.()}
      />
    </div>
  );
}

function AppShellView(props: AppShellProps) {
  const [notificationsOpen, setNotificationsOpen] = useState(false);
  const [commandOpen, setCommandOpen] = useState(false);
  const [applyModalOpen, setApplyModalOpen] = useState(false);

  return (
    <AppShellLayout
      {...props}
      notificationsOpen={notificationsOpen}
      onNotificationsOpenChange={setNotificationsOpen}
      commandOpen={commandOpen}
      onCommandOpenChange={setCommandOpen}
      applyModalOpen={applyModalOpen}
      onApplyModalOpenChange={setApplyModalOpen}
    />
  );
}

function LiveAppShell(props: AppShellProps) {
  const [notificationsOpen, setNotificationsOpen] = useState(false);
  const [commandOpen, setCommandOpen] = useState(false);
  const [applyModalOpen, setApplyModalOpen] = useState(false);

  const handleOpenApplyModalFromBus = useCallback(() => {
    setApplyModalOpen(true);
  }, []);
  useApplyChangesModalTrigger(handleOpenApplyModalFromBus);

  const pendingState = useClusterPending({
    enabled: props.pendingChanges === undefined,
    pendingOverride: props.pendingChanges ?? undefined,
    onToast: props.onToast,
    onApplySuccess: () => setApplyModalOpen(false),
  });

  const handleApplyModalOpenChange = (nextOpen: boolean) => {
    if (!nextOpen) {
      pendingState.clearError();
    }
    setApplyModalOpen(nextOpen);
  };

  const live = useShellLiveData({
    commandOpen,
    hasFiringAlertsOverride: props.firingAlerts !== undefined,
    hasActiveMutesOverride: props.activeMutes !== undefined,
    hasCommandEntitiesOverride: props.commandEntities !== undefined,
    firingAlertsOverride: props.firingAlerts,
    activeMutesOverride: props.activeMutes,
    onToast: props.onToast,
  });

  const resolvedFiringAlerts = props.firingAlerts ?? live.firingAlerts;
  const resolvedActiveMutes = props.activeMutes ?? live.activeMutes;
  const resolvedCommandEntities = props.commandEntities ?? live.commandEntities;
  const resolvedOnMute1h = props.onMuteAlert1h ?? live.muteAlert1h;

  return (
    <AppShellLayout
      {...props}
      firingAlerts={resolvedFiringAlerts}
      activeMutes={resolvedActiveMutes}
      onMuteAlert1h={resolvedOnMute1h}
      commandEntities={resolvedCommandEntities}
      commandLoading={props.commandEntities === undefined ? live.commandPaletteLoading : false}
      mutingAlertIds={props.onMuteAlert1h ? undefined : live.mutingAlertIds}
      mutedAlertIds={props.onMuteAlert1h ? undefined : live.mutedAlertIds}
      muteError={props.onMuteAlert1h ? undefined : live.muteError}
      onDismissMuteError={props.onMuteAlert1h ? undefined : live.dismissMuteError}
      notificationsOpen={notificationsOpen}
      onNotificationsOpenChange={setNotificationsOpen}
      commandOpen={commandOpen}
      onCommandOpenChange={setCommandOpen}
      pendingChanges={props.pendingChanges !== undefined ? props.pendingChanges : pendingState.pending}
      applyModalOpen={applyModalOpen}
      onApplyModalOpenChange={handleApplyModalOpenChange}
      loadingPending={props.pendingChanges === undefined && pendingState.isFetching}
      applyingPending={pendingState.isApplying}
      applyPendingError={pendingState.applyError}
      onConfirmApplyPending={pendingState.applyChanges}
    />
  );
}

export function AppShell(props: AppShellProps) {
  const queryClient = useContext(QueryClientContext);
  if (queryClient && props.liveSync !== false) {
    return <LiveAppShell {...props} />;
  }
  return <AppShellView {...props} />;
}
