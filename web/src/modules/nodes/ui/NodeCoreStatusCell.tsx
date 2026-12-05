import type { NodeDTO } from '@/api/types';
import { CoreHaproxy, CoreXray, StatusBadge, StatusMuted, getPillLabelClass } from '@/common/ui';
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
    return (
      <StatusBadge
        tone="muted"
        icon={<StatusMuted size={14} />}
        label={t('nodes.coreStatus.notConfigured')}
        size="sm"
      />
    );
  }

  const coreShortName =
    coreStatus.coreType === 'xray'
      ? t('nodes.coreStatus.xrayShort')
      : coreStatus.coreType === 'haproxy'
        ? t('nodes.coreStatus.haproxyShort')
        : coreStatus.coreType;

  const icon = coreStatus.coreType === 'haproxy' ? <CoreHaproxy size={14} /> : <CoreXray size={14} />;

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

  return (
    <div className="flex flex-col items-start gap-1">
      <span className="inline-flex items-center gap-1.5 text-[0.8125rem] leading-none font-medium whitespace-nowrap text-fg">
        <span
          className={coreStatus.coreType === 'haproxy' ? 'text-series-orchid' : 'text-series-teal'}
          aria-hidden="true"
        >
          {icon}
        </span>
        <span className={getPillLabelClass(coreShortName)}>{coreShortName}</span>
      </span>
      <StatusBadge
        tone={coreStatus.running ? 'ok' : coreStatus.tone}
        label={coreStatus.running ? t('nodes.coreStatus.running') : t('nodes.coreStatus.down')}
        size="sm"
      />
    </div>
  );
}
