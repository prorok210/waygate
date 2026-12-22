import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { CoreHaproxy, CoreSingbox, CoreXray, LiveDot, StatusBadge, StatusMuted } from '@/common/ui';
import { useI18n } from '@/i18n';
import { getNodeCoreStatus } from '../model/nodeValidation';

export interface NodeCoreStatusCellProps {
  node: Schemas['NodeDTO'];
  layout?: 'cell' | 'inline';
}

export function NodeCoreStatusCell({ node, layout = 'cell' }: NodeCoreStatusCellProps) {
  const { t } = useI18n();
  const coreStatus = getNodeCoreStatus(node);

  if (!coreStatus.configured) {
    if (layout === 'inline') {
      return (
        <StatusBadge
          tone="muted"
          icon={<StatusMuted size={14} />}
          label={t('nodes.coreStatus.notConfigured')}
          size="sm"
        />
      );
    }
    return (
      <span
        data-testid={`node-core-cell-${node.id}`}
        className="inline-flex items-center text-[0.75rem] font-medium whitespace-nowrap text-fg-muted"
      >
        {t('nodes.coreStatus.notConfigured')}
      </span>
    );
  }

  const coreShortName =
    coreStatus.coreType === 'xray'
      ? t('nodes.coreStatus.xrayShort')
      : coreStatus.coreType === 'haproxy'
        ? t('nodes.coreStatus.haproxyShort')
        : coreStatus.coreType === 'singbox'
          ? t('nodes.coreStatus.singboxShort')
          : coreStatus.coreType;

  const icon =
    coreStatus.coreType === 'haproxy' ? (
      <CoreHaproxy size={13} />
    ) : coreStatus.coreType === 'singbox' ? (
      <CoreSingbox size={13} />
    ) : (
      <CoreXray size={13} />
    );

  if (layout === 'inline') {
    const label =
      coreStatus.kind === 'xray_running'
        ? t('nodes.coreStatus.xrayRunning')
        : coreStatus.kind === 'xray_down'
          ? t('nodes.coreStatus.xrayDown')
          : coreStatus.kind === 'haproxy_running'
            ? t('nodes.coreStatus.haproxyRunning')
            : coreStatus.kind === 'haproxy_down'
              ? t('nodes.coreStatus.haproxyDown')
              : coreStatus.kind === 'singbox_running'
                ? t('nodes.coreStatus.singboxRunning')
                : coreStatus.kind === 'singbox_down'
                  ? t('nodes.coreStatus.singboxDown')
                  : coreStatus.running
                    ? t('nodes.coreStatus.otherRunning', { core: coreStatus.coreType })
                    : t('nodes.coreStatus.otherDown', { core: coreStatus.coreType });

    return <StatusBadge tone={coreStatus.tone} icon={icon} label={label} size="sm" />;
  }

  const coreTextClass =
    coreStatus.coreType === 'haproxy'
      ? 'text-series-orchid'
      : coreStatus.coreType === 'singbox'
        ? 'text-series-violet'
        : coreStatus.coreType === 'xray'
          ? 'text-series-teal'
          : 'text-info';
  const stateTone = coreStatus.running ? 'ok' : coreStatus.tone;
  const stateDotTone = stateTone === 'ok' ? 'ok' : stateTone === 'crit' ? 'crit' : 'muted';
  const stateTextClass =
    stateTone === 'ok' ? 'text-ok' : stateTone === 'crit' ? 'text-crit' : 'text-fg-secondary';

  return (
    <div
      data-testid={`node-core-cell-${node.id}`}
      className="inline-flex h-6 items-center gap-2 rounded-sm bg-capsule/80 px-2 whitespace-nowrap"
    >
      <span
        className={cn(
          'inline-flex items-center gap-1.5 text-[0.75rem] leading-none font-medium',
          coreTextClass,
        )}
      >
        {icon}
        <span>{coreShortName}</span>
      </span>
      <span aria-hidden="true" className="h-3 w-px bg-line-hairline" />
      <span
        data-testid={`node-core-state-${node.id}`}
        className={cn(
          'inline-flex items-center gap-1.5 text-[0.75rem] leading-none font-medium whitespace-nowrap',
          stateTextClass,
        )}
      >
        <LiveDot tone={stateDotTone} live={stateTone === 'ok'} size="sm" />
        <span>{coreStatus.running ? t('nodes.coreStatus.running') : t('nodes.coreStatus.down')}</span>
      </span>
    </div>
  );
}
