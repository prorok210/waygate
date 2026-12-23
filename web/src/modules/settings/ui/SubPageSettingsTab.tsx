import type { FormEvent } from 'react';
import { cn } from '@/common/cn';
import { formatApiError } from '@/common/formatApiError';
import {
  Button,
  ConfirmDialog,
  FormField,
  InlineAlertBanner,
  Pill,
  Select,
  Skeleton,
  TextInput,
  Textarea,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { useSubPagePreview } from '../hooks/useSubPagePreview';
import { formatKiB } from '../model/settingsUtils';
import { SUB_PAGE_APPS } from '../model/subPageTelegramUtils';
import { SubPagePreviewPane } from './SubPagePreviewPane';

export interface SubPageSettingsTabProps {
  onDirtyChange: (dirty: boolean) => void;
}

export function SubPageSettingsTab({ onDirtyChange }: SubPageSettingsTabProps) {
  const { t, lang } = useI18n();
  const { canMutate } = useOptionalAuth();
  const state = useSubPagePreview(onDirtyChange);

  const handleSave = (event: FormEvent) => {
    event.preventDefault();
    if (!canMutate) return;
    state.submitSave();
  };

  if (state.isLoading) {
    return (
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <Skeleton variant="chart" className="xl:col-span-6" />
        <Skeleton variant="chart" className="xl:col-span-6" />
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

  const counterColor =
    state.templateTone === 'over'
      ? 'text-crit'
      : state.templateTone === 'warn'
        ? 'text-warn'
        : 'text-fg-muted';

  return (
    <div className="grid grid-cols-1 gap-4 xl:grid-cols-12 xl:items-start">
      <form
        onSubmit={handleSave}
        noValidate
        className="waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 xl:col-span-6"
      >
        <div className="flex flex-col gap-1 border-b border-line-divider pb-4">
          <h2 className="type-heading-display text-fg">{t('settings.subPage.heading')}</h2>
          <p className="type-body text-fg-secondary">{t('settings.subPage.description')}</p>
        </div>

        {state.usingTemplateFile ? (
          <InlineAlertBanner severity="info" message={t('settings.subPage.externalTemplateNotice')} />
        ) : null}

        {formattedApiError ? (
          <InlineAlertBanner
            severity="error"
            title={formattedApiError.title}
            code={formattedApiError.displayCode}
            message={formattedApiError.message}
            details={formattedApiError.details}
          />
        ) : null}

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <FormField
            id="subpage-title"
            label={t('settings.subPage.pageTitleLabel')}
            error={state.fieldErrors.title}
          >
            <TextInput
              id="subpage-title"
              name="title"
              disabled={!canMutate}
              value={state.form.title}
              onChange={(event) => state.updateField('title', event.target.value)}
              placeholder={t('settings.subPage.pageTitlePlaceholder')}
              hasError={Boolean(state.fieldErrors.title)}
            />
          </FormField>

          <FormField
            id="subpage-subtitle"
            label={t('settings.subPage.subtitleLabel')}
            optional
            optionalLabel={t('common.optional')}
            error={state.fieldErrors.subtitle}
          >
            <TextInput
              id="subpage-subtitle"
              name="subtitle"
              disabled={!canMutate}
              value={state.form.subtitle}
              onChange={(event) => state.updateField('subtitle', event.target.value)}
              placeholder={t('settings.subPage.subtitlePlaceholder')}
              hasError={Boolean(state.fieldErrors.subtitle)}
            />
          </FormField>
        </div>

        <FormField
          id="subpage-announcement"
          label={t('settings.subPage.announcementLabel')}
          optional
          optionalLabel={t('common.optional')}
          error={state.fieldErrors.announcement}
          helperText={t('settings.subPage.announcementHelper')}
        >
          <TextInput
            id="subpage-announcement"
            name="announcement"
            disabled={!canMutate}
            value={state.form.announcement}
            onChange={(event) => state.updateField('announcement', event.target.value)}
            placeholder={t('settings.subPage.announcementPlaceholder')}
            hasError={Boolean(state.fieldErrors.announcement)}
          />
        </FormField>

        <FormField
          id="subpage-announce-url"
          label={t('settings.subPage.announceUrlLabel')}
          optional
          optionalLabel={t('common.optional')}
          error={state.fieldErrors.announce_url}
          helperText={t('settings.subPage.announceUrlHelper')}
        >
          <TextInput
            id="subpage-announce-url"
            name="announce_url"
            type="url"
            spellCheck={false}
            disabled={!canMutate}
            value={state.form.announce_url}
            onChange={(event) => state.updateField('announce_url', event.target.value)}
            placeholder={t('settings.subPage.announceUrlPlaceholder')}
            monospace
            hasError={Boolean(state.fieldErrors.announce_url)}
          />
        </FormField>

        <FormField
          id="subpage-support-url"
          label={t('settings.subPage.supportUrlLabel')}
          optional
          optionalLabel={t('common.optional')}
          error={state.fieldErrors.support_url}
          helperText={t('settings.subPage.supportUrlHelper')}
        >
          <TextInput
            id="subpage-support-url"
            name="support_url"
            type="url"
            spellCheck={false}
            disabled={!canMutate}
            value={state.form.support_url}
            onChange={(event) => state.updateField('support_url', event.target.value)}
            placeholder={t('settings.subPage.supportUrlPlaceholder')}
            monospace
            hasError={Boolean(state.fieldErrors.support_url)}
          />
        </FormField>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <FormField id="subpage-default-lang" label={t('settings.subPage.defaultLangLabel')}>
            <Select
              id="subpage-default-lang"
              name="default_lang"
              disabled={!canMutate}
              value={state.form.default_lang}
              onChange={(event) => state.updateField('default_lang', event.target.value as 'en' | 'ru')}
            >
              <option value="en">{t('settings.subPage.langEn')}</option>
              <option value="ru">{t('settings.subPage.langRu')}</option>
            </Select>
          </FormField>

          <FormField id="subpage-default-theme" label={t('settings.subPage.defaultThemeLabel')}>
            <Select
              id="subpage-default-theme"
              name="default_theme"
              disabled={!canMutate}
              value={state.form.default_theme}
              onChange={(event) =>
                state.updateField('default_theme', event.target.value as 'system' | 'dark' | 'light')
              }
            >
              <option value="system">{t('settings.subPage.themeSystem')}</option>
              <option value="dark">{t('settings.subPage.themeDark')}</option>
              <option value="light">{t('settings.subPage.themeLight')}</option>
            </Select>
          </FormField>
        </div>

        <fieldset className="flex flex-col gap-2 rounded-md bg-capsule/60 p-4">
          <legend className="type-table px-1 font-medium text-fg">
            {t('settings.subPage.enabledAppsLegend')}
          </legend>
          <p className="type-meta text-fg-muted">{t('settings.subPage.enabledAppsHelper')}</p>
          <div className="mt-1 grid grid-cols-2 gap-2 sm:grid-cols-3">
            {SUB_PAGE_APPS.map((app) => {
              const checked = state.form.enabled_apps.includes(app.id);
              return (
                <label
                  key={app.id}
                  className={cn(
                    'waygate-touch-target flex items-center gap-2 rounded-sm border border-line-hairline bg-surface px-2.5 py-2 transition-colors',
                    canMutate ? 'cursor-pointer hover:border-line-control' : 'cursor-not-allowed opacity-60',
                  )}
                >
                  <input
                    type="checkbox"
                    checked={checked}
                    disabled={!canMutate}
                    onChange={() => state.toggleApp(app.id)}
                    className="size-4 shrink-0 accent-accent disabled:cursor-not-allowed"
                  />
                  <span className="type-table text-fg">{app.label}</span>
                </label>
              );
            })}
          </div>
        </fieldset>

        <div className="flex flex-col gap-3 rounded-md bg-capsule/60 p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <label
              className={cn(
                'waygate-touch-target flex items-center gap-2.5',
                canMutate ? 'cursor-pointer' : 'cursor-not-allowed opacity-60',
              )}
            >
              <input
                type="checkbox"
                checked={state.form.custom_template_enabled}
                disabled={!canMutate}
                onChange={(event) => state.toggleCustomTemplate(event.target.checked)}
                className="size-4 shrink-0 accent-accent disabled:cursor-not-allowed"
              />
              <span className="type-table text-fg">{t('settings.subPage.customHtmlToggle')}</span>
            </label>

            <Pill size="sm" translate="no" className={cn('mono bg-surface', counterColor)}>
              {t('settings.core.templateBudget', { used: formatKiB(state.templateBytes, lang) })}
            </Pill>
          </div>

          <FormField
            id="subpage-custom-html"
            label={t('settings.subPage.customHtmlLabel')}
            optional={!state.form.custom_template_enabled}
            optionalLabel={t('common.optional')}
            required={state.form.custom_template_enabled}
            error={state.fieldErrors.custom_template_html}
            helperText={t('settings.subPage.customHtmlHelper')}
          >
            <Textarea
              id="subpage-custom-html"
              name="custom_template_html"
              monospace
              rows={8}
              spellCheck={false}
              disabled={!canMutate}
              value={state.form.custom_template_html}
              onChange={(event) => state.updateField('custom_template_html', event.target.value)}
              placeholder={t('settings.subPage.customHtmlPlaceholder')}
              hasError={Boolean(state.fieldErrors.custom_template_html) || state.templateTone === 'over'}
            />
          </FormField>
        </div>

        <div className="flex flex-col-reverse gap-3 border-t border-line-divider pt-4 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between">
          {canMutate ? (
            <Button
              variant="danger-ghost"
              size="md"
              className="self-start sm:self-center"
              disabled={state.isSaving || state.isResetting}
              onClick={() => state.setResetDialogOpen(true)}
            >
              {t('settings.subPage.resetButton')}
            </Button>
          ) : null}

          <div className="flex flex-wrap items-center justify-end gap-2 sm:ml-auto">
            {canMutate ? (
              <Button
                variant="secondary"
                size="md"
                loading={state.isRefreshingPreview}
                onClick={state.refreshPreview}
              >
                {t('settings.subPage.refreshPreviewButton')}
              </Button>
            ) : null}
            {canMutate ? (
              <Button type="submit" variant="primary" size="md" loading={state.isSaving}>
                {t('settings.subPage.saveButton')}
              </Button>
            ) : null}
          </div>
        </div>
      </form>

      <SubPagePreviewPane
        preview={state.preview}
        loading={state.previewLoading}
        error={state.activePreviewError}
        viewport={state.viewport}
        onViewportChange={state.setViewport}
        stripBuiltinScripts={!state.form.custom_template_enabled}
      />

      <ConfirmDialog
        open={state.resetDialogOpen}
        onOpenChange={state.setResetDialogOpen}
        variant="destructive"
        title={t('settings.subPage.resetDialog.title')}
        description={t('settings.subPage.resetDialog.description')}
        confirmLabel={t('settings.subPage.resetDialog.confirmLabel')}
        cancelLabel={t('settings.cancel')}
        loading={state.isResetting}
        onConfirm={state.confirmReset}
      />
    </div>
  );
}
