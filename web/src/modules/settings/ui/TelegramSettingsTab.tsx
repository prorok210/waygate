import type { FormEvent } from 'react';
import {
  Button,
  CloseIcon,
  FormField,
  InlineAlertBanner,
  PillLabel,
  Plus,
  SecretInput,
  Select,
  Skeleton,
  StatusBadge,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { useTelegramSettings } from '../hooks/useTelegramSettings';

export interface TelegramSettingsTabProps {
  onDirtyChange: (dirty: boolean) => void;
}

export function TelegramSettingsTab({ onDirtyChange }: TelegramSettingsTabProps) {
  const { t } = useI18n();
  const { canMutate } = useOptionalAuth();
  const state = useTelegramSettings(onDirtyChange);

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    if (!canMutate) return;
    state.submitTelegram();
  };

  if (state.isLoading) {
    return (
      <div className="waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-5">
        <Skeleton variant="text" width="220px" />
        <Skeleton variant="row" />
        <Skeleton variant="row" />
      </div>
    );
  }

  if (state.loadError) {
    return (
      <InlineAlertBanner
        severity="error"
        code={state.loadError.code}
        message={state.loadError.message}
        action={{ label: t('settings.retry'), onClick: state.retryLoad }}
      />
    );
  }

  return (
    <form onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
      {state.formError ? (
        <InlineAlertBanner severity="error" code={state.formError.code} message={state.formError.message} />
      ) : null}

      {state.notifyFeedback ? (
        <InlineAlertBanner
          severity={state.notifyFeedback.severity}
          code={state.notifyFeedback.code}
          message={state.notifyFeedback.message}
          retryAfterSec={state.notifyFeedback.retryAfterSec}
        />
      ) : null}

      <section className="waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line-divider pb-4">
          <div className="flex flex-col gap-1">
            <h2 className="type-heading-display text-fg">{t('settings.telegram.heading')}</h2>
            <p className="type-body text-fg-secondary">{t('settings.telegram.description')}</p>
          </div>

          <StatusBadge
            variant={state.tokenConfigured ? 'active' : 'muted'}
            label={
              state.tokenConfigured
                ? t('settings.telegram.tokenConfigured')
                : t('settings.telegram.tokenMissing')
            }
          />
        </div>

        <label
          className={`waygate-touch-target flex items-center gap-2.5 rounded-md bg-capsule/60 px-3.5 py-2.5 ${!canMutate ? 'cursor-not-allowed opacity-60' : 'cursor-pointer'}`}
        >
          <input
            type="checkbox"
            checked={state.activeForm.enabled}
            disabled={!canMutate}
            onChange={(event) => state.handleToggleEnabled(event.target.checked)}
            className="size-4 shrink-0 accent-accent disabled:cursor-not-allowed"
          />
          <span className="type-table text-fg">{t('settings.telegram.enableDelivery')}</span>
        </label>

        <div
          className={
            state.hasSelectableApiBaseUrl || state.hasCustomApiBaseUrl
              ? 'grid grid-cols-1 gap-4 md:grid-cols-2'
              : 'grid grid-cols-1 gap-4'
          }
        >
          <div className="flex flex-col gap-2">
            <FormField
              id="telegram-bot-token"
              label={t('settings.telegram.botTokenLabel')}
              required={state.requiresTokenForBaseUrlChange}
              optional={state.tokenConfigured && !state.clearToken && !state.requiresTokenForBaseUrlChange}
              optionalLabel={t('common.optional')}
              helperText={
                state.requiresTokenForBaseUrlChange
                  ? t('settings.telegram.botTokenHelperUrlChanged')
                  : state.tokenConfigured
                    ? t('settings.telegram.botTokenHelperConfigured')
                    : t('settings.telegram.botTokenHelperMissing')
              }
            >
              <SecretInput
                id="telegram-bot-token"
                name="bot_token"
                revealLabel={t('common.revealSecret')}
                hideLabel={t('common.hideSecret')}
                value={state.botToken}
                disabled={!canMutate}
                readOnly={state.clearToken}
                onChange={(event) => state.handleBotTokenChange(event.target.value)}
                autoComplete="off"
                placeholder={
                  state.clearToken
                    ? t('settings.telegram.botTokenPlaceholderClearing')
                    : state.requiresTokenForBaseUrlChange
                      ? t('settings.telegram.botTokenPlaceholderMissing')
                      : state.tokenConfigured
                        ? t('settings.telegram.botTokenPlaceholderConfigured')
                        : t('settings.telegram.botTokenPlaceholderMissing')
                }
              />
            </FormField>

            <label
              className={`waygate-touch-target flex items-center gap-2 text-[0.8125rem] text-fg-secondary ${!canMutate || !state.canClearToken ? 'cursor-not-allowed' : 'cursor-pointer'}`}
            >
              <input
                type="checkbox"
                checked={state.clearToken}
                disabled={!canMutate || !state.canClearToken}
                onChange={(event) => state.handleClearTokenToggle(event.target.checked)}
                className="size-4 shrink-0 accent-accent disabled:cursor-not-allowed disabled:opacity-45"
              />
              <span>{t('settings.telegram.clearStoredToken')}</span>
            </label>
          </div>

          {state.hasSelectableApiBaseUrl ? (
            <FormField
              id="telegram-api-base-url"
              label={t('settings.telegram.apiBaseUrlLabel')}
              helperText={t('settings.telegram.apiBaseUrlSelectHelper')}
              error={state.apiBaseUrlError}
            >
              <Select
                id="telegram-api-base-url"
                name="api_base_url"
                disabled={!canMutate}
                value={state.activeForm.api_base_url || 'https://api.telegram.org'}
                hasError={Boolean(state.apiBaseUrlError)}
                onChange={(event) => state.handleApiBaseUrlChange(event.target.value)}
              >
                {state.apiBaseUrlOptions.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </Select>
            </FormField>
          ) : state.hasCustomApiBaseUrl ? (
            <FormField
              id="telegram-api-base-url"
              label={t('settings.telegram.apiBaseUrlLabel')}
              helperText={t('settings.telegram.apiBaseUrlReadOnlyHelper')}
            >
              <TextInput
                id="telegram-api-base-url"
                name="api_base_url"
                type="url"
                readOnly
                spellCheck={false}
                monospace
                value={state.activeForm.api_base_url}
              />
            </FormField>
          ) : null}
        </div>

        <div className="flex flex-col gap-2.5 rounded-md bg-capsule/60 p-4">
          <div className="flex flex-col gap-0.5">
            <label htmlFor="telegram-chat-id-input" className="type-table text-fg">
              {t('settings.telegram.allowedChatIdsLabel')}
            </label>
            <p className="type-meta text-fg-secondary">{t('settings.telegram.allowedChatIdsHelper')}</p>
          </div>

          {canMutate ? (
            <div className="flex flex-wrap items-center gap-2">
              <TextInput
                id="telegram-chat-id-input"
                name="chat_id_draft"
                value={state.chatIdDraft}
                onChange={(event) => state.handleChatIdDraftChange(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === 'Enter') {
                    event.preventDefault();
                    state.handleAddChatId();
                  }
                }}
                monospace
                spellCheck={false}
                placeholder={t('settings.telegram.chatIdPlaceholder')}
                hasError={Boolean(state.chatIdError)}
                className="max-w-[260px]"
              />
              <Button
                variant="secondary"
                size="md"
                leftIcon={<Plus size={15} />}
                onClick={state.handleAddChatId}
              >
                {t('settings.telegram.addChatIdButton')}
              </Button>
            </div>
          ) : null}

          {state.chatIdError ? (
            <p role="alert" className="type-meta text-crit">
              {state.chatIdError}
            </p>
          ) : null}

          {state.activeForm.allowed_chat_ids.length > 0 ? (
            <div
              className="flex flex-wrap items-center gap-2 pt-1"
              aria-label={t('settings.telegram.configuredChatIdsAria')}
            >
              {state.activeForm.allowed_chat_ids.map((chatId) => (
                <span
                  key={chatId}
                  className="waygate-pill inline-flex h-7 items-center gap-1.5 rounded-sm bg-elevated pr-1 pl-2.5 leading-none text-fg"
                >
                  <PillLabel translate="no" className="mono text-[0.75rem] font-medium">
                    {chatId}
                  </PillLabel>
                  {canMutate ? (
                    <button
                      type="button"
                      aria-label={t('settings.telegram.removeChatIdAria', { id: chatId })}
                      onClick={() => state.handleRemoveChatId(chatId)}
                      className="waygate-touch-target grid size-6 place-items-center rounded-sm text-fg-secondary hover:bg-elevated-hover hover:text-fg"
                    >
                      <CloseIcon size={12} />
                    </button>
                  ) : null}
                </span>
              ))}
            </div>
          ) : (
            <p className="type-meta text-fg-muted">{t('settings.telegram.noChatIds')}</p>
          )}
        </div>

        {canMutate ? (
          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-line-divider pt-4">
            <Button
              variant="secondary"
              size="md"
              loading={state.isTestingNotify}
              onClick={state.triggerTestNotify}
            >
              {t('settings.telegram.testNotificationButton')}
            </Button>

            <div className="flex flex-wrap items-center gap-2">
              {state.isDirty ? (
                <Button
                  variant="secondary"
                  size="md"
                  disabled={state.isSaving}
                  onClick={state.resetAllDrafts}
                >
                  {t('settings.discardChanges')}
                </Button>
              ) : null}
              <Button type="submit" variant="primary" size="md" loading={state.isSaving}>
                {t('settings.telegram.saveButton')}
              </Button>
            </div>
          </div>
        ) : null}
      </section>
    </form>
  );
}
