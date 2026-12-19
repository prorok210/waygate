import type { ChainDTO, SingboxInboundConfig } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, Chevron, HoverPopover, NavChains, Pill, Trash } from '@/common/ui';
import { useI18n } from '@/i18n';
import { isSingboxInboundUDP } from '../../model/singboxModel';
import { getProtocolToneClass } from '../../model/transportTone';

export const SINGBOX_INBOUNDS_GRID_COLS_CLASS =
  'lg:grid-cols-[minmax(130px,1.15fr)_104px_106px_minmax(155px,1.45fr)_minmax(135px,1.15fr)_minmax(115px,0.9fr)_56px]';

export interface SingboxInboundRowProps {
  inbound: SingboxInboundConfig;
  isStaged: boolean;
  effectiveSni: string;
  boundChains: readonly ChainDTO[];
  onEdit: () => void;
  onDelete: () => void;
}

function buildSecurityFlags(ib: SingboxInboundConfig, t: ReturnType<typeof useI18n>['t']): string[] {
  const flags: string[] = [];
  const secMode = ib.protocol === 'vless' ? (ib.security_mode || 'reality').toLowerCase() : 'tls';
  if (secMode === 'tls' && ib.tls_cert_source === 'managed_acme') {
    flags.push(t('nodes.coreTab.clientInboundsAcmeBadge'));
  }
  if (ib.protocol === 'hysteria2' && ib.obfs === 'salamander') flags.push('salamander');
  if (ib.protocol === 'tuic') {
    if (ib.congestion_control) flags.push(ib.congestion_control);
    if (ib.zero_rtt_handshake) flags.push('0-RTT');
  }
  if (ib.cdn_host?.trim()) flags.push(t('nodes.coreTab.clientInboundsCdnBadge'));
  if (ib.accept_proxy_protocol) flags.push(t('nodes.coreTab.clientInboundsProxyV2Badge'));
  return flags;
}

