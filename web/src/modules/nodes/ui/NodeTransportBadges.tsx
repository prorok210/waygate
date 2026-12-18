import { cn } from '@/common/cn';
import { HoverPopover, PillLabel } from '@/common/ui';
import { useI18n, type TranslateFn } from '@/i18n';

import { isNodeCoreConfigured } from '../model/nodeValidation';
import {
  buildClientInboundDisplay,
  type NodeTransportBadgesNode,
  resolvePrimaryInboundPresence,
} from '../model/transportBadgesModel';
import { getProtocolToneClass } from '../model/transportTone';

function formatSecurityShort(mode: string | undefined, t: TranslateFn): string {
  if (mode === 'tls') return 'TLS';
  if (mode === 'none') return t('nodes.transport.securityNone');
  return 'REALITY';
}

export interface NodeTransportBadgesProps {
  node: NodeTransportBadgesNode;
  inline?: boolean;
  compact?: boolean;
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

function ProtocolPill({
  protocol,
  testId,
  title,
  interactive = false,
}: {
  protocol: string;
  testId?: string;
  title?: string;
  interactive?: boolean;
}) {
  return (
    <span
      data-testid={testId}
      translate="no"
      title={title}
      className={cn(
        'mono inline-flex h-5 max-w-[8rem] items-center rounded-sm px-1.5 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-opacity duration-150',
        getProtocolToneClass(protocol),
        interactive && 'group-hover/inbounds:opacity-90',
      )}
    >
      <PillLabel truncate className="min-w-0">
        {protocol}
      </PillLabel>
    </span>
  );
}

export function NodeTransportBadges({
  node,
  inline = false,
  compact = false,
  showPorts = false,
  className,
}: NodeTransportBadgesProps) {
  const { t } = useI18n();
  const coreConfigured = isNodeCoreConfigured(node);
  const { isHaproxy, isSingbox, hasPrimaryInbound, firstFallbackInbound, client } =
    resolvePrimaryInboundPresence(node);
  const coreTransitRaw = node.core_config?.transit_transport;
  const coreTransitPortRaw = node.core_config?.transit_port;
  const transit = isSingbox
    ? typeof coreTransitRaw === 'string' && coreTransitRaw.trim()
      ? coreTransitRaw.trim()
      : 'vision'
    : typeof coreTransitRaw === 'string' && coreTransitRaw.trim()
      ? coreTransitRaw.trim()
      : node.transit_transport || 'xhttp';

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

  const rawHaproxyPort = node.core_config?.default_listen_port;
  const haproxyListenPort =
    typeof rawHaproxyPort === 'number' && Number.isFinite(rawHaproxyPort) && rawHaproxyPort > 0
      ? Math.trunc(rawHaproxyPort)
      : 443;

  const { extraTransports, overflowCount, popoverInbounds } = buildClientInboundDisplay(
    client,
    node,
    compact,
    hasPrimaryInbound,
  );
  const hasMultipleInbounds = popoverInbounds.length > 1;
  const rawClientPort =
    isSingbox || !hasPrimaryInbound ? firstFallbackInbound?.listen_port : node.direct_port;
  const clientPort =
    showPorts && !hasMultipleInbounds && rawClientPort && rawClientPort > 0 ? rawClientPort : null;
  const rawTransitPort =
    typeof coreTransitPortRaw === 'number' && coreTransitPortRaw > 0 ? coreTransitPortRaw : node.transit_port;
  const transitPort = showPorts && rawTransitPort && rawTransitPort > 0 ? rawTransitPort : null;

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
        <>
          <span
            data-testid="node-transport-client"
            title={hasMultipleInbounds ? undefined : `${t('nodes.addDrawer.clientTransport')}: ${client}`}
            className={cn(
              'inline-flex min-h-5 items-center whitespace-nowrap',
              inline ? 'gap-2' : compact ? 'gap-1' : 'gap-1.5',
            )}
          >
            <span
              className={cn(
                'inline-flex items-center gap-1 text-[0.75rem] leading-none font-medium text-fg-secondary',
                !inline && (compact ? 'min-w-[3.125rem]' : 'min-w-[3.625rem]'),
              )}
            >
              <ClientIngressIcon />
              <span>{t('nodes.transport.client')}</span>
            </span>

            {hasMultipleInbounds ? (
              <HoverPopover
                side="bottom"
                align="start"
                openDelay={90}
                closeDelay={140}
                contentClassName="w-max min-w-[290px] max-w-[min(380px,calc(100vw-24px))] p-2.5"
                contentTestId="node-transport-extra-inbounds-popover"
                onContentClick={(e) => e.stopPropagation()}
                trigger={
                  <button
                    type="button"
                    data-testid="node-transport-extra-inbounds"
                    onClick={(e) => e.stopPropagation()}
                    className="group/inbounds inline-flex cursor-pointer items-center gap-1 rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
                  >
                    <span className="sr-only">{t('nodes.coreTab.clientInboundsTitle')}: </span>
                    <ProtocolPill protocol={client} testId="node-transport-client-value" interactive />
                    {extraTransports.map((proto) => (
                      <ProtocolPill key={proto} protocol={proto} interactive />
                    ))}
                    {overflowCount > 0 ? (
                      <span
                        data-testid="node-transport-extra-overflow"
                        translate="no"
                        className="mono inline-flex h-5 items-center rounded-sm bg-capsule px-1.5 text-[0.75rem] leading-none font-medium whitespace-nowrap text-fg-secondary transition-colors duration-150 group-hover/inbounds:bg-elevated group-hover/inbounds:text-fg"
                      >
                        <PillLabel>{`+${overflowCount}`}</PillLabel>
                      </span>
                    ) : null}
                  </button>
                }
              >
                <div className="mb-1.5 flex items-center justify-between gap-2 border-b border-line-divider pb-1.5">
                  <span className="type-header text-fg-secondary">
                    {t('nodes.coreTab.clientInboundsTitle')}
                  </span>
                  <span className="type-mono-sm text-fg-muted tabular-nums">{popoverInbounds.length}</span>
                </div>
                <div className="grid grid-cols-[minmax(0,1fr)_auto_auto_auto] items-center gap-x-3 gap-y-1.5 px-1 py-0.5 text-[0.75rem] leading-snug">
                  {popoverInbounds.map((ib) => {
                    const isPrimary = ib.is_default || ib.tag === '';
                    const key = isPrimary ? '__default__' : ib.tag;
                    return (
                      <div key={key} className="contents">
                        <div className="flex min-w-0 items-center gap-1.5">
                          <span
                            translate="no"
                            className="type-mono-sm max-w-[140px] truncate font-medium text-fg"
                          >
                            {isPrimary ? 'default' : ib.tag}
                          </span>
                          {isPrimary ? (
                            <span className="inline-flex h-4 shrink-0 items-center rounded-sm bg-elevated-hover px-1.5 text-[0.625rem] leading-none font-medium text-fg-secondary">
                              {t('nodes.coreTab.clientInboundsPrimaryBadge')}
                            </span>
                          ) : null}
                        </div>
                        <span
                          translate="no"
                          className={cn(
                            'mono inline-flex h-4.5 w-fit items-center justify-self-start rounded-sm px-1.5 text-[0.6875rem] leading-none font-medium whitespace-nowrap',
                            getProtocolToneClass(ib.transport),
                          )}
                        >
                          {ib.transport}
                        </span>
                        <span
                          translate="no"
                          className="type-meta justify-self-start text-[0.6875rem] whitespace-nowrap text-fg-muted"
                        >
                          {formatSecurityShort(ib.security_mode, t)}
                        </span>
                        <span
                          translate="no"
                          className="type-mono-sm justify-self-end whitespace-nowrap text-fg-secondary tabular-nums"
                        >
                          :{ib.listen_port}
                        </span>
                      </div>
                    );
                  })}
                </div>
              </HoverPopover>
            ) : client === '—' ? (
              <span data-testid="node-transport-client-value" className="type-mono-sm text-fg-muted">
                —
              </span>
            ) : (
              <ProtocolPill protocol={client} testId="node-transport-client-value" title={client} />
            )}

            {clientPort ? (
              <span translate="no" className="type-mono-sm text-fg-muted tabular-nums">
                :{clientPort}
              </span>
            ) : null}
          </span>

          <span
            data-testid="node-transport-transit"
            title={`${t('nodes.addDrawer.transitTransport')}: ${transit}`}
            className={cn(
              'inline-flex min-h-5 items-center whitespace-nowrap',
              inline ? 'gap-2' : compact ? 'gap-1' : 'gap-1.5',
            )}
          >
            <span
              className={cn(
                'inline-flex items-center gap-1 text-[0.75rem] leading-none font-medium text-fg-secondary',
                !inline && (compact ? 'min-w-[3.125rem]' : 'min-w-[3.625rem]'),
              )}
            >
              <TransitRelayIcon />
              <span>{t('nodes.transport.transit')}</span>
            </span>
            <ProtocolPill protocol={transit} testId="node-transport-transit-value" title={transit} />
            {transitPort ? (
              <span translate="no" className="type-mono-sm text-fg-muted tabular-nums">
                :{transitPort}
              </span>
            ) : null}
          </span>
        </>
      )}
    </div>
  );
}
