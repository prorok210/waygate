import type { ProviderFieldDTO } from '@/api/types';
import { FormField, SecretInput, Select, TextInput } from '@/common/ui';

export interface ProviderFieldInputProps {
  field: ProviderFieldDTO;
  idPrefix: string;
  value: string;
  onChange: (next: string) => void;
}

export function ProviderFieldInput({ field, idPrefix, value, onChange }: ProviderFieldInputProps) {
  const id = `${idPrefix}-${field.key}`;

  if (field.type === 'select' && field.options) {
    return (
      <FormField id={id} label={field.label} required={field.required}>
        <Select id={id} value={value} onChange={(e) => onChange(e.target.value)}>
          {field.options.map((opt) => (
            <option key={opt} value={opt}>
              {opt}
            </option>
          ))}
        </Select>
      </FormField>
    );
  }

  if (field.type === 'password' || field.secret) {
    return (
      <FormField id={id} label={field.label} required={field.required}>
        <SecretInput
          id={id}
          placeholder={field.placeholder}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        />
      </FormField>
    );
  }

  return (
    <FormField id={id} label={field.label} required={field.required}>
      <TextInput
        id={id}
        monospace
        placeholder={field.placeholder}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    </FormField>
  );
}
