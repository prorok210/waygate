import { useState } from 'react';
import { Link, useLocation } from '@tanstack/react-router';
import type { SSEConnectionState } from '@/api/sseClient';
import type { AlertEventDTO, AlertMuteDTO, IPRotationDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { formatRelativeTime } from '@/common/format';
import {
  ArrowUpRight,
  Button,
  Drawer,
  InlineAlertBanner,
  PillLabel,
  StatusBadge,
  StatusOk,
  TabsContent,
  TabsList,
  TabsRoot,
  TabsTrigger,
} from '@/common/ui';
import type { StatusVariant } from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import { countUnmutedFiringAlerts, findMatchingMute, formatMuteUntilShort } from '@/modules/alerts';
import { useDrawerFocusRestore } from '../hooks/useDrawerFocusRestore';

export type NotificationsTab = 'all' | 'firing' | 'system';

export interface NotificationsDrawerProps {
  open: boolean;
  onClose: () => void;
  anchorRef?: React.RefObject<HTMLButtonElement | null>;
  sseState: SSEConnectionState;
  ssePaused?: boolean;
  firingAlerts: AlertEventDTO[];
  activeMutes?: AlertMuteDTO[];
  rotations: IPRotationDTO[];
  onMuteAlert1h?: (alertEvent: AlertEventDTO) => void;
  onInspectAlert?: (alertEvent: AlertEventDTO) => void;
  mutingAlertIds?: ReadonlySet<number>;
  mutedAlertIds?: ReadonlySet<number>;
  muteError?: string | null;
  onDismissMuteError?: () => void;
}

export type NotificationsCenterProps = NotificationsDrawerProps;

const NON_TERMINAL_ROTATION_STATES = new Set<IPRotationDTO['state']>([
  'planned',
  'gated',
  'cutting_over',
  'verifying',
  'rolling_back',
]);

function rotationStatusVariant(state: IPRotationDTO['state']): StatusVariant {
  return state;
}

export function NotificationsDrawer({
  open,
  onClose,
  anchorRef,
  sseState,
  ssePaused,
  firingAlerts,
  activeMutes = [],
  rotations,
  onMuteAlert1h,
  onInspectAlert,
  mutingAlertIds,
  mutedAlertIds,
  muteError,
  onDismissMuteError,
}: NotificationsDrawerProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const { pathname } = useLocation();
  const [tab, setTab] = useState<NotificationsTab>('all');

  useDrawerFocusRestore(open, anchorRef, pathname);

  const isPaused = ssePaused ?? sseState === 'paused';
  const effectiveState: SSEConnectionState = isPaused ? 'paused' : sseState;
  const activeCount = countUnmutedFiringAlerts(firingAlerts, activeMutes, mutedAlertIds);

  const sortedRotations = [...rotations].sort((a, b) => {
    const aActive = NON_TERMINAL_ROTATION_STATES.has(a.state) ? 1 : 0;
    const bActive = NON_TERMINAL_ROTATION_STATES.has(b.state) ? 1 : 0;
    return bActive - aActive;
  });

  const sseLabel =
    effectiveState === 'live'
      ? t('nav.notificationsSseLive')
      : effectiveState === 'paused'
        ? t('nav.notificationsSsePaused')
        : effectiveState === 'polling'
          ? t('nav.notificationsSsePolling')
          : t('nav.notificationsSseReconnecting');

  const emptyCaption =
    effectiveState === 'live'
      ? t('nav.notificationsEmptyLive')
      : effectiveState === 'paused'
        ? t('nav.notificationsEmptyPaused')
        : effectiveState === 'polling'
          ? t('nav.notificationsEmptyPolling')
          : t('nav.notificationsEmptyReconnecting');

  const renderFeed = (currentTab: NotificationsTab) => {
    const visibleAlerts = currentTab === 'system' ? [] : firingAlerts;
    const visibleRotations = currentTab === 'firing' ? [] : sortedRotations;
    const isEmpty = visibleAlerts.length === 0 && visibleRotations.length === 0;

    if (isEmpty) {
      return (
        <div className="flex flex-col items-center justify-center gap-2 rounded-md border border-line-divider bg-input px-4 py-10 text-center">
          <span
            aria-hidden="true"
            className="grid size-10 place-items-center rounded-full border border-ok/35 bg-ok-tint text-ok"
          >
            <StatusOk size={18} />
          </span>
          <p className="type-table text-fg">{t('nav.notificationsEmptyTitle')}</p>
          <p className="type-meta text-fg-muted">{emptyCaption}</p>
        </div>
      );
    }

    return (
      <div className="flex flex-col gap-2.5">
        {visibleAlerts.map((alert) => {
          const severityVariant =
            alert.severity === 'critical' ? 'critical' : alert.severity === 'warning' ? 'warning' : 'info';
          const canMute = alert.rule_id !== null || alert.node_id !== null;
          const isMuting = mutingAlertIds?.has(alert.id) ?? false;
          const matchingMute = findMatchingMute(alert, activeMutes);
          const isMutedLocally = mutedAlertIds?.has(alert.id) ?? false;
          const isMuted = Boolean(matchingMute) || isMutedLocally;
          const mutedUntilShort = matchingMute ? formatMuteUntilShort(matchingMute) : null;
          const mutedLabel = matchingMute
            ? mutedUntilShort
              ? t('nav.notificationsMutedUntil', { time: mutedUntilShort })
              : t('nav.notificationsMutedUntilResolved')
            : t('nav.notificationsMuted1h');

          return (
            <article
              key={`alert-${alert.id}`}
              className={cn(
                'flex flex-col gap-2 rounded-md border bg-input p-3',
                isMuted ? 'border-line-hairline' : 'border-crit/25',
              )}
            >
              <div className="flex items-center justify-between gap-2">
                <div className="flex min-w-0 items-center gap-2">
                  <StatusBadge variant={severityVariant} label={statusLabel(severityVariant)} size="sm" />
                  <span translate="no" className="type-table truncate text-fg">
                    {alert.rule_name || `Alert #${alert.id}`}
                  </span>
                </div>
                <span className="type-mono-sm shrink-0 text-fg-muted">
                  {formatRelativeTime(alert.fired_at)}
                </span>
              </div>

              <p translate="no" className="type-mono-sm truncate text-fg-secondary">
                {alert.node_name ? `${alert.node_name} · ` : ''}
                {alert.message}
              </p>

              <div className="flex flex-wrap items-center gap-2">
                {isMuted ? (
                  <StatusBadge variant="muted" size="sm" label={mutedLabel} />
                ) : onMuteAlert1h ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    disabled={!canMute || isMuting}
                    loading={isMuting}
                    title={!canMute ? t('nav.notificationsMuteDisabledTitle') : undefined}
                    onClick={() => onMuteAlert1h(alert)}
                  >
                    {t('nav.notificationsMute1h')}
                  </Button>
                ) : null}

                {onInspectAlert ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => {
                      onInspectAlert(alert);
                      onClose();
                    }}
                  >
                    {t('nav.notificationsInspect')}
                  </Button>
                ) : (
                  <Link
                    to="/alerts"
                    search={{ tab: 'events', event: String(alert.id) }}
                    onClick={onClose}
                    className="waygate-touch-target waygate-pill inline-flex h-8 items-center rounded-full border border-accent-signal/35 bg-violet-tint px-3 text-[0.75rem] leading-none font-medium text-accent-signal hover:border-accent-signal"
                  >
                    <PillLabel>{t('nav.notificationsInspect')}</PillLabel>
                  </Link>
                )}
              </div>
            </article>
          );
        })}

        {visibleRotations.map((rot) => (
          <article
            key={`rot-${rot.id}`}
            className="flex flex-col gap-2 rounded-md border border-line-hairline bg-input p-3"
          >
            <div className="flex items-center justify-between gap-2">
              <div className="flex min-w-0 items-center gap-2">
                <StatusBadge
                  variant={rotationStatusVariant(rot.state)}
                  label={statusLabel(rot.state)}
                  size="sm"
                />
                <span translate="no" className="type-table truncate text-fg">
                  ip_rotations · #{rot.id}
                </span>
              </div>
              <span className="type-mono-sm shrink-0 text-fg-muted">
                {formatRelativeTime(rot.updated_at)}
              </span>
            </div>

            <p translate="no" className="type-mono-sm truncate text-fg-secondary">
              {rot.node_name ? `${rot.node_name} · ` : ''}
              {rot.old_ipv4 || rot.old_ipv6} →{' '}
              {rot.new_ipv4 || rot.new_ipv6 || t('nav.notificationsPendingIp')}
            </p>

            <div>
              <Link
                to="/ip-lifecycle"
                search={{ tab: 'rotations', rotation: String(rot.id) }}
                onClick={onClose}
                className="waygate-touch-target waygate-pill inline-flex h-8 items-center rounded-full border border-line-control bg-elevated px-3 text-[0.75rem] leading-none font-medium text-fg hover:border-accent-signal"
              >
                <PillLabel>{t('nav.notificationsOpenRotation')}</PillLabel>
              </Link>
            </div>
          </article>
        ))}
      </div>
    );
  };

  return (
    <Drawer
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      side="right"
      width={480}
      title={t('nav.notifications')}
      subtitle={t('nav.notificationsSubtitle')}
      closeLabel={t('nav.notificationsClose')}
      footer={
        <div className="flex w-full items-center justify-between gap-2 text-[0.75rem]">
          <Link
            to="/alerts"
            search={{ tab: 'events', state: 'firing' }}
            onClick={onClose}
            className="waygate-touch-target inline-flex items-center gap-1 font-medium text-accent-signal hover:underline"
          >
            <span>{t('nav.notificationsViewAll')}</span>
            <ArrowUpRight size={13} />
          </Link>
          <Link
            to="/settings"
            search={{ tab: 'telegram' }}
            onClick={onClose}
            className="waygate-touch-target font-medium text-fg-secondary hover:text-fg"
          >
            {t('nav.notificationsSettings')}
          </Link>
        </div>
      }
    >
      <div id="notifications-center" className="flex flex-col gap-3.5">
        {/* Status strip */}
        <div className="flex flex-wrap items-center gap-2">
          <span
            className={cn(
              'waygate-pill inline-flex h-6 items-center rounded-full border px-2.5 text-[0.75rem] leading-none font-medium',
              activeCount > 0
                ? 'border-crit/35 bg-crit-tint text-crit'
                : 'border-fg-secondary/30 bg-muted-tint text-fg-secondary',
            )}
          >
            <span className="waygate-pill-label">
              {t('nav.notificationsActiveCount', { count: activeCount })}
            </span>
          </span>
          <span
            className={cn(
              'waygate-pill inline-flex h-6 items-center gap-1.5 rounded-full border px-2.5 text-[0.75rem] leading-none font-medium',
              effectiveState === 'live'
                ? 'border-ok/35 bg-ok-tint text-ok'
                : effectiveState === 'paused'
                  ? 'border-line-rim bg-muted-tint text-fg-secondary'
                  : 'border-warn/35 bg-warn-tint text-warn',
            )}
          >
            <span aria-hidden="true" className="size-1.5 rounded-full bg-current" />
            <span className="waygate-pill-label">{sseLabel}</span>
          </span>
        </div>

        {muteError ? (
          <InlineAlertBanner
            severity="error"
            message={muteError}
            action={
              onDismissMuteError ? { label: t('common.dismiss'), onClick: onDismissMuteError } : undefined
            }
          />
        ) : null}

        <TabsRoot value={tab} onValueChange={(next) => setTab(next as NotificationsTab)}>
          <TabsList aria-label={t('nav.notificationsFilterLabel')} className="grid w-full grid-cols-3">
            <TabsTrigger value="all" id="notif-tab-all" aria-controls="notif-panel-all" className="w-full">
              {t('nav.notificationsTabAll')}
            </TabsTrigger>
            <TabsTrigger
              value="firing"
              id="notif-tab-firing"
              aria-controls="notif-panel-firing"
              className="w-full"
            >
              {t('nav.notificationsTabFiring')}
            </TabsTrigger>
            <TabsTrigger
              value="system"
              id="notif-tab-system"
              aria-controls="notif-panel-system"
              className="w-full"
            >
              {t('nav.notificationsTabSystem')}
            </TabsTrigger>
          </TabsList>

          <TabsContent value="all" id="notif-panel-all" aria-labelledby="notif-tab-all" className="mt-3">
            {renderFeed('all')}
          </TabsContent>
          <TabsContent
            value="firing"
            id="notif-panel-firing"
            aria-labelledby="notif-tab-firing"
            className="mt-3"
          >
            {renderFeed('firing')}
          </TabsContent>
          <TabsContent
            value="system"
            id="notif-panel-system"
            aria-labelledby="notif-tab-system"
            className="mt-3"
          >
            {renderFeed('system')}
          </TabsContent>
        </TabsRoot>
      </div>
    </Drawer>
  );
}

export const NotificationsCenter = NotificationsDrawer;
