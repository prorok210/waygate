import { useRef } from 'react';
import type { FormEvent } from 'react';
import type { Schemas } from '@/api/types';
import { Button, Dialog, FormField, InlineAlertBanner, SecretInput, Select, TextInput } from '@/common/ui';
import type { SelectOption } from '@/common/ui';
import { useI18n } from '@/i18n';
import { isAdminRole } from '@/modules/auth';
import { useCreateAdminForm } from '../hooks/useCreateAdminForm';

export interface CreateAdminDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

const FORM_ID = 'create-admin-form';

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

export function CreateAdminDialog({ open, onOpenChange }: CreateAdminDialogProps) {
  const { t } = useI18n();

  const usernameRef = useRef<HTMLInputElement | null>(null);
  const passwordBoxRef = useRef<HTMLDivElement | null>(null);
  const confirmBoxRef = useRef<HTMLDivElement | null>(null);

  const {
    form,
    isDirty,
    passwordLength,
    passwordChars,
    passwordBytes,
    apiError,
    isServiceBusy,
    isPending,
    handleOpenChange,
    submitCreate,
  } = useCreateAdminForm(open, onOpenChange, (firstInvalid) => {
    if (firstInvalid === 'username') {
      usernameRef.current?.focus();
    } else if (firstInvalid === 'password') {
      passwordBoxRef.current?.querySelector('input')?.focus();
    } else if (firstInvalid === 'confirm') {
      confirmBoxRef.current?.querySelector('input')?.focus();
    }
  });

  const roleOptions: SelectOption[] = [
    {
      value: 'owner' satisfies Schemas['AdminRole'],
      label: t('admins.roles.owner'),
      description: t('admins.roles.ownerDesc'),
    },
    {
      value: 'operator' satisfies Schemas['AdminRole'],
      label: t('admins.roles.operator'),
      description: t('admins.roles.operatorDesc'),
    },
    {
      value: 'viewer' satisfies Schemas['AdminRole'],
      label: t('admins.roles.viewer'),
      description: t('admins.roles.viewerDesc'),
    },
  ];

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    submitCreate();
  };

  return (
    <Dialog
      open={open}
      onOpenChange={handleOpenChange}
      size="sm"
      dirty={isDirty && !isPending}
      title={t('admins.createDialog.title')}
      description={t('admins.createDialog.description')}
      closeLabel={t('admins.createDialog.closeAria')}
      footer={({ requestClose }) => (
        <>
          <Button variant="secondary" size="md" disabled={isPending} onClick={requestClose}>
            {t('admins.cancel')}
          </Button>
          <Button type="submit" form={FORM_ID} variant="primary" size="md" loading={isPending}>
            {t('admins.createDialog.submitLabel')}
          </Button>
        </>
      )}
    >
      {apiError ? (
        <div className="mb-4">
          <InlineAlertBanner
            severity={isServiceBusy ? 'warning' : 'error'}
            code={apiError.code}
            message={apiError.message}
            retryAfterSec={apiError.retryAfterSec}
            action={
              isServiceBusy
                ? {
                    label: t('admins.retry'),
                    loading: isPending,
                    onClick: submitCreate,
                  }
                : undefined
            }
          />
        </div>
      ) : null}

      <form id={FORM_ID} onSubmit={handleSubmit} className="flex flex-col gap-3.5" noValidate>
        <form.Field name="username">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <FormField
                id="create-admin-username"
                label={t('admins.createDialog.usernameLabel')}
                required
                error={error}
                helperText={t('admins.createDialog.usernameHelper')}
              >
                <TextInput
                  ref={usernameRef}
                  id="create-admin-username"
                  name="username"
                  value={field.state.value}
                  onChange={(event) => {
                    field.handleChange(event.target.value);
                    if (field.state.meta.errorMap.onSubmit || field.state.meta.errorMap.onServer) {
                      field.setMeta((prev) => ({
                        ...prev,
                        errorMap: { ...prev.errorMap, onSubmit: undefined, onServer: undefined },
                      }));
                    }
                  }}
                  autoComplete="off"
                  spellCheck={false}
                  placeholder={t('admins.createDialog.usernamePlaceholder')}
                  hasError={Boolean(error)}
                />
              </FormField>
            );
          }}
        </form.Field>

        <form.Field name="role">
          {(field) => (
            <FormField
              id="create-admin-role"
              label={t('admins.createDialog.roleLabel')}
              required
              helperText={t('admins.createDialog.roleHelper')}
            >
              <Select
                id="create-admin-role"
                name="role"
                value={field.state.value}
                onValueChange={(next) => {
                  if (isAdminRole(next)) {
                    field.handleChange(next);
                  }
                }}
                options={roleOptions}
                disabled={isPending}
              />
            </FormField>
          )}
        </form.Field>

        <form.Field name="password">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <div ref={passwordBoxRef}>
                <FormField
                  id="create-admin-password"
                  label={t('admins.createDialog.passwordLabel')}
                  required
                  error={error}
                  helperText={
                    passwordLength > 0
                      ? t('admins.createDialog.passwordHelperBytes', {
                          chars: passwordChars,
                          bytes: passwordBytes,
                        })
                      : t('admins.createDialog.passwordHelperEmpty')
                  }
                >
                  <SecretInput
                    id="create-admin-password"
                    name="password"
                    revealLabel={t('common.revealSecret')}
                    hideLabel={t('common.hideSecret')}
                    value={field.state.value}
                    onChange={(event) => {
                      field.handleChange(event.target.value);
                      if (field.state.meta.errorMap.onSubmit) {
                        field.setMeta((prev) => ({
                          ...prev,
                          errorMap: { ...prev.errorMap, onSubmit: undefined },
                        }));
                      }
                    }}
                    autoComplete="new-password"
                    placeholder={t('admins.createDialog.passwordPlaceholder')}
                    hasError={Boolean(error)}
                  />
                </FormField>
              </div>
            );
          }}
        </form.Field>

        <form.Field name="confirmPassword">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <div ref={confirmBoxRef}>
                <FormField
                  id="create-admin-confirm-password"
                  label={t('admins.createDialog.confirmPasswordLabel')}
                  required
                  error={error}
                >
                  <SecretInput
                    id="create-admin-confirm-password"
                    name="confirm_password"
                    revealLabel={t('common.revealSecret')}
                    hideLabel={t('common.hideSecret')}
                    value={field.state.value}
                    onChange={(event) => {
                      field.handleChange(event.target.value);
                      if (field.state.meta.errorMap.onSubmit) {
                        field.setMeta((prev) => ({
                          ...prev,
                          errorMap: { ...prev.errorMap, onSubmit: undefined },
                        }));
                      }
                    }}
                    autoComplete="new-password"
                    placeholder={t('admins.createDialog.confirmPasswordPlaceholder')}
                    hasError={Boolean(error)}
                  />
                </FormField>
              </div>
            );
          }}
        </form.Field>
      </form>
    </Dialog>
  );
}
