import { useState } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import type { GatewayDTO, UpstreamProtocol } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  buildCreateGatewayPayload,
  buildPatchGatewayPayload,
  createGatewayFormDefaultValues,
  createGatewayFormSchema,
} from '../model/gateway.schema';
import type { GatewayFormErrorCode } from '../model/gateway.schema';
import { useSaveGatewayMutation } from './useGatewayMutations';

export interface UseGatewayFormOptions {
  editingGateway: GatewayDTO | null;
  onOpenChange: (open: boolean) => void;
}

export function useGatewayForm({ editingGateway, onOpenChange }: UseGatewayFormOptions) {
  const { t } = useI18n();
  const { toast } = useToast();

  const isEdit = editingGateway !== null;
  const [showBuilder, setShowBuilder] = useState(!editingGateway);
  const [apiError, setApiError] = useState<string | null>(null);

  const saveMutation = useSaveGatewayMutation({
    onSuccess: (gw) => {
      toast({
        severity: 'success',
        title: isEdit
          ? t('gateways.toastUpdated', { name: gw.name })
          : t('gateways.toastCreated', { name: gw.name }),
        description: `${gw.protocol.toUpperCase()} · ${gw.summary?.host ?? ''}:${gw.summary?.port ?? ''}`,
      });
      onOpenChange(false);
    },
    onError: (msg) => {
      setApiError(msg);
    },
  });

  const translateCode = (code: string): string => {
    switch (code as GatewayFormErrorCode) {
      case 'errRawRequired':
        return t('gateways.errRawRequired');
      case 'errEditRequired':
        return t('gateways.errEditRequired');
      default:
        return code;
    }
  };

  const form = useForm({
    defaultValues: createGatewayFormDefaultValues(editingGateway),
    validators: {
      onSubmit: ({ value }) => {
        const parsed = createGatewayFormSchema(isEdit).safeParse(value);
        if (parsed.success) return undefined;
        const fields: Partial<Record<'name' | 'rawConfig', string>> = {};
        let formMsg: string | undefined;
        for (const issue of parsed.error.issues) {
          const key = issue.path[0];
          const translated = translateCode(issue.message);
          if ((key === 'name' || key === 'rawConfig') && !fields[key]) {
            fields[key] = translated;
          } else if (!formMsg) {
            formMsg = translated;
          }
        }
        return { form: formMsg, fields };
      },
    },
    onSubmit: ({ value }) => {
      setApiError(null);
      if (isEdit && editingGateway) {
        saveMutation.mutate({
          id: editingGateway.id,
          patch: buildPatchGatewayPayload(value),
        });
        return;
      }
      saveMutation.mutate({
        create: buildCreateGatewayPayload(value),
      });
    },
  });

  const isDirty = useStore(form.store, (state) =>
    isEdit
      ? state.values.name.trim() !== (editingGateway?.name ?? '') || state.values.rawConfig.trim().length > 0
      : state.values.name.trim().length > 0 || state.values.rawConfig.trim().length > 0,
  );

  const formValidationError = useStore(form.store, (state) => {
    const first = state.errors[0];
    return typeof first === 'string' && first.length > 0 ? first : null;
  });

  const handleGeneratedRaw = (raw: string, protocol: UpstreamProtocol) => {
    form.setFieldValue('rawConfig', raw);
    if (form.getFieldMeta('rawConfig')?.errorMap.onSubmit) {
      form.setFieldMeta('rawConfig', (prev) => ({
        ...prev,
        errorMap: { ...prev.errorMap, onSubmit: undefined },
      }));
    }
    setApiError(null);
    toast({
      severity: 'info',
      title: t('gateways.toastBuiltConfig', { protocol: protocol.toUpperCase() }),
      description: t('gateways.toastBuiltConfigDesc'),
    });
  };

  return {
    form,
    isEdit,
    isDirty,
    showBuilder,
    toggleBuilder: () => setShowBuilder((prev) => !prev),
    formError: apiError ?? formValidationError,
    clearApiError: () => setApiError(null),
    isPending: saveMutation.isPending,
    handleGeneratedRaw,
    handleSubmit: () => {
      void form.handleSubmit();
    },
  };
}
