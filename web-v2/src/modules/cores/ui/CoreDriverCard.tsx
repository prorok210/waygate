import { Link } from 'react-router-dom';
import { cn } from '@/common/cn';
import { ArrowUpRight, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { CoreDriverSummary } from '../model/coreSummary';

export interface CoreDriverCardProps {
  summary: CoreDriverSummary;
}

export function CoreDriverCard({ summary }: CoreDriverCardProps) {
  const { t } = useI18n();
  const { spec, boundNodes, upCount, attentionNodes, activeRoutesCount } = summary;
  const isHaproxy = spec.type === 'haproxy';

  const capabilities = [
    {
      key: 'term',
      enabled: spec.capabilities.supports_client_termination,
      label: t('cores.capClientTermination'),
    },
    { key: 'l4', enabled: spec.capabilities.supports_l4_passthrough, label: t('cores.capL4Passthrough') },
    { key: 'sync', enabled: spec.capabilities.supports_live_user_sync, label: t('cores.capLiveUserSync') },
    { key: 'stats', enabled: spec.capabilities.supports_traffic_stats, label: t('cores.capTrafficStats') },
    {
      key: 'reload',
      enabled: spec.capabilities.supports_graceful_reload,
      label: t('cores.capGracefulReload'),
    },
    { key: 'raw', enabled: spec.capabilities.supports_raw_template, label: t('cores.capRawTemplate') },
  ];

  const roleNote = isHaproxy
    ? t('cores.haproxyRoleNote')
    : spec.type === 'xray'
      ? t('cores.xrayRoleNote')
      : null;

  const statusLine =
    boundNodes.length === 0
      ? { tone: 'muted' as const, text: t('cores.noNodesBound', { name: spec.display_name }) }
      : attentionNodes.length > 0
        ? {
            tone: 'crit' as const,
            text: t('cores.attentionSummary', {
              count: attentionNodes.length,
              names: attentionNodes.map((n) => n.name).join(', '),
            }),
          }
        : isHaproxy && activeRoutesCount > 0
          ? {
              tone: 'ok' as const,
              text: t('cores.allOperationalWithRoutes', {
                name: spec.display_name,
                routes: activeRoutesCount,
              }),
            }
          : { tone: 'ok' as const, text: t('cores.allOperational', { name: spec.display_name }) };

  return (
    <article
      data-testid={`core-driver-card-${spec.type}`}
      className="waygate-card flex flex-col justify-between gap-4 rounded-lg border border-line-hairline bg-surface p-5"
    >
      <div className="flex flex-col gap-3.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2.5">
            <StatusBadge
              variant={isHaproxy ? 'haproxy' : spec.type === 'xray' ? 'xray' : undefined}
              tone={isHaproxy ? 'orchid' : spec.type === 'xray' ? 'teal' : 'info'}
              label={spec.display_name}
            />
            <span translate="no" className="type-mono-sm text-fg-muted">
              {t('cores.driverMeta', {
                type: spec.type,
                configFmt: spec.config_format.toUpperCase(),
                templateFmt: spec.template_format.toUpperCase(),
              })}
            </span>
          </div>

          <StatusBadge
            tone={attentionNodes.length > 0 ? 'warn' : boundNodes.length > 0 ? 'ok' : 'muted'}
            label={t('cores.boundSummary', { bound: boundNodes.length, up: upCount })}
            size="sm"
          />
        </div>

        <div className="flex flex-col gap-2">
          <span className="type-header text-fg-muted">{t('cores.capabilitiesLabel')}</span>
          <div className="flex flex-wrap gap-1.5">
            {capabilities.map((cap) => (
              <span
                key={cap.key}
                className={cn(
                  'inline-flex items-center gap-1 rounded-full border px-2.5 py-1 text-[0.75rem] font-medium',
                  cap.enabled
                    ? cap.key === 'l4'
                      ? 'border-series-orchid/40 bg-orchid-tint text-series-orchid'
                      : 'border-ok/35 bg-ok-tint text-ok'
                    : 'border-line-hairline bg-input text-fg-muted',
                )}
              >
                <span>{cap.label}</span>
                <span aria-hidden="true">{cap.enabled ? '✓' : '—'}</span>
              </span>
            ))}
          </div>
        </div>
      </div>

      <div className="flex flex-wrap items-end justify-between gap-3 border-t border-line-divider pt-3">
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          {roleNote ? <span className="type-meta text-fg-secondary">{roleNote}</span> : null}
          <span
            className={cn(
              'type-meta',
              statusLine.tone === 'crit'
                ? 'text-crit'
                : statusLine.tone === 'ok'
                  ? 'text-ok'
                  : 'text-fg-muted',
            )}
          >
            {statusLine.text}
          </span>
        </div>

        <Link
          to="/nodes"
          className="waygate-touch-target inline-flex h-8 shrink-0 items-center gap-1.5 rounded-full border border-btn-secondary-border bg-btn-secondary-bg px-3 text-[0.75rem] font-medium text-btn-secondary-text transition-[background-color,border-color] duration-150 hover:border-line-control-hover hover:bg-elevated-hover"
        >
          <span>{t('cores.viewNodes')}</span>
          <ArrowUpRight size={13} />
        </Link>
      </div>
    </article>
  );
}
