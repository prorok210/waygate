import { cn } from '@/common/cn';
import { CoreHaproxy, CoreSingbox, CoreXray, EgressBlackhole, GatewayHex, Pill } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { ChainHopRole } from '../model/chainDraft';
import { DEFAULT_PUBLIC_PORT, formatChainEntryPortSummary } from '../model/chainEntryPort';

export interface HopCapsuleProps {
  hopIndex: number;
  kind: 'node' | 'gateway';
  role: ChainHopRole;
  name: string;
  coreOrProtocol: string;
  port: number | null;
  isDefaultPort?: boolean;
  address: string;
  isBlackhole?: boolean;
  isDragging?: boolean;
  isDropTarget?: boolean;
  className?: string;
}

export function HopCapsule({
  hopIndex,
  kind,
  role,
  name,
  coreOrProtocol,
  port,
  isDefaultPort = false,
  address,
  isBlackhole = false,
  isDragging = false,
  isDropTarget = false,
  className,
}: HopCapsuleProps) {
  const { t } = useI18n();
  const isTerminating = role === 'client_termination';
  const coreLower = coreOrProtocol.toLowerCase();
  const isHaproxy = kind === 'node' && coreLower === 'haproxy';
  const isSingbox = kind === 'node' && coreLower === 'singbox';

  const roleLabel =
    role === 'client_termination'
      ? t('chains.clientTerminationBilling')
      : role === 'entry_relay'
        ? t('chains.entryRelay')
        : isBlackhole
          ? t('chains.egressDropRole')
          : t('chains.egressRole');

  const rolePillClass = isTerminating ? 'bg-teal-tint text-series-teal' : 'bg-muted-tint text-fg-secondary';

  if (isDropTarget) {
    return (
      <div
        data-testid={`hop-drop-slot-${hopIndex}`}
        className={cn(
          'flex h-full w-full flex-col items-center justify-center gap-1 rounded-md border-[1.5px] border-dashed border-accent-signal bg-accent-tint px-3 py-2 text-center',
          className,
        )}
      >
        <span className="type-mono-sm text-accent-signal uppercase">
          {t('chains.dropTargetPosition', { index: hopIndex })}
        </span>
        <span className="type-meta text-fg-secondary">{roleLabel}</span>
      </div>
    );
  }

  const iconNode = isBlackhole ? (
    <EgressBlackhole size={15} className="shrink-0 text-fg-secondary" />
  ) : kind === 'gateway' ? (
    <GatewayHex size={15} className="shrink-0 text-series-orchid" />
  ) : isHaproxy ? (
    <CoreHaproxy size={15} className="shrink-0 text-series-orchid" />
  ) : isSingbox ? (
    <CoreSingbox size={15} className="shrink-0 text-series-violet" />
  ) : (
    <CoreXray size={15} className="shrink-0 text-series-teal" />
  );

  const metaColorClass =
    kind === 'gateway' || isHaproxy
      ? 'text-series-orchid'
      : isSingbox
        ? 'text-series-violet'
        : isBlackhole
          ? 'text-fg-secondary'
          : 'text-series-teal';

  const defaultTag = t('chains.entryPortDefaultTag');
  const portLabel =
    port !== null && port > 0
      ? formatChainEntryPortSummary({ port, isDefault: isDefaultPort }, defaultTag)
      : port === 0
        ? formatChainEntryPortSummary({ port: DEFAULT_PUBLIC_PORT, isDefault: true }, defaultTag)
        : null;

  return (
    <div
      data-testid={`hop-capsule-${hopIndex}`}
      data-role={role}
      data-terminating={isTerminating ? 'true' : 'false'}
      className={cn(
        'waygate-capsule relative flex h-full w-full flex-col justify-between overflow-hidden rounded-md border bg-capsule px-3 py-2',
        isDragging
          ? 'scale-[1.02] border-accent-signal bg-elevated opacity-95 shadow-overlay'
          : 'border-line-hairline transition-[border-color] duration-150 ease-out hover:border-line-rim',
        className,
      )}
    >
      {isTerminating ? (
        <span
          aria-hidden="true"
          data-testid="terminating-top-accent"
          className="absolute inset-x-0 top-0 h-[2px] bg-series-teal"
        />
      ) : null}

      <div className="flex items-center justify-between gap-1.5">
        <Pill
          size="xs"
          truncate
          icon={
            isTerminating ? (
              <span aria-hidden="true" className="size-1.5 rounded-full bg-series-teal" />
            ) : undefined
          }
          className={cn('gap-1.5 border-transparent', rolePillClass)}
        >
          {roleLabel}
        </Pill>
      </div>

      <div className="flex min-w-0 items-center gap-1.5">
        <span aria-hidden="true" className="inline-flex shrink-0 items-center">
          {iconNode}
        </span>
        <span translate="no" className="type-table truncate font-semibold text-fg">
          {name}
        </span>
      </div>

      <div className="flex min-w-0 flex-col gap-0.5 text-[0.75rem]">
        <span translate="no" className={cn('type-mono-sm truncate', metaColorClass)}>
          {portLabel ? `${coreOrProtocol} · ${portLabel}` : coreOrProtocol}
        </span>
        <span translate="no" className="type-mono-sm truncate text-fg-muted">
          {address || '—'}
        </span>
      </div>
    </div>
  );
}
