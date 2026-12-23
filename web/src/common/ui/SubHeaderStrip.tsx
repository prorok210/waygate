import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import { useOverlayLabels } from '@/common/overlayLabels';
import { parseRouterTarget } from '@/common/router';

export interface BreadcrumbSegment {
  label: string;
  to?: string;
}

export interface SubHeaderStripProps {
  breadcrumbs?: BreadcrumbSegment[];
  title: string;
  leading?: ReactNode;
  titleExtra?: ReactNode;
  freshness?: string;
  actions?: ReactNode;
  className?: string;
}

export function SubHeaderStrip({
  breadcrumbs = [],
  title,
  leading,
  titleExtra,
  freshness,
  actions,
  className,
}: SubHeaderStripProps) {
  const overlayLabels = useOverlayLabels();
  return (
    <div className={cn('mt-1 flex flex-col gap-2', className)}>
      {breadcrumbs.length > 0 ? (
        <nav
          aria-label={overlayLabels.breadcrumbAria}
          className="flex flex-wrap items-center gap-1.5 text-[0.75rem]"
        >
          {breadcrumbs.map((crumb, idx) => (
            <span key={`${crumb.label}-${idx}`} className="inline-flex items-center gap-1.5">
              {idx > 0 ? (
                <span aria-hidden="true" className="text-fg-muted/60">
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
        <div className="flex min-w-0 items-center gap-3">
          {leading ? <div className="shrink-0">{leading}</div> : null}
          <div className="flex min-w-0 flex-col gap-1">
            <div className="flex flex-wrap items-center gap-2.5">
              <h1 className="type-display text-fg">{title}</h1>
              {titleExtra}
            </div>
            {freshness ? <span className="type-meta text-fg-muted">{freshness}</span> : null}
          </div>
        </div>

        {actions ? <div className="flex flex-wrap items-center gap-2">{actions}</div> : null}
      </div>
    </div>
  );
}
