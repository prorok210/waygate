import { useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import type { ProviderDTO, ProviderDescriptorDTO, ProviderZoneDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, FormField, InlineAlertBanner, Refresh, Select, Skeleton, TextInput } from '@/common/ui';
import type { SelectOption } from '@/common/ui';
import { useI18n } from '@/i18n';
import { DnsAdvancedOptionsSection } from './DnsAdvancedOptionsSection';
import {
  applyDnsSubdomainInput,
  applyDnsZoneSelection,
  buildDnsTtlSelectOptions,
  buildDnsZoneSelectOptions,
  composeFqdnForZone,
  parseProxiedFlag,
  providerSupportsDnsProxy,
  resolveEffectiveDnsZoneId,
  setOrDeleteMetaKey,
  splitRecordNameForZone,
} from '../model/dnsConfig';

export interface NodeDnsProviderEditorProps {
  idPrefix: string;
  variant?: 'card' | 'embedded';
  headerLeft?: ReactNode;
  headerTrailingAction?: ReactNode;
  provider?: ProviderDTO;
  descriptor?: ProviderDescriptorDTO;
  zones: readonly ProviderZoneDTO[];
  hasRequestedZones?: boolean;
  loadingZones: boolean;
  refreshingZones: boolean;
  zonesError: string | null;
  entries: Record<string, string>;
  publicDomain?: string;
  nodeNameHint?: string;
  onOpenZones?: () => void;
  onRefreshZones: () => void;
  onChange: (nextEntries: Record<string, string>, meta?: { fqdn?: string }) => void;
}

export function NodeDnsProviderEditor({
  idPrefix,
  variant = 'card',
  headerLeft,
  headerTrailingAction,
  provider,
  descriptor,
  zones,
  hasRequestedZones = true,
  loadingZones,
  refreshingZones,
  zonesError,
  entries,
  publicDomain,
  nodeNameHint,
  onOpenZones,
  onRefreshZones,
  onChange,
}: NodeDnsProviderEditorProps) {
  const { t } = useI18n();
  const supportsProxied = providerSupportsDnsProxy(provider, descriptor);
  const proxied = supportsProxied && parseProxiedFlag(entries.proxied);
  const ttlValue = (entries.ttl ?? '').trim();
  const [advancedOpen, setAdvancedOpen] = useState(() => Boolean(ttlValue) || proxied);
  const [recordNameTouched, setRecordNameTouched] = useState(false);

  const defaultZoneId = (provider?.public_config?.zone_id ?? '').trim();
  const effectiveZoneId = useMemo(
    () =>
      resolveEffectiveDnsZoneId({
        metaZoneId: entries.zone_id,
        providerDefaultZoneId: defaultZoneId,
        publicDomain,
        zones,
      }),
    [entries.zone_id, defaultZoneId, publicDomain, zones],
  );

  const selectedZone = useMemo(
    () => zones.find((z) => z.id === effectiveZoneId) ?? null,
    [zones, effectiveZoneId],
  );

  const effectiveRecordName =
    (entries.record_name ?? '').trim() || (!recordNameTouched ? (publicDomain ?? '').trim() : '');
  const split = useMemo(
    () =>
      selectedZone
        ? splitRecordNameForZone(effectiveRecordName, selectedZone.name)
        : { subdomain: '', matchesZone: false },
    [effectiveRecordName, selectedZone],
  );

  const derivedSubdomain = selectedZone && split.matchesZone ? split.subdomain : '';
  const [subdomainDraft, setSubdomainDraft] = useState<string | null>(null);
  const syncKey = `${selectedZone?.id ?? ''}::${effectiveRecordName}`;
  const [prevSyncKey, setPrevSyncKey] = useState(syncKey);
  if (syncKey !== prevSyncKey) {
    setPrevSyncKey(syncKey);
    const draftComposed =
      subdomainDraft !== null && selectedZone
        ? subdomainDraft.trim()
          ? composeFqdnForZone(subdomainDraft, selectedZone.name)
          : ''
        : null;
    if (draftComposed === null || draftComposed !== effectiveRecordName) {
      setSubdomainDraft(null);
    }
  }
  const subdomainValue = subdomainDraft ?? derivedSubdomain;

  const zoneOptions = useMemo<SelectOption[]>(
    () =>
      buildDnsZoneSelectOptions({
        zones,
        defaultZoneId,
        effectiveZoneId,
        defaultTag: t('nodes.addDrawer.dnsZoneDefaultTag'),
      }),
    [defaultZoneId, effectiveZoneId, t, zones],
  );

  const ttlOptions = useMemo<SelectOption[]>(
    () =>
      buildDnsTtlSelectOptions({
        ttlValue,
        labels: {
          defaultLabel: t('nodes.addDrawer.dnsTtlDefault'),
          autoLabel: t('nodes.addDrawer.dnsTtlAuto'),
          hours: (hours) => t('nodes.addDrawer.dnsTtlHours', { hours }),
          minutes: (minutes) => t('nodes.addDrawer.dnsTtlMinutes', { minutes }),
          seconds: (seconds) => t('nodes.addDrawer.dnsTtlSeconds', { seconds }),
        },
      }),
    [t, ttlValue],
  );

  const handleZoneChange = (nextZoneId: string) => {
    setSubdomainDraft(null);
    const res = applyDnsZoneSelection({
      entries,
      nextZoneId,
      zones,
      currentSubdomain: subdomainValue,
      effectiveRecordName: split.matchesZone ? effectiveRecordName : '',
    });
    onChange(res.entries, { fqdn: res.fqdn });
  };

  const handleSubdomainChange = (rawSubdomain: string) => {
    setRecordNameTouched(true);
    if (selectedZone) {
      setSubdomainDraft(rawSubdomain);
    }
    const res = applyDnsSubdomainInput({ entries, rawSubdomain, effectiveZoneId, selectedZone });
    onChange(res.entries, { fqdn: res.fqdn });
  };

  const withEffectiveZoneAndRecord = (base: Record<string, string>) => {
    let next = base;
    if (effectiveZoneId && !next.zone_id) {
      next = { ...next, zone_id: effectiveZoneId };
    }
    if (split.matchesZone && effectiveRecordName && !next.record_name) {
      next = { ...next, record_name: effectiveRecordName };
    }
    return next;
  };

  const handleProxiedChange = (nextChecked: boolean) => {
    const base = withEffectiveZoneAndRecord(entries);
    onChange(
      setOrDeleteMetaKey(base, 'proxied', nextChecked ? 'true' : ''),
      base.record_name && !entries.record_name ? { fqdn: base.record_name } : undefined,
    );
  };

  const handleTtlChange = (nextTtl: string) => {
    const base = withEffectiveZoneAndRecord(entries);
    onChange(
      setOrDeleteMetaKey(base, 'ttl', nextTtl),
      base.record_name && !entries.record_name ? { fqdn: base.record_name } : undefined,
    );
  };

  const handleManualZoneIdChange = (rawZoneId: string) => {
    onChange(setOrDeleteMetaKey(entries, 'zone_id', rawZoneId.trim()));
  };

  const providerCaption = descriptor
    ? `${descriptor.display_name} (${descriptor.kind})`
    : provider
      ? `${provider.name} (${provider.kind})`
      : null;

  const zoneSelectId = `${idPrefix}-dns-zone`;
  const subdomainId = `${idPrefix}-dns-subdomain`;
  const isLazyZones = Boolean(onOpenZones);
  const showManualFallback =
    Boolean(zonesError) || (hasRequestedZones && !loadingZones && zones.length === 0);
  const hasZoneSelected = Boolean(selectedZone || effectiveZoneId);
  const zoneSelectOptions: SelectOption[] =
    zoneOptions.length === 0 && loadingZones
      ? [{ value: '__loading__', label: t('nodes.addDrawer.dnsZoneLoading'), disabled: true }]
      : zoneOptions;

  const subdomainField = (
    <FormField
      id={subdomainId}
      label={t('nodes.addDrawer.dnsSubdomainLabel')}
      helperText={
        selectedZone
          ? entries.record_name
            ? t('nodes.addDrawer.dnsRecordPreview', { fqdn: entries.record_name })
            : undefined
          : !showManualFallback && !hasZoneSelected
            ? t('nodes.addDrawer.dnsSubdomainNeedZone')
            : undefined
      }
    >
      {selectedZone ? (
        <div className="flex h-11 w-full items-stretch overflow-hidden rounded-md border border-line-control bg-input transition-colors focus-within:border-focus-ring md:h-9">
          <input
            id={subdomainId}
            type="text"
            autoComplete="off"
            placeholder={nodeNameHint?.trim() || t('nodes.addDrawer.dnsSubdomainPlaceholder')}
            value={subdomainValue}
            onChange={(e) => handleSubdomainChange(e.target.value)}
            onBlur={() => setSubdomainDraft(null)}
            className="h-full min-w-0 flex-1 bg-transparent px-3 py-0 font-mono text-[1rem] text-fg placeholder:text-fg-muted focus:outline-none md:text-[0.875rem]"
          />
          <span
            translate="no"
            className="flex shrink-0 items-center border-l border-line-hairline bg-elevated/70 px-2.5 font-mono text-[0.75rem] text-fg-secondary select-none"
          >
            .{selectedZone.name}
          </span>
        </div>
      ) : (
        <TextInput
          id={subdomainId}
          monospace
          autoComplete="off"
          disabled={!showManualFallback && !hasZoneSelected}
          placeholder="edge-eu-01.example.com"
          value={effectiveRecordName}
          onChange={(e) => handleSubdomainChange(e.target.value)}
        />
      )}
    </FormField>
  );

  const zonesErrorBanner = zonesError ? (
    <InlineAlertBanner
      severity="error"
      title={t('nodes.addDrawer.dnsZoneErrorPrefix')}
      message={zonesError}
      action={{
        label: t('nodes.addDrawer.dnsZoneRefresh'),
        onClick: onRefreshZones,
        loading: refreshingZones,
      }}
    />
  ) : null;

  const isEmbedded = variant === 'embedded';

  return (
    <div
      data-testid={`${idPrefix}-dns-editor`}
      className={cn(
        'flex flex-col gap-3',
        isEmbedded ? 'p-3.5' : 'rounded-md border border-line-hairline bg-surface p-3.5',
      )}
    >
      <div
        className={cn('flex items-center justify-between gap-2', isEmbedded ? 'flex-nowrap' : 'flex-wrap')}
      >
        <div
          className={cn(
            'flex min-w-0 items-center gap-2',
            isEmbedded ? 'flex-1 overflow-hidden' : 'flex-wrap',
          )}
        >
          {headerLeft ?? (
            <>
              <span className="type-header text-fg-muted">{t('nodes.addDrawer.dnsConfigTitle')}</span>
              {providerCaption ? (
                <span translate="no" className="type-mono-sm text-fg-muted">
                  {providerCaption}
                </span>
              ) : null}
            </>
          )}
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          {isEmbedded ? (
            <button
              type="button"
              aria-label={t('nodes.addDrawer.dnsZoneRefresh')}
              title={t('nodes.addDrawer.dnsZoneRefresh')}
              disabled={refreshingZones}
              onClick={onRefreshZones}
              className="inline-flex items-center justify-center rounded-sm p-1 text-fg-secondary transition-colors hover:bg-elevated-hover hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring disabled:opacity-50"
            >
              <Refresh size={13} className={refreshingZones ? 'animate-spin' : undefined} />
            </button>
          ) : (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="shrink-0 whitespace-nowrap"
              leftIcon={<Refresh size={13} />}
              loading={refreshingZones}
              onClick={onRefreshZones}
            >
              {t('nodes.addDrawer.dnsZoneRefresh')}
            </Button>
          )}
          {headerTrailingAction}
        </div>
      </div>

      {!isLazyZones && loadingZones && zones.length === 0 ? (
        <div
          role="status"
          aria-busy="true"
          aria-label={t('nodes.addDrawer.dnsZoneLoading')}
          className="flex flex-col gap-2"
        >
          <Skeleton height="36px" />
          <span className="type-meta text-fg-muted">{t('nodes.addDrawer.dnsZoneLoading')}</span>
        </div>
      ) : null}

      {zonesErrorBanner}

      {hasRequestedZones && !loadingZones && !zonesError && zones.length === 0 ? (
        <p className="type-meta text-fg-muted">{t('nodes.addDrawer.dnsZoneEmpty')}</p>
      ) : null}

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)]">
        {zones.length > 0 || effectiveZoneId || (isLazyZones && (!hasRequestedZones || loadingZones)) ? (
          <FormField id={zoneSelectId} label={t('nodes.addDrawer.dnsZoneLabel')}>
            <Select
              id={zoneSelectId}
              ariaLabel={t('nodes.addDrawer.dnsZoneLabel')}
              value={effectiveZoneId}
              placeholder={t('nodes.addDrawer.dnsZonePlaceholder')}
              options={zoneSelectOptions}
              disabled={!isLazyZones && loadingZones && zones.length === 0}
              onOpenChange={
                onOpenZones
                  ? (nextOpen) => {
                      if (nextOpen) onOpenZones();
                    }
                  : undefined
              }
              onValueChange={handleZoneChange}
            />
          </FormField>
        ) : null}

        {subdomainField}
      </div>

      <DnsAdvancedOptionsSection
        idPrefix={idPrefix}
        open={advancedOpen}
        onToggleOpen={() => setAdvancedOpen((prev) => !prev)}
        supportsProxied={supportsProxied}
        proxied={proxied}
        onProxiedChange={handleProxiedChange}
        ttlValue={ttlValue}
        ttlOptions={ttlOptions}
        onTtlChange={handleTtlChange}
        showManualZoneId={showManualFallback}
        manualZoneId={entries.zone_id ?? ''}
        onManualZoneIdChange={handleManualZoneIdChange}
      />
    </div>
  );
}
