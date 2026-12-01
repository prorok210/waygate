import { useRef } from 'react';
import type { FormEvent } from 'react';
import { Button, Dialog, FormField, InlineAlertBanner, SecretInput, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useCreateAdminForm } from '../hooks/useCreateAdminForm';

export interface CreateAdminDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

const FORM_ID = 'create-admin-form';

export function CreateAdminDialog({ open, onOpenChange }: CreateAdminDialogProps) {
  const { t } = useI18n();
  const form = useCreateAdminForm(open, onOpenChange);

  const usernameRef = useRef<HTMLInputElement | null>(null);
  const passwordBoxRef = useRef<HTMLDivElement | null>(null);
  const confirmBoxRef = useRef<HTMLDivElement | null>(null);

  const triggerSubmit = () => {
    const firstInvalid = form.submitCreate();
    if (firstInvalid === 'username') {
      usernameRef.current?.focus();
    } else if (firstInvalid === 'password') {
      passwordBoxRef.current?.querySelector('input')?.focus();
    } else if (firstInvalid === 'confirm') {
      confirmBoxRef.current?.querySelector('input')?.focus();
    }
  };

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    triggerSubmit();
  };

  return (
    <Dialog
      open={open}
      onOpenChange={form.handleOpenChange}
      size="sm"
      dirty={false}
      title={t('admins.createDialog.title')}
      description={t('admins.createDialog.description')}
      closeLabel={t('admins.createDialog.closeAria')}
      footer={
        <>
          <Button
            variant="secondary"
            size="md"
            disabled={form.isPending}
            onClick={() => form.handleOpenChange(false)}
          >
            {t('admins.cancel')}
          </Button>
          <Button type="submit" form={FORM_ID} variant="primary" size="md" loading={form.isPending}>
            {t('admins.createDialog.submitLabel')}
          </Button>
        </>
      }
    >
      {form.apiError ? (
        <div className="mb-4">
          <InlineAlertBanner
            severity={form.isServiceBusy ? 'warning' : 'error'}
            code={form.apiError.code}
            message={form.apiError.message}
            retryAfterSec={form.apiError.retryAfterSec}
            action={
              form.isServiceBusy
                ? {
                    label: t('admins.retry'),
                    loading: form.isPending,
                    onClick: triggerSubmit,
                  }
                : undefined
            }
          />
        </div>
      ) : null}

      <form id={FORM_ID} onSubmit={handleSubmit} className="flex flex-col gap-3.5" noValidate>
        <FormField
          id="create-admin-username"
          label={t('admins.createDialog.usernameLabel')}
          required
          error={form.fieldErrors.username}
          helperText={t('admins.createDialog.usernameHelper')}
        >
          <TextInput
            ref={usernameRef}
            id="create-admin-username"
            name="username"
            value={form.username}
            onChange={(event) => form.handleUsernameChange(event.target.value)}
            autoComplete="off"
            spellCheck={false}
            placeholder={t('admins.createDialog.usernamePlaceholder')}
            hasError={Boolean(form.fieldErrors.username)}
          />
        </FormField>

        <div ref={passwordBoxRef}>
          <FormField
            id="create-admin-password"
            label={t('admins.createDialog.passwordLabel')}
            required
            error={form.fieldErrors.password}
            helperText={
              form.password.length > 0
                ? t('admins.createDialog.passwordHelperBytes', { bytes: form.passwordBytes })
                : t('admins.createDialog.passwordHelperEmpty')
            }
          >
            <SecretInput
              id="create-admin-password"
              name="password"
              value={form.password}
              onChange={(event) => form.handlePasswordChange(event.target.value)}
              autoComplete="new-password"
              placeholder={t('admins.createDialog.passwordPlaceholder')}
              hasError={Boolean(form.fieldErrors.password)}
            />
          </FormField>
        </div>

        <div ref={confirmBoxRef}>
          <FormField
            id="create-admin-confirm-password"
            label={t('admins.createDialog.confirmPasswordLabel')}
            required
            error={form.fieldErrors.confirm}
          >
            <SecretInput
              id="create-admin-confirm-password"
              name="confirm_password"
              value={form.confirmPassword}
              onChange={(event) => form.handleConfirmChange(event.target.value)}
              autoComplete="new-password"
              placeholder={t('admins.createDialog.confirmPasswordPlaceholder')}
              hasError={Boolean(form.fieldErrors.confirm)}
            />
          </FormField>
        </div>
      </form>
    </Dialog>
  );
}
