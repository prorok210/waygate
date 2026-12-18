import { useContext, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { QueryClientContext } from '@tanstack/react-query';
import type { SSEConnectionState } from '@/api/sseClient';
import type {
  AdminIdentity,
  AlertEventDTO,
  AlertMuteDTO,
  ClusterPendingChangesResponse,
  IPRotationDTO,
} from '@/api/types';
import type { ToastInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { countUnmutedFiringAlerts } from '@/modules/alerts';
import { ApplyChangesModal, PendingChangesBar, useClusterPending } from '@/modules/cluster';
import { SSEContext } from '@/modules/live';
import { useShellLiveData } from '../hooks/useShellLiveData';
import { useSidebarExpanded } from '../hooks/useSidebarExpanded';
import type { CommandPaletteAction, CommandPaletteEntity } from '../model/shellTypes';
import { CommandPalette } from './CommandPalette';
import { FloatingIconRail } from './FloatingIconRail';
import { NotificationsDrawer } from './NotificationsDrawer';
import { TopPillNavBar } from './TopPillNavBar';

export interface AppShellProps {
  admin: AdminIdentity | null;
  sseState: SSEConnectionState;
  ssePaused?: boolean;
  onTogglePauseSSE?: () => void;
  onReconnectSSE: () => void;
  firingAlerts?: AlertEventDTO[];
  activeMutes?: AlertMuteDTO[];
  rotations?: IPRotationDTO[];
  activeRotation?: IPRotationDTO | null;
  onMuteAlert1h?: (alertEvent: AlertEventDTO) => void;
  onInspectAlert?: (alertEvent: AlertEventDTO) => void;
  onSignOut: () => void;
  commandEntities?: CommandPaletteEntity[];
  commandActions?: CommandPaletteAction[];
  defaultSidebarExpanded?: boolean;
  liveSync?: boolean;
  pendingChanges?: ClusterPendingChangesResponse | null;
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
  rotations = [],
  activeRotation = null,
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
  const sseCtx = useContext(SSEContext);
  const sidebar = useSidebarExpanded(defaultSidebarExpanded);
  const [mobileDrawerOpen, setMobileDrawerOpen] = useState(false);
  const bellButtonRef = useRef<HTMLButtonElement | null>(null);
  const mobileMenuButtonRef = useRef<HTMLButtonElement | null>(null);

  const effectiveSseState = sseCtx ? sseCtx.state : sseState;
  const effectivePaused = ssePaused ?? (sseCtx ? sseCtx.paused : sseState === 'paused');
  const effectiveTogglePause = onTogglePauseSSE ?? sseCtx?.togglePaused;
  const effectiveReconnect = onReconnectSSE ?? sseCtx?.reconnectNow;

  // Bell & Rail indicator exclude muted firing alerts
  const activeAlertsCount = countUnmutedFiringAlerts(firingAlerts, activeMutes, mutedAlertIds);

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
        activeRotation={activeRotation}
        onSignOut={onSignOut}
      />

      <PendingChangesBar
        pending={pendingChanges}
        applying={applyingPending}
        onOpenModal={() => onApplyModalOpenChange(true)}
      />

      <div className="flex min-w-0 flex-1">
        <FloatingIconRail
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

        <main
          id="main-content"
          tabIndex={-1}
          className="w-full min-w-0 flex-1 px-4 pt-5 pb-24 focus-visible:outline-none sm:px-6 lg:px-8 lg:pb-10"
        >
          {children}
        </main>
      </div>

      <NotificationsDrawer
        open={notificationsOpen}
        onClose={() => onNotificationsOpenChange(false)}
        anchorRef={bellButtonRef}
        sseState={effectiveSseState}
        ssePaused={effectivePaused}
        firingAlerts={firingAlerts}
        activeMutes={activeMutes}
        rotations={rotations}
        onMuteAlert1h={onMuteAlert1h}
        onInspectAlert={onInspectAlert}
        mutingAlertIds={mutingAlertIds}
        mutedAlertIds={mutedAlertIds}
        muteError={muteError}
        onDismissMuteError={onDismissMuteError}
      />

      <CommandPalette
        open={commandOpen}
        onOpenChange={onCommandOpenChange}
        entities={commandEntities}
        quickActions={commandActions}
        loading={commandLoading}
      />

      <ApplyChangesModal
        open={applyModalOpen}
        onOpenChange={onApplyModalOpenChange}
        pending={pendingChanges}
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
    notificationsOpen,
    commandOpen,
    hasFiringAlertsOverride: props.firingAlerts !== undefined,
    hasActiveMutesOverride: props.activeMutes !== undefined,
    hasRotationsOverride: props.rotations !== undefined,
    hasActiveRotationOverride: props.activeRotation !== undefined,
    hasCommandEntitiesOverride: props.commandEntities !== undefined,
    firingAlertsOverride: props.firingAlerts,
    activeMutesOverride: props.activeMutes,
    onToast: props.onToast,
  });

  const resolvedFiringAlerts = props.firingAlerts ?? live.firingAlerts;
  const resolvedActiveMutes = props.activeMutes ?? live.activeMutes;
  const resolvedRotations = props.rotations ?? live.rotations;
  const resolvedActiveRotation =
    props.activeRotation !== undefined ? props.activeRotation : live.activeRotation;
  const resolvedCommandEntities = props.commandEntities ?? live.commandEntities;
  const resolvedOnMute1h = props.onMuteAlert1h ?? live.muteAlert1h;

  return (
    <AppShellLayout
      {...props}
      firingAlerts={resolvedFiringAlerts}
      activeMutes={resolvedActiveMutes}
      rotations={resolvedRotations}
      activeRotation={resolvedActiveRotation}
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
