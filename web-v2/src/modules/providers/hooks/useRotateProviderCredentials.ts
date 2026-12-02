import { useMemo, useState } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { CreateProviderRequest, NodeDTO, PatchNodeRequest, ProviderDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { providersApi, providersKeys, providersQueries } from '../api/providers.queries';
import {
  buildReplacementProviderPayload,
  createRotateProviderStep1DefaultValues,
  createRotateProviderStep1Schema,
  resolveEffectiveProviderConfig,
} from '../model/provider.schema';
import { buildRebindTasks, type RebindNodeTask, type RotateWizardStep } from '../model/providerHelpers';
import { translateProviderFormError } from './useAddProviderForm';
import { formatProviderApiError, formatProviderRebindError } from './useProviderMutations';

export interface UseRotateProviderCredentialsParams {
  provider: ProviderDTO;
  nodes: readonly NodeDTO[];
  onRebindNode: (nodeId: number, patch: PatchNodeRequest) => Promise<unknown>;
  onNodesRebound?: () => void;
}

export function useRotateProviderCredentials({
  provider,
  nodes,
  onRebindNode,
  onNodesRebound,
}: UseRotateProviderCredentialsParams) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const [step, setStep] = useState<RotateWizardStep>(1);
  const [newProvider, setNewProvider] = useState<ProviderDTO | null>(null);
  const [rebindTasks, setRebindTasks] = useState<RebindNodeTask[]>([]);
  const [rebindingActive, setRebindingActive] = useState(false);
  const [retired, setRetired] = useState(false);
  const [stepError, setStepError] = useState<string | null>(null);

  const catalogQuery = useQuery(providersQueries.catalog());

  const descriptor = useMemo(
    () => (catalogQuery.data?.items ?? []).find((d) => d.kind === provider.kind),
    [catalogQuery.data, provider.kind],
  );

  const affectedNodesSnapshot = useMemo<NodeDTO[]>(
    () => nodes.filter((n) => n.ip_provider_id === provider.id || n.dns_provider_id === provider.id),
    [nodes, provider.id],
  );

  const createReplacementMutation = useMutation({
    mutationFn: (payload: CreateProviderRequest) => providersApi.create(payload),
    onSuccess: (created) => {
      setStepError(null);
      setNewProvider(created);
      setRebindTasks(buildRebindTasks(affectedNodesSnapshot, provider.id));
      setStep(2);
      void queryClient.invalidateQueries({ queryKey: providersKeys.list() });
    },
    onError: (err) => {
      setStepError(formatProviderApiError(err, 'Failed to create replacement provider.'));
    },
  });

  const form = useForm({
    defaultValues: createRotateProviderStep1DefaultValues(provider.name),
    validators: {
      onSubmit: ({ value }) => {
        const currentDescriptor = (catalogQuery.data?.items ?? []).find((d) => d.kind === provider.kind);
        const parsed = createRotateProviderStep1Schema(provider.name, currentDescriptor).safeParse(value);
        if (parsed.success) return undefined;

        const fields: Partial<Record<'replacementName', string>> = {};
        let formMsg: string | undefined;
        for (const issue of parsed.error.issues) {
          const translated = translateProviderFormError(issue.message, t);
          if (issue.path[0] === 'replacementName' && !fields.replacementName) {
            fields.replacementName = translated;
          } else if (!formMsg) {
            formMsg = translated;
          }
        }
        return { form: formMsg, fields };
      },
    },
    onSubmit: ({ value }) => {
      const currentDescriptor = (catalogQuery.data?.items ?? []).find((d) => d.kind === provider.kind);
      setStepError(null);
      createReplacementMutation.mutate(
        buildReplacementProviderPayload(value, provider.kind, currentDescriptor),
      );
    },
  });

  const configValues = useStore(form.store, (s) => s.values.configValues);
  const step1FormError = useStore(form.store, (s) => {
    const first = s.errors[0];
    return typeof first === 'string' && first.length > 0 ? first : null;
  });

  const effectiveConfigValues = useMemo(
    () => resolveEffectiveProviderConfig(descriptor, configValues),
    [descriptor, configValues],
  );

  const runSequentialRebind = async () => {
    if (!newProvider) return;
    setStepError(null);
    setRebindingActive(true);

    const snapshotTasks = [...rebindTasks];
    let halted = false;

    for (let i = 0; i < snapshotTasks.length; i += 1) {
      const task = snapshotTasks[i]!;
      if (task.status === 'bound') continue;

      setRebindTasks((prev) =>
        prev.map((item) =>
          item.nodeId === task.nodeId ? { ...item, status: 'rebinding', error: undefined } : item,
        ),
      );

      const patch: PatchNodeRequest = {};
      if (task.usesIp) patch.ip_provider_id = newProvider.id;
      if (task.usesDns) patch.dns_provider_id = newProvider.id;

      try {
        await onRebindNode(task.nodeId, patch);
        setRebindTasks((prev) =>
          prev.map((item) => (item.nodeId === task.nodeId ? { ...item, status: 'bound' } : item)),
        );
      } catch (err) {
        const msg = formatProviderRebindError(err);
        setRebindTasks((prev) =>
          prev.map((item) =>
            item.nodeId === task.nodeId ? { ...item, status: 'failed', error: msg } : item,
          ),
        );
        setStepError(t('providers.rebindHalted', { node: task.nodeName, error: msg }));
        halted = true;
        break;
      }
    }

    setRebindingActive(false);
    onNodesRebound?.();

    if (!halted) {
      setStep(3);
    }
  };

  const retireMutation = useMutation({
    mutationFn: () => providersApi.remove(provider.id),
    onSuccess: () => {
      setStepError(null);
      setRetired(true);
      void queryClient.invalidateQueries({ queryKey: providersKeys.list() });
      onNodesRebound?.();
      toast({
        severity: 'success',
        title: t('providers.toastRotated'),
        description: t('providers.toastRotatedDesc', {
          replacement: newProvider?.name ?? '',
          legacy: provider.name,
        }),
      });
    },
    onError: (err) => {
      setStepError(formatProviderApiError(err, 'Failed to delete legacy provider.'));
    },
  });

  const allRebound = rebindTasks.every((task) => task.status === 'bound');
  const hasFailedRebind = rebindTasks.some((task) => task.status === 'failed');

  return {
    form,
    step,
    setStep,
    descriptor,
    effectiveConfigValues,
    setFieldValue: (key: string, value: string) => {
      form.setFieldValue('configValues', (prev) => ({
        ...prev,
        [key]: value,
      }));
      setStepError(null);
    },
    clearStepError: () => setStepError(null),
    affectedNodesSnapshot,
    newProvider,
    rebindTasks,
    rebindingActive,
    retired,
    stepError: stepError ?? (step === 1 ? step1FormError : null),
    allRebound,
    hasFailedRebind,
    isCreatingReplacement: createReplacementMutation.isPending,
    isRetiring: retireMutation.isPending,
    handleStep1Submit: () => {
      void form.handleSubmit();
    },
    runSequentialRebind,
    retireLegacy: () => retireMutation.mutate(),
  };
}
