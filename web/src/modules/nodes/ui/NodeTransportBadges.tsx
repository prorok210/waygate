import type { NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { PillLabel, Terminal } from '@/common/ui';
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
      className="shrink-0 text-fg-muted"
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
      className="shrink-0 text-fg-muted"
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
      className="shrink-0 text-fg-muted"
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
      <div data-testid="node-transport-badges" className={cn('flex flex-col items-start gap-1', className)}>
        <span
          data-testid="node-transport-unconfigured"
          className="mono inline-flex h-5 items-center rounded-sm border border-line-hairline bg-input px-2 text-[0.75rem] leading-none font-medium whitespace-nowrap text-fg-muted"
        >
          <PillLabel>{unconfiguredLabel}</PillLabel>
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
      : 'border-line-hairline bg-input text-fg';

  const xrayRows = [
    {
      testId: 'node-transport-client',
      valueTestId: 'node-transport-client-value',
      title: `${t('nodes.addDrawer.clientTransport')}: ${client}`,
      label: t('nodes.transport.client'),
      value: client,
      icon: <ClientIngressIcon />,
      toneClass: clientToneClass,
    },
    {
      testId: 'node-transport-transit',
      valueTestId: 'node-transport-transit-value',
      title: `${t('nodes.addDrawer.transitTransport')}: ${transit}`,
      label: t('nodes.transport.transit'),
      value: transit,
      icon: <TransitRelayIcon />,
      toneClass: transitToneClass,
    },
  ] as const;

  return (
    <div data-testid="node-transport-badges" className={cn('flex flex-col items-start gap-1', className)}>
      {isHaproxy ? (
        <span
          data-testid="node-transport-l4"
          translate="no"
          className="mono inline-flex h-5 items-center gap-1.5 rounded-sm border border-line-hairline bg-input px-2 text-[0.75rem] leading-none font-medium whitespace-nowrap text-fg"
        >
          <L4PassthroughIcon />
          <PillLabel>{t('nodes.transport.l4Passthrough')}</PillLabel>
        </span>
      ) : (
        xrayRows.map((row) => (
          <span
            key={row.testId}
            data-testid={row.testId}
            title={row.title}
            className="inline-flex min-h-5 items-center gap-2 whitespace-nowrap"
          >
            <span className="inline-flex min-w-[4.25rem] items-center gap-1.5 text-[0.75rem] leading-none font-medium text-fg-secondary">
              {row.icon}
              <span>{row.label}</span>
            </span>
            <span
              data-testid={row.valueTestId}
              translate="no"
              title={row.value}
              className={cn(
                'mono inline-flex h-5 max-w-[8rem] items-center rounded-sm border px-1.5 text-[0.75rem] leading-none font-medium whitespace-nowrap',
                row.toneClass,
              )}
            >
              <PillLabel truncate className="min-w-0">
                {row.value}
              </PillLabel>
            </span>
          </span>
        ))
      )}

      {hasConfigOverride && node.config_mode ? (
        <span
          data-testid="node-config-override"
          title={`${t('nodes.configModes.ariaLabel')}: ${node.config_mode}`}
          className="mono inline-flex h-5 items-center gap-1.5 rounded-sm border border-warn/35 bg-warn-tint px-2 text-[0.75rem] leading-none font-medium whitespace-nowrap text-warn"
        >
          <Terminal size={11} className="shrink-0" aria-hidden="true" />
          <PillLabel translate="no">{node.config_mode}</PillLabel>
        </span>
      ) : null}
    </div>
  );
}
