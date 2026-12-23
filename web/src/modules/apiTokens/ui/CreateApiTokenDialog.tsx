import type { FormEvent } from 'react';
import type { Schemas } from '@/api/types';
import { Button, Dialog, FormField, InlineAlertBanner, Select, TextInput, Textarea } from '@/common/ui';
import type { SelectOption } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useCreateApiToken } from '../hooks/useCreateApiToken';
import { API_TOKEN_EXPIRY_PRESETS, API_TOKEN_ROLES, API_TOKEN_SCOPE_GROUPS } from '../model/apiTokenUtils';
import type { ApiTokenExpiryPreset, ApiTokenRole, CreateApiTokenFieldError } from '../model/apiTokenUtils';

export interface CreateApiTokenDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: (res: Schemas['CreateAPITokenResponse']) => void;
}

const FORM_ID = 'create-api-token-form';

export function CreateApiTokenDialog({ open, onOpenChange, onCreated }: CreateApiTokenDialogProps) {
  const { t } = useI18n();
  const state = useCreateApiToken(onOpenChange, onCreated);

  const translateFieldError = (err?: CreateApiTokenFieldError): string | undefined => {
    if (!err) return undefined;
    switch (err) {
      case 'nameRequired':
        return t('apiTokens.validation.nameRequired');
      case 'nameLength':
        return t('apiTokens.validation.nameLength');
      case 'scopesRequired':
        return t('apiTokens.validation.scopesRequired');
      case 'invalidCidr':
        return t('apiTokens.validation.invalidCidr');
      case 'noExpiryConfirmRequired':
        return t('apiTokens.validation.noExpiryConfirmRequired');
    }
  };

  const roleOptions: SelectOption[] = API_TOKEN_ROLES.map((role) => ({
    value: role,
    label: t(`apiTokens.roles.${role}`),
  }));

  const expiryOptions: SelectOption[] = API_TOKEN_EXPIRY_PRESETS.map((preset) => ({
    value: preset,
    label: t(`apiTokens.expiry.${preset}`),
  }));

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    state.submit();
  };

  return (
    <Dialog
      open={open}
      onOpenChange={state.handleOpenChange}
      size="md"
      dirty={state.isDirty && !state.isPending}
      title={t('apiTokens.createDialog.title')}
      description={t('apiTokens.createDialog.description')}
      closeLabel={t('apiTokens.createDialog.closeAria')}
      footer={({ requestClose }) => (
        <>
          <Button variant="secondary" size="md" disabled={state.isPending} onClick={requestClose}>
            {t('apiTokens.cancel')}
          </Button>
          <Button type="submit" form={FORM_ID} variant="primary" size="md" loading={state.isPending}>
            {t('apiTokens.createDialog.submitLabel')}
          </Button>
        </>
      )}
    >
      {state.apiError ? (
        <div className="mb-4">
          <InlineAlertBanner
            severity="error"
            code={state.apiError.code}
            message={state.apiError.message}
            retryAfterSec={state.apiError.retryAfterSec}
          />
        </div>
      ) : null}

      <form id={FORM_ID} onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
        <FormField
          id="create-api-token-name"
          label={t('apiTokens.createDialog.nameLabel')}
          required
          error={translateFieldError(state.fieldErrors.name)}
          helperText={t('apiTokens.createDialog.nameHelper')}
        >
          <TextInput
            id="create-api-token-name"
            name="name"
            value={state.name}
            onChange={(event) => state.setName(event.target.value)}
            placeholder={t('apiTokens.createDialog.namePlaceholder')}
            autoComplete="off"
            hasError={Boolean(state.fieldErrors.name)}
          />
        </FormField>

        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
          <FormField
            id="create-api-token-role"
            label={t('apiTokens.createDialog.roleLabel')}
            helperText={t('apiTokens.createDialog.roleHelper')}
          >
            <Select
              id="create-api-token-role"
              value={state.role}
              options={roleOptions}
              disabled={state.isPending}
              onValueChange={(next) => state.setRole(next as ApiTokenRole)}
            />
          </FormField>

          <FormField
            id="create-api-token-expiry"
            label={t('apiTokens.createDialog.expiryLabel')}
            helperText={t('apiTokens.createDialog.expiryHelper')}
          >
            <Select
              id="create-api-token-expiry"
              value={state.expiryPreset}
              options={expiryOptions}
              disabled={state.isPending}
              onValueChange={(next) => state.setExpiryPreset(next as ApiTokenExpiryPreset)}
            />
          </FormField>
        </div>

        {state.expiryPreset === 'never' ? (
          <div className="flex flex-col gap-2.5 rounded-md border border-line-hairline bg-input p-3.5">
            <InlineAlertBanner severity="warning" message={t('apiTokens.createDialog.noExpiryWarning')} />
            <label className="waygate-touch-target flex cursor-pointer items-center gap-2 rounded-sm border border-line-hairline bg-surface px-2.5 py-2 hover:border-line-control">
              <input
                id="create-api-token-no-expiry-confirm"
                type="checkbox"
                checked={state.confirmNoExpiry}
                disabled={state.isPending}
                onChange={(event) => state.setConfirmNoExpiry(event.target.checked)}
                className="size-4 shrink-0 accent-accent"
              />
              <span className="type-meta text-fg">{t('apiTokens.createDialog.noExpiryConfirmLabel')}</span>
            </label>
            {state.fieldErrors.confirm_no_expiry ? (
              <p className="type-meta text-crit">
                {translateFieldError(state.fieldErrors.confirm_no_expiry)}
              </p>
            ) : null}
          </div>
        ) : null}

        <fieldset className="flex flex-col gap-2.5 rounded-md border border-line-hairline bg-input p-3.5">
          <legend className="type-table px-1 font-medium text-fg">
            {t('apiTokens.createDialog.scopesLabel')}
          </legend>
          {state.fieldErrors.scopes ? (
            <p className="type-meta text-crit">{translateFieldError(state.fieldErrors.scopes)}</p>
          ) : (
            <p className="type-meta text-fg-secondary">{t('apiTokens.createDialog.scopesHelper')}</p>
          )}
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {API_TOKEN_SCOPE_GROUPS.map((group) => (
              <div key={group.id} className="flex flex-col gap-1.5">
                <span className="type-header text-fg-muted">{t(`apiTokens.scopeGroups.${group.id}`)}</span>
                <div className="flex flex-col gap-1.5">
                  {group.scopes.map((scope) => {
                    const checked = state.scopes.includes(scope);
                    return (
                      <label
                        key={scope}
                        className="waygate-touch-target flex cursor-pointer items-center gap-2 rounded-sm border border-line-hairline bg-surface px-2.5 py-1.5 hover:border-line-control"
                      >
                        <input
                          type="checkbox"
                          checked={checked}
                          disabled={state.isPending}
                          onChange={() => state.toggleScope(scope)}
                          className="size-4 shrink-0 accent-accent"
                        />
                        <code translate="no" className="type-mono-sm text-fg">
                          {scope}
                        </code>
                      </label>
                    );
                  })}
                </div>
              </div>
            ))}
          </div>
        </fieldset>

        <FormField
          id="create-api-token-cidrs"
          label={t('apiTokens.createDialog.cidrsLabel')}
          optional
          optionalLabel={t('common.optional')}
          error={translateFieldError(state.fieldErrors.allowed_cidrs)}
          helperText={t('apiTokens.createDialog.cidrsHelper')}
        >
          <Textarea
            id="create-api-token-cidrs"
            name="allowed_cidrs"
            monospace
            rows={3}
            spellCheck={false}
            value={state.allowedCidrsRaw}
            onChange={(event) => state.setAllowedCidrsRaw(event.target.value)}
            placeholder={t('apiTokens.createDialog.cidrsPlaceholder')}
            hasError={Boolean(state.fieldErrors.allowed_cidrs)}
          />
        </FormField>
      </form>
    </Dialog>
  );
}
