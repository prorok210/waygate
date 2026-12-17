import type { ChainDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, Chevron, HoverPopover, NavChains, Pill, Trash } from '@/common/ui';
import { useI18n } from '@/i18n';
import { getProtocolToneClass } from '../../model/transportTone';

export const EDITOR_INBOUNDS_GRID_COLS_CLASS =
  'lg:grid-cols-[minmax(135px,1.25fr)_72px_92px_minmax(125px,1.05fr)_minmax(140px,1.3fr)_minmax(135px,1.1fr)_56px]';

export interface XrayClientInboundRowProps {
  rowTestId: string;
  editTestId: string;
  deleteTestId: string;
  tag: string;
  label?: string;
  isPrimary?: boolean;
  isStaged: boolean;
  disabled?: boolean;
  port: number;
  transport: string;
  securityMode: string;
  sni: string;
  behindSniMux: boolean;
  cdnHost?: string;
  splitEnabled: boolean;
  acceptProxy: boolean;
  boundChains: readonly ChainDTO[];
  deleteDisabled: boolean;
  deleteReasonTitle?: string;
  deleteTooltip: string;
  deleteAriaLabel: string;
  onEdit: () => void;
  onDelete?: () => void;
}

export function XrayClientInboundRow({
  rowTestId,
  editTestId,
  deleteTestId,
  tag,
  label,
  isPrimary = false,
  isStaged,
  disabled = false,
  port,
  transport,
  securityMode,
  sni,
  behindSniMux,
  cdnHost,
  splitEnabled,
  acceptProxy,
  boundChains,
  deleteDisabled,
  deleteReasonTitle,
  deleteTooltip,
  deleteAriaLabel,
  onEdit,
  onDelete,
}: XrayClientInboundRowProps) {
  const { t } = useI18n();
  const isBound = boundChains.length > 0;
  const securityLabel =
    securityMode === 'tls'
      ? t('cores.xrayForm.securityModeTls')
      : securityMode === 'none'
        ? t('cores.xrayForm.securityModeNone')
        : t('cores.xrayForm.securityModeReality');

  const securityFlags: string[] = [];
  if (behindSniMux) securityFlags.push(t('nodes.coreTab.clientInboundsSniMuxBadge'));
  if (cdnHost) securityFlags.push(t('nodes.coreTab.clientInboundsCdnBadge'));
  if (transport === 'xhttp' && splitEnabled) securityFlags.push(t('nodes.coreTab.clientInboundsSplitBadge'));
  if (acceptProxy) securityFlags.push(t('nodes.coreTab.clientInboundsProxyV2Badge'));

  return (
    <div
      data-testid={rowTestId}
      className={cn(
        'group relative grid grid-cols-1 items-center gap-x-4 gap-y-2 px-4 py-3 transition-colors hover:bg-elevated-hover/35 lg:grid',
        EDITOR_INBOUNDS_GRID_COLS_CLASS,
      )}
    >
      <button
        type="button"
        data-testid={editTestId}
        aria-label={t('cores.xrayForm.inboundsEditRowAria', { tag })}
        onClick={onEdit}
        className="absolute inset-0 z-0 cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-focus-ring"
      />

      <div className="pointer-events-none relative z-10 flex min-w-0 flex-col gap-0.5">
        <div className="flex flex-wrap items-center gap-1.5">
          <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
            {tag}
          </span>
          {isPrimary ? (
            <Pill size="xs" className="border-transparent bg-elevated-hover text-fg-secondary">
              {t('cores.xrayForm.inboundsPrimaryBadge')}
            </Pill>
          ) : null}
          {isStaged ? (
            <Pill size="xs" className="border-transparent bg-warn-tint text-warn">
              {t('cores.xrayForm.inboundsDraftBadge')}
            </Pill>
          ) : null}
          {disabled ? (
            <Pill size="xs" className="border-transparent bg-muted-tint text-fg-muted">
              {t('cores.xrayForm.inboundsDisabledBadge')}
            </Pill>
          ) : null}
        </div>
        {label ? <span className="type-meta truncate text-fg-muted">{label}</span> : null}
      </div>

      <div className="pointer-events-none relative z-10 flex items-center gap-2 lg:block">
        <span translate="no" className="type-mono-sm text-fg tabular-nums">
          :{port}
        </span>
      </div>

      <div className="pointer-events-none relative z-10 flex items-center">
        <Pill
          size="xs"
          translate="no"
          className={cn('mono border-transparent', getProtocolToneClass(transport))}
        >
          {transport}
        </Pill>
      </div>

      <div className="pointer-events-none relative z-10 flex min-w-0 flex-wrap items-center gap-1.5">
        <span
          className={cn(
            'text-[0.8125rem] whitespace-nowrap',
            securityMode === 'none' ? 'font-medium text-warn' : 'text-fg',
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
          {sni || '—'}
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
        {deleteDisabled ? (
          <div className="pointer-events-auto">
            <HoverPopover
              side="top"
              align="end"
              openDelay={80}
              closeDelay={120}
              contentClassName="min-w-[210px] max-w-[290px] p-2.5"
              contentTestId={`${deleteTestId}-reason`}
              trigger={
                <button
                  type="button"
                  aria-disabled="true"
                  data-testid={deleteTestId}
                  aria-label={deleteAriaLabel}
                  title={deleteTooltip}
                  className="waygate-touch-target inline-flex size-8 shrink-0 cursor-not-allowed items-center justify-center rounded-md border border-transparent bg-transparent text-fg-muted opacity-35 focus-visible:outline-2 focus-visible:outline-focus-ring"
                >
                  <Trash size={14} />
                </button>
              }
            >
              <div className="flex flex-col gap-1">
                {deleteReasonTitle ? (
                  <span className="type-meta font-semibold text-fg">{deleteReasonTitle}</span>
                ) : null}
                <p className="type-meta text-fg-secondary">{deleteTooltip}</p>
              </div>
            </HoverPopover>
          </div>
        ) : (
          <Button
            variant="danger-ghost"
            size="sm"
            className="pointer-events-auto size-8 p-0"
            data-testid={deleteTestId}
            aria-label={deleteAriaLabel}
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
