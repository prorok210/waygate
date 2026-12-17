import { useState, type ChangeEvent, type FocusEvent } from 'react';
import {
  blockInvalidRangeKeyDown,
  blockNonDigitKeyDown,
  sanitizeDigitsInput,
  sanitizeRangeInput,
} from '@/common/numericInput';
import { TextInput, type TextInputProps } from '@/common/ui';

export interface UnsignedIntInputProps extends Omit<
  TextInputProps,
  'type' | 'inputMode' | 'value' | 'onChange'
> {
  value: string;
  onValueChange: (digits: string) => void;
  /**
   * Keeps an empty local editing buffer while the user clears a defaulted field (e.g. Transit Port "8444")
   * so they can type a new number without the fallback immediately snapping back mid-edit.
   */
  allowClearToDefault?: boolean;
}

export function UnsignedIntInput({
  value,
  onValueChange,
  allowClearToDefault = false,
  onKeyDown,
  onBlur,
  ...rest
}: UnsignedIntInputProps) {
  const [clearedWhileFocused, setClearedWhileFocused] = useState(false);
  const displayValue = allowClearToDefault && clearedWhileFocused ? '' : value;

  const handleChange = (e: ChangeEvent<HTMLInputElement>) => {
    const sanitized = sanitizeDigitsInput(e.target.value);
    if (e.target.value !== sanitized) {
      e.target.value = sanitized;
    }
    if (allowClearToDefault) {
      setClearedWhileFocused(sanitized === '');
    }
    if (sanitized !== displayValue || sanitized !== value) {
      onValueChange(sanitized);
    }
  };

  const handleBlur = (e: FocusEvent<HTMLInputElement>) => {
    if (allowClearToDefault && clearedWhileFocused) {
      setClearedWhileFocused(false);
    }
    onBlur?.(e);
  };

  return (
    <TextInput
      {...rest}
      type="text"
      inputMode="numeric"
      pattern="[0-9]*"
      monospace
      value={displayValue}
      onKeyDown={(e) => {
        blockNonDigitKeyDown(e);
        if (!e.defaultPrevented) onKeyDown?.(e);
      }}
      onChange={handleChange}
      onBlur={handleBlur}
    />
  );
}

export interface RangeTextInputProps extends Omit<TextInputProps, 'type' | 'value' | 'onChange'> {
  value: string;
  onValueChange: (range: string) => void;
}

export function RangeTextInput({ value, onValueChange, onKeyDown, ...rest }: RangeTextInputProps) {
  const handleChange = (e: ChangeEvent<HTMLInputElement>) => {
    const sanitized = sanitizeRangeInput(e.target.value);
    if (e.target.value !== sanitized) {
      e.target.value = sanitized;
    }
    if (sanitized !== value) {
      onValueChange(sanitized);
    }
  };

  return (
    <TextInput
      {...rest}
      type="text"
      pattern="[0-9]*(-[0-9]*)?"
      monospace
      value={value}
      onKeyDown={(e) => {
        blockInvalidRangeKeyDown(e);
        if (!e.defaultPrevented) onKeyDown?.(e);
      }}
      onChange={handleChange}
    />
  );
}
