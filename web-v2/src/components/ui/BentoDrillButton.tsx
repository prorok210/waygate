import { Link } from 'react-router-dom';
import { cn } from '../../lib/cn';
import { ArrowUpRight } from '../icons';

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
      ? 'border-white/22 bg-[rgba(24,18,58,0.72)] text-white hover:border-white/45 hover:bg-[rgba(24,18,58,0.92)]'
      : 'border-white/12 bg-[#171721] text-[#F8FAFC] hover:border-[#9D86FF] hover:bg-[#222232]',
    className,
  );

  if (to) {
    return (
      <Link to={to} aria-label={ariaLabel} className={sharedClasses}>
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
