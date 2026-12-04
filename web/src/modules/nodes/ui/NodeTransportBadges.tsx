import type { NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { Terminal } from '@/common/ui';
import { useI18n } from '@/i18n';

import { isNodeCoreConfigured } from '../model/nodeValidation';

export interface NodeTransportBadgesProps {
  node: Pick<
    NodeDTO,
    'core_type' | 'core_configured' | 'client_transport' | 'transit_transport' | 'config_mode'
  >;
  className?: string;
}

function ClientIngressIcon() {
  return (
    <svg
      width={12}
      height={12}
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.6}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className="shrink-0 opacity-80"
    >
      <path d="M2.5 8H11" />
      <path d="M8.2 5.2L11 8L8.2 10.8" />
      <path d="M13.5 3.5V12.5" />
    </svg>
  );
}

function TransitRelayIcon() {
  return (
    <svg
      width={12}
      height={12}
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.6}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className="shrink-0 opacity-80"
    >
      <circle cx="3.5" cy="8" r="1.5" />
      <circle cx="12.5" cy="8" r="1.5" />
      <path d="M5 8H11" />
    </svg>
  );
}

function L4PassthroughIcon() {
  return (
    <svg
      width={12}
      height={12}
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.6}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className="shrink-0 opacity-80"
    >
      <path d="M2.5 5H13.5" />
      <path d="M11 2.8L13.5 5L11 7.2" />
      <path d="M2.5 11H13.5" />
      <path d="M11 8.8L13.5 11L11 13.2" />
    </svg>
  );
}

export function NodeTransportBadges({ node, className }: NodeTransportBadgesProps) {
  const { t } = useI18n();
  const coreConfigured = isNodeCoreConfigured(node);
  const isHaproxy = node.core_type === 'haproxy';
  const client = node.client_transport || 'xhttp';
  const transit = node.transit_transport || 'xhttp';
  const hasConfigOverride = coreConfigured && Boolean(node.config_mode && node.config_mode !== 'managed');

  if (!coreConfigured) {
    return (
      <div
        data-testid="node-transport-badges"
        className={cn('inline-flex flex-wrap items-center gap-1.5', className)}
      >
        <span
          data-testid="node-transport-unconfigured"
          className="waygate-pill type-mono-sm inline-flex h-6 items-center gap-1.5 rounded-full border border-line-hairline bg-input px-2.5 whitespace-nowrap text-fg-muted"
        >
          <span>{t('nodes.transport.unconfigured')}</span>
        </span>
      </div>
    );
  }

  const clientToneClass =
    client === 'vision'
      ? 'border-info/35 bg-info-tint text-info'
      : client === 'xhttp'
        ? 'border-accent-signal/35 bg-violet-tint text-accent-signal'
        : 'border-series-teal/35 bg-teal-tint text-series-teal';

  const transitToneClass =
    transit === 'vision'
      ? 'border-series-orchid/35 bg-orchid-tint text-series-orchid'
      : 'border-line-hairline bg-input text-fg-secondary';

  return (
    <div
      data-testid="node-transport-badges"
      className={cn('inline-flex flex-wrap items-center gap-1.5', className)}
    >
      {isHaproxy ? (
        <span
          data-testid="node-transport-l4"
          translate="no"
          className="waygate-pill type-mono-sm inline-flex h-6 items-center gap-1.5 rounded-full border border-line-hairline bg-input px-2.5 whitespace-nowrap text-fg-secondary"
        >
          <L4PassthroughIcon />
          <span className="text-fg">{t('nodes.transport.l4Passthrough')}</span>
        </span>
      ) : (
        <>
          <span
            data-testid="node-transport-client"
            title={`${t('nodes.addDrawer.clientTransport')}: ${client}`}
            className={cn(
              'waygate-pill type-mono-sm inline-flex h-6 items-center gap-1.5 rounded-full border px-2.5 whitespace-nowrap',
              clientToneClass,
            )}
          >
            <ClientIngressIcon />
            <span className="font-sans font-medium">{t('nodes.transport.client')}</span>
            <span translate="no">{client}</span>
          </span>
          <span
            data-testid="node-transport-transit"
            title={`${t('nodes.addDrawer.transitTransport')}: ${transit}`}
            className={cn(
              'waygate-pill type-mono-sm inline-flex h-6 items-center gap-1.5 rounded-full border px-2.5 whitespace-nowrap',
              transitToneClass,
            )}
          >
            <TransitRelayIcon />
            <span className="font-sans font-medium">{t('nodes.transport.transit')}</span>
            <span translate="no" className={transit === 'vision' ? undefined : 'text-fg'}>
              {transit}
            </span>
          </span>
        </>
      )}

      {hasConfigOverride ? (
        <span
          data-testid="node-config-override"
          title={`${t('nodes.configModes.ariaLabel')}: ${node.config_mode}`}
          className="waygate-pill type-mono-sm inline-flex h-6 items-center gap-1 rounded-full border border-warn/35 bg-warn-tint px-2 whitespace-nowrap text-warn"
        >
          <Terminal size={11} className="shrink-0 opacity-80" aria-hidden="true" />
          <span translate="no">{node.config_mode}</span>
        </span>
      ) : null}
    </div>
  );
}
