import { useMemo, useState } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import { useMutation } from '@tanstack/react-query';
import type { IPFamily, NodeDTO, NodeRotateIPResponse } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  buildOneClickRotatePayload,
  createOneClickRotateDefaultValues,
  oneClickRotateFormSchema,
} from '../model/ipForm.schema';
import { extractIpApiError } from '../model/ipUtils';

export interface UseOneClickRotateFormOptions {
  nodes: readonly NodeDTO[];
  initialNodeId: number | null;
  onRotateIp: (nodeId: number, family: IPFamily) => Promise<NodeRotateIPResponse>;
}

export function useOneClickRotateForm({ nodes, initialNodeId, onRotateIp }: UseOneClickRotateFormOptions) {
  const { toast } = useToast();
  const { t } = useI18n();

  const initialValues = useMemo(() => createOneClickRotateDefaultValues(initialNodeId), [initialNodeId]);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [result, setResult] = useState<NodeRotateIPResponse | null>(null);

  const rotateMutation = useMutation({
    mutationFn: ({ targetNodeId, targetFamily }: { targetNodeId: number; targetFamily: IPFamily }) =>
      onRotateIp(targetNodeId, targetFamily),
    onSuccess: (res) => {
      setConfirmOpen(false);
      setResult(res);
      toast({
        severity: res.dns_error || res.reconcile_error ? 'warning' : 'success',
        title: t('ip.oneClickDrawer.toastCompleteTitle'),
        description: `${res.old_ip} → ${res.new_ip}`,
      });
    },
    onError: (err) => {
      setConfirmOpen(false);
      const parsed = extractIpApiError(err);
      toast({
        severity: 'error',
        title: t('ip.oneClickDrawer.toastFailedTitle'),
        description: parsed.message,
      });
    },
  });

  const form = useForm({
    defaultValues: initialValues,
    validators: {
      onSubmit: ({ value }) => {
        const parsed = oneClickRotateFormSchema.safeParse(value);
        if (parsed.success) return undefined;
        const fields: Partial<Record<'nodeId', string>> = {};
        for (const issue of parsed.error.issues) {
          if (issue.path[0] === 'nodeId' && !fields.nodeId) {
            fields.nodeId = t('ip.oneClickDrawer.valNodeRequired');
          }
        }
        return { fields };
      },
    },
    onSubmit: () => {
      setConfirmOpen(true);
    },
  });

  const nodeId = useStore(form.store, (s) => s.values.nodeId);
  const family = useStore(form.store, (s) => s.values.family);
  const isDirty = useStore(
    form.store,
    (s) => s.values.nodeId !== initialValues.nodeId || s.values.family !== initialValues.family,
  );

  const selectedNode = nodes.find((n) => String(n.id) === nodeId) ?? null;
  const apiErr = rotateMutation.error ? extractIpApiError(rotateMutation.error) : null;

  const confirmRotate = () => {
    const parsed = oneClickRotateFormSchema.safeParse(form.state.values);
    if (!parsed.success) return;
    rotateMutation.mutate(buildOneClickRotatePayload(parsed.data));
  };

  return {
    form,
    family,
    selectedNode,
    confirmOpen,
    setConfirmOpen,
    result,
    apiErr,
    isDirty: isDirty && !result && !rotateMutation.isPending,
    isPending: rotateMutation.isPending,
    handleOpenConfirm: () => {
      void form.handleSubmit();
    },
    confirmRotate,
  };
}
