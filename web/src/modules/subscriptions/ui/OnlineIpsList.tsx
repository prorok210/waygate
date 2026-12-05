import { cn } from '@/common/cn';
import { Pill } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface OnlineIpsListProps {
  ips: readonly string[];
  maxVisible?: number;
  offlineLabel?: string;
  className?: string;
}

export function OnlineIpsList({ ips, maxVisible = 3, offlineLabel, className }: OnlineIpsListProps) {
  const { t } = useI18n();

  if (ips.length === 0) {
    return (
      <span className={cn('type-meta text-fg-muted', className)}>
        {offlineLabel ?? t('subscriptions.offline')}
      </span>
    );
  }

  const limit = Math.max(1, maxVisible);
  const visible = ips.slice(0, limit);
  const hidden = ips.slice(limit);

  return (
    <div data-testid="online-ips-list" className={cn('flex flex-wrap items-center gap-1.5', className)}>
      {visible.map((ip) => (
        <Pill
          key={ip}
          size="md"
          translate="no"
          data-testid="online-ip-chip"
          icon={<span className="size-1.5 rounded-full bg-series-teal" />}
          className="mono border-series-teal/30 bg-teal-tint px-2 text-series-teal"
        >
          {ip}
        </Pill>
      ))}
      {hidden.length > 0 ? (
        <Pill
          size="md"
          data-testid="online-ips-overflow"
          title={hidden.join(', ')}
          aria-label={t('subscriptions.onlineIpsOverflowAria', {
            count: hidden.length,
            ips: hidden.join(', '),
          })}
          className="mono border-line-hairline bg-input px-2 text-fg-secondary"
        >
          {`+${hidden.length}`}
        </Pill>
      ) : null}
    </div>
  );
}
