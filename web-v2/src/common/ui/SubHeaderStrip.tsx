import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { cn } from '@/common/cn';

export interface BreadcrumbSegment {
  label: string;
  to?: string;
}

export interface SubContextItem {
  label: string;
  to: string;
  active: boolean;
}

export interface SubHeaderStripProps {
  breadcrumbs: BreadcrumbSegment[];
  title: string;
  freshness?: string;
  subContext?: {
    label?: string;
    items: SubContextItem[];
  };
  actions?: ReactNode;
  className?: string;
}

export function SubHeaderStrip({
  breadcrumbs,
  title,
  freshness,
  subContext,
  actions,
  className,
}: SubHeaderStripProps) {
  return (
    <div className={cn('mt-4 flex flex-col gap-3', className)}>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <nav aria-label="Breadcrumb" className="flex flex-wrap items-center gap-1.5 text-[0.75rem]">
          {breadcrumbs.map((crumb, idx) => (
            <span key={`${crumb.label}-${idx}`} className="inline-flex items-center gap-1.5">
              {idx > 0 ? (
                <span aria-hidden="true" className="text-line-control">
                  /
                </span>
              ) : null}
              {crumb.to ? (
                <Link to={crumb.to} className="type-meta text-fg-secondary hover:text-fg">
                  {crumb.label}
                </Link>
              ) : (
                <span className="type-meta text-fg-secondary">{crumb.label}</span>
              )}
            </span>
          ))}
        </nav>

        {subContext ? (
          <nav
            aria-label={subContext.label ?? 'Section views'}
            className="inline-flex max-w-full flex-wrap items-center gap-1 rounded-full border border-line-hairline bg-rail p-1"
          >
            {subContext.items.map((item) => (
              <Link
                key={item.to}
                to={item.to}
                aria-current={item.active ? 'page' : undefined}
                className={cn(
                  'waygate-touch-target inline-flex h-7 items-center rounded-full px-3 text-[0.75rem] font-medium whitespace-nowrap transition-[background-color,color] duration-150 ease-out',
                  item.active
                    ? 'waygate-pill-active border border-accent-signal/35 text-fg'
                    : 'text-fg-secondary hover:text-fg',
                )}
              >
                {item.label}
              </Link>
            ))}
          </nav>
        ) : null}
      </div>

      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="type-display text-fg">{title}</h1>
          {freshness ? <span className="type-meta text-fg-muted">{freshness}</span> : null}
        </div>

        {actions ? <div className="flex flex-wrap items-center gap-2">{actions}</div> : null}
      </div>
    </div>
  );
}
