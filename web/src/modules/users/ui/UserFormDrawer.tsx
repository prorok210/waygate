import type { Schemas } from '@/api/types';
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
import { validateVPNUsername } from '../model/validateVPNUsername';

export interface UserFormDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  mode: 'create' | 'edit';
  user?: Schemas['UserDTO'] | null;
  chains?: readonly Schemas['ChainDTO'][];
  onSuccess?: (user: Schemas['UserDTO']) => void;
}

interface UserFormBodyProps {
  mode: 'create' | 'edit';
  user?: Schemas['UserDTO'] | null;
  chains: readonly Schemas['ChainDTO'][];
  onClose: () => void;
  onSuccess?: (user: Schemas['UserDTO']) => void;
}

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

function UserFormBody({ mode, user, chains, onClose, onSuccess }: UserFormBodyProps) {
  const { t } = useI18n();
  const {
    form,
    includeInitialSub,
    subChainIds,
    toggleInitialSub,
    toggleSubChain,
    validateUsernameOnBlur,
    formError,
    isDirty,
    isPending,
    handleSubmit,
  } = useUserForm({ mode, user, onClose, onSuccess });

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      size="md"
      dirty={isDirty}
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
          <Button variant="ghost" size="md" disabled={isPending} onClick={requestClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="user-form" variant="primary" size="md" loading={isPending}>
            {mode === 'create' ? t('users.form.createSubmit') : t('users.form.saveSubmit')}
          </Button>
        </>
      )}
    >
      <form id="user-form" onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
        {formError ? <InlineAlertBanner severity="error" message={formError} /> : null}

        <form.Field name="username" validators={{ onBlur: ({ value }) => validateUsernameOnBlur(value) }}>
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <FormField
                id="user-username"
                label={t('users.form.usernameLabel')}
                required
                helperText={t('users.form.usernameHelper')}
                error={error}
              >
                <TextInput
                  id="user-username"
                  name="username"
                  value={field.state.value}
                  spellCheck={false}
                  autoComplete="off"
                  placeholder={t('users.form.usernamePlaceholder')}
                  hasError={Boolean(error)}
                  onChange={(e) => {
                    const next = e.target.value;
                    field.handleChange(next);
                    if (error) {
                      const check = validateVPNUsername(next);
                      field.setMeta((prev) => ({
                        ...prev,
                        errorMap: {
                          ...prev.errorMap,
                          onSubmit: check.valid ? undefined : check.error,
                          onBlur: undefined,
                          onServer: undefined,
                        },
                      }));
                    }
                  }}
                  onBlur={field.handleBlur}
                />
              </FormField>
            );
          }}
        </form.Field>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <form.Field name="displayName">
            {(field) => (
              <FormField
                id="user-display-name"
                label={t('users.form.displayNameLabel')}
                optional
                optionalLabel={t('common.optional')}
              >
                <TextInput
                  id="user-display-name"
                  name="display_name"
                  value={field.state.value}
                  maxLength={128}
                  autoComplete="off"
                  placeholder={t('users.form.displayNamePlaceholder')}
                  onChange={(e) => field.handleChange(e.target.value)}
                />
              </FormField>
            )}
          </form.Field>

          <form.Field name="telegramId">
            {(field) => (
              <FormField
                id="user-telegram-id"
                label={t('users.form.telegramIdLabel')}
                optional
                optionalLabel={t('common.optional')}
              >
                <TextInput
                  id="user-telegram-id"
                  name="telegram_id"
                  value={field.state.value}
                  spellCheck={false}
                  maxLength={64}
                  autoComplete="off"
                  placeholder={t('users.form.telegramIdPlaceholder')}
                  onChange={(e) => field.handleChange(e.target.value)}
                />
              </FormField>
            )}
          </form.Field>
        </div>

        <form.Field name="status">
          {(field) => (
            <FormField id="user-status" label={t('users.form.accountStatusLabel')}>
              <Select
                id="user-status"
                name="status"
                value={field.state.value}
                onChange={(e) => field.handleChange(e.target.value as Schemas['UserStatus'])}
              >
                <option value="active">{t('common.active')}</option>
                <option value="disabled">{t('common.disabled')}</option>
              </Select>
            </FormField>
          )}
        </form.Field>

        <form.Field name="note">
          {(field) => (
            <FormField
              id="user-note"
              label={t('users.form.noteLabel')}
              optional
              optionalLabel={t('common.optional')}
            >
              <Textarea
                id="user-note"
                name="note"
                rows={3}
                value={field.state.value}
                maxLength={512}
                placeholder={t('users.form.notePlaceholder')}
                onChange={(e) => field.handleChange(e.target.value)}
              />
            </FormField>
          )}
        </form.Field>

        {mode === 'create' ? (
          <div className="rounded-md border border-line-hairline bg-input">
            <button
              type="button"
              aria-expanded={includeInitialSub}
              onClick={toggleInitialSub}
              className="waygate-touch-target flex w-full items-center justify-between gap-2 px-3.5 py-3 text-left"
            >
              <span className="type-table text-fg">{t('users.form.initialSubToggle')}</span>
              <Chevron size={14} direction={includeInitialSub ? 'down' : 'right'} />
            </button>

            {includeInitialSub ? (
              <div className="flex flex-col gap-3.5 border-t border-line-divider p-3.5">
                <form.Field name="subName">
                  {(field) => {
                    const error = firstErrorString(field.state.meta.errors);
                    return (
                      <FormField id="init-sub-name" label={t('users.form.subNameLabel')} error={error}>
                        <TextInput
                          id="init-sub-name"
                          name="initial_subscription_name"
                          value={field.state.value}
                          spellCheck={false}
                          placeholder={t('users.form.subNamePlaceholder')}
                          hasError={Boolean(error)}
                          onChange={(e) => {
                            field.handleChange(e.target.value);
                            if (field.state.meta.errorMap.onSubmit) {
                              field.setMeta((prev) => ({
                                ...prev,
                                errorMap: { ...prev.errorMap, onSubmit: undefined },
                              }));
                            }
                          }}
                        />
                      </FormField>
                    );
                  }}
                </form.Field>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <form.Field name="subStatus">
                    {(field) => (
                      <FormField id="init-sub-status" label={t('common.status')}>
                        <Select
                          id="init-sub-status"
                          value={field.state.value}
                          onChange={(e) =>
                            field.handleChange(e.target.value as Schemas['SubscriptionStatus'])
                          }
                        >
                          <option value="active">{t('common.active')}</option>
                          <option value="disabled">{t('common.disabled')}</option>
                        </Select>
                      </FormField>
                    )}
                  </form.Field>

                  <form.Field name="subLimitGiB">
                    {(field) => {
                      const error = firstErrorString(field.state.meta.errors);
                      const setLimit = (val: string) => {
                        field.handleChange(val);
                        if (field.state.meta.errorMap.onSubmit) {
                          field.setMeta((prev) => ({
                            ...prev,
                            errorMap: { ...prev.errorMap, onSubmit: undefined },
                          }));
                        }
                      };
                      return (
                        <FormField
                          id="init-sub-limit"
                          label={t('users.form.limitGibLabel')}
                          helperText={
                            field.state.value.trim() === ''
                              ? t('users.form.limitHelperEmpty')
                              : Number(field.state.value) === 0
                                ? t('users.form.limitHelperZero')
                                : t('users.form.limitHelperDefault')
                          }
                          error={error}
                        >
                          <div className="flex items-center gap-2">
                            <TextInput
                              id="init-sub-limit"
                              type="number"
                              min="0"
                              step="0.5"
                              inputMode="decimal"
                              value={field.state.value}
                              hasError={Boolean(error)}
                              onChange={(e) => setLimit(e.target.value)}
                            />
                            <Button type="button" variant="secondary" size="sm" onClick={() => setLimit('0')}>
                              {t('subscriptions.unlimited')}
                            </Button>
                          </div>
                        </FormField>
                      );
                    }}
                  </form.Field>
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <form.Field name="subResetStrategy">
                    {(field) => (
                      <FormField id="init-sub-reset" label={t('users.form.resetScheduleLabel')}>
                        <Select
                          id="init-sub-reset"
                          value={field.state.value}
                          onChange={(e) =>
                            field.handleChange(e.target.value as Schemas['TrafficResetStrategy'])
                          }
                        >
                          <option value="none">{t('subscriptions.resetScheduleOptions.none')}</option>
                          <option value="day">{t('subscriptions.resetScheduleOptions.day')}</option>
                          <option value="week">{t('subscriptions.resetScheduleOptions.week')}</option>
                          <option value="month">{t('subscriptions.resetScheduleOptions.month')}</option>
                        </Select>
                      </FormField>
                    )}
                  </form.Field>

                  <form.Field name="subExpireDate">
                    {(field) => (
                      <FormField
                        id="init-sub-expire"
                        label={t('users.form.expiryDateLabel')}
                        optional
                        optionalLabel={t('common.optional')}
                      >
                        <TextInput
                          id="init-sub-expire"
                          type="date"
                          value={field.state.value}
                          onChange={(e) => field.handleChange(e.target.value)}
                        />
                      </FormField>
                    )}
                  </form.Field>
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
                            checked={subChainIds.includes(chain.id)}
                            onChange={() => toggleSubChain(chain.id)}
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

                <form.Field name="subNote">
                  {(field) => (
                    <FormField
                      id="init-sub-note"
                      label={t('users.form.subNoteLabel')}
                      optional
                      optionalLabel={t('common.optional')}
                    >
                      <TextInput
                        id="init-sub-note"
                        value={field.state.value}
                        maxLength={512}
                        placeholder={t('users.form.subNotePlaceholder')}
                        onChange={(e) => field.handleChange(e.target.value)}
                      />
                    </FormField>
                  )}
                </form.Field>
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
