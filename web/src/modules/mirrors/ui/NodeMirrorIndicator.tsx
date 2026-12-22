import { Mirror, Pill } from '@/common/ui';
import { cn } from '@/common/cn';
import { useI18n, usePlural } from '@/i18n';
import type { NodeMirrorSummary } from '../model/mirrorValidation';

export interface NodeMirrorIndicatorProps {
  summary?: NodeMirrorSummary;
}

export function NodeMirrorIndicator({ summary }: NodeMirrorIndicatorProps) {
  const { t } = useI18n();
  const plural = usePlural();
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

  return (
    <Pill
      size="sm"
      icon={<Mirror size={12} />}
      className={cn(toneClass, 'whitespace-nowrap')}
      aria-label={plural(
        summary.active,
        {
          one: t('nodes.mirrorsCountBadgeAriaOne'),
          few: t('nodes.mirrorsCountBadgeAriaFew'),
          many: t('nodes.mirrorsCountBadgeAria'),
          other: t('nodes.mirrorsCountBadgeAria'),
        },
        { active: summary.active, total: summary.total },
      )}
      title={summary.urls.join('\n')}
      data-testid="node-mirror-indicator"
    >
      {t('nodes.mirrorsCountBadge', { active: summary.active, total: summary.total })}
    </Pill>
  );
}
