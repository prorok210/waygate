import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import type {
  MirrorACMEProvider,
  MirrorDTO,
  MirrorListenMode,
  MirrorPreflightResult,
  MirrorTLSMode,
  NodeDTO,
} from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { mirrorsApi, mirrorsKeys } from '../api/mirrors.queries';
import {
  type MirrorFormErrors,
  type MirrorFormField,
  type MirrorFormValues,
  isACMETLSMode,
  isShared443Mode,
  isValidMirrorDomain,
  parseMirrorPort,
  recommendedListenModeForNode,
  validateMirrorForm,
} from '../model/mirrorValidation';
import { formatMirrorApiError } from './useMirrorActions';

function normalizeACMEProvider(raw?: string): MirrorACMEProvider {
  return raw === 'letsencrypt_staging' ? 'letsencrypt_staging' : 'letsencrypt';
}

function parseOptionalPositiveInt(raw: string): number | undefined {
  const num = Number.parseInt(raw, 10);
  return Number.isFinite(num) && num > 0 ? num : undefined;
}

function buildInitialValues(
  mirror: MirrorDTO | null,
  defaultNodeId: number | undefined,
  reverseNodes: readonly NodeDTO[],
): MirrorFormValues {
  if (mirror) {
    return {
      node_id: String(mirror.node_id),
      domain: mirror.domain,
      listen_mode: mirror.listen_mode,
      listen_port: String(mirror.listen_port),
      tls_mode: mirror.tls_mode,
      acme_provider: normalizeACMEProvider(mirror.acme_provider),
      acme_email: mirror.acme_email ?? '',
      dns_provider_id: mirror.dns_provider_id ? String(mirror.dns_provider_id) : '',
      auto_dns: Boolean(mirror.auto_dns),
      dns_proxied: Boolean(mirror.dns_proxied),
      cert_pem: '',
      key_pem: '',
      replaceCert: false,
      enabled: mirror.enabled,
    };
  }
  const initialNode = reverseNodes.find((n) => n.id === defaultNodeId) ?? reverseNodes[0];
  const recommended = recommendedListenModeForNode(initialNode);
  return {
    node_id: defaultNodeId ? String(defaultNodeId) : '',
    domain: '',
    listen_mode: recommended.listen_mode,
    listen_port: recommended.listen_port,
    tls_mode: 'custom_pem',
    acme_provider: 'letsencrypt',
    acme_email: '',
    dns_provider_id: '',
    auto_dns: false,
    dns_proxied: false,
    cert_pem: '',
    key_pem: '',
    replaceCert: true,
    enabled: true,
  };
}

