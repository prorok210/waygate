import type { NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { CoreHaproxy, CoreXray, LiveDot, StatusBadge, StatusMuted } from '@/common/ui';
import { useI18n } from '@/i18n';
import { getNodeCoreStatus } from '../model/nodeValidation';

export interface NodeCoreStatusCellProps {
  node: NodeDTO;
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
        className="inline-flex items-center gap-1.5 text-[0.75rem] font-medium whitespace-nowrap text-fg-muted"
      >
        <LiveDot tone="muted" live={false} size="sm" />
        <span>{t('nodes.coreStatus.notConfigured')}</span>
      </span>
    );
  }

  const coreShortName =
    coreStatus.coreType === 'xray'
      ? t('nodes.coreStatus.xrayShort')
      : coreStatus.coreType === 'haproxy'
        ? t('nodes.coreStatus.haproxyShort')
        : coreStatus.coreType;

  const icon = coreStatus.coreType === 'haproxy' ? <CoreHaproxy size={13} /> : <CoreXray size={13} />;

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
              : coreStatus.running
                ? t('nodes.coreStatus.otherRunning', { core: coreStatus.coreType })
                : t('nodes.coreStatus.otherDown', { core: coreStatus.coreType });

    return <StatusBadge tone={coreStatus.tone} icon={icon} label={label} size="sm" />;
  }

  const coreTone =
    coreStatus.coreType === 'haproxy' ? 'orchid' : coreStatus.coreType === 'xray' ? 'teal' : 'info';
  const stateTone = coreStatus.running ? 'ok' : coreStatus.tone;
  const stateDotTone = stateTone === 'ok' ? 'ok' : stateTone === 'crit' ? 'crit' : 'muted';
  const stateTextClass =
    stateTone === 'ok' ? 'text-ok' : stateTone === 'crit' ? 'text-crit' : 'text-fg-secondary';

  return (
    <div data-testid={`node-core-cell-${node.id}`} className="flex flex-col items-start gap-1">
      <StatusBadge tone={coreTone} icon={icon} label={coreShortName} size="sm" />
      <span
        data-testid={`node-core-state-${node.id}`}
        className={cn(
          'inline-flex items-center gap-1.5 pl-0.5 text-[0.75rem] leading-tight font-medium whitespace-nowrap',
          stateTextClass,
        )}
      >
        <LiveDot tone={stateDotTone} live={stateTone === 'ok'} size="sm" />
        <span>{coreStatus.running ? t('nodes.coreStatus.running') : t('nodes.coreStatus.down')}</span>
      </span>
    </div>
  );
}
