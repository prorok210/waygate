import type { SubscriptionDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { BentoDrillButton, Button, Copy, Refresh, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import type { DeliverySourceOption } from '../hooks/useSubscriptionDelivery';
import {
  extractSubscriptionOnlineIps,
  formatBytesGiBNumber,
  formatDateShortUTC,
  formatLimitDisplay,
} from '../model/formatters';
import { OnlineIpsList } from './OnlineIpsList';
import { QuotaDisplay } from './QuotaDisplay';

export interface SubscriptionDeliveryHeroProps {
  sub: SubscriptionDTO;
  subUrl: string;
  xrayUrl: string;
  xrayJsonUrl: string;
  safeQrUri: string | null;
  linksLoading: boolean;
  copiedKey: string | null;
  rotating: boolean;
  deliverySources?: readonly DeliverySourceOption[];
  activeSourceId?: string;
  defaultSourceId?: string;
  onSelectSource?: (sourceId: string) => void;
  onSetDefaultSource?: (sourceId: string) => void;
  onCopy: (key: string, text: string, label: string) => void;
  onRotateClick: () => void;
  onNavigateUser: () => void;
}

export function SubscriptionDeliveryHero({
  sub,
  subUrl,
  xrayUrl,
  xrayJsonUrl,
  safeQrUri,
  linksLoading,
  copiedKey,
  rotating,
  deliverySources = [],
  activeSourceId,
  defaultSourceId,
  onSelectSource,
  onSetDefaultSource,
  onCopy,
  onRotateClick,
  onNavigateUser,
}: SubscriptionDeliveryHeroProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const isUnlimited = sub.traffic_limit_bytes <= 0;
  const resetText = t(`subscriptions.resetStrategies.${sub.traffic_reset_strategy}`);
  const expiryText = formatDateShortUTC(sub.expire_at, t('common.never'));
  const onlineIps = extractSubscriptionOnlineIps(sub);
  const hasMirrors = deliverySources.length > 1;
  const isCurrentDefault = Boolean(activeSourceId && defaultSourceId && activeSourceId === defaultSourceId);

  return (
    <section
      aria-label={t('subscriptions.deliveryDrawer.summaryAria')}
      className="relative overflow-hidden rounded-xl border border-accent-signal/35 p-5"
      style={{ background: 'var(--bg-hero-gradient)' }}
    >
      <svg
        aria-hidden="true"
        viewBox="0 0 420 120"
        preserveAspectRatio="none"
        className="pointer-events-none absolute right-0 bottom-0 left-0 h-28 w-full opacity-25"
      >
        <path d="M0 96 C 110 42, 220 116, 420 32 L 420 120 L 0 120 Z" fill="url(#waygateHeroWave)" />
        <defs>
          <linearGradient id="waygateHeroWave" x1="0%" y1="0%" x2="100%" y2="0%">
            <stop offset="0%" stopColor="var(--color-accent)" stopOpacity="0.35" />
            <stop offset="100%" stopColor="var(--color-series-teal)" stopOpacity="0.2" />
          </linearGradient>
        </defs>
      </svg>

      <div className="relative flex flex-col gap-4">
        <div className="flex items-center justify-between gap-2">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <span translate="no" className="type-heading truncate text-fg">
              {sub.username} / {sub.name}
            </span>
            <StatusBadge variant={sub.status} label={statusLabel(sub.status)} size="sm" />
          </div>
          <BentoDrillButton
            to={`/users/${sub.user_id}`}
            aria-label={t('subscriptions.deliveryDrawer.openUserAria', { username: sub.username })}
            onClick={onNavigateUser}
          />
        </div>

        <div className="flex flex-col-reverse items-start justify-between gap-4 sm:flex-row sm:items-center">
          <div className="flex min-w-0 flex-1 flex-col gap-2">
            {!isUnlimited ? (
              <div className="flex items-baseline gap-1.5">
                <span className="type-kpi text-fg">{formatBytesGiBNumber(sub.traffic_used_bytes)}</span>
                <span className="type-kpi-unit text-fg-muted">
                  / {formatLimitDisplay(sub.traffic_limit_bytes, t('subscriptions.unlimited'))}
                </span>
              </div>
            ) : null}

            <QuotaDisplay
              usedBytes={sub.traffic_used_bytes}
              limitBytes={sub.traffic_limit_bytes}
              status={sub.status}
            />

            <p className="type-meta text-fg-secondary">
              {resetText} · {t('subscriptions.deliveryDrawer.expLabel', { date: expiryText })}
            </p>
          </div>

          <div className="mx-auto shrink-0 sm:mx-0">
            {linksLoading ? (
              <div className="size-[160px] rounded-md bg-white p-2">
                <Skeleton className="size-full rounded-sm bg-fg-muted/30" />
              </div>
            ) : safeQrUri ? (
              <div className="size-[160px] rounded-md bg-white p-2 shadow-none">
                <img
                  src={safeQrUri}
                  width={144}
                  height={144}
                  alt={t('subscriptions.deliveryDrawer.qrAlt', {
                    username: sub.username,
                    name: sub.name,
                  })}
                  className="block size-full object-contain"
                />
              </div>
            ) : (
              <div className="grid size-[160px] place-items-center rounded-md border border-line-hairline bg-input p-3 text-center">
                <span className="type-meta text-fg-muted">
                  {t('subscriptions.deliveryDrawer.qrUnavailable')}
                </span>
              </div>
            )}
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line-hairline bg-input px-3 py-2">
          <span className="type-meta text-fg-muted">{t('subscriptions.columns.onlineIps')}</span>
          <OnlineIpsList ips={onlineIps} />
        </div>

        <div className="flex flex-col gap-2.5">
          {hasMirrors ? (
            <div className="flex flex-col gap-2">
              <div
                role="group"
                aria-label={t('subscriptions.deliveryDrawer.mirrorsAria')}
                className="flex flex-wrap items-center gap-1.5"
              >
                {deliverySources.map((src) => {
                  const selected = src.id === activeSourceId;
                  const isDefault = src.id === defaultSourceId;
                  const roleLabel = src.isPrimary
                    ? t('subscriptions.deliveryDrawer.primarySource')
                    : t('subscriptions.deliveryDrawer.mirrorSource', { index: src.index });
                  return (
                    <button
                      key={src.id}
                      type="button"
                      aria-pressed={selected}
                      onClick={() => onSelectSource?.(src.id)}
                      className={cn(
                        'waygate-touch-target inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[0.75rem] font-medium transition-[background-color,border-color,color] duration-150 ease-out',
                        selected
                          ? 'waygate-pill-active border-accent-signal/50 text-fg'
                          : 'border-line-hairline bg-input text-fg-secondary hover:text-fg',
                      )}
                    >
                      <span>{roleLabel}</span>
                      {src.host ? (
                        <span translate="no" className="type-mono-sm text-fg-muted">
                          {src.host}
                        </span>
                      ) : null}
                      {isDefault ? (
                        <span className="rounded-full bg-accent-signal/15 px-1.5 py-0.5 text-[0.6875rem] font-semibold text-accent-signal">
                          {t('subscriptions.deliveryDrawer.defaultBadge')}
                        </span>
                      ) : null}
                    </button>
                  );
                })}
              </div>
              {onSetDefaultSource && activeSourceId ? (
                <div className="flex items-center justify-end">
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={isCurrentDefault}
                    aria-pressed={isCurrentDefault}
                    onClick={() => onSetDefaultSource(activeSourceId)}
                  >
                    {isCurrentDefault
                      ? t('subscriptions.deliveryDrawer.isDefaultMirror')
                      : t('subscriptions.deliveryDrawer.setDefaultMirror')}
                  </Button>
                </div>
              ) : null}
            </div>
          ) : null}

          <div className="rounded-md border border-line-hairline bg-input px-3 py-2">
            <p translate="no" title={subUrl} className="type-mono-sm truncate text-fg">
              {subUrl || t('subscriptions.deliveryDrawer.urlUnavailable')}
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="primary"
              size="sm"
              leftIcon={<Copy size={14} />}
              disabled={!subUrl}
              onClick={() => onCopy('sub_url', subUrl, t('subscriptions.deliveryDrawer.subUrlLabel'))}
            >
              {copiedKey === 'sub_url'
                ? t('subscriptions.deliveryDrawer.copied')
                : t('subscriptions.deliveryDrawer.copyUrl')}
            </Button>
            <Button
              variant="secondary"
              size="sm"
              leftIcon={<Refresh size={14} />}
              loading={rotating}
              onClick={onRotateClick}
            >
              {t('subscriptions.rotateToken')}
            </Button>
          </div>
        </div>

        <div className="flex flex-col gap-1.5 border-t border-line-hairline pt-3">
          <p className="type-meta text-series-teal">{t('subscriptions.deliveryDrawer.directCoreNote')}</p>
          <p className="type-meta text-fg-muted">{t('subscriptions.deliveryDrawer.rotateHint')}</p>
          {subUrl ? (
            <div className="mt-1 flex flex-col gap-1.5">
              <div className="flex items-center justify-between gap-2 rounded-md border border-line-hairline bg-input px-2.5 py-1.5">
                <span translate="no" className="type-mono-sm min-w-0 flex-1 truncate text-fg-secondary">
                  {xrayUrl}
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={t('subscriptions.deliveryDrawer.copyXrayAria')}
                  onClick={() => onCopy('xray', xrayUrl, t('subscriptions.deliveryDrawer.xrayLinkLabel'))}
                >
                  {copiedKey === 'xray' ? t('subscriptions.deliveryDrawer.copied') : t('common.copy')}
                </Button>
              </div>
              <div className="flex items-center justify-between gap-2 rounded-md border border-line-hairline bg-input px-2.5 py-1.5">
                <span translate="no" className="type-mono-sm min-w-0 flex-1 truncate text-fg-secondary">
                  {xrayJsonUrl}
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={t('subscriptions.deliveryDrawer.copyXrayJsonAria')}
                  onClick={() =>
                    onCopy('xray-json', xrayJsonUrl, t('subscriptions.deliveryDrawer.xrayJsonLinkLabel'))
                  }
                >
                  {copiedKey === 'xray-json' ? t('subscriptions.deliveryDrawer.copied') : t('common.copy')}
                </Button>
              </div>
            </div>
          ) : null}
        </div>
      </div>
    </section>
  );
}
