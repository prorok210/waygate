import { useEffect, useMemo, useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import type { MirrorPreflightResult, NodeDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { type MirrorRecordDTO, mirrorsApi, mirrorsKeys } from '../api/mirrors.queries';
import {
  applyMirrorFieldUpdate,
  buildInitialMirrorFormValues,
  buildMirrorPreflightPayload,
  buildMirrorSavePayloads,
} from '../model/mirrorFormState';
import {
  type BoundMirrorZoneDTO,
  DEFAULT_MIRROR_SETTINGS,
  type MirrorSettingsDTO,
  getDefaultBoundZone,
  matchDomainToBoundZone,
  resolveEffectiveDefaultTlsMode,
  zoneSelectionKey,
} from '../model/mirrorSettings';
import {
  type MirrorDomainInputMode,
  type MirrorFormErrors,
  type MirrorFormField,
  type MirrorFormValues,
  isValidMirrorDomain,
  parseMirrorPort,
  validateMirrorForm,
} from '../model/mirrorValidation';
import { composeMirrorDomain, generateSubdomainLabel } from '../model/subdomainGenerator';
import { formatMirrorApiError } from './useMirrorActions';

export function useMirrorForm({
  editingMirror,
  defaultNodeId,
  reverseNodes,
  mirrorSettings = DEFAULT_MIRROR_SETTINGS,
  existingMirrors = [],
  txtSupportByProviderId,
  onSaved,
}: {
  editingMirror: MirrorRecordDTO | null;
  defaultNodeId?: number;
  reverseNodes: readonly NodeDTO[];
  mirrorSettings?: MirrorSettingsDTO;
  existingMirrors?: readonly MirrorRecordDTO[];
  txtSupportByProviderId?: ReadonlyMap<string, boolean>;
  onSaved: (mirror: MirrorRecordDTO) => void;
}) {
  const isEdit = Boolean(editingMirror);
  const activeZones = useMemo(
    () => mirrorSettings.zones.filter((z) => !z.provider_missing),
    [mirrorSettings.zones],
  );
  const existingDomains = useMemo(
    () => existingMirrors.filter((m) => !editingMirror || m.id !== editingMirror.id).map((m) => m.domain),
    [existingMirrors, editingMirror],
  );

  const fallbackNodeId = defaultNodeId ?? reverseNodes[0]?.id;
  const [initial] = useState<MirrorFormValues>(() =>
    buildInitialMirrorFormValues({
      mirror: editingMirror,
      defaultNodeId: fallbackNodeId,
      reverseNodes,
      mirrorSettings,
      existingDomains,
    }),
  );
  const [values, setValues] = useState<MirrorFormValues>(initial);
  const [listenModeTouched, setListenModeTouched] = useState<boolean>(isEdit);
  const [fieldErrors, setFieldErrors] = useState<MirrorFormErrors>({});
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [preflightResult, setPreflightResult] = useState<MirrorPreflightResult | null>(null);
  const [preflightError, setPreflightError] = useState<string | null>(null);

  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const dirty =
    values.node_id !== initial.node_id ||
    values.domain !== initial.domain ||
    values.dns_zone_id !== initial.dns_zone_id ||
    values.listen_mode !== initial.listen_mode ||
    values.listen_port !== initial.listen_port ||
    values.tls_mode !== initial.tls_mode ||
    values.acme_provider !== initial.acme_provider ||
    values.acme_email !== initial.acme_email ||
    values.dns_provider_id !== initial.dns_provider_id ||
    values.auto_dns !== initial.auto_dns ||
    values.dns_proxied !== initial.dns_proxied ||
    values.cert_pem !== initial.cert_pem ||
    values.key_pem !== initial.key_pem ||
    values.enabled !== initial.enabled;

  const clearErrors = (...keys: MirrorFormField[]) => {
    setFieldErrors((prev) => {
      let changed = false;
      const next = { ...prev };
      for (const k of keys) {
        if (k in next) {
          delete next[k];
          changed = true;
        }
      }
      return changed ? next : prev;
    });
  };

  const preflightSeqRef = useRef(0);

  const resetPreflight = () => {
    preflightSeqRef.current += 1;
    setPreflightResult(null);
    setPreflightError(null);
  };

  const applyBoundZone = (zone: BoundMirrorZoneDTO, subOverride?: string) => {
    resetPreflight();
    setValues((prev) => {
      const sub =
        subOverride !== undefined
          ? subOverride
          : prev.subdomain.trim() ||
            generateSubdomainLabel({
              strategy: mirrorSettings.subdomain_strategy,
              prefix: mirrorSettings.subdomain_prefix,
              zoneName: zone.zone_name,
              existingDomains,
            });
      const portNum = parseMirrorPort(prev.listen_port) ?? 443;
      const isCf = zone.provider_kind === 'cloudflare';
      const nextTls =
        prev.tls_mode === 'acme_dns01' && zone.can_manage_txt === false
          ? resolveEffectiveDefaultTlsMode('auto', {
              hasBoundZone: true,
              zoneCanManageTxt: false,
              listenPort: portNum,
              dnsProxied: isCf && prev.dns_proxied,
            })
          : prev.tls_mode;
      return {
        ...prev,
        domain_mode: 'zone',
        selected_zone_key: zoneSelectionKey(zone),
        subdomain: sub,
        dns_zone_id: zone.zone_id,
        dns_zone_name: zone.zone_name,
        domain: composeMirrorDomain(sub, zone.zone_name),
        dns_provider_id: String(zone.dns_provider_id),
        tls_mode: nextTls,
        auto_dns: isEdit ? prev.auto_dns : mirrorSettings.default_auto_dns,
        dns_proxied: isCf ? prev.dns_proxied : false,
      };
    });
    clearErrors('subdomain', 'domain', 'dns_provider_id');
    setSubmitError(null);
  };

  const selectBoundZone = (zoneKey: string) => {
    const zone = activeZones.find((z) => zoneSelectionKey(z) === zoneKey);
    if (zone) applyBoundZone(zone);
  };

  const regenerateSubdomain = () => {
    resetPreflight();
    const nextSub = generateSubdomainLabel({
      strategy: mirrorSettings.subdomain_strategy,
      prefix: mirrorSettings.subdomain_prefix,
      zoneName: values.dns_zone_name,
      existingDomains,
      excludeLabel: values.subdomain,
    });
    setValues((prev) => ({
      ...prev,
      subdomain: nextSub,
      domain: composeMirrorDomain(nextSub, prev.dns_zone_name),
    }));
    clearErrors('subdomain', 'domain');
    setSubmitError(null);
  };

  const switchDomainMode = (mode: MirrorDomainInputMode) => {
    if (mode === values.domain_mode) return;
    if (mode === 'zone') {
      const targetZone =
        activeZones.find((z) => zoneSelectionKey(z) === values.selected_zone_key) ??
        getDefaultBoundZone(activeZones);
      if (!targetZone) return;
      const matched = matchDomainToBoundZone(values.domain, [targetZone]);
      applyBoundZone(targetZone, matched?.subdomain);
      return;
    }
    resetPreflight();
    setValues((prev) => ({
      ...prev,
      domain_mode: 'manual',
      dns_zone_id: '',
      dns_zone_name: '',
    }));
    clearErrors('subdomain', 'domain');
    setSubmitError(null);
  };

  const hasPreflightBlockingError = Boolean(
    preflightResult &&
    (!preflightResult.ok ||
      preflightResult.errors.length > 0 ||
      (preflightResult.hints ?? []).some((hint) => hint.severity === 'error')),
  );

  const updateField = <K extends keyof MirrorFormValues>(field: K, value: MirrorFormValues[K]) => {
    if (field === 'listen_mode') setListenModeTouched(true);
    if (
      field === 'node_id' ||
      field === 'listen_mode' ||
      field === 'domain' ||
      field === 'subdomain' ||
      field === 'listen_port' ||
      field === 'tls_mode' ||
      field === 'dns_provider_id' ||
      field === 'dns_zone_id' ||
      field === 'auto_dns' ||
      field === 'cert_pem' ||
      field === 'key_pem' ||
      field === 'replaceCert'
    ) {
      resetPreflight();
    }
    setValues((prev) =>
      applyMirrorFieldUpdate(prev, field, value, {
        isEdit,
        listenModeTouched,
        reverseNodes,
        editingMirror,
      }),
    );
    if (field === 'subdomain') {
      clearErrors('subdomain', 'domain');
    } else if (field === 'replaceCert') {
      clearErrors('cert_pem', 'key_pem');
    } else if (field === 'tls_mode' || field === 'listen_mode' || field === 'node_id') {
      clearErrors(field as MirrorFormField, 'listen_port', 'dns_provider_id', 'cert_pem', 'key_pem');
    } else if (field in fieldErrors) {
      clearErrors(field as MirrorFormField);
    }
    setSubmitError(null);
  };

  const preflightMutation = useMutation({
    onMutate: () => ({ seq: ++preflightSeqRef.current }),
    mutationFn: (payload: ReturnType<typeof buildMirrorPreflightPayload>) => mirrorsApi.preflight(payload),
    onSuccess: (res, _payload, context) => {
      if (context && context.seq !== preflightSeqRef.current) return;
      setPreflightError(null);
      setPreflightResult(res);
    },
    onError: (err, _payload, context) => {
      if (context && context.seq !== preflightSeqRef.current) return;
      setPreflightResult(null);
      setPreflightError(formatMirrorApiError(err, t('mirrors.form.preflightFailed')));
    },
  });

  const { mutate: runPreflight } = preflightMutation;

  const autoPreflightPayload = useMemo(() => {
    const nid = Number.parseInt(values.node_id, 10);
    const port = parseMirrorPort(values.listen_port);
    const dom = values.domain.trim().toLowerCase();
    if (!Number.isFinite(nid) || nid <= 0 || port === null || !isValidMirrorDomain(dom)) {
      return null;
    }
    return buildMirrorPreflightPayload(values, editingMirror?.id);
  }, [values, editingMirror?.id]);

  const autoPreflightKey = autoPreflightPayload
    ? JSON.stringify({
        node_id: autoPreflightPayload.node_id,
        domain: autoPreflightPayload.domain,
        listen_mode: autoPreflightPayload.listen_mode,
        listen_port: autoPreflightPayload.listen_port,
        tls_mode: autoPreflightPayload.tls_mode,
        exclude_mirror_id: autoPreflightPayload.exclude_mirror_id,
        dns_provider_id: autoPreflightPayload.dns_provider_id,
        dns_zone_id: autoPreflightPayload.dns_zone_id,
        auto_dns: autoPreflightPayload.auto_dns,
      })
    : '';

  useEffect(() => {
    if (!autoPreflightKey || !autoPreflightPayload) return;
    const payload = autoPreflightPayload;
    const timer = setTimeout(() => {
      runPreflight(payload);
    }, 320);
    return () => clearTimeout(timer);
    // Re-run only when core deployment parameters change, not on PEM typing.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autoPreflightKey, runPreflight]);

  const saveMutation = useMutation({
    mutationFn: async () => {
      const payloads = buildMirrorSavePayloads(values, editingMirror);
      if (editingMirror && payloads.patch) {
        return mirrorsApi.patch(editingMirror.id, payloads.patch);
      }
      return mirrorsApi.create(payloads.create!);
    },
    onSuccess: (saved) => {
      void queryClient.invalidateQueries({ queryKey: mirrorsKeys.all() });
      void queryClient.invalidateQueries({ queryKey: ['subscriptions'] });
      toast({
        severity: 'success',
        title: isEdit
          ? saved.status === 'provisioning'
            ? t('mirrors.toasts.updatedProvisioning')
            : t('mirrors.toasts.updated')
          : saved.status === 'provisioning'
            ? t('mirrors.toasts.createdProvisioning')
            : t('mirrors.toasts.created'),
      });
      onSaved(saved);
    },
    onError: (err) => {
      setSubmitError(formatMirrorApiError(err, t('mirrors.loadError')));
    },
  });

  const handlePreflight = () => {
    const errors: MirrorFormErrors = {};
    const nid = Number.parseInt(values.node_id, 10);
    if (!Number.isFinite(nid) || nid <= 0) errors.node_id = t('mirrors.form.validation.nodeRequired');
    if (values.domain_mode === 'zone') {
      if (!values.subdomain.trim()) errors.subdomain = t('mirrors.form.validation.subdomainRequired');
    } else if (!values.domain.trim()) {
      errors.domain = t('mirrors.form.validation.domainRequired');
    } else if (!isValidMirrorDomain(values.domain)) {
      errors.domain = t('mirrors.form.validation.domainInvalid');
    }
    if (parseMirrorPort(values.listen_port) === null) {
      errors.listen_port = t('mirrors.form.validation.portRange');
    }
    if (Object.keys(errors).length > 0) {
      setFieldErrors(errors);
      return;
    }
    runPreflight(buildMirrorPreflightPayload(values, editingMirror?.id));
  };

  const handleSubmit = () => {
    if (hasPreflightBlockingError) {
      return;
    }
    const selectedSupportsTxt = values.dns_provider_id
      ? txtSupportByProviderId?.get(values.dns_provider_id)
      : undefined;
    const errors = validateMirrorForm(
      values,
      isEdit,
      {
        nodeRequired: t('mirrors.form.validation.nodeRequired'),
        subdomainRequired: t('mirrors.form.validation.subdomainRequired'),
        subdomainInvalid: t('mirrors.form.validation.subdomainInvalid'),
        domainRequired: t('mirrors.form.validation.domainRequired'),
        domainInvalid: t('mirrors.form.validation.domainInvalid'),
        portRange: t('mirrors.form.validation.portRange'),
        alpnPort443: t('mirrors.form.validation.alpnPort443'),
        sharedModePort443: t('mirrors.form.validation.sharedModePort443'),
        acmeEmailInvalid: t('mirrors.form.validation.acmeEmailInvalid'),
        dnsProviderRequired: t('mirrors.form.validation.dnsProviderRequired'),
        dnsProviderTxtUnsupported: t('mirrors.form.validation.dnsProviderTxtUnsupported'),
        certRequired: t('mirrors.form.validation.certRequired'),
        keyRequired: t('mirrors.form.validation.keyRequired'),
        certPairRequired: t('mirrors.form.validation.certPairRequired'),
      },
      { dnsProviderSupportsTxt: selectedSupportsTxt },
    );
    if (Object.keys(errors).length > 0) {
      setFieldErrors(errors);
      return;
    }
    saveMutation.mutate();
  };

  return {
    isEdit,
    activeZones,
    values,
    dirty,
    fieldErrors,
    submitError,
    preflightResult,
    preflightError,
    preflightPending: preflightMutation.isPending,
    hasPreflightBlockingError,
    savePending: saveMutation.isPending,
    updateField,
    selectBoundZone,
    regenerateSubdomain,
    switchDomainMode,
    handlePreflight,
    handleSubmit,
  };
}