export function SingboxInboundRow({
  inbound,
  isStaged,
  effectiveSni,
  boundChains,
  onEdit,
  onDelete,
}: SingboxInboundRowProps) {
  const { t } = useI18n();
  const isBound = boundChains.length > 0;
  const isUdp = isSingboxInboundUDP(inbound.protocol);
  const secMode = inbound.protocol === 'vless' ? (inbound.security_mode || 'reality').toLowerCase() : 'tls';
  const securityLabel =
    secMode === 'tls'
      ? t('cores.xrayForm.securityModeTls')
      : secMode === 'none'
        ? t('cores.xrayForm.securityModeNone')
        : t('cores.xrayForm.securityModeReality');
  const securityFlags = buildSecurityFlags(inbound, t);
  const protoLabel =
    inbound.protocol === 'vless' && inbound.transport
      ? `${inbound.protocol} · ${inbound.transport}`
      : inbound.protocol;

  const deleteTooltip = isBound
    ? t('cores.xrayForm.inboundsDeleteBlockedTooltip', {
        chains: boundChains.map((c) => c.name).join(', '),
      })
    : t('cores.xrayForm.inboundsDeleteAction');

  return (
    <div
      data-testid={`singbox-inbound-row-${inbound.tag}`}
      className={cn(
        'group relative grid grid-cols-1 items-center gap-x-4 gap-y-2 px-4 py-3 transition-colors hover:bg-elevated-hover/35 lg:grid',
        SINGBOX_INBOUNDS_GRID_COLS_CLASS,
      )}
    >
      <button
        type="button"
        data-testid={`singbox-inbound-edit-${inbound.tag}`}
        aria-label={t('cores.xrayForm.inboundsEditRowAria', { tag: inbound.tag })}
        onClick={onEdit}
        className="absolute inset-0 z-0 cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-focus-ring"
      />

      <div className="pointer-events-none relative z-10 flex min-w-0 flex-col gap-0.5">
        <div className="flex flex-wrap items-center gap-1.5">
          <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
            {inbound.tag}
          </span>
          {isStaged ? (
            <Pill size="xs" className="border-transparent bg-warn-tint text-warn">
              {t('cores.xrayForm.inboundsDraftBadge')}
            </Pill>
          ) : null}
          {inbound.enabled === false ? (
            <Pill size="xs" className="border-transparent bg-muted-tint text-fg-muted">
              {t('cores.xrayForm.inboundsDisabledBadge')}
            </Pill>
          ) : null}
        </div>
        {inbound.label ? <span className="type-meta truncate text-fg-muted">{inbound.label}</span> : null}
      </div>

      <div className="pointer-events-none relative z-10 flex flex-wrap items-center gap-1.5">
        <span translate="no" className="type-mono-sm text-fg tabular-nums">
          :{inbound.port}
        </span>
        <Pill size="xs" translate="no" className="mono border-line-hairline bg-input text-fg-secondary">
          {isUdp ? 'UDP' : 'TCP'}
        </Pill>
        {inbound.protocol === 'hysteria2' && inbound.port_hopping ? (
          <Pill size="xs" translate="no" className="mono border-line-hairline bg-input text-fg-muted">
            {inbound.port_hopping}
          </Pill>
        ) : null}
      </div>

      <div className="pointer-events-none relative z-10 flex items-center">
        <Pill
          size="xs"
          translate="no"
          className={cn('mono border-transparent', getProtocolToneClass(inbound.protocol))}
        >
          {protoLabel}
        </Pill>
      </div>

      <div className="pointer-events-none relative z-10 flex min-w-0 flex-wrap items-center gap-1.5">
        <span
          className={cn(
            'text-[0.8125rem] whitespace-nowrap',
            secMode === 'none' ? 'font-medium text-warn' : 'text-fg',
          )}
        >
          {securityLabel}
        </span>
        {securityFlags.length > 0 ? (
          <span className="type-meta truncate text-fg-muted">· {securityFlags.join(' · ')}</span>
        ) : null}
      </div>

      <div className="pointer-events-none relative z-10 min-w-0">
        <span translate="no" className="type-mono-sm block truncate text-fg-secondary">
          {effectiveSni || '—'}
        </span>
      </div>

      <div
        className="pointer-events-none relative z-10 flex flex-wrap items-center gap-1.5 lg:justify-end"
        title={isBound ? boundChains.map((c) => c.name).join(', ') : undefined}
      >
        {!isBound ? (
          <span className="type-meta text-fg-muted">{t('nodes.coreTab.clientInboundsUnbound')}</span>
        ) : (
          <>
            {boundChains.slice(0, 2).map((chain) => (
              <span
                key={chain.id}
                className="waygate-pill inline-flex h-6 items-center gap-1.5 rounded-sm bg-accent-tint px-2 text-[0.75rem] leading-snug font-medium text-accent-signal"
              >
                <NavChains size={12} className="shrink-0 opacity-85" aria-hidden="true" />
                <span translate="no">{chain.name}</span>
              </span>
            ))}
            {boundChains.length > 2 ? (
              <Pill size="xs" className="mono border-transparent bg-capsule text-fg-secondary">
                +{boundChains.length - 2}
              </Pill>
            ) : null}
          </>
        )}
      </div>

      <div className="pointer-events-none relative z-10 flex items-center justify-end gap-1">
        {isBound ? (
          <div className="pointer-events-auto">
            <HoverPopover
              side="top"
              align="end"
              openDelay={80}
              closeDelay={120}
              contentClassName="min-w-[210px] max-w-[290px] p-2.5"
              contentTestId={`singbox-inbound-delete-${inbound.tag}-reason`}
              trigger={
                <button
                  type="button"
                  aria-disabled="true"
                  data-testid={`singbox-inbound-delete-${inbound.tag}`}
                  aria-label={`${t('cores.xrayForm.inboundsDeleteAction')} ${inbound.tag}`}
                  title={deleteTooltip}
                  className="waygate-touch-target inline-flex size-8 shrink-0 cursor-not-allowed items-center justify-center rounded-md border border-transparent bg-transparent text-fg-muted opacity-35 focus-visible:outline-2 focus-visible:outline-focus-ring"
                >
                  <Trash size={14} />
                </button>
              }
            >
              <div className="flex flex-col gap-1">
                <span className="type-meta font-semibold text-fg">
                  {t('cores.xrayForm.inboundsDeleteBlockedTitle')}
                </span>
                <p className="type-meta text-fg-secondary">{deleteTooltip}</p>
              </div>
            </HoverPopover>
          </div>
        ) : (
          <Button
            variant="danger-ghost"
            size="sm"
            className="pointer-events-auto size-8 p-0"
            data-testid={`singbox-inbound-delete-${inbound.tag}`}
            aria-label={`${t('cores.xrayForm.inboundsDeleteAction')} ${inbound.tag}`}
            title={deleteTooltip}
            onClick={onDelete}
          >
            <Trash size={14} />
          </Button>
        )}
        <Chevron
          direction="right"
          size={15}
          aria-hidden="true"
          className="hidden shrink-0 text-fg-muted transition-transform duration-150 group-hover:translate-x-0.5 group-hover:text-fg lg:block"
        />
      </div>
    </div>
  );
}
