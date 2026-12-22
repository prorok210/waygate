import type { Schemas } from '@/api/types';
import { StatusBadge, type StatusTone } from '@/common/ui';
import { useI18n } from '@/i18n';

const TONE_BY_STATUS: Record<Schemas['MirrorStatus'], StatusTone> = {
  active: 'ok',
  provisioning: 'info',
  degraded: 'warn',
  error: 'crit',
  disabled: 'muted',
};

export interface MirrorStatusBadgeProps {
  status: Schemas['MirrorStatus'];
  size?: 'sm' | 'md';
}

export function MirrorStatusBadge({ status, size = 'sm' }: MirrorStatusBadgeProps) {
  const { t } = useI18n();
  const tone = TONE_BY_STATUS[status] ?? 'muted';
  return <StatusBadge tone={tone} label={t(`mirrors.status.${status}`)} size={size} />;
}
