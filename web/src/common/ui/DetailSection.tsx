import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import { splitUtcTimestamp } from '@/common/format';
import { parseRouterTarget } from '@/common/router';
import { CopyableValue } from './CopyableValue';
import { InsetMiniTile } from './InsetMiniTile';
import { Pill } from './Pill';

export interface DetailSectionProps {
  title: string;
  count?: number;
  eyebrow?: string;
  action?: ReactNode;
  emptyMessage?: string;
  isEmpty?: boolean;
  ariaLabel?: string;
  testId?: string;
  className?: string;
  bodyClassName?: string;
  children?: ReactNode;
}

/**
 * Standardized read-only surface card used inside EntityDetailDrawer views.
 */
export function DetailSection({
  title,
  count,
  eyebrow,
  action,
  emptyMessage,
  isEmpty = false,
  ariaLabel,
  testId,
  className,
  bodyClassName,
  children,
}: DetailSectionProps) {
  return (
    <section
      aria-label={ariaLabel ?? title}
      data-testid={testId}
      className={cn('flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-4', className)}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <h3 className="type-heading truncate text-fg">{title}</h3>
          {count !== undefined ? (
            <Pill size="xs" className="mono border-transparent bg-capsule text-fg-secondary tabular-nums">
              {count}
            </Pill>
          ) : null}
        </div>
        {eyebrow || action ? (
          <div className="flex shrink-0 items-center gap-2">
            {eyebrow ? (
              <span className="mono text-[0.6875rem] font-semibold tracking-[0.06em] text-fg-muted uppercase">
                {eyebrow}
              </span>
            ) : null}
            {action}
          </div>
        ) : null}
      </div>

      {isEmpty && emptyMessage ? (
        <p className="type-meta text-fg-muted">{emptyMessage}</p>
      ) : (
        <div className={cn('flex flex-col', bodyClassName)}>{children}</div>
      )}
    </section>
  );
}

export interface DetailListProps {
  children: ReactNode;
  className?: string;
}

export function DetailList({ children, className }: DetailListProps) {
  return <dl className={cn('m-0 flex flex-col', className)}>{children}</dl>;
}

export interface DetailRowProps {
  label: string;
  value?: string | number | null;
  mono?: boolean;
  copyable?: boolean;
  copyDisplay?: string;
  copyLabel?: string;
  translateValue?: boolean;
  testId?: string;
  children?: ReactNode;
}

/**
 * Precision key-value specification row aligned with Waygate's read-only spec cards.
 */
export function DetailRow({
  label,
  value,
  mono = false,
  copyable = false,
  copyDisplay,
  copyLabel,
  translateValue,
  testId,
  children,
}: DetailRowProps) {
  const stringVal = value === null || value === undefined ? '' : String(value).trim();
  const resolvedTranslate = translateValue === false || mono || copyable ? 'no' : undefined;

  let content: ReactNode = children;
  if (content === undefined) {
    if (!stringVal) {
      content = <span className="type-mono-sm text-fg-muted">—</span>;
    } else if (copyable) {
      content = (
        <CopyableValue
          value={stringVal}
          display={copyDisplay}
          label={copyLabel ?? label}
          align="end"
          className="text-fg"
        />
      );
    } else {
      content = (
        <span
          translate={resolvedTranslate}
          className={cn(mono ? 'type-mono-sm tabular-nums text-fg' : 'text-[0.8125rem] text-fg')}
        >
          {stringVal}
        </span>
      );
    }
  }

  return (
    <div
      data-testid={testId}
      className="flex min-h-[36px] items-start justify-between gap-4 border-t border-line-divider py-2 first:border-t-0 first:pt-0 last:pb-0"
    >
      <dt className="shrink-0 pt-0.5 text-[0.8125rem] text-fg-secondary">{label}</dt>
      <dd className="m-0 flex min-w-0 flex-1 items-center justify-end text-right break-words [overflow-wrap:anywhere]">
        {content}
      </dd>
    </div>
  );
}

export interface DetailMetricGridProps {
  children: ReactNode;
  className?: string;
}

export function DetailMetricGrid({ children, className }: DetailMetricGridProps) {
  return <div className={cn('grid grid-cols-2 gap-2.5', className)}>{children}</div>;
}

export interface DetailTimestampTileProps {
  label: string;
  iso: string | null | undefined;
  fallback?: string;
  tone?: 'default' | 'ok' | 'warn' | 'crit';
  className?: string;
}

/**
 * Compact InsetMiniTile for UTC timestamps: splits YYYY-MM-DD and HH:MM:SS UTC across
 * value/secondary lines so dates never truncate in 2-column inspector grids or on mobile.
 */
export function DetailTimestampTile({
  label,
  iso,
  fallback = '—',
  tone = 'default',
  className,
}: DetailTimestampTileProps) {
  const parts = splitUtcTimestamp(iso, fallback);
  return (
    <InsetMiniTile
      label={label}
      value={parts.date}
      secondary={parts.time}
      tone={tone}
      className={className}
    />
  );
}

export interface DetailEntityLinkItem {
  key: string | number;
  title: string;
  subtitle?: string;
  icon?: ReactNode;
  badge?: ReactNode;
  to: string;
  ariaLabel?: string;
}

export interface DetailEntityLinkListProps {
  items: readonly DetailEntityLinkItem[];
  emptyMessage?: string;
  onNavigate?: () => void;
  className?: string;
}

export function DetailEntityLinkList({
  items,
  emptyMessage,
  onNavigate,
  className,
}: DetailEntityLinkListProps) {
  if (items.length === 0) {
    return emptyMessage ? <p className="type-meta text-fg-muted">{emptyMessage}</p> : null;
  }

  return (
    <ul className={cn('m-0 flex list-none flex-col gap-2 p-0', className)}>
      {items.map((item) => (
        <li key={item.key}>
          <Link
            {...parseRouterTarget(item.to)}
            title={item.ariaLabel}
            onClick={() => onNavigate?.()}
            className="waygate-touch-target group flex items-center justify-between gap-3 rounded-md border border-line-divider bg-input px-3 py-2.5 transition-colors hover:border-line-control-hover hover:bg-elevated focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
          >
            <div className="flex min-w-0 items-center gap-2.5">
              {item.icon ? (
                <span className="inline-flex shrink-0 items-center text-fg-muted" aria-hidden="true">
                  {item.icon}
                </span>
              ) : null}
              <div className="flex min-w-0 flex-col gap-0.5">
                <div className="flex flex-wrap items-center gap-2">
                  <span
                    translate="no"
                    className="type-table truncate font-medium text-fg group-hover:text-accent-signal"
                  >
                    {item.title}
                  </span>
                  {item.badge}
                </div>
                {item.subtitle ? (
                  <span translate="no" className="type-mono-sm truncate text-fg-secondary">
                    {item.subtitle}
                  </span>
                ) : null}
              </div>
            </div>
          </Link>
        </li>
      ))}
    </ul>
  );
}

export interface DetailCodeBlockProps {
  code: string;
  className?: string;
}

export function DetailCodeBlock({ code, className }: DetailCodeBlockProps) {
  return (
    <pre
      translate="no"
      className={cn(
        'type-mono-sm m-0 max-h-72 overflow-auto rounded-md border border-line-hairline bg-input p-3.5 text-fg',
        className,
      )}
    >
      <code>{code}</code>
    </pre>
  );
}
