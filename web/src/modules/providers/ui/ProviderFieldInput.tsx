import { useState } from 'react';
import type { ProviderFieldDTO } from '@/api/types';
import { Button, FormField, SecretInput, Select, StatusBadge, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { isSecretProviderField } from '../model/providerHelpers';

export interface ProviderFieldInputProps {
  field: ProviderFieldDTO;
  providerKind?: string;
  idPrefix: string;
  value: string;
  error?: string;
  preserveConfiguredSecret?: boolean;
  onChange: (next: string) => void;
}

export function ProviderFieldInput({
  field,
  providerKind,
  idPrefix,
  value,
  error,
  preserveConfiguredSecret = false,
  onChange,
}: ProviderFieldInputProps) {
  const { t } = useI18n();
  const [replacingSecret, setReplacingSecret] = useState(false);
  const id = `${idPrefix}-${field.key}`;
  const isCloudflareToken = providerKind?.toLowerCase() === 'cloudflare' && field.key === 'api_token';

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

  if (isSecretProviderField(field)) {
    const keepCurrent = preserveConfiguredSecret;
    const isEditingSecret = !keepCurrent || replacingSecret || value.length > 0;

    if (!isEditingSecret) {
      const labelId = `${id}-saved-label`;
      return (
        <div
          role="group"
          aria-labelledby={labelId}
          data-testid={`saved-secret-${field.key}`}
          className="flex flex-col gap-1.5"
        >
          <div className="flex items-center justify-between gap-2">
            <span id={labelId} className="type-table text-fg">
              {field.label}
            </span>
            <span className="type-meta text-fg-muted">{t('providers.secretConfiguredBadge')}</span>
          </div>

          <div className="flex min-h-11 flex-wrap items-center justify-between gap-2 rounded-md border border-line-hairline bg-input px-3 py-2 md:min-h-10">
            <div className="flex min-w-0 items-center gap-2">
              <StatusBadge tone="ok" label={t('providers.secretSavedStatus')} size="sm" />
              <span aria-hidden="true" className="type-mono-sm text-fg-muted">
                ••••••••
              </span>
            </div>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              aria-label={t('providers.replaceSecretAria', { label: field.label })}
              onClick={() => setReplacingSecret(true)}
            >
              {t('providers.replaceSecret')}
            </Button>
          </div>

          <p className="type-meta text-fg-secondary">{t('providers.secretSavedHint')}</p>
          {isCloudflareToken ? (
            <p
              data-testid="cloudflare-token-scopes-note"
              className="type-meta rounded-md border border-line-hairline bg-elevated/50 px-3 py-2 text-fg-secondary"
            >
              {t('providers.cloudflareTokenScopesNote')}
            </p>
          ) : null}
        </div>
      );
    }

    return (
      <div className="flex flex-col gap-2">
        <FormField
          id={id}
          label={field.label}
          required={field.required && !keepCurrent}
          optional={keepCurrent}
          optionalLabel={keepCurrent ? t('providers.secretConfiguredBadge') : undefined}
          helperText={keepCurrent ? t('providers.keepSecretHint') : undefined}
          error={error}
        >
          <SecretInput
            id={id}
            autoComplete="new-password"
            hasError={Boolean(error)}
            placeholder={keepCurrent ? '••••••••' : field.placeholder}
            value={value}
            onChange={(e) => onChange(e.target.value)}
          />
        </FormField>
        {isCloudflareToken ? (
          <p
            data-testid="cloudflare-token-scopes-note"
            className="type-meta rounded-md border border-line-hairline bg-elevated/50 px-3 py-2 text-fg-secondary"
          >
            {t('providers.cloudflareTokenScopesNote')}
          </p>
        ) : null}
        {keepCurrent ? (
          <div className="flex justify-end">
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => {
                onChange('');
                setReplacingSecret(false);
              }}
            >
              {t('providers.cancelReplaceSecret')}
            </Button>
          </div>
        ) : null}
      </div>
    );
  }

  return (
    <FormField id={id} label={field.label} required={field.required} error={error}>
      <TextInput
        id={id}
        monospace
        autoComplete="off"
        hasError={Boolean(error)}
        placeholder={field.placeholder}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    </FormField>
  );
}
