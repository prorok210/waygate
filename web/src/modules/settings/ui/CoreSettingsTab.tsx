import type { FormEvent } from 'react';
import { cn } from '@/common/cn';
import { formatApiError } from '@/common/formatApiError';
import { Button, FormField, InlineAlertBanner, Select, Skeleton, TextInput, Textarea } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useCoreSettings } from '../hooks/useCoreSettings';
import {
  FINGERPRINT_SUGGESTIONS,
  MAX_TEMPLATE_BYTES,
  formatKiB,
  getBudgetTone,
  getUtf8ByteLength,
} from '../model/settingsUtils';

export interface CoreSettingsTabProps {
  onDirtyChange: (dirty: boolean) => void;
}

interface TemplateEditorCardProps {
  id: string;
  title: string;
  description: string;
  value: string;
  error?: string;
  placeholder: string;
  onChange: (value: string) => void;
}

function TemplateEditorCard({
  id,
  title,
  description,
  value,
  error,
  placeholder,
  onChange,
}: TemplateEditorCardProps) {
  const { t } = useI18n();
  const bytes = getUtf8ByteLength(value);
  const tone = getBudgetTone(bytes, MAX_TEMPLATE_BYTES);
  const counterColor = tone === 'over' ? 'text-crit' : tone === 'warn' ? 'text-warn' : 'text-fg-muted';

  return (
    <section className="waygate-card flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-5">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="flex flex-col gap-0.5">
          <h3 className="type-heading text-fg">{title}</h3>
          <p className="type-meta text-fg-secondary">{description}</p>
        </div>
        <span
          translate="no"
          className={cn(
            'waygate-pill mono inline-flex h-6 items-center rounded-full border border-line-hairline bg-input px-2.5 text-[0.75rem] leading-none font-medium',
            counterColor,
          )}
        >
          <span className="waygate-pill-label">
            {t('settings.core.templateBudget', { used: formatKiB(bytes) })}
          </span>
        </span>
      </div>

      <FormField id={id} label={t('settings.core.templateSourceLabel', { title })} optional error={error}>
        <Textarea
          id={id}
          name={id}
          monospace
          rows={9}
          spellCheck={false}
          value={value}
          onChange={(event) => onChange(event.target.value)}
          placeholder={placeholder}
          hasError={Boolean(error) || tone === 'over'}
        />
      </FormField>
    </section>
  );
}

