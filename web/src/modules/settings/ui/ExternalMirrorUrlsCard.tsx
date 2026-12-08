import { Button, FormField, InlineAlertBanner, Skeleton, Textarea } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useGeneralSettings } from '../hooks/useGeneralSettings';

export interface ExternalMirrorUrlsCardProps {
  onDirtyChange: (dirty: boolean) => void;
}

export function ExternalMirrorUrlsCard({ onDirtyChange }: ExternalMirrorUrlsCardProps) {
  const { t } = useI18n();
  const state = useGeneralSettings(onDirtyChange);

  if (state.isLoading) {
    return (
      <div className="waygate-card flex flex-col gap-4 rounded-xl border border-line-hairline bg-surface p-4 sm:p-5">
        <Skeleton variant="text" className="w-56" />
        <Skeleton variant="card" className="h-32" />
      </div>
    );
  }

  return (
    <form
      data-testid="external-mirror-urls-card"
      className="waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6"
      onSubmit={(event) => {
        event.preventDefault();
        state.submitGeneral();
      }}
    >
      <div className="flex flex-col gap-1 border-b border-line-divider pb-4">
        <h3 className="type-heading-section text-fg">{t('mirrors.external.heading')}</h3>
        <p className="type-body text-fg-secondary">{t('mirrors.external.description')}</p>
      </div>

      {state.loadError ? (
        <InlineAlertBanner
          severity="error"
          code={state.loadError.code}
          message={state.loadError.message}
          action={{ label: t('settings.retry'), onClick: state.retryLoad }}
        />
      ) : null}

      {state.apiError ? (
        <InlineAlertBanner severity="error" code={state.apiError.code} message={state.apiError.message} />
      ) : null}

      <FormField
        id="mirrors-external-sub-mirror-urls"
        label={t('mirrors.external.urlsLabel')}
        error={state.fieldErrors.sub_mirror_urls}
        helperText={t('mirrors.external.urlsHelper')}
      >
        <Textarea
          id="mirrors-external-sub-mirror-urls"
          name="external_sub_mirror_urls"
          rows={3}
          className="font-mono"
          value={state.form.sub_mirror_urls}
          onChange={(event) => state.updateField('sub_mirror_urls', event.target.value)}
          placeholder={t('mirrors.external.urlsPlaceholder')}
          disabled={state.isSaving}
          hasError={Boolean(state.fieldErrors.sub_mirror_urls)}
        />
      </FormField>

      <div className="flex flex-wrap items-center gap-3">
        <Button type="submit" loading={state.isSaving} disabled={state.isSaving || !state.isDirty}>
          {t('mirrors.external.saveButton')}
        </Button>
        {state.isDirty ? (
          <Button type="button" variant="ghost" onClick={state.resetChanges} disabled={state.isSaving}>
            {t('settings.discardChanges')}
          </Button>
        ) : null}
      </div>
    </form>
  );
}
