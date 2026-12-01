import { useContext, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { QueryClientContext } from '@tanstack/react-query';
import type { SSEConnectionState } from '../../api/sse';
import type { AdminIdentity, AlertEventDTO, IPRotationDTO } from '../../api/types';
import { cn } from '../../lib/cn';
import type { ToastInput } from '../ui/ToastProvider';
import type { CommandPaletteAction, CommandPaletteEntity } from './CommandPalette';
import { CommandPalette } from './CommandPalette';
import { FloatingIconRail } from './FloatingIconRail';
import { NotificationsCenter } from './NotificationsCenter';
import { TopPillNavBar } from './TopPillNavBar';
import { useShellLiveData } from './useShellLiveData';

export interface AppShellProps {
  admin: AdminIdentity | null;
  sseState: SSEConnectionState;
  onReconnectSSE: () => void;
  firingAlerts?: AlertEventDTO[];
  rotations?: IPRotationDTO[];
  activeRotation?: IPRotationDTO | null;
  onMuteAlert1h?: (alertEvent: AlertEventDTO) => void;
  onInspectAlert?: (alertEvent: AlertEventDTO) => void;
  onSignOut: () => void;
  commandEntities?: CommandPaletteEntity[];
  commandActions?: CommandPaletteAction[];
  liveSync?: boolean;
  onToast?: (input: ToastInput) => void;
  children: ReactNode;
}

interface AppShellInternalProps extends AppShellProps {
  notificationsOpen: boolean;
  onNotificationsOpenChange: React.Dispatch<React.SetStateAction<boolean>>;
  commandOpen: boolean;
  onCommandOpenChange: React.Dispatch<React.SetStateAction<boolean>>;
  commandLoading?: boolean;
  mutingAlertIds?: ReadonlySet<number>;
  mutedAlertIds?: ReadonlySet<number>;
  muteError?: string | null;
  onDismissMuteError?: () => void;
}

function AppShellLayout({
  admin,
  sseState,
  onReconnectSSE,
  firingAlerts = [],
  rotations = [],
  activeRotation = null,
  onMuteAlert1h,
  onInspectAlert,
  onSignOut,
  commandEntities = [],
  commandActions,
  notificationsOpen,
  onNotificationsOpenChange,
  commandOpen,
  onCommandOpenChange,
  commandLoading,
  mutingAlertIds,
  mutedAlertIds,
  muteError,
  onDismissMuteError,
  children,
}: AppShellInternalProps) {
  const [flyoutExpanded, setFlyoutExpanded] = useState(false);
  const [mobileDrawerOpen, setMobileDrawerOpen] = useState(false);
  const bellButtonRef = useRef<HTMLButtonElement | null>(null);
  const mobileMenuButtonRef = useRef<HTMLButtonElement | null>(null);

  const activeAlertsCount = firingAlerts.length;

  return (
    <div id="app-shell" className="min-h-screen bg-transparent text-[#F8FAFC]">
      <a href="#main-content" className="skip-link">
        Skip to main content
      </a>

      <FloatingIconRail
        flyoutExpanded={flyoutExpanded}
        onFlyoutExpandedChange={setFlyoutExpanded}
        mobileDrawerOpen={mobileDrawerOpen}
        onMobileDrawerOpenChange={setMobileDrawerOpen}
        mobileMenuButtonRef={mobileMenuButtonRef}
        activeAlertsCount={activeAlertsCount}
      />

      <div
        className={cn(
          'flex min-h-screen flex-col transition-[padding-left] duration-200 ease-out',
          flyoutExpanded ? 'md:pl-[244px]' : 'md:pl-[88px]',
        )}
      >
        <TopPillNavBar
          admin={admin}
          sseState={sseState}
          onReconnectSSE={onReconnectSSE}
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

        <main
          id="main-content"
          tabIndex={-1}
          className="mx-auto w-full max-w-[1440px] flex-1 px-3 pb-24 focus-visible:outline-none md:px-6 md:pb-8"
        >
          {children}
        </main>
      </div>

      <NotificationsCenter
        open={notificationsOpen}
        onClose={() => onNotificationsOpenChange(false)}
        anchorRef={bellButtonRef}
        sseState={sseState}
        firingAlerts={firingAlerts}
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
    </div>
  );
}

function AppShellView(props: AppShellProps) {
  const [notificationsOpen, setNotificationsOpen] = useState(false);
  const [commandOpen, setCommandOpen] = useState(false);

  return (
    <AppShellLayout
      {...props}
      notificationsOpen={notificationsOpen}
      onNotificationsOpenChange={setNotificationsOpen}
      commandOpen={commandOpen}
      onCommandOpenChange={setCommandOpen}
    />
  );
}

function LiveAppShell(props: AppShellProps) {
  const [notificationsOpen, setNotificationsOpen] = useState(false);
  const [commandOpen, setCommandOpen] = useState(false);

  const live = useShellLiveData({
    notificationsOpen,
    commandOpen,
    hasFiringAlertsOverride: props.firingAlerts !== undefined,
    hasRotationsOverride: props.rotations !== undefined,
    hasActiveRotationOverride: props.activeRotation !== undefined,
    hasCommandEntitiesOverride: props.commandEntities !== undefined,
    firingAlertsOverride: props.firingAlerts,
    onToast: props.onToast,
  });

  const resolvedFiringAlerts = props.firingAlerts ?? live.firingAlerts;
  const resolvedRotations = props.rotations ?? live.rotations;
  const resolvedActiveRotation =
    props.activeRotation !== undefined ? props.activeRotation : live.activeRotation;
  const resolvedCommandEntities = props.commandEntities ?? live.commandEntities;
  const resolvedOnMute1h = props.onMuteAlert1h ?? live.muteAlert1h;

  return (
    <AppShellLayout
      {...props}
      firingAlerts={resolvedFiringAlerts}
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
