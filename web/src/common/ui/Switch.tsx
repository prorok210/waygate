import { Switch as BaseSwitch } from '@base-ui/react/switch';
import { cn } from '@/common/cn';

export interface SwitchProps {
  id?: string;
  name?: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  disabled?: boolean;
  'aria-label'?: string;
  'aria-labelledby'?: string;
  'aria-describedby'?: string;
  className?: string;
  'data-testid'?: string;
}

export function Switch({
  id,
  name,
  checked,
  onCheckedChange,
  disabled = false,
  'aria-label': ariaLabel,
  'aria-labelledby': ariaLabelledBy,
  'aria-describedby': ariaDescribedBy,
  className,
  'data-testid': dataTestId,
}: SwitchProps) {
  return (
    <BaseSwitch.Root
      render={<button type="button" />}
      nativeButton
      id={id}
      name={name}
      checked={checked}
      onCheckedChange={(next) => onCheckedChange(next)}
      disabled={disabled}
      aria-label={ariaLabel}
      aria-labelledby={ariaLabelledBy}
      aria-describedby={ariaDescribedBy}
      data-testid={dataTestId}
      className={cn(
        'waygate-touch-target relative inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border p-0.5 transition-colors duration-150 ease-out',
        'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring',
        'disabled:cursor-not-allowed disabled:opacity-50 data-[disabled]:cursor-not-allowed data-[disabled]:opacity-50',
        checked
          ? 'border-accent bg-accent-action'
          : 'border-line-control bg-input hover:border-line-control-hover',
        className,
      )}
    >
      <BaseSwitch.Thumb
        className={cn(
          'pointer-events-none block size-3.5 rounded-full transition-transform duration-150 ease-out',
          checked ? 'translate-x-4 bg-btn-primary-text' : 'translate-x-0 bg-fg',
        )}
      />
    </BaseSwitch.Root>
  );
}