export function useMirrorForm({
  editingMirror,
  defaultNodeId,
  reverseNodes,
  txtSupportByProviderId,
  onSaved,
}: {
  editingMirror: MirrorDTO | null;
  defaultNodeId?: number;
  reverseNodes: readonly NodeDTO[];
  txtSupportByProviderId?: ReadonlyMap<string, boolean>;
  onSaved: (mirror: MirrorDTO) => void;
}) {
  const isEdit = Boolean(editingMirror);
  const fallbackNodeId = defaultNodeId ?? reverseNodes[0]?.id;
  const [initial] = useState<MirrorFormValues>(() =>
    buildInitialValues(editingMirror, fallbackNodeId, reverseNodes),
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

  const updateField = <K extends keyof MirrorFormValues>(field: K, value: MirrorFormValues[K]) => {
    if (field === 'listen_mode') {
      setListenModeTouched(true);
    }
    if (field === 'node_id' || field === 'listen_mode') {
      setPreflightResult(null);
      setPreflightError(null);
    }
    setValues((prev) => {
      const next = { ...prev, [field]: value };
      if (field === 'node_id' && !isEdit) {
        const targetNode = reverseNodes.find((n) => String(n.id) === String(value));
        const recommended = recommendedListenModeForNode(targetNode);
        const targetCore = (targetNode?.core_type ?? '').trim().toLowerCase();
        if (!listenModeTouched) {
          next.listen_mode = recommended.listen_mode;
          next.listen_port = prev.tls_mode === 'acme_alpn01' ? '443' : recommended.listen_port;
        } else if (targetCore === 'haproxy' && prev.listen_mode === 'agent_sni_mux') {
          next.listen_mode = 'haproxy_sni';
          next.listen_port = '443';
        } else if (targetCore !== 'haproxy' && prev.listen_mode === 'haproxy_sni') {
          next.listen_mode = recommended.listen_mode;
          next.listen_port = prev.tls_mode === 'acme_alpn01' ? '443' : recommended.listen_port;
        }
      }
      if (field === 'listen_mode') {
        const nextListenMode = value as MirrorListenMode;
        if (isShared443Mode(nextListenMode)) {
          next.listen_port = '443';
        } else if (
          !isEdit &&
          isShared443Mode(prev.listen_mode) &&
          prev.listen_port === '443' &&
          prev.tls_mode !== 'acme_alpn01'
        ) {
          next.listen_port = '2096';
        }
      }
      if (field === 'tls_mode') {
        const nextMode = value as MirrorTLSMode;
        if (nextMode === 'acme_alpn01') {
          next.listen_port = '443';
          next.dns_proxied = false;
        }
        if (nextMode === 'custom_pem' && editingMirror && editingMirror.tls_mode !== 'custom_pem') {
          next.replaceCert = true;
        }
      }
      if (field === 'auto_dns' && value === false) {
        next.dns_proxied = false;
      }
      return next;
    });
    if (field in fieldErrors) {
      setFieldErrors((prev) => {
        const next = { ...prev };
        delete next[field as MirrorFormField];
        if (field === 'tls_mode' || field === 'listen_mode' || field === 'node_id') {
          delete next.listen_port;
          delete next.dns_provider_id;
          delete next.cert_pem;
          delete next.key_pem;
        }
        return next;
      });
    }
    setSubmitError(null);
  };

  const preflightMutation = useMutation({
    mutationFn: () => {
      const port = parseMirrorPort(values.listen_port) ?? 443;
      const nodeId = Number.parseInt(values.node_id, 10);
      const dnsProviderId = parseOptionalPositiveInt(values.dns_provider_id);
      const isCustom = !isACMETLSMode(values.tls_mode);
      return mirrorsApi.preflight({
        node_id: nodeId,
        domain: values.domain.trim(),
        listen_mode: values.listen_mode,
        listen_port: port,
        tls_mode: values.tls_mode,
        ...(isCustom && values.cert_pem.trim() ? { cert_pem: values.cert_pem.trim() } : {}),
        ...(isCustom && values.key_pem.trim() ? { key_pem: values.key_pem.trim() } : {}),
        ...(dnsProviderId ? { dns_provider_id: dnsProviderId } : {}),
        auto_dns: values.auto_dns,
      });
    },
    onSuccess: (res) => {
      setPreflightError(null);
      setPreflightResult(res);
    },
    onError: (err) => {
      setPreflightResult(null);
      setPreflightError(formatMirrorApiError(err, t('mirrors.form.preflightFailed')));
    },
  });

  const saveMutation = useMutation({
    mutationFn: async () => {
      const nodeId = Number.parseInt(values.node_id, 10);
      const port = parseMirrorPort(values.listen_port) ?? 2096;
      const dnsProviderId = parseOptionalPositiveInt(values.dns_provider_id);
      const isAcme = isACMETLSMode(values.tls_mode);
      const proxied = values.auto_dns && values.tls_mode !== 'acme_alpn01' ? values.dns_proxied : false;

      if (editingMirror) {
        const clearDnsProvider = Boolean(editingMirror.dns_provider_id) && !dnsProviderId;
        return mirrorsApi.patch(editingMirror.id, {
          node_id: nodeId,
          domain: values.domain.trim(),
          listen_mode: values.listen_mode,
          listen_port: port,
          tls_mode: values.tls_mode,
          ...(isAcme
            ? {
                acme_provider: values.acme_provider,
                acme_email: values.acme_email.trim(),
              }
            : values.replaceCert && values.cert_pem.trim()
              ? { cert_pem: values.cert_pem, key_pem: values.key_pem }
              : {}),
          ...(dnsProviderId ? { dns_provider_id: dnsProviderId } : {}),
          ...(clearDnsProvider ? { clear_dns_provider: true } : {}),
          auto_dns: values.auto_dns,
          dns_proxied: proxied,
          enabled: values.enabled,
        });
      }

      return mirrorsApi.create({
        node_id: nodeId,
        domain: values.domain.trim(),
        listen_mode: values.listen_mode,
        listen_port: port,
        tls_mode: values.tls_mode,
        ...(isAcme
          ? {
              acme_provider: values.acme_provider,
              ...(values.acme_email.trim() ? { acme_email: values.acme_email.trim() } : {}),
            }
          : {
              cert_pem: values.cert_pem,
              key_pem: values.key_pem,
            }),
        ...(dnsProviderId ? { dns_provider_id: dnsProviderId } : {}),
        auto_dns: values.auto_dns,
        dns_proxied: proxied,
        enabled: values.enabled,
      });
    },
    onSuccess: (saved) => {
      void queryClient.invalidateQueries({ queryKey: mirrorsKeys.all() });
      void queryClient.invalidateQueries({ queryKey: ['subscriptions'] });
      toast({
        severity: 'success',
        title: isEdit ? t('mirrors.toasts.updated') : t('mirrors.toasts.created'),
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
    if (!values.domain.trim()) errors.domain = t('mirrors.form.validation.domainRequired');
    else if (!isValidMirrorDomain(values.domain)) errors.domain = t('mirrors.form.validation.domainInvalid');
    if (parseMirrorPort(values.listen_port) === null)
      errors.listen_port = t('mirrors.form.validation.portRange');
    if (Object.keys(errors).length > 0) {
      setFieldErrors(errors);
      return;
    }
    preflightMutation.mutate();
  };

  const handleSubmit = () => {
    const selectedSupportsTxt = values.dns_provider_id
      ? txtSupportByProviderId?.get(values.dns_provider_id)
      : undefined;
    const errors = validateMirrorForm(
      values,
      isEdit,
      {
        nodeRequired: t('mirrors.form.validation.nodeRequired'),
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
    values,
    dirty,
    fieldErrors,
    submitError,
    preflightResult,
    preflightError,
    preflightPending: preflightMutation.isPending,
    savePending: saveMutation.isPending,
    updateField,
    handlePreflight,
    handleSubmit,
  };
}
