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
    'waygate-touch-target inline-grid size-9 shrink-0 place-items-center rounded-md border md:size-8',
    'transition-[background-color,border-color,color,transform] duration-150 ease-out',
    inActiveChart
      ? 'border-accent-signal/30 bg-badge-inchart/80 text-accent-signal hover:border-accent-signal/50 hover:bg-badge-inchart'
      : 'border-line-hairline bg-elevated/80 text-fg-secondary hover:border-line-rim hover:bg-elevated-hover hover:text-fg',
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
