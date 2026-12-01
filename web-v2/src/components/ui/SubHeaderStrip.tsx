import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { cn } from '../../lib/cn';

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
                <span aria-hidden="true" className="text-[#626780]">
                  /
                </span>
              ) : null}
              {crumb.to ? (
                <Link to={crumb.to} className="type-meta text-[#A0A4B8] hover:text-[#F8FAFC]">
                  {crumb.label}
                </Link>
              ) : (
                <span className="type-meta text-[#A0A4B8]">{crumb.label}</span>
              )}
            </span>
          ))}
        </nav>

        {subContext ? (
          <nav
            aria-label={subContext.label ?? 'Section views'}
            className="inline-flex items-center gap-1 rounded-full border border-white/8 bg-[#0E0E15] p-1"
          >
            {subContext.items.map((item) => (
              <Link
                key={item.to}
                to={item.to}
                aria-current={item.active ? 'page' : undefined}
                className={cn(
                  'inline-flex h-7 items-center rounded-full px-3 text-[0.75rem] font-medium whitespace-nowrap transition-[background-color,color] duration-150 ease-out',
                  item.active
                    ? 'waygate-pill-active border border-[#9D86FF]/35 text-[#F8FAFC]'
                    : 'text-[#A0A4B8] hover:text-[#F8FAFC]',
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
          <h1 className="type-display text-[#F8FAFC]">{title}</h1>
          {freshness ? <span className="type-mono-sm text-[#8B8FA3]">{freshness}</span> : null}
        </div>

        {actions ? <div className="flex flex-wrap items-center gap-2">{actions}</div> : null}
      </div>
    </div>
  );
}
