import { useState } from 'react';
import type { ChangeEventHandler } from 'react';
import { Button as BaseButton } from '@base-ui/react/button';
import { Input as BaseInput } from '@base-ui/react/input';
import { cn } from '@/common/cn';
import { Copy, EyeOff, EyeOpen } from './icons/ActionIcons';
import { StatusOk } from './icons/StatusCoreIcons';

function dedupeIdList(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined;
  const ids = Array.from(new Set(value.split(/\s+/).filter(Boolean)));
  return ids.length > 0 ? ids.join(' ') : undefined;
}

export interface SecretInputProps {
  id: string;
  name?: string;
  value: string;
  onChange?: ChangeEventHandler<HTMLInputElement>;
  revealed?: boolean;
  onToggleReveal?: () => void;
  readOnly?: boolean;
  disabled?: boolean;
  copyable?: boolean;
  redacted?: boolean;
  hasError?: boolean;
  placeholder?: string;
  autoComplete?: string;
  maskedLabel?: string;
  revealLabel?: string;
  hideLabel?: string;
  copyLabel?: string;
  copiedLabel?: string;
  'aria-describedby'?: string;
  className?: string;
}

export function SecretInput({
  id,
  name,
  value,
  onChange,
  revealed: controlledRevealed,
  onToggleReveal,
  readOnly = false,
  disabled = false,
  copyable = false,
  redacted = false,
  hasError = false,
  placeholder,
  autoComplete = 'off',
  maskedLabel = 'Masked until revealed',
  revealLabel = 'Reveal secret',
  hideLabel = 'Hide secret',
  copyLabel = 'Copy secret',
  copiedLabel = 'Copied secret',
  'aria-describedby': ariaDescribedBy,
  className,
}: SecretInputProps) {
  const [internalRevealed, setInternalRevealed] = useState(false);
  const [copied, setCopied] = useState(false);

  const isRevealed = controlledRevealed ?? internalRevealed;
  const isRedactedLocked = redacted && !isRevealed;

  const handleToggleReveal = () => {
    if (onToggleReveal) {
      onToggleReveal();
      return;
    }
    setInternalRevealed((prev) => !prev);
  };

  const handleCopy = async () => {
    if (!value || isRedactedLocked) return;
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      // Clipboard unavailable
    }
  };

  return (
    <div
      className={cn(
        'waygate-composite-input flex min-h-11 items-center gap-2 rounded-md border bg-input px-3 md:min-h-9',
        'transition-[border-color,box-shadow] duration-150 ease-out',
        hasError
          ? 'border-crit hover:border-crit focus-within:border-crit focus-within:ring-1 focus-within:ring-crit/35'
          : 'border-line-control hover:border-line-control-hover focus-within:border-focus-ring focus-within:ring-1 focus-within:ring-focus-ring/35',
        disabled && 'cursor-not-allowed opacity-50',
        className,
      )}
    >
      {isRedactedLocked ? (
        <div className="flex min-w-0 flex-1 items-center gap-2 py-1.5">
          <span className="type-mono-sm rounded-sm bg-diff-redact px-2 py-0.5 text-warn">[REDACTED]</span>
          <span className="type-meta truncate text-fg-muted" title={maskedLabel}>
            {maskedLabel}
          </span>
        </div>
      ) : (
        <BaseInput
          id={id}
          name={name}
          type={isRevealed ? 'text' : 'password'}
          value={value}
          onChange={onChange}
          readOnly={readOnly}
          disabled={disabled}
          placeholder={placeholder}
          autoComplete={autoComplete}
          spellCheck={false}
          aria-invalid={hasError || undefined}
          aria-describedby={ariaDescribedBy}
          render={(props) => <input {...props} aria-describedby={dedupeIdList(props['aria-describedby'])} />}
          className="waygate-input-inner mono min-w-0 flex-1 bg-transparent py-2 text-[1rem] text-fg outline-none placeholder:text-fg-muted focus:outline-none focus-visible:outline-none disabled:cursor-not-allowed md:text-[0.8125rem]"
        />
      )}

      <div className="flex shrink-0 items-center gap-1">
        <BaseButton
          type="button"
          onClick={handleToggleReveal}
          disabled={disabled}
          aria-label={isRevealed ? hideLabel : revealLabel}
          aria-pressed={isRevealed}
          className="waygate-touch-target grid size-9 place-items-center rounded-sm text-fg-secondary hover:bg-elevated hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-0 focus-visible:outline-focus-ring disabled:cursor-not-allowed disabled:opacity-40 md:size-7"
        >
          {isRevealed ? <EyeOff size={15} /> : <EyeOpen size={15} />}
        </BaseButton>

        {copyable ? (
          <BaseButton
            type="button"
            onClick={() => void handleCopy()}
            disabled={disabled || !value || isRedactedLocked}
            aria-label={copied ? copiedLabel : copyLabel}
            className="waygate-touch-target grid size-9 place-items-center rounded-sm text-fg-secondary hover:bg-elevated hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-0 focus-visible:outline-focus-ring disabled:cursor-not-allowed disabled:opacity-40 md:size-7"
          >
            {copied ? <StatusOk size={15} className="text-ok" /> : <Copy size={15} />}
          </BaseButton>
        ) : null}
      </div>
    </div>
  );
}