export function CoreSettingsTab({ onDirtyChange }: CoreSettingsTabProps) {
  const { t, lang } = useI18n();
  const state = useCoreSettings(onDirtyChange);

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    state.submitCore();
  };

  if (state.isLoading) {
    return (
      <div className="flex flex-col gap-4">
        <Skeleton variant="card" />
        <Skeleton variant="card" />
      </div>
    );
  }

  if (state.loadError) {
    const formatted = formatApiError({
      code: state.loadError.code,
      message: state.loadError.message,
      lang,
    });
    return (
      <InlineAlertBanner
        severity="error"
        title={formatted.title}
        code={formatted.displayCode}
        message={formatted.message}
        details={formatted.details}
        action={{ label: t('settings.retry'), onClick: state.retryLoad }}
      />
    );
  }

  const formattedApiError = state.apiError
    ? formatApiError({ code: state.apiError.code, message: state.apiError.message, lang })
    : null;

  return (
    <form onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
      {formattedApiError ? (
        <InlineAlertBanner
          severity="error"
          title={formattedApiError.title}
          code={formattedApiError.displayCode}
          message={formattedApiError.message}
          details={formattedApiError.details}
        />
      ) : null}

      <section className="waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-5">
        <div className="flex flex-col gap-1">
          <h2 className="type-heading-display text-fg">{t('settings.core.heading')}</h2>
          <p className="type-body text-fg-secondary">{t('settings.core.description')}</p>
        </div>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <FormField
            id="core-default-fingerprint"
            label={t('settings.core.fingerprintLabel')}
            error={state.fieldErrors.default_fingerprint}
            helperText={t('settings.core.fingerprintHelper')}
          >
            <>
              <TextInput
                id="core-default-fingerprint"
                name="default_fingerprint"
                list="waygate-fingerprint-options"
                spellCheck={false}
                value={state.form.default_fingerprint}
                onChange={(event) => state.updateField('default_fingerprint', event.target.value)}
                placeholder={t('settings.core.fingerprintPlaceholder')}
                hasError={Boolean(state.fieldErrors.default_fingerprint)}
              />
              <datalist id="waygate-fingerprint-options">
                {FINGERPRINT_SUGGESTIONS.map((option) => (
                  <option key={option} value={option} />
                ))}
              </datalist>
            </>
          </FormField>

          <FormField
            id="core-xhttp-path"
            label={t('settings.core.xhttpPathLabel')}
            error={state.fieldErrors.xhttp_path}
            helperText={t('settings.core.xhttpPathHelper')}
          >
            <TextInput
              id="core-xhttp-path"
              name="xhttp_path"
              monospace
              spellCheck={false}
              value={state.form.xhttp_path}
              onChange={(event) => state.updateField('xhttp_path', event.target.value)}
              placeholder={t('settings.core.xhttpPathPlaceholder')}
              hasError={Boolean(state.fieldErrors.xhttp_path)}
            />
          </FormField>

          <FormField
            id="core-xhttp-mode"
            label={t('settings.core.xhttpModeLabel')}
            error={state.fieldErrors.xhttp_mode}
          >
            <Select
              id="core-xhttp-mode"
              name="xhttp_mode"
              value={state.form.xhttp_mode}
              onChange={(event) => state.updateField('xhttp_mode', event.target.value)}
              hasError={Boolean(state.fieldErrors.xhttp_mode)}
            >
              {state.modeOptions.map((mode) => (
                <option key={mode} value={mode}>
                  {mode}
                </option>
              ))}
            </Select>
          </FormField>

          <FormField
            id="core-x-padding-bytes"
            label={t('settings.core.xPaddingLabel')}
            error={state.fieldErrors.x_padding_bytes}
            helperText={t('settings.core.xPaddingHelper')}
          >
            <TextInput
              id="core-x-padding-bytes"
              name="x_padding_bytes"
              monospace
              spellCheck={false}
              value={state.form.x_padding_bytes}
              onChange={(event) => state.updateField('x_padding_bytes', event.target.value)}
              placeholder={t('settings.core.xPaddingPlaceholder')}
              hasError={Boolean(state.fieldErrors.x_padding_bytes)}
            />
          </FormField>
        </div>
      </section>

      <TemplateEditorCard
        id="core-clash-template"
        title={t('settings.core.clashTitle')}
        description={t('settings.core.clashDescription')}
        value={state.form.clash_template}
        error={state.fieldErrors.clash_template}
        placeholder={t('settings.core.clashPlaceholder')}
        onChange={(value) => state.updateField('clash_template', value)}
      />

      <TemplateEditorCard
        id="core-singbox-template"
        title={t('settings.core.singboxTitle')}
        description={t('settings.core.singboxDescription')}
        value={state.form.singbox_template}
        error={state.fieldErrors.singbox_template}
        placeholder={t('settings.core.singboxPlaceholder')}
        onChange={(value) => state.updateField('singbox_template', value)}
      />

      <TemplateEditorCard
        id="core-xray-json-template"
        title={t('settings.core.xrayTitle')}
        description={t('settings.core.xrayDescription')}
        value={state.form.xray_json_template}
        error={state.fieldErrors.xray_json_template}
        placeholder={t('settings.core.xrayPlaceholder')}
        onChange={(value) => state.updateField('xray_json_template', value)}
      />

      <div className="flex flex-wrap items-center justify-end gap-2">
        {state.isDirty ? (
          <Button variant="secondary" size="md" disabled={state.isSaving} onClick={state.resetChanges}>
            {t('settings.discardChanges')}
          </Button>
        ) : null}
        <Button type="submit" variant="primary" size="md" loading={state.isSaving}>
          {t('settings.core.saveButton')}
        </Button>
      </div>
    </form>
  );
}
