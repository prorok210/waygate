import type { ChainDTO, SubscriptionStatus, TrafficResetStrategy, UserDTO, UserStatus } from '@/api/types';
import {
  Button,
  Chevron,
  Dialog,
  FormField,
  InlineAlertBanner,
  Select,
  TextInput,
  Textarea,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useUserForm } from '../hooks/useUserForm';

export interface UserFormDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  mode: 'create' | 'edit';
  user?: UserDTO | null;
  chains?: readonly ChainDTO[];
  onSuccess?: (user: UserDTO) => void;
}

interface UserFormBodyProps {
  mode: 'create' | 'edit';
  user?: UserDTO | null;
  chains: readonly ChainDTO[];
  onClose: () => void;
  onSuccess?: (user: UserDTO) => void;
}

function UserFormBody({ mode, user, chains, onClose, onSuccess }: UserFormBodyProps) {
  const { t } = useI18n();
  const form = useUserForm({ mode, user, onClose, onSuccess });

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      size="md"
      dirty={form.isDirty}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      closeLabel={t('common.close')}
      title={
        mode === 'create'
          ? t('users.form.createTitle')
          : t('users.form.editTitle', { username: user?.username ?? '' })
      }
      description={mode === 'create' ? t('users.form.createSubtitle') : t('users.form.editSubtitle')}
      footer={({ requestClose }) => (
        <>
          <Button variant="ghost" size="md" disabled={form.isPending} onClick={requestClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="user-form" variant="primary" size="md" loading={form.isPending}>
            {mode === 'create' ? t('users.form.createSubmit') : t('users.form.saveSubmit')}
          </Button>
        </>
      )}
    >
      <form id="user-form" onSubmit={form.handleSubmit} className="flex flex-col gap-4" noValidate>
        {form.formError ? <InlineAlertBanner severity="error" message={form.formError} /> : null}

        <FormField
          id="user-username"
          label={t('users.form.usernameLabel')}
          required
          helperText={t('users.form.usernameHelper')}
          error={form.usernameError}
        >
          <TextInput
            id="user-username"
            name="username"
            value={form.username}
            spellCheck={false}
            autoComplete="off"
            placeholder={t('users.form.usernamePlaceholder')}
            hasError={Boolean(form.usernameError)}
            onChange={(e) => form.handleUsernameChange(e.target.value)}
            onBlur={form.handleUsernameBlur}
          />
        </FormField>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <FormField id="user-display-name" label={t('users.form.displayNameLabel')} optional>
            <TextInput
              id="user-display-name"
              name="display_name"
              value={form.displayName}
              maxLength={128}
              autoComplete="off"
              placeholder={t('users.form.displayNamePlaceholder')}
              onChange={(e) => form.setDisplayName(e.target.value)}
            />
          </FormField>

          <FormField id="user-telegram-id" label={t('users.form.telegramIdLabel')} optional>
            <TextInput
              id="user-telegram-id"
              name="telegram_id"
              value={form.telegramId}
              spellCheck={false}
              maxLength={64}
              autoComplete="off"
              placeholder={t('users.form.telegramIdPlaceholder')}
              onChange={(e) => form.setTelegramId(e.target.value)}
            />
          </FormField>
        </div>

        <FormField id="user-status" label={t('users.form.accountStatusLabel')}>
          <Select
            id="user-status"
            name="status"
            value={form.status}
            onChange={(e) => form.setStatus(e.target.value as UserStatus)}
          >
            <option value="active">{t('common.active')}</option>
            <option value="disabled">{t('common.disabled')}</option>
          </Select>
        </FormField>

        <FormField id="user-note" label={t('users.form.noteLabel')} optional>
          <Textarea
            id="user-note"
            name="note"
            rows={3}
            value={form.note}
            maxLength={512}
            placeholder={t('users.form.notePlaceholder')}
            onChange={(e) => form.setNote(e.target.value)}
          />
        </FormField>

        {mode === 'create' ? (
          <div className="rounded-md border border-line-hairline bg-input">
            <button
              type="button"
              aria-expanded={form.includeInitialSub}
              onClick={form.toggleInitialSub}
              className="waygate-touch-target flex w-full items-center justify-between gap-2 px-3.5 py-3 text-left"
            >
              <span className="type-table text-fg">{t('users.form.initialSubToggle')}</span>
              <Chevron size={14} direction={form.includeInitialSub ? 'down' : 'right'} />
            </button>

            {form.includeInitialSub ? (
              <div className="flex flex-col gap-3.5 border-t border-line-divider p-3.5">
                <FormField id="init-sub-name" label={t('users.form.subNameLabel')} error={form.subNameError}>
                  <TextInput
                    id="init-sub-name"
                    name="initial_subscription_name"
                    value={form.subName}
                    spellCheck={false}
                    placeholder={t('users.form.subNamePlaceholder')}
                    hasError={Boolean(form.subNameError)}
                    onChange={(e) => form.setSubName(e.target.value)}
                  />
                </FormField>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <FormField id="init-sub-status" label={t('common.status')}>
                    <Select
                      id="init-sub-status"
                      value={form.subStatus}
                      onChange={(e) => form.setSubStatus(e.target.value as SubscriptionStatus)}
                    >
                      <option value="active">{t('common.active')}</option>
                      <option value="disabled">{t('common.disabled')}</option>
                    </Select>
                  </FormField>

                  <FormField
                    id="init-sub-limit"
                    label={t('users.form.limitGibLabel')}
                    helperText={
                      form.subLimitGiB.trim() === ''
                        ? t('users.form.limitHelperEmpty')
                        : Number(form.subLimitGiB) === 0
                          ? t('users.form.limitHelperZero')
                          : t('users.form.limitHelperDefault')
                    }
                    error={form.subLimitError}
                  >
                    <div className="flex items-center gap-2">
                      <TextInput
                        id="init-sub-limit"
                        type="number"
                        min="0"
                        step="0.5"
                        inputMode="decimal"
                        value={form.subLimitGiB}
                        hasError={Boolean(form.subLimitError)}
                        onChange={(e) => form.setSubLimitGiB(e.target.value)}
                      />
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        onClick={() => form.setSubLimitGiB('0')}
                      >
                        {t('subscriptions.unlimited')}
                      </Button>
                    </div>
                  </FormField>
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <FormField id="init-sub-reset" label={t('users.form.resetScheduleLabel')}>
                    <Select
                      id="init-sub-reset"
                      value={form.subResetStrategy}
                      onChange={(e) => form.setSubResetStrategy(e.target.value as TrafficResetStrategy)}
                    >
                      <option value="none">{t('subscriptions.resetScheduleOptions.none')}</option>
                      <option value="day">{t('subscriptions.resetScheduleOptions.day')}</option>
                      <option value="week">{t('subscriptions.resetScheduleOptions.week')}</option>
                      <option value="month">{t('subscriptions.resetScheduleOptions.month')}</option>
                    </Select>
                  </FormField>

                  <FormField id="init-sub-expire" label={t('users.form.expiryDateLabel')} optional>
                    <TextInput
                      id="init-sub-expire"
                      type="date"
                      value={form.subExpireDate}
                      onChange={(e) => form.setSubExpireDate(e.target.value)}
                    />
                  </FormField>
                </div>

                {chains.length > 0 ? (
                  <fieldset className="flex flex-col gap-1.5">
                    <legend className="type-meta mb-1 text-fg-secondary">
                      {t('users.form.routingChainsLegend')}
                    </legend>
                    <div className="flex max-h-32 flex-col gap-1 overflow-y-auto rounded-sm border border-line-divider bg-surface p-2">
                      {chains.map((chain) => (
                        <label
                          key={chain.id}
                          className="waygate-touch-target flex cursor-pointer items-center gap-2 rounded-sm px-1.5 py-1 hover:bg-elevated"
                        >
                          <input
                            type="checkbox"
                            checked={form.subChainIds.includes(chain.id)}
                            onChange={() => form.toggleSubChain(chain.id)}
                            className="size-4 accent-accent"
                          />
                          <span translate="no" className="type-table text-fg">
                            {chain.name}
                          </span>
                        </label>
                      ))}
                    </div>
                  </fieldset>
                ) : null}

                <FormField id="init-sub-note" label={t('users.form.subNoteLabel')} optional>
                  <TextInput
                    id="init-sub-note"
                    value={form.subNote}
                    maxLength={512}
                    placeholder={t('users.form.subNotePlaceholder')}
                    onChange={(e) => form.setSubNote(e.target.value)}
                  />
                </FormField>
              </div>
            ) : null}
          </div>
        ) : null}
      </form>
    </Dialog>
  );
}

export function UserFormDrawer({
  open,
  onOpenChange,
  mode,
  user,
  chains = [],
  onSuccess,
}: UserFormDrawerProps) {
  if (!open) return null;

  return (
    <UserFormBody
      key={`${mode}-${user?.id ?? 'new'}`}
      mode={mode}
      user={user}
      chains={chains}
      onClose={() => onOpenChange(false)}
      onSuccess={onSuccess}
    />
  );
}
