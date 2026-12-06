import { useMemo, useState } from 'react';
import type { FormEvent } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import type {
  IPFamily,
  IPRotationDTO,
  NodeBoundProviderDTO,
  NodeDTO,
  NodeRotateIPResponse,
  PlanRotationRequest,
  ProviderDTO,
} from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { ipApi, ipKeys } from '../api/ip.queries';
import {
  buildChangeNodeIPPlanPayload,
  createChangeNodeIPDefaultValues,
  createChangeNodeIPSchema,
  resolveProviderStrategy,
  type ChangeIPMode,
} from '../model/ipForm.schema';
import { extractIpApiError } from '../model/ipUtils';

export interface UseChangeNodeIPFormOptions {
  node: NodeDTO;
  ipProvider: NodeBoundProviderDTO | null;
  dnsProvider: NodeBoundProviderDTO | null;
  dnsProviders?: readonly ProviderDTO[];
  onQuickRotate: (family: IPFamily) => Promise<NodeRotateIPResponse>;
  onClose: () => void;
  onPlanned?: (rotation: IPRotationDTO) => void;
  onQuickRotated?: (result: NodeRotateIPResponse) => void;
}

function translateChangeNodeIPError(code: string, t: ReturnType<typeof useI18n>['t']): string {
  switch (code) {
    case 'valNoAutoProvider':
      return t('ip.changeDrawer.valNoAutoProvider');
    case 'valAllocateTargetRequired':
      return t('ip.changeDrawer.valAllocateTargetRequired');
    case 'valManualTargetRequired':
      return t('ip.changeDrawer.valManualTargetRequired');
    case 'valInvalidIpv4':
      return t('ip.changeDrawer.valInvalidIpv4');
    case 'valInvalidIpv6':
      return t('ip.changeDrawer.valInvalidIpv6');
    default:
      return code;
  }
}

export function useChangeNodeIPForm({
  node,
  ipProvider,
  dnsProvider,
  dnsProviders: passedDnsProviders,
  onQuickRotate,
  onClose,
  onPlanned,
  onQuickRotated,
}: UseChangeNodeIPFormOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const strategy = useMemo(() => resolveProviderStrategy(ipProvider), [ipProvider]);
  const hasProviderAuto = strategy !== 'none';

  const initialValues = useMemo(
    () => createChangeNodeIPDefaultValues({ node, ipProvider, dnsProvider }),
    [node, ipProvider, dnsProvider],
  );

  const dnsProviderOptions = useMemo(() => {
    if (passedDnsProviders && passedDnsProviders.length > 0) {
      return passedDnsProviders.map((p) => ({ id: p.id, name: p.name, kind: p.kind }));
    }
    if (dnsProvider) {
      return [{ id: dnsProvider.id, name: dnsProvider.name, kind: dnsProvider.kind }];
    }
    return [];
  }, [passedDnsProviders, dnsProvider]);

  const [confirmOpen, setConfirmOpen] = useState(false);
  const [quickRotateResult, setQuickRotateResult] = useState<NodeRotateIPResponse | null>(null);

  const rotateMutation = useMutation({
    mutationFn: (family: IPFamily) => onQuickRotate(family),
    onSuccess: (res) => {
      setConfirmOpen(false);
      setQuickRotateResult(res);
      void queryClient.invalidateQueries({ queryKey: ipKeys.all() });
      toast({
        severity: res.dns_error || res.reconcile_error ? 'warning' : 'success',
        title: t('ip.changeDrawer.toastQuickCompleteTitle'),
        description: `${res.old_ip} → ${res.new_ip}`,
      });
      onQuickRotated?.(res);
    },
    onError: (err) => {
      setConfirmOpen(false);
      const parsed = extractIpApiError(err);
      toast({
        severity: 'error',
        title: t('ip.changeDrawer.toastQuickFailedTitle'),
        description: parsed.message,
      });
    },
  });

  const planMutation = useMutation({
    mutationFn: (payload: PlanRotationRequest) => ipApi.planRotation(payload),
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: ipKeys.all() });
      toast({
        severity: 'success',
        title: t('ip.changeDrawer.toastPlannedTitle', { id: created.id }),
        description: t('ip.changeDrawer.toastPlannedDesc', {
          node: created.node_name || t('ip.checks.nodeFallback', { id: created.node_id }),
        }),
      });
      onPlanned?.(created);
      onClose();
    },
  });

  const form = useForm({
    defaultValues: initialValues,
    validators: {
      onSubmit: ({ value }) => {
        const parsed = createChangeNodeIPSchema(strategy).safeParse(value);
        if (parsed.success) return undefined;

        const fields: Partial<Record<'newIpv4' | 'newIpv6', string>> = {};
        let formMsg: string | undefined;
        for (const issue of parsed.error.issues) {
          const translated = translateChangeNodeIPError(issue.message, t);
          const key = issue.path[0];
          if ((key === 'newIpv4' || key === 'newIpv6') && !fields[key]) {
            fields[key] = translated;
          } else if (!formMsg) {
            formMsg = translated;
          }
        }
        return { form: formMsg, fields };
      },
    },
    onSubmit: ({ value }) => {
      if (value.mode === 'provider' && strategy === 'quick_rotate') {
        setConfirmOpen(true);
        return;
      }
      const payload = buildChangeNodeIPPlanPayload(node.id, ipProvider?.id ?? null, value);
      planMutation.mutate(payload);
    },
  });

  const mode = useStore(form.store, (s) => s.values.mode);
  const family = useStore(form.store, (s) => s.values.family);
  const allocateIpv4 = useStore(form.store, (s) => s.values.allocateIpv4);
  const allocateIpv6 = useStore(form.store, (s) => s.values.allocateIpv6);
  const dnsProviderId = useStore(form.store, (s) => s.values.dnsProviderId);
  const domain = useStore(form.store, (s) => s.values.domain);

  const isDirty = useStore(
    form.store,
    (s) =>
      s.values.mode !== initialValues.mode ||
      s.values.family !== initialValues.family ||
      s.values.dnsProviderId !== initialValues.dnsProviderId ||
      s.values.domain !== initialValues.domain ||
      s.values.allocateIpv4 !== initialValues.allocateIpv4 ||
      s.values.allocateIpv6 !== initialValues.allocateIpv6 ||
      s.values.newIpv4.trim() !== '' ||
      s.values.newIpv6.trim() !== '',
  );

  const validationError = useStore(form.store, (s) => {
    const first = s.errors[0];
    return typeof first === 'string' && first.length > 0 ? first : null;
  });

  const activeError =
    mode === 'provider' && strategy === 'quick_rotate' ? rotateMutation.error : planMutation.error;
  const apiErr = activeError ? extractIpApiError(activeError) : null;
  const isPending = rotateMutation.isPending || planMutation.isPending;

  const setMode = (nextMode: ChangeIPMode) => {
    form.setFieldValue('mode', nextMode);
    form.setErrorMap({ onSubmit: undefined });
    rotateMutation.reset();
    planMutation.reset();
  };

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void form.handleSubmit();
  };

  const confirmQuickRotate = () => {
    rotateMutation.mutate(form.state.values.family);
  };

  return {
    form,
    strategy,
    hasProviderAuto,
    dnsProviderOptions,
    mode,
    setMode,
    family,
    allocateIpv4,
    allocateIpv6,
    dnsProviderId,
    domain,
    confirmOpen,
    setConfirmOpen,
    quickRotateResult,
    validationError,
    apiErr,
    isDirty: isDirty && !quickRotateResult && !isPending,
    isPending,
    handleSubmit,
    confirmQuickRotate,
  };
}
