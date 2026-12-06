import { Pill, StatusCrit, StatusOk, StatusWarn } from '@/common/ui';
import { cn } from '@/common/cn';
import { useI18n } from '@/i18n';
import type { NodeMirrorSummary } from '../model/mirrorValidation';

export interface NodeMirrorIndicatorProps {
  summary?: NodeMirrorSummary;
}

export function NodeMirrorIndicator({ summary }: NodeMirrorIndicatorProps) {
  const { t } = useI18n();
  if (!summary || summary.total <= 0) {
    return null;
  }

  const hasError = summary.error > 0;
  const hasExpiring = summary.expiringSoon > 0;
  const hasDegraded = summary.degraded > 0 || summary.active < summary.total || hasExpiring;

  const toneClass = hasError
    ? 'border-crit/35 bg-crit-tint text-crit'
    : hasDegraded
      ? 'border-warn/35 bg-warn-tint text-warn'
      : 'border-ok/35 bg-ok-tint text-ok';

  const icon = hasError ? (
    <StatusCrit size={12} />
  ) : hasDegraded ? (
    <StatusWarn size={12} />
  ) : (
    <StatusOk size={12} />
  );

  return (
    <Pill
      size="sm"
      icon={icon}
      className={cn(toneClass, 'whitespace-nowrap')}
      aria-label={t('nodes.mirrorsCountBadgeAria', { active: summary.active, total: summary.total })}
      title={summary.urls.join('\n')}
      data-testid="node-mirror-indicator"
    >
      {t('nodes.mirrorsCountBadge', { active: summary.active, total: summary.total })}
    </Pill>
  );
}
