import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import type { MirrorDTO, MirrorPreflightResult, NodeDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { mirrorsApi, mirrorsKeys } from '../api/mirrors.queries';
import {
  type MirrorFormErrors,
  type MirrorFormField,
  type MirrorFormValues,
  isValidMirrorDomain,
  parseMirrorPort,
  validateMirrorForm,
} from '../model/mirrorValidation';
import { formatMirrorApiError } from './useMirrorActions';

function buildInitialValues(mirror: MirrorDTO | null, defaultNodeId?: number): MirrorFormValues {
  if (mirror) {
    return {
      node_id: String(mirror.node_id),
      domain: mirror.domain,
      listen_mode: mirror.listen_mode,
      listen_port: String(mirror.listen_port),
      tls_mode: mirror.tls_mode,
      cert_pem: '',
      key_pem: '',
      replaceCert: false,
      enabled: mirror.enabled,
    };
  }
  return {
    node_id: defaultNodeId ? String(defaultNodeId) : '',
    domain: '',
    listen_mode: 'dedicated_port',
    listen_port: '2096',
    tls_mode: 'custom_pem',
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
  onSaved,
}: {
  editingMirror: MirrorDTO | null;
  defaultNodeId?: number;
  reverseNodes: readonly NodeDTO[];
  onSaved: (mirror: MirrorDTO) => void;
}) {
  const isEdit = Boolean(editingMirror);
  const fallbackNodeId = defaultNodeId ?? reverseNodes[0]?.id;
  const [initial] = useState<MirrorFormValues>(() => buildInitialValues(editingMirror, fallbackNodeId));
  const [values, setValues] = useState<MirrorFormValues>(initial);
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
    values.listen_port !== initial.listen_port ||
    values.cert_pem !== initial.cert_pem ||
    values.key_pem !== initial.key_pem ||
    values.enabled !== initial.enabled;

  const updateField = <K extends keyof MirrorFormValues>(field: K, value: MirrorFormValues[K]) => {
    setValues((prev) => ({ ...prev, [field]: value }));
    if (field in fieldErrors) {
      setFieldErrors((prev) => {
        const next = { ...prev };
        delete next[field as MirrorFormField];
        return next;
      });
    }
    setSubmitError(null);
  };

  const preflightMutation = useMutation({
    mutationFn: () => {
      const port = parseMirrorPort(values.listen_port) ?? 443;
      const nodeId = Number.parseInt(values.node_id, 10);
      return mirrorsApi.preflight({
        node_id: nodeId,
        domain: values.domain.trim(),
        listen_mode: values.listen_mode,
        listen_port: port,
        tls_mode: values.tls_mode,
        cert_pem: values.cert_pem.trim() || undefined,
        key_pem: values.key_pem.trim() || undefined,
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
      if (editingMirror) {
        return mirrorsApi.patch(editingMirror.id, {
          node_id: nodeId,
          domain: values.domain.trim(),
          listen_mode: values.listen_mode,
          listen_port: port,
          tls_mode: values.tls_mode,
          ...(values.replaceCert && values.cert_pem.trim()
            ? { cert_pem: values.cert_pem, key_pem: values.key_pem }
            : {}),
          enabled: values.enabled,
        });
      }
      return mirrorsApi.create({
        node_id: nodeId,
        domain: values.domain.trim(),
        listen_mode: values.listen_mode,
        listen_port: port,
        tls_mode: values.tls_mode,
        cert_pem: values.cert_pem,
        key_pem: values.key_pem,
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
    const errors = validateMirrorForm(values, isEdit, {
      nodeRequired: t('mirrors.form.validation.nodeRequired'),
      domainRequired: t('mirrors.form.validation.domainRequired'),
      domainInvalid: t('mirrors.form.validation.domainInvalid'),
      portRange: t('mirrors.form.validation.portRange'),
      certRequired: t('mirrors.form.validation.certRequired'),
      keyRequired: t('mirrors.form.validation.keyRequired'),
      certPairRequired: t('mirrors.form.validation.certPairRequired'),
    });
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
