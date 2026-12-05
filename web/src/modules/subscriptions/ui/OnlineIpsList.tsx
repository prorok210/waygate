import { cn } from '@/common/cn';
import { getPillLabelClass } from '@/common/ui';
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
        <span
          key={ip}
          translate="no"
          data-testid="online-ip-chip"
          className="waygate-pill mono inline-flex h-6 items-center gap-1.5 rounded-full border border-series-teal/30 bg-teal-tint px-2 text-[0.75rem] leading-none font-medium whitespace-nowrap text-series-teal"
        >
          <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-series-teal" />
          <span className={getPillLabelClass(ip)}>{ip}</span>
        </span>
      ))}
      {hidden.length > 0 ? (
        <span
          data-testid="online-ips-overflow"
          title={hidden.join(', ')}
          aria-label={t('subscriptions.onlineIpsOverflowAria', {
            count: hidden.length,
            ips: hidden.join(', '),
          })}
          className="waygate-pill mono inline-flex h-6 items-center rounded-full border border-line-hairline bg-input px-2 text-[0.75rem] leading-none font-medium whitespace-nowrap text-fg-secondary"
        >
          <span className="waygate-pill-label">+{hidden.length}</span>
        </span>
      ) : null}
    </div>
  );
}
