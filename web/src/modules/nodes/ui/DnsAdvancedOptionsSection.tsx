import { cn } from '@/common/cn';
import { Chevron, FormField, Pill, PillLabel, Select, Switch, TextInput } from '@/common/ui';
import type { SelectOption } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface DnsAdvancedOptionsSectionProps {
  idPrefix: string;
  open: boolean;
  onToggleOpen: () => void;
  supportsProxied: boolean;
  proxied: boolean;
  onProxiedChange: (checked: boolean) => void;
  ttlValue: string;
  ttlOptions: SelectOption[];
  onTtlChange: (ttl: string) => void;
  showManualZoneId: boolean;
  manualZoneId: string;
  onManualZoneIdChange: (zoneId: string) => void;
}

export function DnsAdvancedOptionsSection({
  idPrefix,
  open,
  onToggleOpen,
  supportsProxied,
  proxied,
  onProxiedChange,
  ttlValue,
  ttlOptions,
  onTtlChange,
  showManualZoneId,
  manualZoneId,
  onManualZoneIdChange,
}: DnsAdvancedOptionsSectionProps) {
  const { t } = useI18n();
  const proxiedId = `${idPrefix}-dns-proxied`;
  const ttlId = `${idPrefix}-dns-ttl`;

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          aria-expanded={open}
          onClick={onToggleOpen}
          className="inline-flex w-fit items-center gap-1.5 rounded-sm py-0.5 text-[0.75rem] font-medium text-fg-secondary transition-colors hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
        >
          <Chevron
            size={14}
            className={cn('transition-transform duration-150 ease-out', open && 'rotate-180')}
          />
          <span>{t('nodes.addDrawer.dnsAdvancedToggle')}</span>
        </button>

        {!open && proxied ? (
          <Pill size="sm" className="border-warn/35 bg-warn-tint text-warn">
            <PillLabel>{t('nodes.addDrawer.dnsProxiedActiveBadge')}</PillLabel>
          </Pill>
        ) : null}
      </div>

      {open ? (
        <div className="flex flex-col gap-3 rounded-md bg-surface/75 p-3">
          {supportsProxied ? (
            <div className="flex items-start justify-between gap-3">
              <div className="flex min-w-0 flex-col gap-0.5">
                <label htmlFor={proxiedId} className="cursor-pointer text-[0.8125rem] font-medium text-fg">
                  {t('nodes.addDrawer.dnsProxiedLabel')}
                </label>
                <span className="type-meta text-fg-secondary">{t('nodes.addDrawer.dnsProxiedHelper')}</span>
              </div>
              <Switch
                id={proxiedId}
                checked={proxied}
                onCheckedChange={onProxiedChange}
                aria-label={t('nodes.addDrawer.dnsProxiedLabel')}
                className="mt-0.5"
              />
            </div>
          ) : null}

          <div
            className={cn(
              'grid grid-cols-1 gap-3 sm:grid-cols-2',
              supportsProxied && 'border-t border-line-hairline pt-3',
            )}
          >
            <FormField id={ttlId} label={t('nodes.addDrawer.dnsTtlLabel')}>
              <Select
                id={ttlId}
                ariaLabel={t('nodes.addDrawer.dnsTtlLabel')}
                value={ttlValue}
                options={ttlOptions}
                onValueChange={onTtlChange}
              />
            </FormField>

            {showManualZoneId ? (
              <FormField id={`${idPrefix}-manual-zone`} label={t('nodes.addDrawer.dnsManualZoneIdLabel')}>
                <TextInput
                  id={`${idPrefix}-manual-zone`}
                  monospace
                  placeholder="zone-example-001"
                  value={manualZoneId}
                  onChange={(e) => onManualZoneIdChange(e.target.value)}
                />
              </FormField>
            ) : null}
          </div>
        </div>
      ) : null}
    </div>
  );
}
