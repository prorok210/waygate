import type { ProviderFieldDTO } from '@/api/types';
import { FormField, SecretInput, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface ProviderFieldInputProps {
  field: ProviderFieldDTO;
  idPrefix: string;
  value: string;
  error?: string;
  onChange: (next: string) => void;
}

export function ProviderFieldInput({ field, idPrefix, value, error, onChange }: ProviderFieldInputProps) {
  const { t } = useI18n();
  const id = `${idPrefix}-${field.key}`;

  if (field.type === 'select' && field.options) {
    return (
      <FormField id={id} label={field.label} required={field.required} error={error}>
        <Select id={id} value={value} hasError={Boolean(error)} onChange={(e) => onChange(e.target.value)}>
          {!field.required ? (
            <option value="">
              {field.placeholder
                ? t('providers.defaultSelectOption', { value: field.placeholder })
                : t('providers.noSelectedValue')}
            </option>
          ) : null}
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
      <FormField id={id} label={field.label} required={field.required} error={error}>
        <SecretInput
          id={id}
          hasError={Boolean(error)}
          placeholder={field.placeholder}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        />
      </FormField>
    );
  }

  return (
    <FormField id={id} label={field.label} required={field.required} error={error}>
      <TextInput
        id={id}
        monospace
        hasError={Boolean(error)}
        placeholder={field.placeholder}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    </FormField>
  );
}
