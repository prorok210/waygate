import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { NodeDTO, PatchNodeRequest, ProviderDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { providersApi, providersKeys, providersQueries } from '../api/providers.queries';
import {
  buildInitialFieldValues,
  buildRebindTasks,
  type RebindNodeTask,
  type RotateWizardStep,
} from '../model/providerHelpers';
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
  const [replacementName, setReplacementName] = useState(`${provider.name}-rotated`);
  const [configValues, setConfigValues] = useState<Record<string, string>>({});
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

  const effectiveConfigValues = useMemo(
    () => ({
      ...buildInitialFieldValues(descriptor),
      ...configValues,
    }),
    [descriptor, configValues],
  );

  const affectedNodesSnapshot = useMemo<NodeDTO[]>(
    () => nodes.filter((n) => n.ip_provider_id === provider.id || n.dns_provider_id === provider.id),
    [nodes, provider.id],
  );

  const createReplacementMutation = useMutation({
    mutationFn: () => {
      const config: Record<string, string> = {};
      for (const [k, v] of Object.entries(effectiveConfigValues)) {
        const trimmed = v.trim();
        if (trimmed) config[k] = trimmed;
      }
      return providersApi.create({
        name: replacementName.trim(),
        kind: provider.kind,
        config,
      });
    },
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

  const handleStep1Submit = () => {
    if (!replacementName.trim()) {
      setStepError(t('providers.errReplacementNameRequired'));
      return;
    }
    if (replacementName.trim() === provider.name) {
      setStepError(t('providers.errReplacementNameSame'));
      return;
    }
    if (descriptor) {
      for (const field of descriptor.fields) {
        if (field.required && !(effectiveConfigValues[field.key] ?? '').trim()) {
          setStepError(t('providers.errFieldRequired', { label: field.label }));
          return;
        }
      }
    }
    setStepError(null);
    createReplacementMutation.mutate();
  };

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
    step,
    setStep,
    replacementName,
    setReplacementName,
    descriptor,
    effectiveConfigValues,
    setFieldValue: (key: string, value: string) =>
      setConfigValues((prev) => ({
        ...prev,
        [key]: value,
      })),
    affectedNodesSnapshot,
    newProvider,
    rebindTasks,
    rebindingActive,
    retired,
    stepError,
    allRebound,
    hasFailedRebind,
    isCreatingReplacement: createReplacementMutation.isPending,
    isRetiring: retireMutation.isPending,
    handleStep1Submit,
    runSequentialRebind,
    retireLegacy: () => retireMutation.mutate(),
  };
}
