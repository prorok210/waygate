import type { FormEvent } from 'react';
import type { Schemas } from '@/api/types';
import { Button, Dialog, FormField, InlineAlertBanner, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useWebhookForm } from '../hooks/useWebhookForm';
import { ALL_WEBHOOK_EVENTS, WEBHOOK_EVENT_GROUPS } from '../model/webhookUtils';

export interface WebhookFormDialogProps {
  open: boolean;
  editing: Schemas['EventWebhookDTO'] | null;
  onOpenChange: (open: boolean) => void;
  onCreated: (res: Schemas['CreateEventWebhookResponse']) => void;
}

export function WebhookFormDialog({ open, editing, onOpenChange, onCreated }: WebhookFormDialogProps) {
  const { t } = useI18n();
  const state = useWebhookForm(editing, onOpenChange, onCreated);

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    state.submit();
  };

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      dirty={state.isDirty}
      title={editing ? t('webhooks.formDialog.editTitle') : t('webhooks.formDialog.createTitle')}
      description={
        editing ? t('webhooks.formDialog.editDescription') : t('webhooks.formDialog.createDescription')
      }
      closeLabel={t('common.dialog.closeAria')}
      footer={
        <div className="flex flex-wrap items-center justify-end gap-2">
          <Button
            variant="secondary"
            size="md"
            disabled={state.isPending}
            onClick={() => onOpenChange(false)}
          >
            {t('webhooks.formDialog.cancel')}
          </Button>
          <Button
            type="submit"
            form="event-webhook-form"
            variant="primary"
            size="md"
            loading={state.isPending}
          >
            {editing ? t('webhooks.formDialog.saveSubmit') : t('webhooks.formDialog.createSubmit')}
          </Button>
        </div>
      }
    >
      <form id="event-webhook-form" onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
        {state.apiError ? (
          <InlineAlertBanner
            severity="error"
            code={state.apiError.code}
            message={state.apiError.message}
            retryAfterSec={state.apiError.retryAfterSec}
          />
        ) : null}

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
          <FormField
            id="webhook-name"
            label={t('webhooks.formDialog.nameLabel')}
            required
            error={
              state.fieldErrors.name
                ? t(`webhooks.formDialog.validation.${state.fieldErrors.name}`)
                : undefined
            }
            className="sm:col-span-2"
          >
            <TextInput
              id="webhook-name"
              name="name"
              value={state.name}
              onChange={(event) => state.setName(event.target.value)}
              placeholder={t('webhooks.formDialog.namePlaceholder')}
              hasError={Boolean(state.fieldErrors.name)}
              maxLength={100}
            />
          </FormField>

          <FormField
            id="webhook-timeout"
            label={t('webhooks.formDialog.timeoutLabel')}
            helperText={t('webhooks.formDialog.timeoutHelper')}
            error={
              state.fieldErrors.timeout_seconds
                ? t(`webhooks.formDialog.validation.${state.fieldErrors.timeout_seconds}`)
                : undefined
            }
          >
            <TextInput
              id="webhook-timeout"
              name="timeout_seconds"
              type="number"
              min={1}
              max={30}
              value={state.timeoutSeconds}
              onChange={(event) => state.setTimeoutSeconds(event.target.value)}
              hasError={Boolean(state.fieldErrors.timeout_seconds)}
              monospace
            />
          </FormField>
        </div>

        <FormField
          id="webhook-url"
          label={t('webhooks.formDialog.urlLabel')}
          required
          helperText={t('webhooks.formDialog.urlHelper')}
          error={
            state.fieldErrors.url ? t(`webhooks.formDialog.validation.${state.fieldErrors.url}`) : undefined
          }
        >
          <TextInput
            id="webhook-url"
            name="url"
            type="url"
            spellCheck={false}
            monospace
            value={state.url}
            onChange={(event) => state.setUrl(event.target.value)}
            placeholder={t('webhooks.formDialog.urlPlaceholder')}
            hasError={Boolean(state.fieldErrors.url)}
          />
        </FormField>

        <div className="waygate-touch-target flex items-center justify-between gap-3 rounded-md bg-capsule/60 px-3.5 py-2.5">
          <label htmlFor="webhook-enabled" className="type-table cursor-pointer text-fg">
            {t('webhooks.formDialog.enabledLabel')}
          </label>
          <Switch id="webhook-enabled" checked={state.enabled} onCheckedChange={state.setEnabled} />
        </div>

        <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-capsule/40 p-3.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-col gap-0.5">
              <span className="type-table text-fg">{t('webhooks.formDialog.eventsLabel')}</span>
              <span className="type-meta text-fg-secondary">{t('webhooks.formDialog.eventsHelper')}</span>
            </div>
            <div className="flex items-center gap-2">
              <Button variant="secondary" size="sm" onClick={() => state.setEvents([...ALL_WEBHOOK_EVENTS])}>
                {t('webhooks.formDialog.selectAll')}
              </Button>
              <Button variant="secondary" size="sm" onClick={() => state.setEvents([])}>
                {t('webhooks.formDialog.clearAll')}
              </Button>
            </div>
          </div>

          {state.fieldErrors.events ? (
            <p role="alert" className="type-meta text-crit">
              {t(`webhooks.formDialog.validation.${state.fieldErrors.events}`)}
            </p>
          ) : null}

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {WEBHOOK_EVENT_GROUPS.map((group) => (
              <fieldset key={group.id} className="flex flex-col gap-1.5">
                <legend className="type-header mb-1 text-fg-muted">
                  {t(`webhooks.eventGroups.${group.id}`)}
                </legend>
                {group.events.map((eventType) => {
                  const checked = state.events.includes(eventType);
                  return (
                    <label
                      key={eventType}
                      className="waygate-touch-target flex cursor-pointer items-center gap-2.5 rounded-sm px-2 py-1 hover:bg-elevated/60"
                    >
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={() => state.toggleEvent(eventType)}
                        className="size-4 shrink-0 accent-accent"
                      />
                      <code translate="no" className="type-mono-sm text-fg">
                        {t(`webhooks.events.${eventType}`)}
                      </code>
                    </label>
                  );
                })}
              </fieldset>
            ))}
          </div>
        </div>
      </form>
    </Dialog>
  );
}
