import type { FormEvent } from 'react';
import { formatDateTime } from '@/common/format';
import {
  Button,
  ConfirmDialog,
  EmptyState,
  FormField,
  InlineAlertBanner,
  Pill,
  Skeleton,
  StatusBadge,
  TextInput,
  Trash,
} from '@/common/ui';
import { Key } from '@/common/ui/icons/ActionIcons';
import { useI18n } from '@/i18n';
import { usePasskeys } from '../hooks/usePasskeys';

export function PasskeysCard() {
  const { t } = useI18n();
  const state = usePasskeys();

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    void state.handleAddPasskey();
  };

  const canRegister = state.browserSupported && state.passkeysEnabled;

  return (
    <section
      aria-labelledby="passkeys-heading"
      className="waygate-card flex flex-col gap-4 rounded-xl border border-line-hairline bg-surface p-5"
    >
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-3">
          <span
            aria-hidden="true"
            className="mt-0.5 grid size-8 shrink-0 place-items-center rounded-md bg-capsule text-accent-signal"
          >
            <Key size={16} />
          </span>
          <div className="flex flex-col gap-0.5">
            <h2 id="passkeys-heading" className="type-heading-card text-fg">
              {t('account.passkeys.heading')}
            </h2>
            <p className="type-body text-fg-secondary">{t('account.passkeys.description')}</p>
          </div>
        </div>
      </header>

      {!state.browserSupported ? (
        <InlineAlertBanner severity="info" message={t('account.passkeys.unsupportedNotice')} />
      ) : !state.passkeysEnabled ? (
        <InlineAlertBanner severity="info" message={t('account.passkeys.disabledNotice')} />
      ) : null}

      {state.actionError ? <InlineAlertBanner severity="error" message={state.actionError} /> : null}

      {canRegister ? (
        <form onSubmit={handleSubmit} className="flex flex-col gap-3 sm:flex-row sm:items-end" noValidate>
          <div className="min-w-0 flex-1">
            <FormField
              id="passkey-label-input"
              label={t('account.passkeys.addLabel')}
              error={state.labelError}
            >
              <TextInput
                id="passkey-label-input"
                name="passkey_label"
                value={state.label}
                maxLength={64}
                placeholder={t('account.passkeys.addPlaceholder')}
                disabled={state.registering}
                hasError={Boolean(state.labelError)}
                onChange={(e) => state.handleLabelChange(e.target.value)}
              />
            </FormField>
          </div>
          <Button
            type="submit"
            variant="primary"
            size="md"
            loading={state.registering}
            disabled={state.registering}
            className="min-h-10 shrink-0"
            leftIcon={<Key size={15} />}
          >
            {state.registering ? t('account.passkeys.addingButton') : t('account.passkeys.addButton')}
          </Button>
        </form>
      ) : null}

      {state.isLoading ? (
        <div className="flex flex-col gap-2">
          <Skeleton variant="text" className="h-12 w-full" />
          <Skeleton variant="text" className="h-12 w-full" />
        </div>
      ) : state.isError ? (
        <InlineAlertBanner
          severity="error"
          message={t('account.passkeys.loadError')}
          action={{ label: t('account.retry'), onClick: state.refetch }}
        />
      ) : state.items.length === 0 ? (
        <EmptyState
          title={t('account.passkeys.emptyTitle')}
          description={t('account.passkeys.emptyDescription')}
        />
      ) : (
        <ul className="flex flex-col divide-y divide-line-hairline rounded-lg border border-line-hairline bg-canvas/40">
          {state.items.map((pk) => (
            <li
              key={pk.id}
              data-testid={`passkey-row-${pk.id}`}
              className="flex flex-col justify-between gap-3 p-3.5 sm:flex-row sm:items-center"
            >
              <div className="flex min-w-0 flex-col gap-1.5">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="truncate font-medium text-fg">{pk.label}</span>
                  <StatusBadge
                    variant={pk.backup_state ? 'active' : 'muted'}
                    label={
                      pk.backup_state
                        ? t('account.passkeys.syncedBadge')
                        : pk.backup_eligible
                          ? t('account.passkeys.syncEligibleBadge')
                          : t('account.passkeys.deviceBoundBadge')
                    }
                  />
                  {(pk.transports ?? []).map((tr) => (
                    <Pill key={tr} size="sm" className="bg-capsule text-fg-muted">
                      {tr}
                    </Pill>
                  ))}
                </div>
                <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-fg-muted type-meta">
                  <span>
                    {t('account.passkeys.createdPrefix')}: {formatDateTime(pk.created_at)}
                  </span>
                  <span>
                    {t('account.passkeys.lastUsedPrefix')}:{' '}
                    {pk.last_used_at ? formatDateTime(pk.last_used_at) : t('account.passkeys.neverUsed')}
                  </span>
                </div>
              </div>
              <Button
                type="button"
                variant="danger-ghost"
                size="sm"
                className="min-h-9 shrink-0 self-start sm:self-center"
                aria-label={t('account.passkeys.removeAria', { label: pk.label })}
                leftIcon={<Trash size={14} />}
                onClick={() => state.requestDelete(pk)}
              >
                {t('account.passkeys.removeButton')}
              </Button>
            </li>
          ))}
        </ul>
      )}

      <ConfirmDialog
        open={Boolean(state.pendingDelete)}
        onOpenChange={(open) => {
          if (!open) state.cancelDelete();
        }}
        variant="destructive"
        title={t('account.passkeys.removeDialog.title')}
        description={t('account.passkeys.removeDialog.description', {
          label: state.pendingDelete?.label ?? '',
        })}
        confirmLabel={t('account.passkeys.removeDialog.confirmLabel')}
        cancelLabel={t('account.cancel')}
        loading={state.isDeleting}
        onConfirm={() => void state.handleConfirmDelete()}
      />
    </section>
  );
}
