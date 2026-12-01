import type { ReactNode } from 'react';
import { cn } from '../../lib/cn';
import { Button } from './Button';

export interface EmptyStateAction {
  label: string;
  onClick: () => void;
  leftIcon?: ReactNode;
}

export interface EmptyStateProps {
  icon: ReactNode;
  title: string;
  description: string;
  primaryAction?: EmptyStateAction;
  secondaryAction?: EmptyStateAction;
  className?: string;
}

export function EmptyState({
  icon,
  title,
  description,
  primaryAction,
  secondaryAction,
  className,
}: EmptyStateProps) {
  return (
    <div
      className={cn(
        'waygate-card flex flex-col items-center justify-center gap-3 rounded-[16px] border border-white/8 bg-[#111118] p-8 text-center',
        className,
      )}
    >
      <div
        aria-hidden="true"
        className="grid size-11 place-items-center rounded-full border border-white/10 bg-[#171721] text-[#9D86FF]"
      >
        {icon}
      </div>
      <div className="flex max-w-[48ch] flex-col gap-1">
        <h3 className="type-heading text-[#F8FAFC]">{title}</h3>
        <p className="type-body text-[#A0A4B8]">{description}</p>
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
