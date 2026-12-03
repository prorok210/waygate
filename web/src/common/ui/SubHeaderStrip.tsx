import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import { parseRouterTarget } from '@/common/router';

export interface BreadcrumbSegment {
  label: string;
  to?: string;
}

export interface SubHeaderStripProps {
  breadcrumbs?: BreadcrumbSegment[];
  title: string;
  freshness?: string;
  actions?: ReactNode;
  className?: string;
}

export function SubHeaderStrip({
  breadcrumbs = [],
  title,
  freshness,
  actions,
  className,
}: SubHeaderStripProps) {
  return (
    <div className={cn('mt-4 flex flex-col gap-3', className)}>
      {breadcrumbs.length > 0 ? (
        <nav aria-label="Breadcrumb" className="flex flex-wrap items-center gap-1.5 text-[0.75rem]">
          {breadcrumbs.map((crumb, idx) => (
            <span key={`${crumb.label}-${idx}`} className="inline-flex items-center gap-1.5">
              {idx > 0 ? (
                <span aria-hidden="true" className="text-line-control">
                  /
                </span>
              ) : null}
              {crumb.to ? (
                <Link {...parseRouterTarget(crumb.to)} className="type-meta text-fg-secondary hover:text-fg">
                  {crumb.label}
                </Link>
              ) : (
                <span className="type-meta text-fg-secondary">{crumb.label}</span>
              )}
            </span>
          ))}
        </nav>
      ) : null}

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
