import { useState } from 'react';
import type { ChangeEventHandler } from 'react';
import { cn } from '../../lib/cn';
import { Copy, EyeOff, EyeOpen, StatusOk } from '../icons';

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
  'aria-describedby': ariaDescribedBy,
  className,
}: SecretInputProps) {
  const [internalRevealed, setInternalRevealed] = useState(false);
  const [copied, setCopied] = useState(false);

  const isRevealed = controlledRevealed ?? internalRevealed;
  const isRedactedLocked = redacted && !isRevealed;

  const handleToggle = () => {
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
        'flex min-h-11 md:min-h-10 items-center gap-2 rounded-[12px] border bg-[#0D0D14] px-3',
        'transition-[border-color] duration-150 ease-out focus-within:border-[#9D86FF]',
        hasError ? 'border-[#F87171]' : 'border-[#626780] hover:border-[#8388A6]',
        className,
      )}
    >
      {isRedactedLocked ? (
        <div className="flex min-w-0 flex-1 items-center gap-2 py-1.5">
          <span className="type-mono-sm rounded-[8px] bg-[#272038] px-2 py-0.5 text-[#FBBF24]">
            [REDACTED]
          </span>
          <span className="type-meta truncate text-[#8B8FA3]">Masked until revealed</span>
        </div>
      ) : (
        <input
          id={id}
          name={name}
          type={isRevealed ? 'text' : 'password'}
          value={value}
          onChange={onChange}
          readOnly={readOnly}
          placeholder={placeholder}
          autoComplete={autoComplete}
          spellCheck={false}
          aria-invalid={hasError || undefined}
          aria-describedby={ariaDescribedBy}
          className="mono min-w-0 flex-1 bg-transparent py-2 text-[1rem] md:text-[0.8125rem] text-[#F8FAFC] placeholder:text-[#8B8FA3] focus-visible:outline-none"
        />
      )}

      <div className="flex shrink-0 items-center gap-1">
        <button
          type="button"
          onClick={handleToggle}
          aria-label={isRevealed ? 'Hide secret' : 'Reveal secret'}
          aria-pressed={isRevealed}
          className="waygate-touch-target grid size-7 place-items-center rounded-[8px] text-[#A0A4B8] hover:bg-white/6 hover:text-[#F8FAFC]"
        >
          {isRevealed ? <EyeOff size={15} /> : <EyeOpen size={15} />}
        </button>

        {copyable ? (
          <button
            type="button"
            onClick={() => void handleCopy()}
            disabled={!value || isRedactedLocked}
            aria-label={copied ? 'Copied secret' : 'Copy secret'}
            className="waygate-touch-target grid size-7 place-items-center rounded-[8px] text-[#A0A4B8] hover:bg-white/6 hover:text-[#F8FAFC] disabled:cursor-not-allowed disabled:opacity-40"
          >
            {copied ? <StatusOk size={15} className="text-[#34D399]" /> : <Copy size={15} />}
          </button>
        ) : null}
      </div>
    </div>
  );
}
