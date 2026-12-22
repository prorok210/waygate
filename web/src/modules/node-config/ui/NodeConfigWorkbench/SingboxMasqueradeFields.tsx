import { FormField, InlineAlertBanner, Select, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { SingboxInboundDraft, SingboxInboundFieldErrors } from '../../model/singboxInboundDraft';
import type { SingboxMasqueradeMode } from '../../model/singboxMasquerade';
import { UnsignedIntInput } from './NumericFieldInput';

export interface SingboxMasqueradeFieldsProps {
  idPrefix: string;
  draft: SingboxInboundDraft;
  errors: SingboxInboundFieldErrors;
  onChange: (updater: (prev: SingboxInboundDraft) => SingboxInboundDraft) => void;
}

export function SingboxMasqueradeFields({ idPrefix, draft, errors, onChange }: SingboxMasqueradeFieldsProps) {
  const { t } = useI18n();

  const handleModeChange = (next: string) => {
    const mode: SingboxMasqueradeMode =
      next === 'file' || next === 'proxy' || next === 'string' ? next : 'none';
    onChange((prev) => ({
      ...prev,
      masquerade_mode: mode,
      masquerade_source_format: mode === 'string' ? 'object' : 'string',
    }));
  };

  return (
    <div className="flex flex-col gap-3 rounded-md border border-line-divider bg-input/30 p-3">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <FormField id={`${idPrefix}-masquerade-mode`} label={t('cores.singboxForm.masqueradeLabel')}>
          <Select
            id={`${idPrefix}-masquerade-mode`}
            aria-label={t('cores.singboxForm.masqueradeLabel')}
            value={draft.masquerade_mode}
            onValueChange={handleModeChange}
            options={[
              { value: 'none', label: t('cores.singboxForm.masqueradeModeNone') },
              { value: 'file', label: t('cores.singboxForm.masqueradeModeFile') },
              { value: 'proxy', label: t('cores.singboxForm.masqueradeModeProxy') },
              { value: 'string', label: t('cores.singboxForm.masqueradeModeString') },
            ]}
          />
        </FormField>

        {draft.masquerade_mode === 'file' ? (
          <FormField
            id={`${idPrefix}-masquerade-dir`}
            label={t('cores.singboxForm.masqueradeDirectoryLabel')}
            required
            helperText={t('cores.singboxForm.masqueradeDirectoryHelper')}
            error={errors.masquerade}
          >
            <TextInput
              id={`${idPrefix}-masquerade-dir`}
              monospace
              hasError={Boolean(errors.masquerade)}
              placeholder="/var/lib/cover-site"
              value={draft.masquerade_directory}
              onChange={(e) => onChange((p) => ({ ...p, masquerade_directory: e.target.value }))}
            />
          </FormField>
        ) : null}

        {draft.masquerade_mode === 'proxy' ? (
          <FormField
            id={`${idPrefix}-masquerade-url`}
            label={t('cores.singboxForm.masqueradeUrlLabel')}
            required
            error={errors.masquerade}
          >
            <TextInput
              id={`${idPrefix}-masquerade-url`}
              monospace
              hasError={Boolean(errors.masquerade)}
              placeholder="https://example.com"
              value={draft.masquerade_url}
              onChange={(e) => onChange((p) => ({ ...p, masquerade_url: e.target.value }))}
            />
          </FormField>
        ) : null}

        {draft.masquerade_mode === 'string' ? (
          <FormField
            id={`${idPrefix}-masquerade-status`}
            label={t('cores.singboxForm.masqueradeStatusCodeLabel')}
            optional
            optionalLabel={t('common.optional')}
          >
            <UnsignedIntInput
              id={`${idPrefix}-masquerade-status`}
              maxLength={3}
              placeholder="200"
              value={draft.masquerade_status_code}
              onValueChange={(masquerade_status_code) => onChange((p) => ({ ...p, masquerade_status_code }))}
            />
          </FormField>
        ) : null}
      </div>

      {draft.masquerade_mode === 'proxy' ? (
        <div className="flex items-center justify-between gap-3">
          <label
            htmlFor={`${idPrefix}-masquerade-rewrite-host`}
            className="cursor-pointer text-[0.8125rem] text-fg"
          >
            {t('cores.singboxForm.masqueradeRewriteHostLabel')}
          </label>
          <Switch
            id={`${idPrefix}-masquerade-rewrite-host`}
            aria-label={t('cores.singboxForm.masqueradeRewriteHostLabel')}
            checked={draft.masquerade_rewrite_host}
            onCheckedChange={(masquerade_rewrite_host) =>
              onChange((p) => ({ ...p, masquerade_rewrite_host }))
            }
          />
        </div>
      ) : null}

      {draft.masquerade_mode === 'string' ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField
            id={`${idPrefix}-masquerade-headers`}
            label={t('cores.singboxForm.masqueradeHeadersLabel')}
            optional
            optionalLabel={t('common.optional')}
            helperText={t('cores.singboxForm.masqueradeHeadersHelper')}
          >
            <textarea
              id={`${idPrefix}-masquerade-headers`}
              rows={3}
              spellCheck={false}
              placeholder="Content-Type: text/plain"
              value={draft.masquerade_headers_text}
              onChange={(e) => onChange((p) => ({ ...p, masquerade_headers_text: e.target.value }))}
              className="type-mono-sm w-full rounded-md border border-line-control bg-input px-3 py-2 text-fg placeholder:text-fg-muted focus-visible:outline-2 focus-visible:outline-focus-ring"
            />
          </FormField>

          <FormField
            id={`${idPrefix}-masquerade-content`}
            label={t('cores.singboxForm.masqueradeContentLabel')}
            optional
            optionalLabel={t('common.optional')}
          >
            <textarea
              id={`${idPrefix}-masquerade-content`}
              rows={3}
              spellCheck={false}
              placeholder="Not Found"
              value={draft.masquerade_content}
              onChange={(e) => onChange((p) => ({ ...p, masquerade_content: e.target.value }))}
              className="type-mono-sm w-full rounded-md border border-line-control bg-input px-3 py-2 text-fg placeholder:text-fg-muted focus-visible:outline-2 focus-visible:outline-focus-ring"
            />
          </FormField>
        </div>
      ) : null}

      {draft.masquerade_mode === 'string' && errors.masquerade ? (
        <InlineAlertBanner severity="error" message={errors.masquerade} />
      ) : null}
    </div>
  );
}
