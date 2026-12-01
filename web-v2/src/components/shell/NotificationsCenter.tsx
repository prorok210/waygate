import { useCallback, useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import type { SSEConnectionState } from '../../api/sse';
import type { AlertEventDTO, IPRotationDTO } from '../../api/types';
import { cn } from '../../lib/cn';
import { ArrowUpRight, StatusOk } from '../icons';
import { Button, CloseButton } from '../ui/Button';
import { InlineAlertBanner } from '../ui/InlineAlertBanner';
import { StatusBadge } from '../ui/StatusBadge';
import type { StatusVariant } from '../ui/StatusBadge';

export type NotificationsTab = 'all' | 'firing' | 'system';

export interface NotificationsCenterProps {
  open: boolean;
  onClose: () => void;
  anchorRef: React.RefObject<HTMLButtonElement | null>;
  sseState: SSEConnectionState;
  firingAlerts: AlertEventDTO[];
  rotations: IPRotationDTO[];
  onMuteAlert1h?: (alertEvent: AlertEventDTO) => void;
  onInspectAlert?: (alertEvent: AlertEventDTO) => void;
  mutingAlertIds?: ReadonlySet<number>;
  mutedAlertIds?: ReadonlySet<number>;
  muteError?: string | null;
  onDismissMuteError?: () => void;
}

const NON_TERMINAL_ROTATION_STATES = new Set<IPRotationDTO['state']>([
  'planned',
  'gated',
  'cutting_over',
  'verifying',
  'rolling_back',
]);

function formatRelativeTime(isoString: string): string {
  const ts = Date.parse(isoString);
  if (Number.isNaN(ts)) return 'just now';
  const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  if (diffSec < 60) return `${diffSec}s ago`;
  const mins = Math.floor(diffSec / 60);
  if (mins < 60) return `${mins}m ago`;
  const hrs = Math.floor(mins / 60);
  if (hrs < 24) return `${hrs}h ago`;
  return `${Math.floor(hrs / 24)}d ago`;
}

function rotationStatusVariant(state: IPRotationDTO['state']): StatusVariant {
  switch (state) {
    case 'planned':
      return 'planned';
    case 'gated':
      return 'gated';
    case 'cutting_over':
      return 'cutting_over';
    case 'verifying':
      return 'verifying';
    case 'rolling_back':
      return 'rolling_back';
    case 'completed':
      return 'completed';
    case 'rolled_back':
      return 'rolled_back';
    case 'failed':
      return 'failed';
  }
}

export function NotificationsCenter({
  open,
  onClose,
  anchorRef,
  sseState,
  firingAlerts,
  rotations,
  onMuteAlert1h,
  onInspectAlert,
  mutingAlertIds,
  mutedAlertIds,
  muteError,
  onDismissMuteError,
}: NotificationsCenterProps) {
  const [tab, setTab] = useState<NotificationsTab>('all');
  const containerRef = useRef<HTMLDivElement | null>(null);
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);
  const wasOpenRef = useRef(false);
  const shouldRestoreFocusRef = useRef(false);

  const dismissWithFocusRestore = useCallback(() => {
    shouldRestoreFocusRef.current = true;
    onClose();
  }, [onClose]);

  useEffect(() => {
    if (open) {
      wasOpenRef.current = true;
      shouldRestoreFocusRef.current = false;
    } else if (wasOpenRef.current) {
      wasOpenRef.current = false;
      if (shouldRestoreFocusRef.current) {
        shouldRestoreFocusRef.current = false;
        anchorRef.current?.focus();
      }
    }
  }, [open, anchorRef]);

  useEffect(() => {
    if (!open) return;

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        dismissWithFocusRestore();
      }
    };

    const handlePointerDown = (event: MouseEvent) => {
      const target = event.target as Node | null;
      if (!target) return;
      if (containerRef.current?.contains(target)) return;
      if (anchorRef.current?.contains(target)) return;
      const interactiveOutside =
        target instanceof Element &&
        Boolean(
          target.closest(
            'a[href], button, input, select, textarea, [contenteditable="true"], [tabindex]:not([tabindex="-1"])',
          ),
        );
      if (interactiveOutside) {
        onClose();
      } else {
        event.preventDefault();
        dismissWithFocusRestore();
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    document.addEventListener('mousedown', handlePointerDown);
    return () => {
      window.removeEventListener('keydown', handleKeyDown);
      document.removeEventListener('mousedown', handlePointerDown);
    };
  }, [open, onClose, dismissWithFocusRestore, anchorRef]);

  if (!open) return null;

  const activeCount = firingAlerts.length;
  const visibleAlerts = tab === 'system' ? [] : firingAlerts;
  const visibleRotations =
    tab === 'firing'
      ? []
      : [...rotations].sort((a, b) => {
          const aActive = NON_TERMINAL_ROTATION_STATES.has(a.state) ? 1 : 0;
          const bActive = NON_TERMINAL_ROTATION_STATES.has(b.state) ? 1 : 0;
          return bActive - aActive;
        });
  const isEmpty = visibleAlerts.length === 0 && visibleRotations.length === 0;

  const tabs: Array<{ id: NotificationsTab; label: string }> = [
    { id: 'all', label: 'All' },
    { id: 'firing', label: 'Firing' },
    { id: 'system', label: 'System' },
  ];

  const handleTabKeyDown = (idx: number, event: React.KeyboardEvent<HTMLButtonElement>) => {
    let targetIdx: number | null = null;
    if (event.key === 'ArrowRight') {
      targetIdx = (idx + 1) % tabs.length;
    } else if (event.key === 'ArrowLeft') {
      targetIdx = (idx - 1 + tabs.length) % tabs.length;
    } else if (event.key === 'Home') {
      targetIdx = 0;
    } else if (event.key === 'End') {
      targetIdx = tabs.length - 1;
    }
    if (targetIdx !== null) {
      event.preventDefault();
      const targetTab = tabs[targetIdx];
      if (targetTab) {
        setTab(targetTab.id);
        tabRefs.current[targetIdx]?.focus();
      }
    }
  };

  return (
    <>
      <div className="fixed inset-0 z-30 bg-[rgba(4,4,8,0.6)] md:hidden" aria-hidden="true" />
      <section
        id="notifications-center"
        ref={containerRef}
        role="dialog"
        aria-modal="false"
        aria-label="Notifications"
        className={cn(
          'fixed inset-x-0 bottom-0 z-40 flex max-h-[82vh] w-screen flex-col rounded-t-[16px] border border-white/14 bg-[#171721] shadow-[0_16px_40px_rgba(0,0,0,0.68)] overscroll-contain',
          'md:inset-x-auto md:top-[76px] md:right-6 md:bottom-auto md:max-h-[560px] md:w-[400px] md:rounded-[16px]',
        )}
      >
        {/* Mobile grabber */}
        <div className="flex justify-center pt-2 md:hidden" aria-hidden="true">
          <span className="h-1 w-10 rounded-full bg-white/20" />
        </div>

        {/* Header */}
        <div className="flex items-center justify-between gap-2 px-4 pt-3 pb-3">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="type-heading-display text-[#F8FAFC]">Notifications</h2>
            <span
              className={cn(
                'inline-flex h-6 items-center rounded-full border px-2.5 text-[0.75rem] font-medium',
                activeCount > 0
                  ? 'border-[#F87171]/35 bg-[#311B22] text-[#F87171]'
                  : 'border-[#A0A4B8]/30 bg-[#1B1C26] text-[#A0A4B8]',
              )}
            >
              {activeCount} Active
            </span>
            <span
              className={cn(
                'inline-flex h-6 items-center gap-1.5 rounded-full border px-2.5 text-[0.75rem] font-medium',
                sseState === 'live'
                  ? 'border-[#34D399]/35 bg-[#102C26] text-[#34D399]'
                  : 'border-[#FBBF24]/35 bg-[#2D2514] text-[#FBBF24]',
              )}
            >
              <span aria-hidden="true" className="size-1.5 rounded-full bg-current" />
              <span>
                {sseState === 'live' ? 'SSE Live' : sseState === 'polling' ? 'Polling' : 'Reconnecting'}
              </span>
            </span>
          </div>
          <CloseButton aria-label="Close notifications" onClick={dismissWithFocusRestore} />
        </div>

        {/* Tabs */}
        <div className="px-4 pb-3">
          <div
            role="tablist"
            aria-label="Notification filter"
            className="grid grid-cols-3 gap-1 rounded-full border border-white/8 bg-[#0D0D14] p-1"
          >
            {tabs.map((item, idx) => {
              const selected = tab === item.id;
              return (
                <button
                  key={item.id}
                  id={`notif-tab-${item.id}`}
                  ref={(el) => {
                    tabRefs.current[idx] = el;
                  }}
                  type="button"
                  role="tab"
                  aria-selected={selected}
                  aria-controls="notif-tabpanel"
                  tabIndex={selected ? 0 : -1}
                  onClick={() => setTab(item.id)}
                  onKeyDown={(e) => handleTabKeyDown(idx, e)}
                  className={cn(
                    'h-8 rounded-full text-[0.8125rem] font-medium transition-[background-color,color] duration-150 ease-out',
                    selected
                      ? 'waygate-pill-active border border-[#9D86FF]/35 text-[#F8FAFC]'
                      : 'text-[#A0A4B8] hover:text-[#F8FAFC]',
                  )}
                >
                  {item.label}
                </button>
              );
            })}
          </div>
        </div>

        {/* Feed */}
        <div
          id="notif-tabpanel"
          role="tabpanel"
          aria-labelledby={`notif-tab-${tab}`}
          className="min-h-0 flex-1 overflow-y-auto px-4 pb-4"
        >
          {muteError ? (
            <InlineAlertBanner
              severity="error"
              message={muteError}
              action={onDismissMuteError ? { label: 'Dismiss', onClick: onDismissMuteError } : undefined}
              className="mb-2.5"
            />
          ) : null}
          {isEmpty ? (
            <div className="flex flex-col items-center justify-center gap-2 rounded-[12px] border border-white/6 bg-[#0D0D14] px-4 py-10 text-center">
              <span
                aria-hidden="true"
                className="grid size-10 place-items-center rounded-full border border-[#34D399]/35 bg-[#102C26] text-[#34D399]"
              >
                <StatusOk size={18} />
              </span>
              <p className="type-table text-[#F8FAFC]">All clear · No active alerts</p>
              <p className="type-meta text-[#8B8FA3]">
                {sseState === 'live'
                  ? 'SSE stream healthy · 15s telemetry cadence'
                  : sseState === 'polling'
                    ? 'Polling fallback active · 15s interval'
                    : 'Reconnecting to event stream…'}
              </p>
            </div>
          ) : (
            <div className="flex flex-col gap-2.5">
              {visibleAlerts.map((alert) => {
                const severityVariant: StatusVariant =
                  alert.severity === 'critical'
                    ? 'critical'
                    : alert.severity === 'warning'
                      ? 'warning'
                      : 'info';
                const canMute = alert.rule_id !== null || alert.node_id !== null;
                const isMuting = mutingAlertIds?.has(alert.id) ?? false;
                const isMuted = mutedAlertIds?.has(alert.id) ?? false;
                return (
                  <article
                    key={`alert-${alert.id}`}
                    className="flex flex-col gap-2 rounded-[12px] border border-[#F87171]/25 bg-[#0D0D14] p-3"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex min-w-0 items-center gap-2">
                        <StatusBadge variant={severityVariant} size="sm" />
                        <span translate="no" className="type-table truncate text-[#F8FAFC]">
                          {alert.rule_name || `Alert #${alert.id}`}
                        </span>
                      </div>
                      <span className="type-mono-sm shrink-0 text-[#8B8FA3]">
                        {formatRelativeTime(alert.fired_at)}
                      </span>
                    </div>

                    <p translate="no" className="type-mono-sm truncate text-[#A0A4B8]">
                      {alert.node_name ? `${alert.node_name} · ` : ''}
                      {alert.message}
                    </p>

                    <div className="flex flex-wrap items-center gap-2">
                      {onMuteAlert1h ? (
                        isMuted ? (
                          <StatusBadge variant="muted" size="sm" label="Muted 1h" />
                        ) : (
                          <Button
                            variant="secondary"
                            size="sm"
                            disabled={!canMute || isMuting}
                            loading={isMuting}
                            title={
                              !canMute
                                ? 'Global webhook alerts without a rule or node cannot be muted'
                                : undefined
                            }
                            onClick={() => onMuteAlert1h(alert)}
                          >
                            Mute 1h
                          </Button>
                        )
                      ) : null}
                      {onInspectAlert ? (
                        <Button
                          variant="ghost"
                          size="sm"
                          className="border border-[#9D86FF]/35 bg-[#211C38] text-[#9D86FF]"
                          onClick={() => {
                            onInspectAlert(alert);
                            onClose();
                          }}
                        >
                          Inspect
                        </Button>
                      ) : (
                        <Link
                          to={`/alerts?tab=events&event=${alert.id}`}
                          onClick={onClose}
                          className="inline-flex h-8 items-center rounded-full border border-[#9D86FF]/35 bg-[#211C38] px-3 text-[0.75rem] font-medium text-[#9D86FF] hover:border-[#9D86FF]"
                        >
                          Inspect
                        </Link>
                      )}
                    </div>
                  </article>
                );
              })}

              {visibleRotations.map((rot) => (
                <article
                  key={`rot-${rot.id}`}
                  className="flex flex-col gap-2 rounded-[12px] border border-white/8 bg-[#0D0D14] p-3"
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-2">
                      <StatusBadge variant={rotationStatusVariant(rot.state)} size="sm" />
                      <span translate="no" className="type-table truncate text-[#F8FAFC]">
                        ip_rotations · #{rot.id}
                      </span>
                    </div>
                    <span className="type-mono-sm shrink-0 text-[#8B8FA3]">
                      {formatRelativeTime(rot.updated_at)}
                    </span>
                  </div>

                  <p translate="no" className="type-mono-sm truncate text-[#A0A4B8]">
                    {rot.node_name ? `${rot.node_name} · ` : ''}
                    {rot.old_ipv4 || rot.old_ipv6} → {rot.new_ipv4 || rot.new_ipv6 || 'pending'}
                  </p>

                  <div>
                    <Link
                      to={`/ip-lifecycle?tab=rotations&rotation=${rot.id}`}
                      onClick={onClose}
                      className="inline-flex h-8 items-center rounded-full border border-[#626780] bg-[#171721] px-3 text-[0.75rem] font-medium text-[#F8FAFC] hover:border-[#9D86FF]"
                    >
                      Open Rotation
                    </Link>
                  </div>
                </article>
              ))}
            </div>
          )}
        </div>

        {/* Footer */}
        <footer className="flex items-center justify-between gap-2 border-t border-white/8 px-4 py-3 text-[0.75rem]">
          <Link
            to="/alerts?tab=events&state=firing"
            onClick={onClose}
            className="inline-flex items-center gap-1 font-medium text-[#9D86FF] hover:underline"
          >
            <span>View all in Alerts</span>
            <ArrowUpRight size={13} />
          </Link>
          <Link
            to="/settings?tab=telegram"
            onClick={onClose}
            className="font-medium text-[#A0A4B8] hover:text-[#F8FAFC]"
          >
            Notification Settings
          </Link>
        </footer>
      </section>
    </>
  );
}
