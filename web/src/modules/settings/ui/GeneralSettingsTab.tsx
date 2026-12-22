import type { FormEvent } from 'react';
import { Link } from '@tanstack/react-router';
import { formatApiError } from '@/common/formatApiError';
import { Button, FormField, InlineAlertBanner, Skeleton, TextInput, Textarea } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useCombinedDirty } from '../hooks/useCombinedDirty';
import { useGeneralSettings } from '../hooks/useGeneralSettings';
import { ProbeSettingsCard } from './ProbeSettingsCard';

export interface GeneralSettingsTabProps {
  onDirtyChange: (dirty: boolean) => void;
}

export function GeneralSettingsTab({ onDirtyChange }: GeneralSettingsTabProps) {
  const { t, lang } = useI18n();
  const { onGeneralDirtyChange, onProbeDirtyChange } = useCombinedDirty(onDirtyChange);
  const state = useGeneralSettings(onGeneralDirtyChange);

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    state.submitGeneral();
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

  const formattedPlaceholderWarn = state.hasPlaceholderBaseUrl
    ? formatApiError({
        code: 'placeholder_url',
        message: t('settings.general.placeholderWarning'),
        lang,
      })
    : null;
  const formattedApiError = state.apiError
    ? formatApiError({ code: state.apiError.code, message: state.apiError.message, lang })
    : null;

  return (
    <div className="flex flex-col gap-5">
      <form onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
        {formattedPlaceholderWarn ? (
          <InlineAlertBanner
            severity="warning"
            title={formattedPlaceholderWarn.title}
            code={formattedPlaceholderWarn.displayCode}
            message={formattedPlaceholderWarn.message}
          />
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

        <section className="waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6">
          <div className="flex flex-col gap-1 border-b border-line-divider pb-4">
            <h2 className="type-heading-display text-fg">{t('settings.general.heading')}</h2>
            <p className="type-body text-fg-secondary">{t('settings.general.description')}</p>
          </div>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <FormField
              id="general-profile-title"
              label={t('settings.general.profileTitleLabel')}
              required
              error={state.fieldErrors.profile_title}
              helperText={t('settings.general.profileTitleHelper')}
            >
              <TextInput
                id="general-profile-title"
                name="profile_title"
                value={state.form.profile_title}
                onChange={(event) => state.updateField('profile_title', event.target.value)}
                placeholder={t('settings.general.profileTitlePlaceholder')}
                hasError={Boolean(state.fieldErrors.profile_title)}
              />
            </FormField>

            <FormField
              id="general-profile-update-hours"
              label={t('settings.general.updateHoursLabel')}
              required
              error={state.fieldErrors.profile_update_hours}
              helperText={t('settings.general.updateHoursHelper')}
            >
              <TextInput
                id="general-profile-update-hours"
                name="profile_update_hours"
                type="number"
                inputMode="numeric"
                min={1}
                max={720}
                value={state.form.profile_update_hours}
                onChange={(event) => state.updateField('profile_update_hours', event.target.value)}
                monospace
                hasError={Boolean(state.fieldErrors.profile_update_hours)}
              />
            </FormField>

            <FormField
              id="general-sub-base-url"
              label={t('settings.general.subBaseUrlLabel')}
              optional
              optionalLabel={t('common.optional')}
              error={state.fieldErrors.sub_base_url}
              helperText={t('settings.general.subBaseUrlHelper')}
            >
              <TextInput
                id="general-sub-base-url"
                name="sub_base_url"
                type="url"
                spellCheck={false}
                value={state.form.sub_base_url}
                onChange={(event) => state.updateField('sub_base_url', event.target.value)}
                placeholder={t('settings.general.subBaseUrlPlaceholder')}
                monospace
                hasError={Boolean(state.fieldErrors.sub_base_url)}
              />
            </FormField>

            <FormField
              id="general-sub-prefix"
              label={t('settings.general.subPrefixLabel')}
              required
              error={state.fieldErrors.sub_prefix}
              helperText={t('settings.general.subPrefixHelper')}
            >
              <TextInput
                id="general-sub-prefix"
                name="sub_prefix"
                spellCheck={false}
                value={state.form.sub_prefix}
                onChange={(event) => state.updateField('sub_prefix', event.target.value)}
                placeholder={t('settings.general.subPrefixPlaceholder')}
                monospace
                hasError={Boolean(state.fieldErrors.sub_prefix)}
              />
            </FormField>

            <FormField
              id="general-sub-mirror-urls"
              label={t('settings.general.subMirrorUrlsLabel')}
              optional
              optionalLabel={t('common.optional')}
              error={state.fieldErrors.sub_mirror_urls}
              helperText={t('settings.general.subMirrorUrlsHelper')}
              className="md:col-span-2"
            >
              <Textarea
                id="general-sub-mirror-urls"
                name="sub_mirror_urls"
                rows={3}
                spellCheck={false}
                value={state.form.sub_mirror_urls}
                onChange={(event) => state.updateField('sub_mirror_urls', event.target.value)}
                placeholder={t('settings.general.subMirrorUrlsPlaceholder')}
                monospace
                hasError={Boolean(state.fieldErrors.sub_mirror_urls)}
              />
            </FormField>

            <div className="flex flex-wrap items-center justify-between gap-2 rounded-md bg-capsule/60 px-3.5 py-2.5 md:col-span-2">
              <span className="type-meta text-fg-secondary">{t('mirrors.generalHint')}</span>
              <Link
                to="/subscriptions"
                search={{ tab: 'mirrors' }}
                className="waygate-touch-target type-meta inline-flex min-h-6 shrink-0 items-center font-medium text-accent-signal hover:underline"
              >
                {t('mirrors.manageMirrorsLink')}
              </Link>
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-end gap-2 border-t border-line-divider pt-4">
            {state.isDirty ? (
              <Button variant="secondary" size="md" disabled={state.isSaving} onClick={state.resetChanges}>
                {t('settings.discardChanges')}
              </Button>
            ) : null}
            <Button type="submit" variant="primary" size="md" loading={state.isSaving}>
              {t('settings.general.saveButton')}
            </Button>
          </div>
        </section>
      </form>

      <ProbeSettingsCard onDirtyChange={onProbeDirtyChange} />
    </div>
  );
}
