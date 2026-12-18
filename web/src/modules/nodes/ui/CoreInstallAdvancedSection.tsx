import type { CoreInstallDelivery } from '@/api/types';
import { FormField, SegmentedControl, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { InstallableCoreType } from '../model/coreInstall';

export interface CoreInstallAdvancedSectionProps {
  coreType: InstallableCoreType;
  coreLabel: string;
  sha256: string;
  sha256Error?: string;
  showSha256Field: boolean;
  delivery: CoreInstallDelivery;
  sourceUrl: string;
  sourceUrlError?: string;
  submitting: boolean;
  onSha256Change: (next: string) => void;
  onSha256Blur: () => void;
  onDeliveryChange: (next: CoreInstallDelivery) => void;
  onSourceUrlChange: (next: string) => void;
  onSourceUrlBlur: () => void;
}

export function CoreInstallAdvancedSection({
  coreType,
  coreLabel,
  sha256,
  sha256Error,
  showSha256Field,
  delivery,
  sourceUrl,
  sourceUrlError,
  submitting,
  onSha256Change,
  onSha256Blur,
  onDeliveryChange,
  onSourceUrlChange,
  onSourceUrlBlur,
}: CoreInstallAdvancedSectionProps) {
  const { t } = useI18n();
  const isSingbox = coreType === 'singbox';

  const deliveryOptions: ReadonlyArray<{ value: CoreInstallDelivery; label: string }> = [
    { value: 'direct', label: t('nodes.coreInstall.dialog.deliveryDirect') },
    { value: 'proxy_via_cp', label: t('nodes.coreInstall.dialog.deliveryProxyViaCp') },
  ];

  return (
    <div className="flex flex-col gap-4">
      {showSha256Field ? (
        <FormField
          id="xray-install-sha256"
          label={t('nodes.coreInstall.dialog.sha256Label')}
          required
          helperText={t('nodes.coreInstall.dialog.sha256Helper')}
          error={sha256Error}
        >
          <TextInput
            id="xray-install-sha256"
            name="sha256"
            monospace
            autoComplete="off"
            placeholder={t('nodes.coreInstall.dialog.sha256Placeholder')}
            value={sha256}
            hasError={Boolean(sha256Error)}
            disabled={submitting}
            onChange={(e) => onSha256Change(e.target.value)}
            onBlur={onSha256Blur}
          />
        </FormField>
      ) : null}

      <div className="flex flex-col gap-1.5">
        <span className="type-table text-fg">{t('nodes.coreInstall.dialog.deliveryLabel')}</span>
        <SegmentedControl<CoreInstallDelivery>
          aria-label={t('nodes.coreInstall.dialog.deliveryAriaLabel', { core: coreLabel })}
          size="md"
          fullWidth
          value={delivery}
          disabled={submitting}
          onValueChange={onDeliveryChange}
          options={deliveryOptions}
        />
        <p className="type-meta text-fg-secondary">
          {delivery === 'proxy_via_cp'
            ? t('nodes.coreInstall.dialog.deliveryProxyHelper')
            : t('nodes.coreInstall.dialog.deliveryDirectHelper')}
        </p>
      </div>

      <FormField
        id="xray-install-source-url"
        label={t('nodes.coreInstall.dialog.sourceUrlLabel')}
        optional
        optionalLabel={t('nodes.coreInstall.dialog.sourceUrlOptional')}
        helperText={
          isSingbox
            ? t('nodes.coreInstall.dialog.singboxSourceUrlHelper')
            : t('nodes.coreInstall.dialog.sourceUrlHelper')
        }
        error={sourceUrlError}
      >
        <TextInput
          id="xray-install-source-url"
          name="source_url"
          type="url"
          monospace
          autoComplete="off"
          placeholder={
            isSingbox
              ? t('nodes.coreInstall.dialog.singboxSourceUrlPlaceholder')
              : t('nodes.coreInstall.dialog.sourceUrlPlaceholder')
          }
          value={sourceUrl}
          hasError={Boolean(sourceUrlError)}
          disabled={submitting}
          onChange={(e) => onSourceUrlChange(e.target.value)}
          onBlur={onSourceUrlBlur}
        />
      </FormField>
    </div>
  );
}
