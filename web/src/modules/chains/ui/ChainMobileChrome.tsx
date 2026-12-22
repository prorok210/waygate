import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { EgressBlackhole, GatewayHex, Pill, StatusCrit, StatusOk } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { CanvasEdgeView } from '../model/canvasProbeView';
import { type InlineProbeState, stateToDataAttr } from '../model/probeStates';

export function MobileEdgeConnector({ edgeView }: { edgeView: CanvasEdgeView }) {
  return (
    <div className="flex flex-col items-center gap-1 py-0.5" aria-hidden="true">
      <div className="h-3 w-px bg-line-control" />
      {edgeView.label ? (
        <Pill size="xs" className={cn('mono', edgeView.pillClass)}>
          {edgeView.label}
        </Pill>
      ) : null}
      {edgeView.errorText ? (
        <span className="type-meta max-w-full break-words text-center text-crit">{edgeView.errorText}</span>
      ) : null}
      <div className="h-3 w-px bg-line-control" />
    </div>
  );
}

export function MobileEntryCard({
  entryDisplay,
  entryTooltip,
  entryIsDefault,
}: {
  entryDisplay: string;
  entryTooltip: string;
  entryIsDefault: boolean;
}) {
  const { t } = useI18n();
  return (
    <div
      data-testid="canvas-entry-node"
      title={entryTooltip}
      className="flex items-center justify-between gap-2 rounded-md border border-line-rim bg-capsule px-3.5 py-2.5"
    >
      <span className="type-header text-fg-muted">{t('chains.entryHopBadge')}</span>
      <div className="flex items-center gap-1.5">
        <span translate="no" className="type-mono-sm font-semibold text-fg">
          {t('chains.clientsEntry', { port: entryDisplay })}
        </span>
        {entryIsDefault ? (
          <span className="type-meta text-fg-muted">({t('chains.entryPortDefaultTag')})</span>
        ) : null}
      </div>
    </div>
  );
}

export function MobileEgressCard({
  egressMode,
  egressNodeState,
  egressLabel,
  egressIp,
}: {
  egressMode: Schemas['ChainEgressMode'];
  egressNodeState: InlineProbeState;
  egressLabel: string;
  egressIp?: string;
}) {
  return (
    <div
      data-testid="canvas-egress-node"
      data-probe-state={stateToDataAttr(egressNodeState)}
      className={cn(
        'flex items-center justify-between gap-2 rounded-md border px-3.5 py-2.5',
        egressMode === 'blackhole'
          ? 'border-line-rim bg-muted-tint text-fg-secondary'
          : egressNodeState === 'fail'
            ? 'border-crit bg-crit-tint text-crit'
            : egressNodeState === 'degraded'
              ? 'border-warn/50 bg-warn-tint text-warn'
              : egressNodeState === 'skipped-fail'
                ? 'border-line-hairline bg-capsule text-fg-muted opacity-75'
                : 'border-ok/45 bg-ok-tint text-ok',
      )}
    >
      <div className="flex min-w-0 items-center gap-2">
        {egressMode === 'blackhole' ? (
          <EgressBlackhole size={15} className="shrink-0" />
        ) : egressNodeState === 'fail' ? (
          <StatusCrit size={15} className="shrink-0" />
        ) : egressMode === 'gateway' ? (
          <GatewayHex size={15} className="shrink-0" />
        ) : egressNodeState === 'skipped-fail' ? null : (
          <StatusOk size={15} className="shrink-0" />
        )}
        <span translate="no" className="type-table truncate font-semibold">
          {egressLabel}
        </span>
      </div>
      {egressIp ? (
        <span translate="no" className="type-mono-sm shrink-0 text-fg-secondary">
          {egressIp}
        </span>
      ) : null}
    </div>
  );
}
