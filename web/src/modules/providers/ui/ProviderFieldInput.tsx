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

const PROVIDER_CREDENTIAL_NOTES = {
  'cloudflare:api_token': {
    testId: 'cloudflare-token-scopes-note',
    i18nKey: 'providers.cloudflareTokenScopesNote',
  },
  'sprintbox:auth_key': {
    testId: 'sprintbox-credentials-note',
    i18nKey: 'providers.sprintboxCredentialsNote',
  },
  'webdock:api_token': {
    testId: 'webdock-credentials-note',
    i18nKey: 'providers.webdockCredentialsNote',
  },
} as const;

type CredentialNoteLookupKey = keyof typeof PROVIDER_CREDENTIAL_NOTES;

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
  const noteLookupKey = `${(providerKind ?? '').toLowerCase()}:${field.key}`;
  const noteEntry =
    noteLookupKey in PROVIDER_CREDENTIAL_NOTES
      ? PROVIDER_CREDENTIAL_NOTES[noteLookupKey as CredentialNoteLookupKey]
      : null;
  const credentialNote = noteEntry ? { testId: noteEntry.testId, text: t(noteEntry.i18nKey) } : null;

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
          className="flex flex-col gap-2"
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex min-w-0 flex-wrap items-center gap-2">
              <span id={labelId} className="type-table text-fg">
                {field.label}
              </span>
              <StatusBadge tone="ok" label={t('providers.secretSavedStatus')} size="sm" />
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
          {credentialNote ? (
            <p
              data-testid={credentialNote.testId}
              className="type-meta rounded-md border border-line-hairline bg-elevated/50 px-3 py-2 text-fg-secondary"
            >
              {credentialNote.text}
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
        {credentialNote ? (
          <p
            data-testid={credentialNote.testId}
            className="type-meta rounded-md border border-line-hairline bg-elevated/50 px-3 py-2 text-fg-secondary"
          >
            {credentialNote.text}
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
