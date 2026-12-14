import type { NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { PillLabel } from '@/common/ui';
import { useI18n } from '@/i18n';

import { isNodeCoreConfigured } from '../model/nodeValidation';

function getProtocolToneClass(protocol: string): string {
  switch (protocol) {
    case 'xhttp':
      return 'bg-accent-tint text-accent-signal';
    case 'vision':
      return 'bg-info-tint text-info';
    case 'ws':
      return 'bg-violet-tint text-series-violet';
    case 'grpc':
      return 'bg-orchid-tint text-series-orchid';
    case 'httpupgrade':
      return 'bg-teal-tint text-series-teal';
    default:
      return 'bg-capsule text-fg-secondary';
  }
}

export interface NodeTransportBadgesProps {
  node: Pick<
    NodeDTO,
    'core_type' | 'core_configured' | 'client_transport' | 'transit_transport' | 'config_mode'
  > &
    Partial<Pick<NodeDTO, 'direct_port' | 'transit_port' | 'core_config'>>;
  inline?: boolean;
  showPorts?: boolean;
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

export function NodeTransportBadges({
  node,
  inline = false,
  showPorts = false,
  className,
}: NodeTransportBadgesProps) {
  const { t } = useI18n();
  const coreConfigured = isNodeCoreConfigured(node);
  const isHaproxy = node.core_type === 'haproxy';
  const client = node.client_transport || 'xhttp';
  const transit = node.transit_transport || 'xhttp';

  if (!coreConfigured) {
    const unconfiguredLabel = t('nodes.transport.unconfigured');
    return (
      <div data-testid="node-transport-badges" className={cn('flex flex-col items-start', className)}>
        <span
          data-testid="node-transport-unconfigured"
          title={unconfiguredLabel}
          className="type-mono-sm text-fg-muted"
        >
          <span aria-hidden="true">—</span>
          <span className="sr-only">{unconfiguredLabel}</span>
        </span>
      </div>
    );
  }

  const clientToneClass = getProtocolToneClass(client);
  const transitToneClass = getProtocolToneClass(transit);

  const xrayRows = [
    {
      testId: 'node-transport-client',
      valueTestId: 'node-transport-client-value',
      title: `${t('nodes.addDrawer.clientTransport')}: ${client}`,
      label: t('nodes.transport.client'),
      value: client,
      port: showPorts && node.direct_port && node.direct_port > 0 ? node.direct_port : null,
      icon: <ClientIngressIcon />,
      toneClass: clientToneClass,
    },
    {
      testId: 'node-transport-transit',
      valueTestId: 'node-transport-transit-value',
      title: `${t('nodes.addDrawer.transitTransport')}: ${transit}`,
      label: t('nodes.transport.transit'),
      value: transit,
      port: showPorts && node.transit_port && node.transit_port > 0 ? node.transit_port : null,
      icon: <TransitRelayIcon />,
      toneClass: transitToneClass,
    },
  ] as const;

  const rawHaproxyPort = node.core_config?.default_listen_port;
  const haproxyListenPort =
    typeof rawHaproxyPort === 'number' && Number.isFinite(rawHaproxyPort) && rawHaproxyPort > 0
      ? Math.trunc(rawHaproxyPort)
      : 443;

  return (
    <div
      data-testid="node-transport-badges"
      className={cn(
        inline ? 'flex flex-wrap items-center gap-x-3 gap-y-1' : 'flex flex-col items-start gap-1',
        className,
      )}
    >
      {isHaproxy ? (
        <span className="inline-flex min-h-5 items-center gap-1.5 whitespace-nowrap">
          <span
            data-testid="node-transport-l4"
            translate="no"
            className="mono inline-flex h-5 items-center gap-1.5 rounded-sm bg-capsule px-2 text-[0.75rem] leading-none font-medium whitespace-nowrap text-fg-secondary"
          >
            <L4PassthroughIcon />
            <PillLabel>{t('nodes.transport.l4Passthrough')}</PillLabel>
          </span>
          {showPorts ? (
            <span translate="no" className="type-mono-sm text-fg-muted tabular-nums">
              :{haproxyListenPort}
            </span>
          ) : null}
        </span>
      ) : (
        xrayRows.map((row) => (
          <span
            key={row.testId}
            data-testid={row.testId}
            title={row.title}
            className="inline-flex min-h-5 items-center gap-1.5 whitespace-nowrap"
          >
            <span
              className={cn(
                'inline-flex items-center gap-1 text-[0.75rem] leading-none font-medium text-fg-secondary',
                !inline && 'min-w-[4.25rem]',
              )}
            >
              {row.icon}
              <span>{row.label}</span>
            </span>
            <span
              data-testid={row.valueTestId}
              translate="no"
              title={row.value}
              className={cn(
                'mono inline-flex h-5 max-w-[8rem] items-center rounded-sm px-1.5 text-[0.75rem] leading-none font-medium whitespace-nowrap',
                row.toneClass,
              )}
            >
              <PillLabel truncate className="min-w-0">
                {row.value}
              </PillLabel>
            </span>
            {row.port ? (
              <span translate="no" className="type-mono-sm text-fg-muted tabular-nums">
                :{row.port}
              </span>
            ) : null}
          </span>
        ))
      )}
    </div>
  );
}
