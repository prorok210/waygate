import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { MirrorACMEProvider, ProviderDTO, ProviderZoneDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { providersApi, providersKeys, providersQueries } from '@/modules/providers';
import { mirrorsMutations } from '../api/mirrors.mutations';
import { mirrorsKeys, mirrorsQueries } from '../api/mirrors.queries';
import {
  type BoundMirrorZoneDTO,
  DEFAULT_MIRROR_SETTINGS,
  type MirrorDefaultTLSMode,
  type MirrorSettingsDTO,
  type MirrorSettingsValidationErrors,
  type MirrorSubdomainStrategy,
  areMirrorSettingsEqual,
  getDefaultBoundZone,
  isValidZoneName,
  normalizeZoneName,
  validateMirrorSettingsDraft,
  zoneSelectionKey,
} from '../model/mirrorSettings';
import { generateSubdomainLabel } from '../model/subdomainGenerator';

export interface DnsProviderOption {
  provider: ProviderDTO;
  canManageTxt: boolean;
  supportsZoneListing: boolean;
}

export function useMirrorSettings(onDirtyChange?: (dirty: boolean) => void) {
  const { t } = useI18n();
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const settingsQuery = useQuery(mirrorsQueries.settings());
  const dnsProvidersQuery = useQuery(providersQueries.list('dns'));
  const dnsCatalogQuery = useQuery(providersQueries.catalog('dns'));

  const dnsProviders = useMemo<DnsProviderOption[]>(() => {
    const txtByKind = new Map(
      (dnsCatalogQuery.data?.items ?? []).map((desc) => [
        desc.kind,
        Boolean(desc.capabilities.can_manage_txt),
      ]),
    );
    return (dnsProvidersQuery.data?.items ?? [])
      .filter((p) => p.category === 'dns')
      .map((provider) => ({
        provider,
        canManageTxt: txtByKind.get(provider.kind) ?? provider.kind === 'cloudflare',
        supportsZoneListing: provider.kind === 'cloudflare',
      }));
  }, [dnsProvidersQuery.data?.items, dnsCatalogQuery.data?.items]);

  const baseline = settingsQuery.data ?? DEFAULT_MIRROR_SETTINGS;
  const [draft, setDraft] = useState<MirrorSettingsDTO | null>(null);
  const form = draft ?? baseline;

  const [validationErrors, setValidationErrors] = useState<MirrorSettingsValidationErrors>({});
  const [apiError, setApiError] = useState<string | null>(null);

  // Zone picker UI state
  const [pickerOpen, setPickerOpen] = useState(false);
  const [selectedProviderId, setSelectedProviderId] = useState<string>('');
  const [manualZoneName, setManualZoneName] = useState('');
  const [manualZoneId, setManualZoneId] = useState('');
  const [manualZoneError, setManualZoneError] = useState<string | null>(null);

  const effectiveProviderId =
    selectedProviderId || (dnsProviders[0] ? String(dnsProviders[0].provider.id) : '');
  const selectedProviderEntry = dnsProviders.find((e) => String(e.provider.id) === effectiveProviderId);

  const providerZonesQuery = useQuery({
    queryKey: [...providersKeys.all(), 'mirror-bind-zones', selectedProviderEntry?.provider.id ?? 0],
    queryFn: ({ signal }) =>
      providersApi.listZones(
        {
          kind: selectedProviderEntry!.provider.kind,
          provider_id: selectedProviderEntry!.provider.id,
        },
        { signal },
      ),
    enabled: Boolean(pickerOpen && selectedProviderEntry?.supportsZoneListing),
    retry: false,
    staleTime: 30_000,
  });

  // Live preview of generated subdomain
  const defaultZone = useMemo(() => getDefaultBoundZone(form.zones), [form.zones]);
  const previewZoneName = defaultZone?.zone_name ?? 'example.com';
  const [previewLabel, setPreviewLabel] = useState<string>(() =>
    generateSubdomainLabel({ strategy: form.subdomain_strategy, prefix: form.subdomain_prefix }),
  );

  const regeneratePreview = (
    nextStrategy: MirrorSubdomainStrategy = form.subdomain_strategy,
    nextPrefix: string = form.subdomain_prefix,
  ) => {
    setPreviewLabel((cur) =>
      generateSubdomainLabel({
        strategy: nextStrategy,
        prefix: nextPrefix,
        zoneName: previewZoneName,
        excludeLabel: cur,
      }),
    );
  };

  const isDirty = Boolean(draft && settingsQuery.data && !areMirrorSettingsEqual(draft, settingsQuery.data));

  useEffect(() => {
    onDirtyChange?.(isDirty);
  }, [isDirty, onDirtyChange]);

  const mutateDraft = (updater: (cur: MirrorSettingsDTO) => MirrorSettingsDTO) => {
    setDraft((prev) => updater(prev ?? baseline));
    setApiError(null);
  };

  const setStrategy = (strategy: MirrorSubdomainStrategy) => {
    mutateDraft((cur) => ({ ...cur, subdomain_strategy: strategy }));
    setValidationErrors((prev) => ({ ...prev, subdomain_prefix: undefined }));
    regeneratePreview(strategy, form.subdomain_prefix);
  };

  const setPrefix = (prefix: string) => {
    mutateDraft((cur) => ({ ...cur, subdomain_prefix: prefix }));
    setValidationErrors((prev) => ({ ...prev, subdomain_prefix: undefined }));
    if (form.subdomain_strategy === 'prefix_word') {
      regeneratePreview('prefix_word', prefix);
    }
  };

  const setDefaultTlsMode = (mode: MirrorDefaultTLSMode) => {
    mutateDraft((cur) => ({
      ...cur,
      default_tls_mode: mode,
      default_dns_proxied: mode === 'acme_alpn01' ? false : cur.default_dns_proxied,
    }));
  };

  const setDefaultAcmeProvider = (provider: MirrorACMEProvider) => {
    mutateDraft((cur) => ({ ...cur, default_acme_provider: provider }));
  };

  const setDefaultAcmeEmail = (email: string) => {
    mutateDraft((cur) => ({ ...cur, default_acme_email: email }));
    setValidationErrors((prev) => ({ ...prev, default_acme_email: undefined }));
  };

  const setDefaultAutoDns = (enabled: boolean) => {
    mutateDraft((cur) => ({
      ...cur,
      default_auto_dns: enabled,
      default_dns_proxied: enabled ? cur.default_dns_proxied : false,
    }));
  };

  const setDefaultDnsProxied = (proxied: boolean) => {
    mutateDraft((cur) => ({ ...cur, default_dns_proxied: proxied }));
  };

  const bindZone = (entry: DnsProviderOption, zone: { id: string; name: string }) => {
    const cleanName = normalizeZoneName(zone.name);
    const key = zoneSelectionKey({
      dns_provider_id: entry.provider.id,
      zone_id: zone.id,
      zone_name: cleanName,
    });
    mutateDraft((cur) => {
      if (cur.zones.some((existing) => zoneSelectionKey(existing) === key)) {
        return cur;
      }
      const nextZone: BoundMirrorZoneDTO = {
        dns_provider_id: entry.provider.id,
        zone_id: zone.id.trim(),
        zone_name: cleanName,
        is_default: cur.zones.length === 0,
        provider_name: entry.provider.name,
        provider_kind: entry.provider.kind,
        can_manage_txt: entry.canManageTxt,
        provider_missing: false,
      };
      return { ...cur, zones: [...cur.zones, nextZone] };
    });
  };

  const bindProviderZone = (zone: ProviderZoneDTO) => {
    if (!selectedProviderEntry) return;
    bindZone(selectedProviderEntry, zone);
  };

  const bindManualZone = () => {
    if (!selectedProviderEntry) return;
    const clean = normalizeZoneName(manualZoneName);
    if (!isValidZoneName(clean)) {
      setManualZoneError(t('mirrors.settings.validation.invalidZoneName'));
      return;
    }
    setManualZoneError(null);
    bindZone(selectedProviderEntry, { id: manualZoneId.trim(), name: clean });
    setManualZoneName('');
    setManualZoneId('');
  };

  const removeZone = (key: string) => {
    mutateDraft((cur) => {
      const remaining = cur.zones.filter((z) => zoneSelectionKey(z) !== key);
      if (remaining.length > 0 && !remaining.some((z) => z.is_default)) {
        remaining[0] = { ...remaining[0]!, is_default: true };
      }
      return { ...cur, zones: remaining };
    });
  };

  const setDefaultZone = (key: string) => {
    mutateDraft((cur) => ({
      ...cur,
      zones: cur.zones.map((z) => ({ ...z, is_default: zoneSelectionKey(z) === key })),
    }));
  };

  const saveMutation = useMutation({
    ...mirrorsMutations.updateSettings(),
    onSuccess: (saved) => {
      queryClient.setQueryData(mirrorsKeys.settings(), saved);
      setDraft(null);
      setPickerOpen(false);
      setValidationErrors({});
      setApiError(null);
      toast({
        severity: 'success',
        title: t('mirrors.settings.toastSavedTitle'),
        description: t('mirrors.settings.toastSavedDescription'),
      });
    },
    onError: (err) => {
      setApiError(
        err instanceof ApiError
          ? err.error
          : err instanceof Error
            ? err.message
            : t('mirrors.settings.saveError'),
      );
    },
  });

  const handleSave = () => {
    const { errors, payload } = validateMirrorSettingsDraft(form);
    setValidationErrors(errors);
    if (!payload) return;
    setApiError(null);
    saveMutation.mutate(payload);
  };

  const handleDiscard = () => {
    setDraft(null);
    setValidationErrors({});
    setApiError(null);
  };

  return {
    isLoading: settingsQuery.isLoading && !settingsQuery.data,
    loadError:
      settingsQuery.error && !settingsQuery.data
        ? settingsQuery.error instanceof Error
          ? settingsQuery.error.message
          : t('mirrors.settings.loadError')
        : null,
    retryLoad: () => void settingsQuery.refetch(),
    form,
    isDirty,
    isSaving: saveMutation.isPending,
    validationErrors,
    apiError,
    dnsProviders,
    pickerOpen,
    setPickerOpen,
    selectedProviderId: effectiveProviderId,
    setSelectedProviderId: (id: string) => {
      setSelectedProviderId(id);
      setManualZoneError(null);
    },
    selectedProviderEntry,
    providerZones: providerZonesQuery.data?.items ?? [],
    providerZonesLoading: providerZonesQuery.isPending || providerZonesQuery.isFetching,
    providerZonesError: providerZonesQuery.isError
      ? providerZonesQuery.error instanceof ApiError
        ? providerZonesQuery.error.error
        : t('mirrors.settings.zonesLoadError')
      : null,
    refetchProviderZones: () => void providerZonesQuery.refetch(),
    manualZoneName,
    setManualZoneName: (val: string) => {
      setManualZoneName(val);
      setManualZoneError(null);
    },
    manualZoneId,
    setManualZoneId,
    manualZoneError,
    bindProviderZone,
    bindManualZone,
    removeZone,
    setDefaultZone,
    previewDomain: `${previewLabel}.${previewZoneName}`,
    regeneratePreview: () => regeneratePreview(),
    setStrategy,
    setPrefix,
    setDefaultTlsMode,
    setDefaultAcmeProvider,
    setDefaultAcmeEmail,
    setDefaultAutoDns,
    setDefaultDnsProxied,
    handleSave,
    handleDiscard,
  };
}
