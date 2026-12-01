import { CoreHaproxy, CoreXray, EgressBlackhole, GatewayHex } from '../../components/icons';
import { cn } from '../../lib/cn';
import type { ChainHopRole } from './graphValidation';

export interface HopCapsuleProps {
  hopIndex: number;
  kind: 'node' | 'gateway';
  role: ChainHopRole;
  name: string;
  coreOrProtocol: string;
  port: number | null;
  address: string;
  isBlackhole?: boolean;
  isDragging?: boolean;
  isDropTarget?: boolean;
  className?: string;
}

function getRolePillConfig(
  role: ChainHopRole,
  isBlackhole: boolean,
): {
  label: string;
  pillClass: string;
  showDot: boolean;
} {
  if (role === 'client_termination') {
    return {
      label: 'Client Termination · Billing',
      pillClass: 'bg-[#122C2D] text-[#4FD1C5]',
      showDot: true,
    };
  }
  if (role === 'entry_relay') {
    return {
      label: 'Entry Relay',
      pillClass: 'bg-[#1B1C26] text-[#A0A4B8]',
      showDot: false,
    };
  }
  return {
    label: isBlackhole ? 'Egress · Drop' : 'Egress',
    pillClass: 'bg-[#1B1C26] text-[#A0A4B8]',
    showDot: false,
  };
}

export function HopCapsule({
  hopIndex,
  kind,
  role,
  name,
  coreOrProtocol,
  port,
  address,
  isBlackhole = false,
  isDragging = false,
  isDropTarget = false,
  className,
}: HopCapsuleProps) {
  const isTerminating = role === 'client_termination';
  const isHaproxy = kind === 'node' && coreOrProtocol.toLowerCase() === 'haproxy';
  const rolePill = getRolePillConfig(role, isBlackhole);

  if (isDropTarget) {
    return (
      <div
        data-testid={`hop-drop-slot-${hopIndex}`}
        className={cn(
          'flex h-full w-full flex-col items-center justify-center gap-1 rounded-[12px] border-[1.5px] border-dashed border-[#9D86FF] bg-[rgba(123,97,255,0.14)] px-3 py-2 text-center',
          className,
        )}
      >
        <span className="type-mono-sm text-[#9D86FF] uppercase">DROP TARGET · POSITION {hopIndex}</span>
        <span className="type-meta text-[#A0A4B8]">{rolePill.label}</span>
      </div>
    );
  }

  const iconNode = isBlackhole ? (
    <EgressBlackhole size={15} className="shrink-0 text-[#A0A4B8]" />
  ) : kind === 'gateway' ? (
    <GatewayHex size={15} className="shrink-0 text-[#D67BE8]" />
  ) : isHaproxy ? (
    <CoreHaproxy size={15} className="shrink-0 text-[#D67BE8]" />
  ) : (
    <CoreXray size={15} className="shrink-0 text-[#4FD1C5]" />
  );

  const metaColorClass =
    kind === 'gateway' || isHaproxy ? 'text-[#D67BE8]' : isBlackhole ? 'text-[#A0A4B8]' : 'text-[#4FD1C5]';

  const portLabel = port !== null && port > 0 ? `:${port}` : ':auto';

  return (
    <div
      data-testid={`hop-capsule-${hopIndex}`}
      data-role={role}
      data-terminating={isTerminating ? 'true' : 'false'}
      className={cn(
        'waygate-capsule relative flex h-full w-full flex-col justify-between overflow-hidden rounded-[12px] border bg-[#13131D] px-3 py-2',
        isDragging
          ? 'scale-[1.02] border-[#9D86FF] bg-[#171721] opacity-95 shadow-[0_16px_40px_rgba(0,0,0,0.68)]'
          : 'border-white/8 transition-[border-color] duration-150 ease-out hover:border-white/14',
        className,
      )}
    >
      {isTerminating ? (
        <span
          aria-hidden="true"
          data-testid="terminating-top-accent"
          className="absolute inset-x-0 top-0 h-[2px] bg-[#4FD1C5]"
        />
      ) : null}

      <div className="flex items-center justify-between gap-1.5">
        <span
          className={cn(
            'inline-flex max-w-full items-center gap-1.5 rounded-full px-2 py-0.5 text-[0.6875rem] font-medium whitespace-nowrap',
            rolePill.pillClass,
          )}
        >
          {rolePill.showDot ? (
            <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-[#4FD1C5]" />
          ) : null}
          <span className="truncate">{rolePill.label}</span>
        </span>
      </div>

      <div className="flex min-w-0 items-center gap-1.5">
        <span aria-hidden="true" className="inline-flex shrink-0 items-center">
          {iconNode}
        </span>
        <span translate="no" className="type-table truncate font-semibold text-[#F8FAFC]">
          {name}
        </span>
      </div>

      <div className="flex min-w-0 flex-col gap-0.5 text-[0.75rem]">
        <span translate="no" className={cn('type-mono-sm truncate', metaColorClass)}>
          {coreOrProtocol} · {portLabel}
        </span>
        <span translate="no" className="type-mono-sm truncate text-[#8B8FA3]">
          {address || '—'}
        </span>
      </div>
    </div>
  );
}
