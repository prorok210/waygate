import type { ReactNode } from 'react';
import { cn } from '@/common/cn';
import { Button } from './Button';

export interface EmptyStateAction {
  label: string;
  onClick: () => void;
  leftIcon?: ReactNode;
}

export interface EmptyStateProps {
  icon?: ReactNode;
  title: string;
  headingLevel?: 'h2' | 'h3';
  description?: string;
  primaryAction?: EmptyStateAction;
  secondaryAction?: EmptyStateAction;
  className?: string;
}

export function EmptyState({
  icon,
  title,
  headingLevel = 'h3',
  description,
  primaryAction,
  secondaryAction,
  className,
}: EmptyStateProps) {
  const HeadingTag = headingLevel;
  return (
    <div
      className={cn(
        'waygate-card flex flex-col items-center justify-center gap-3 rounded-lg border border-line-hairline bg-surface p-8 text-center',
        className,
      )}
    >
      {icon ? (
        <div
          aria-hidden="true"
          className="grid size-11 place-items-center rounded-full border border-line-hairline bg-elevated text-accent-signal"
        >
          {icon}
        </div>
      ) : null}
      <div className="flex max-w-[48ch] flex-col gap-1">
        <HeadingTag className="type-heading text-fg">{title}</HeadingTag>
        {description ? <p className="type-body text-fg-secondary">{description}</p> : null}
      </div>
      {primaryAction || secondaryAction ? (
        <div className="mt-1 flex flex-wrap items-center justify-center gap-2">
          {primaryAction ? (
            <Button
              variant="primary"
              size="md"
              onClick={primaryAction.onClick}
              leftIcon={primaryAction.leftIcon}
            >
              {primaryAction.label}
            </Button>
          ) : null}
          {secondaryAction ? (
            <Button
              variant="secondary"
              size="md"
              onClick={secondaryAction.onClick}
              leftIcon={secondaryAction.leftIcon}
            >
              {secondaryAction.label}
            </Button>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
