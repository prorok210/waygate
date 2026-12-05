import { cn } from '@/common/cn';
import { HoverPopover } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface OnlineIpsListProps {
  ips: readonly string[];
  maxVisible?: number;
  offlineLabel?: string;
  className?: string;
}

function renderIpChip(ip: string) {
  return (
    <span
      key={ip}
      translate="no"
      data-testid="online-ip-chip"
      className="type-mono-sm inline-flex max-w-full items-center gap-1.5 rounded-full border border-series-teal/30 bg-teal-tint px-2 py-0.5 whitespace-nowrap text-series-teal"
    >
      <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-series-teal" />
      <span className="max-w-[180px] truncate">{ip}</span>
    </span>
  );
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

  if (hidden.length === 0) {
    return (
      <div data-testid="online-ips-list" className={cn('flex flex-col items-start gap-1', className)}>
        {visible.map(renderIpChip)}
      </div>
    );
  }

  return (
    <div
      data-testid="online-ips-list"
      className={cn('inline-flex max-w-full flex-col items-start', className)}
    >
      <HoverPopover
        openDelay={120}
        closeDelay={150}
        contentTestId="online-ips-popover"
        contentClassName="w-[260px] max-w-[calc(100vw-24px)]"
        onContentClick={(e) => e.stopPropagation()}
        trigger={
          <button
            type="button"
            data-testid="online-ips-trigger"
            onClick={(e) => e.stopPropagation()}
            className="group/online-ips flex max-w-full cursor-pointer flex-col items-start gap-1 rounded-md text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
          >
            <span className="sr-only">{t('subscriptions.columns.onlineIps')}: </span>
            {visible.map(renderIpChip)}
            <span
              data-testid="online-ips-overflow"
              className="type-mono-sm inline-flex items-center rounded-full border border-line-hairline bg-input px-2 py-0.5 whitespace-nowrap text-fg-secondary transition-[border-color,color] duration-150 ease-out group-hover/online-ips:border-line-control group-hover/online-ips:text-fg"
            >
              +{hidden.length}
            </span>
          </button>
        }
      >
        <div className="mb-1.5 flex items-center justify-between gap-2 border-b border-line-divider pb-1.5">
          <span className="type-header text-fg-secondary">{t('subscriptions.columns.onlineIps')}</span>
          <span className="type-mono-sm text-fg-muted">{ips.length}</span>
        </div>
        <ul
          tabIndex={ips.length > 6 ? 0 : undefined}
          className={cn(
            'flex flex-col gap-1',
            ips.length > 6 &&
              'max-h-60 overflow-y-auto rounded-sm focus-visible:outline-2 focus-visible:outline-focus-ring',
          )}
        >
          {ips.map((ip) => (
            <li
              key={ip}
              data-testid="online-ips-popover-item"
              className="flex items-center gap-2 rounded-sm px-2 py-1 hover:bg-elevated-hover"
            >
              <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-series-teal" />
              <span translate="no" className="type-mono-sm truncate text-series-teal">
                {ip}
              </span>
            </li>
          ))}
        </ul>
      </HoverPopover>
    </div>
  );
}
