import { useState } from 'react';
import type { ChangeEventHandler } from 'react';
import { Button as PrimitiveButton } from '@ui-sdk/react/button';
import { PasswordInput, PasswordInputControl, PasswordInputToggle } from '@ui-sdk/react/password-input';
import { cn } from '@/common/cn';
import { Copy, EyeOff, EyeOpen, StatusOk } from './icons';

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

  const handleVisibleChange = (next: boolean) => {
    if (next === isRevealed) return;
    if (onToggleReveal) {
      onToggleReveal();
      return;
    }
    setInternalRevealed(next);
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
    <PasswordInput
      name={name}
      value={isRedactedLocked ? '' : value}
      visible={isRevealed}
      onVisibleChange={handleVisibleChange}
      readOnly={readOnly}
      autoComplete={autoComplete}
      className={cn(
        'flex min-h-11 items-center gap-2 rounded-md border bg-input px-3 md:min-h-10',
        'transition-[border-color,box-shadow] duration-150 ease-out focus-within:border-focus-ring focus-within:ring-2 focus-within:ring-focus-ring/40',
        hasError ? 'border-crit' : 'border-line-control hover:border-line-control-hover',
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
        <PasswordInputControl
          id={id}
          onChange={onChange}
          placeholder={placeholder}
          spellCheck={false}
          aria-invalid={hasError || undefined}
          aria-describedby={ariaDescribedBy}
          render={(props) => (
            <input
              {...props}
              autoComplete={autoComplete}
              aria-describedby={dedupeIdList(props['aria-describedby'])}
            />
          )}
          className="mono min-w-0 flex-1 bg-transparent py-2 text-[1rem] text-fg placeholder:text-fg-muted focus-visible:outline-none md:text-[0.8125rem]"
        />
      )}

      <div className="flex shrink-0 items-center gap-1">
        <PasswordInputToggle
          aria-label={isRevealed ? hideLabel : revealLabel}
          className="waygate-touch-target grid size-7 place-items-center rounded-sm text-fg-secondary hover:bg-white/6 hover:text-fg"
        >
          {isRevealed ? <EyeOff size={15} /> : <EyeOpen size={15} />}
        </PasswordInputToggle>

        {copyable ? (
          <PrimitiveButton
            type="button"
            onClick={() => void handleCopy()}
            disabled={!value || isRedactedLocked}
            aria-label={copied ? copiedLabel : copyLabel}
            className="waygate-touch-target grid size-7 place-items-center rounded-sm text-fg-secondary hover:bg-white/6 hover:text-fg disabled:cursor-not-allowed disabled:opacity-40"
          >
            {copied ? <StatusOk size={15} className="text-ok" /> : <Copy size={15} />}
          </PrimitiveButton>
        ) : null}
      </div>
    </PasswordInput>
  );
}
