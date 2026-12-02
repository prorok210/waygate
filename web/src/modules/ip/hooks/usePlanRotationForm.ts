import { useMemo } from 'react';
import type { FormEvent } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import type { IPRotationDTO, PlanRotationRequest, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { ipApi, ipKeys } from '../api/ip.queries';
import {
  buildPlanRotationPayload,
  createPlanRotationDefaultValues,
  createPlanRotationFormSchema,
} from '../model/ipForm.schema';
import { extractIpApiError } from '../model/ipUtils';

export interface UsePlanRotationFormOptions {
  providers: readonly ProviderDTO[];
  providerCatalog: readonly ProviderDescriptorDTO[];
  initialNodeId: number | null;
  onClose: () => void;
  onPlanned?: (rotation: IPRotationDTO) => void;
}

function translatePlanRotationError(code: string, t: ReturnType<typeof useI18n>['t']): string {
  if (code === 'valNodeRequired') return t('ip.planDrawer.valNodeRequired');
  if (code === 'valTargetRequired') return t('ip.planDrawer.valTargetRequired');
  if (code === 'valProviderRequired') return t('ip.planDrawer.valProviderRequired');
  if (code.startsWith('valProviderUnsupported:')) {
    return t('ip.planDrawer.valProviderUnsupported', {
      name: code.slice('valProviderUnsupported:'.length),
    });
  }
  return code;
}

export function usePlanRotationForm({
  providers,
  providerCatalog,
  initialNodeId,
  onClose,
  onPlanned,
}: UsePlanRotationFormOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const initialValues = useMemo(() => createPlanRotationDefaultValues(initialNodeId), [initialNodeId]);
  const descriptorByKind = useMemo(
    () => new Map(providerCatalog.map((desc) => [desc.kind, desc])),
    [providerCatalog],
  );
  const vmProviders = useMemo(() => providers.filter((p) => p.category === 'vm'), [providers]);
  const dnsProviders = useMemo(
    () =>
      providers.filter(
        (p) => p.category === 'dns' && descriptorByKind.get(p.kind)?.capabilities.can_manage_dns !== false,
      ),
    [providers, descriptorByKind],
  );

  const planMutation = useMutation({
    mutationFn: (payload: PlanRotationRequest) => ipApi.planRotation(payload),
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: ipKeys.all() });
      toast({
        severity: 'success',
        title: t('ip.planDrawer.toastPlannedTitle', { id: created.id }),
        description: t('ip.planDrawer.toastPlannedDesc', {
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
        const parsed = createPlanRotationFormSchema(vmProviders, descriptorByKind).safeParse(value);
        if (parsed.success) return undefined;

        const fields: Partial<Record<'nodeId' | 'providerId', string>> = {};
        let formMsg: string | undefined;
        for (const issue of parsed.error.issues) {
          const translated = translatePlanRotationError(issue.message, t);
          const key = issue.path[0];
          if ((key === 'nodeId' || key === 'providerId') && !fields[key]) {
            fields[key] = translated;
          } else if (!formMsg) {
            formMsg = translated;
          }
        }
        return { form: formMsg, fields };
      },
    },
    onSubmit: ({ value }) => {
      planMutation.mutate(buildPlanRotationPayload(value));
    },
  });

  const allocateIpv4 = useStore(form.store, (s) => s.values.allocateIpv4);
  const allocateIpv6 = useStore(form.store, (s) => s.values.allocateIpv6);
  const isDirty = useStore(
    form.store,
    (s) =>
      s.values.nodeId !== initialValues.nodeId ||
      s.values.providerId !== '' ||
      s.values.dnsProviderId !== '' ||
      s.values.domain.trim() !== '' ||
      s.values.allocateIpv4 ||
      s.values.allocateIpv6 ||
      s.values.newIpv4.trim() !== '' ||
      s.values.newIpv6.trim() !== '',
  );
  const validationError = useStore(form.store, (s) => {
    const first = s.errors[0];
    return typeof first === 'string' && first.length > 0 ? first : null;
  });

  const clearProviderSubmitError = () => {
    if (form.getFieldMeta('providerId')?.errorMap.onSubmit) {
      form.setFieldMeta('providerId', (prev) => ({
        ...prev,
        errorMap: { ...prev.errorMap, onSubmit: undefined },
      }));
    }
  };

  const setAllocateIpv4 = (checked: boolean) => {
    form.setFieldValue('allocateIpv4', checked);
    if (checked) form.setFieldValue('newIpv4', '');
    clearProviderSubmitError();
  };

  const setNewIpv4 = (next: string) => {
    form.setFieldValue('newIpv4', next);
    if (next.trim()) {
      form.setFieldValue('allocateIpv4', false);
      clearProviderSubmitError();
    }
  };

  const setAllocateIpv6 = (checked: boolean) => {
    form.setFieldValue('allocateIpv6', checked);
    if (checked) form.setFieldValue('newIpv6', '');
    clearProviderSubmitError();
  };

  const setNewIpv6 = (next: string) => {
    form.setFieldValue('newIpv6', next);
    if (next.trim()) {
      form.setFieldValue('allocateIpv6', false);
      clearProviderSubmitError();
    }
  };

  const apiErr = planMutation.error ? extractIpApiError(planMutation.error) : null;

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void form.handleSubmit();
  };

  return {
    form,
    descriptorByKind,
    vmProviders,
    dnsProviders,
    allocateIpv4,
    allocateIpv6,
    setAllocateIpv4,
    setNewIpv4,
    setAllocateIpv6,
    setNewIpv6,
    isDirty,
    isPending: planMutation.isPending,
    validationError,
    apiErr,
    handleSubmit,
  };
}
