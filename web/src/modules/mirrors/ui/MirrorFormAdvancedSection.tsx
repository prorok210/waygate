import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  Chevron,
  FormField,
  InlineAlertBanner,
  Select,
  type SelectOption,
  TextInput,
  Textarea,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import type { MirrorRecordDTO } from '../api/mirrors.queries';
import {
  type MirrorFormErrors,
  type MirrorFormValues,
  isACMETLSMode,
  isShared443Mode,
} from '../model/mirrorValidation';
import { type DnsProviderChoice, MirrorFormACMESection } from './MirrorFormACMESection';

export interface MirrorFormAdvancedSectionProps {
  isEdit: boolean;
  values: MirrorFormValues;
  fieldErrors: MirrorFormErrors;
  selectedCoreType: string;
  dnsProviders: readonly DnsProviderChoice[];
  selectedSupportsTxt?: boolean;
  editingMirror: MirrorRecordDTO | null;
  onRenew?: (mirror: MirrorRecordDTO) => void;
  renewBusy?: boolean;
  updateField: <K extends keyof MirrorFormValues>(field: K, value: MirrorFormValues[K]) => void;
}

export function MirrorFormAdvancedSection({
  isEdit,
  values,
  fieldErrors,
  selectedCoreType,
  dnsProviders,
  selectedSupportsTxt,
  editingMirror,
  onRenew,
  renewBusy,
  updateField,
}: MirrorFormAdvancedSectionProps) {
  const { t } = useI18n();
  const shared443 = isShared443Mode(values.listen_mode);
  const isAcmeMode = isACMETLSMode(values.tls_mode);
  const hasAdvancedError = Boolean(
    fieldErrors.listen_port ||
    fieldErrors.acme_email ||
    fieldErrors.cert_pem ||
    fieldErrors.key_pem ||
    (selectedSupportsTxt === false && values.tls_mode === 'acme_dns01'),
  );
  const [userExpanded, setUserExpanded] = useState(isEdit);
  const expanded = userExpanded || hasAdvancedError;

  const listenModeOptions: SelectOption[] = [
    {
      value: 'dedicated_port',
      label: t('mirrors.modes.dedicated_port'),
      description: t('mirrors.modeDescriptions.dedicated_port'),
    },
    {
      value: 'haproxy_sni',
      label: t('mirrors.modes.haproxy_sni'),
      description:
        selectedCoreType === 'haproxy'
          ? t('mirrors.modeDescriptions.haproxy_sni')
          : t('mirrors.modeDescriptions.haproxyOnly'),
      disabled: selectedCoreType !== 'haproxy',
    },
  ];

  const tlsModeOptions: SelectOption[] = [
    { value: 'acme_dns01', label: t('mirrors.tlsModes.acme_dns01') },
    { value: 'acme_alpn01', label: t('mirrors.tlsModes.acme_alpn01') },
    { value: 'custom_pem', label: t('mirrors.tlsModes.custom_pem') },
  ];

  return (
    <div className="flex flex-col gap-4 border-t border-line-divider pt-3">
      <button
        type="button"
        aria-expanded={expanded}
        data-testid="mirror-advanced-toggle"
        onClick={() => setUserExpanded((prev) => !prev)}
        className="waygate-touch-target -mx-2 flex w-[calc(100%+1rem)] items-center justify-between gap-2 rounded-md px-2 py-2 text-left transition-colors hover:bg-elevated/60 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
      >
        <span className="type-table font-medium text-fg">{t('mirrors.form.advancedHeading')}</span>
        <span className="flex items-center gap-2 text-fg-secondary">
          <span className="type-mono-sm text-fg-muted">
            :{shared443 ? '443' : values.listen_port || '443'} · {t(`mirrors.tlsModes.${values.tls_mode}`)}
          </span>
          <Chevron
            size={14}
            className={cn('shrink-0 transition-transform duration-150 ease-out', expanded && 'rotate-180')}
          />
        </span>
      </button>

      {expanded ? (
        <div className="flex flex-col gap-4">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <FormField id="mirror-listen-mode" label={t('mirrors.form.listenModeLabel')}>
              <Select
                id="mirror-listen-mode"
                value={values.listen_mode}
                onValueChange={(next) => updateField('listen_mode', next as Schemas['MirrorListenMode'])}
                options={listenModeOptions}
              />
            </FormField>

            <FormField
              id="mirror-listen-port"
              label={t('mirrors.form.listenPortLabel')}
              helperText={
                shared443
                  ? t('mirrors.form.listenPortShared443Helper')
                  : selectedCoreType === 'xray'
                    ? t('mirrors.form.listenPortXrayHelper')
                    : t('mirrors.form.listenPortHelper')
              }
              error={fieldErrors.listen_port}
              required={!shared443}
            >
              <TextInput
                id="mirror-listen-port"
                name="listen_port"
                type="number"
                min={1}
                max={65535}
                value={values.listen_port}
                disabled={shared443}
                onChange={(e) => updateField('listen_port', e.target.value)}
                hasError={Boolean(fieldErrors.listen_port)}
              />
            </FormField>
          </div>

          <FormField id="mirror-tls-mode" label={t('mirrors.form.tlsModeLabel')}>
            <Select
              id="mirror-tls-mode"
              value={values.tls_mode}
              onValueChange={(next) => updateField('tls_mode', next as Schemas['MirrorTLSMode'])}
              options={tlsModeOptions}
            />
          </FormField>

          <MirrorFormACMESection
            values={values}
            fieldErrors={fieldErrors}
            updateField={updateField}
            dnsProviders={dnsProviders}
            editingMirror={editingMirror}
            onRenew={onRenew}
            renewBusy={renewBusy}
          />

          {selectedSupportsTxt === false && values.tls_mode === 'acme_dns01' ? (
            <InlineAlertBanner
              severity="warning"
              message={t('mirrors.form.validation.dnsProviderTxtUnsupported')}
            />
          ) : null}

          {isAcmeMode ? null : isEdit && !values.replaceCert ? (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line-hairline bg-input p-3">
              <span className="type-meta text-fg-secondary">{t('mirrors.form.existingCertHint')}</span>
              <Button
                type="button"
                variant="secondary"
                size="sm"
                onClick={() => updateField('replaceCert', true)}
                data-testid="mirror-replace-cert-button"
              >
                {t('mirrors.form.replaceCertButton')}
              </Button>
            </div>
          ) : (
            <div className="flex flex-col gap-3">
              {isEdit && editingMirror?.has_cert && editingMirror.tls_mode === 'custom_pem' ? (
                <div className="flex items-center justify-end">
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={() => updateField('replaceCert', false)}
                    data-testid="mirror-cancel-replace-cert-button"
                  >
                    {t('mirrors.form.cancelReplaceCertButton')}
                  </Button>
                </div>
              ) : null}
              <FormField
                id="mirror-cert-pem"
                label={t('mirrors.form.certPemLabel')}
                error={fieldErrors.cert_pem}
                required={!isEdit || values.replaceCert}
              >
                <Textarea
                  id="mirror-cert-pem"
                  name="cert_pem"
                  rows={4}
                  className="font-mono"
                  value={values.cert_pem}
                  onChange={(e) => updateField('cert_pem', e.target.value)}
                  placeholder={t('mirrors.form.certPemPlaceholder')}
                  hasError={Boolean(fieldErrors.cert_pem)}
                />
              </FormField>

              <FormField
                id="mirror-key-pem"
                label={t('mirrors.form.keyPemLabel')}
                error={fieldErrors.key_pem}
                required={!isEdit || values.replaceCert}
              >
                <Textarea
                  id="mirror-key-pem"
                  name="key_pem"
                  rows={4}
                  className="font-mono"
                  value={values.key_pem}
                  onChange={(e) => updateField('key_pem', e.target.value)}
                  placeholder={t('mirrors.form.keyPemPlaceholder')}
                  hasError={Boolean(fieldErrors.key_pem)}
                />
              </FormField>
            </div>
          )}

          <label className="flex cursor-pointer items-center gap-2.5 text-fg">
            <input
              type="checkbox"
              checked={values.enabled}
              onChange={(e) => updateField('enabled', e.target.checked)}
              className="size-4 accent-accent"
            />
            <span className="type-table">
              {isEdit ? t('mirrors.form.enabledEditLabel') : t('mirrors.form.enabledLabel')}
            </span>
          </label>
        </div>
      ) : null}
    </div>
  );
}
