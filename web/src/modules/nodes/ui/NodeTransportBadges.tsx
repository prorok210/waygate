import type { NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { Pill, PillLabel, Terminal } from '@/common/ui';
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
    const unconfiguredLabel = t('nodes.transport.unconfigured');
    return (
      <div
        data-testid="node-transport-badges"
        className={cn('inline-flex flex-wrap items-center gap-1.5', className)}
      >
        <Pill
          size="md"
          data-testid="node-transport-unconfigured"
          className="mono border-line-hairline bg-input text-fg-muted"
        >
          {unconfiguredLabel}
        </Pill>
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

  const l4Label = t('nodes.transport.l4Passthrough');
  const clientLabel = t('nodes.transport.client');
  const transitLabel = t('nodes.transport.transit');

  return (
    <div
      data-testid="node-transport-badges"
      className={cn('inline-flex flex-wrap items-center gap-1.5', className)}
    >
      {isHaproxy ? (
        <Pill
          size="md"
          data-testid="node-transport-l4"
          translate="no"
          icon={<L4PassthroughIcon />}
          className="mono border-line-hairline bg-input text-fg-secondary"
        >
          <PillLabel className="text-fg">{l4Label}</PillLabel>
        </Pill>
      ) : (
        <>
          <Pill
            size="md"
            data-testid="node-transport-client"
            title={`${t('nodes.addDrawer.clientTransport')}: ${client}`}
            icon={<ClientIngressIcon />}
            className={cn('mono', clientToneClass)}
          >
            <PillLabel className="font-sans font-medium">{clientLabel}</PillLabel>
            <PillLabel translate="no">{client}</PillLabel>
          </Pill>
          <Pill
            size="md"
            data-testid="node-transport-transit"
            title={`${t('nodes.addDrawer.transitTransport')}: ${transit}`}
            icon={<TransitRelayIcon />}
            className={cn('mono', transitToneClass)}
          >
            <PillLabel className="font-sans font-medium">{transitLabel}</PillLabel>
            <PillLabel translate="no" className={transit === 'vision' ? undefined : 'text-fg'}>
              {transit}
            </PillLabel>
          </Pill>
        </>
      )}

      {hasConfigOverride && node.config_mode ? (
        <Pill
          size="md"
          data-testid="node-config-override"
          title={`${t('nodes.configModes.ariaLabel')}: ${node.config_mode}`}
          icon={<Terminal size={11} className="opacity-80" />}
          className="mono gap-1 border-warn/35 bg-warn-tint px-2 text-warn"
        >
          <PillLabel translate="no">{node.config_mode}</PillLabel>
        </Pill>
      ) : null}
    </div>
  );
}
