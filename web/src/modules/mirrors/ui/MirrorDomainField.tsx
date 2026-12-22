import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { formatHostPort } from '@/common/format';
import { Button, Refresh, Select, type SelectOption, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { zoneSelectionKey } from '../model/mirrorSettings';
import type { MirrorDomainInputMode, MirrorFormErrors, MirrorFormValues } from '../model/mirrorValidation';

export interface MirrorDomainFieldProps {
  values: MirrorFormValues;
  fieldErrors: MirrorFormErrors;
  activeZones: readonly Schemas['BoundMirrorZoneDTO'][];
  onSubdomainChange: (next: string) => void;
  onDomainChange: (next: string) => void;
  onSelectZone: (zoneKey: string) => void;
  onRegenerate: () => void;
  onSwitchMode: (mode: MirrorDomainInputMode) => void;
  onBindZonesClick?: () => void;
}

function buildPreviewUrl(domain: string, listenPort: string): string {
  const clean = domain.trim().toLowerCase().replace(/\.$/, '');
  if (!clean) return '';
  const port = Number.parseInt(listenPort, 10);
  if (!Number.isFinite(port) || port <= 0 || port === 443) {
    return `https://${clean}`;
  }
  return `https://${formatHostPort(clean, port)}`;
}

export function MirrorDomainField({
  values,
  fieldErrors,
  activeZones,
  onSubdomainChange,
  onDomainChange,
  onSelectZone,
  onRegenerate,
  onSwitchMode,
  onBindZonesClick,
}: MirrorDomainFieldProps) {
  const { t } = useI18n();
  const hasZones = activeZones.length > 0;
  const previewUrl = buildPreviewUrl(values.domain, values.listen_port);

  const zoneOptions: SelectOption[] = activeZones.map((zone) => ({
    value: zoneSelectionKey(zone),
    label: `.${zone.zone_name}`,
    description: zone.provider_name
      ? `${zone.provider_name}${zone.is_default ? ` · ${t('mirrors.settings.defaultZoneBadge')}` : ''}`
      : undefined,
  }));

  if (values.domain_mode === 'zone' && hasZones) {
    return (
      <div className="flex flex-col gap-1.5" data-testid="mirror-domain-zone-mode">
        <div className="flex items-center justify-between gap-2">
          <label htmlFor="mirror-subdomain" className="type-table text-fg">
            {t('mirrors.form.subdomainLabel')}
            <span className="ml-1 text-crit" aria-hidden="true">
              *
            </span>
          </label>
          <button
            type="button"
            onClick={() => onSwitchMode('manual')}
            data-testid="mirror-switch-manual-domain"
            className="type-meta font-medium text-accent-signal hover:underline"
          >
            {t('mirrors.form.switchToManualDomain')}
          </button>
        </div>

        <div className="flex flex-col gap-2 sm:flex-row sm:items-stretch">
          <div className="flex min-w-0 flex-1 items-center gap-1.5">
            <TextInput
              id="mirror-subdomain"
              name="subdomain"
              spellCheck={false}
              monospace
              value={values.subdomain}
              onChange={(e) => onSubdomainChange(e.target.value)}
              placeholder={t('mirrors.form.subdomainPlaceholder')}
              hasError={Boolean(fieldErrors.subdomain)}
              aria-describedby={fieldErrors.subdomain ? 'mirror-subdomain-error' : undefined}
              className="min-w-0 flex-1"
            />
            <Button
              type="button"
              variant="secondary"
              size="md"
              className="shrink-0"
              aria-label={t('mirrors.form.regenerateSubdomain')}
              title={t('mirrors.form.regenerateSubdomain')}
              onClick={onRegenerate}
              data-testid="mirror-regenerate-subdomain"
            >
              <Refresh size={14} />
            </Button>
          </div>

          {activeZones.length > 1 ? (
            <div className="sm:w-52">
              <Select
                id="mirror-zone-select"
                aria-label={t('mirrors.form.zoneLabel')}
                value={values.selected_zone_key}
                onValueChange={onSelectZone}
                options={zoneOptions}
              />
            </div>
          ) : (
            <div
              translate="no"
              className="type-mono-sm flex h-11 items-center rounded-md border border-line-hairline bg-surface-2 px-3 text-fg-secondary md:h-10"
            >
              .{values.dns_zone_name}
            </div>
          )}
        </div>

        {fieldErrors.subdomain ? (
          <p id="mirror-subdomain-error" role="alert" className="type-meta text-crit">
            {fieldErrors.subdomain}
          </p>
        ) : previewUrl ? (
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="type-meta text-fg-secondary">
              {t('mirrors.form.urlPreviewPrefix')}{' '}
              <span translate="no" data-testid="mirror-url-preview" className="type-mono-sm text-fg">
                {previewUrl}
              </span>
            </span>
          </div>
        ) : null}
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-1.5" data-testid="mirror-domain-manual-mode">
      <div className="flex items-center justify-between gap-2">
        <label htmlFor="mirror-domain" className="type-table text-fg">
          {t('mirrors.form.domainLabel')}
          <span className="ml-1 text-crit" aria-hidden="true">
            *
          </span>
        </label>
        {hasZones ? (
          <button
            type="button"
            onClick={() => onSwitchMode('zone')}
            data-testid="mirror-switch-zone-domain"
            className="type-meta font-medium text-accent-signal hover:underline"
          >
            {t('mirrors.form.switchToBoundZone')}
          </button>
        ) : (
          <Link
            to="/subscriptions"
            search={{ tab: 'mirrors', section: 'defaults' }}
            onClick={onBindZonesClick}
            data-testid="mirror-bind-zones-link"
            className="type-meta font-medium text-accent-signal hover:underline"
          >
            {t('mirrors.form.bindZonesHintLink')} →
          </Link>
        )}
      </div>

      <TextInput
        id="mirror-domain"
        name="domain"
        spellCheck={false}
        monospace
        value={values.domain}
        onChange={(e) => onDomainChange(e.target.value)}
        placeholder={t('mirrors.form.domainPlaceholder')}
        hasError={Boolean(fieldErrors.domain)}
        aria-describedby={fieldErrors.domain ? 'mirror-domain-error' : 'mirror-domain-helper'}
      />

      {fieldErrors.domain ? (
        <p id="mirror-domain-error" role="alert" className="type-meta text-crit">
          {fieldErrors.domain}
        </p>
      ) : (
        <p id="mirror-domain-helper" className="type-meta text-fg-secondary">
          {t('mirrors.form.domainHelper')}
        </p>
      )}
    </div>
  );
}
