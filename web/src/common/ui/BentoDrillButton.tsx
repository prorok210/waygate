import { Link } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import { parseRouterTarget } from '@/common/router';
import { ArrowUpRight } from './icons';

export interface BentoDrillButtonProps {
  to?: string;
  onClick?: () => void;
  'aria-label': string;
  inActiveChart?: boolean;
  className?: string;
}

export function BentoDrillButton({
  to,
  onClick,
  'aria-label': ariaLabel,
  inActiveChart = false,
  className,
}: BentoDrillButtonProps) {
  const sharedClasses = cn(
    'waygate-touch-target inline-grid size-8 shrink-0 place-items-center rounded-full border',
    'transition-[background-color,border-color,transform] duration-150 ease-out',
    inActiveChart
      ? 'border-white/25 bg-badge-inchart/75 text-btn-primary-text hover:border-white/45 hover:bg-badge-inchart/95'
      : 'border-line-rim bg-elevated text-fg hover:border-focus-ring hover:bg-elevated-hover',
    className,
  );

  if (to) {
    return (
      <Link {...parseRouterTarget(to)} aria-label={ariaLabel} className={sharedClasses}>
        <ArrowUpRight size={16} />
      </Link>
    );
  }

  return (
    <button type="button" onClick={onClick} aria-label={ariaLabel} className={sharedClasses}>
      <ArrowUpRight size={16} />
    </button>
  );
}
