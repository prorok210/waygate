import { useMemo, useState } from 'react';
import type { FormEvent } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { subscriptionsApi, subscriptionsKeys } from '../api/subscriptions.queries';
import { areIdArraysEqual } from '../model/formatters';
import {
  buildCreateSubscriptionPayload,
  buildPatchSubscriptionPayload,
  computeSubscriptionLimitBytes,
  createSubscriptionFormDefaultValues,
  createSubscriptionFormSchema,
} from '../model/subscription.schema';
import type { SubscriptionFormErrorCode } from '../model/subscription.schema';

export interface UseSubscriptionFormOptions {
  mode: 'create' | 'edit';
  subscription?: Schemas['SubscriptionDTO'] | null;
  defaultUserId?: number;
  onClose: () => void;
  onSuccess?: (sub: Schemas['SubscriptionDTO']) => void;
}

function translateSubscriptionError(code: string, t: ReturnType<typeof useI18n>['t']): string {
  switch (code as SubscriptionFormErrorCode) {
    case 'selectUser':
      return t('subscriptions.form.validation.selectUser');
    case 'nameSlashes':
      return t('subscriptions.form.validation.nameSlashes');
    case 'nameLength':
      return t('subscriptions.form.validation.nameLength');
    case 'limitEmpty':
      return t('subscriptions.form.validation.limitEmpty');
    case 'limitInvalid':
      return t('subscriptions.form.validation.limitInvalid');
    case 'expireInvalid':
      return t('subscriptions.form.validation.expireInvalid');
    default:
      return code;
  }
}

export function useSubscriptionForm({
  mode,
  subscription,
  defaultUserId,
  onClose,
  onSuccess,
}: UseSubscriptionFormOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const initialValues = useMemo(
    () => createSubscriptionFormDefaultValues(mode, subscription, defaultUserId),
    [mode, subscription, defaultUserId],
  );
  const [formError, setFormError] = useState<string | null>(null);

  const createMutation = useMutation({
    mutationFn: (body: Schemas['CreateSubscriptionRequest']) => subscriptionsApi.create(body),
    onSuccess: async (created) => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() }),
        queryClient.invalidateQueries({ queryKey: ['users'] }),
        queryClient.invalidateQueries({ queryKey: ['users', created.user_id] }),
      ]);
      toast({
        severity: 'success',
        title: t('subscriptions.toasts.createdTitle'),
        description: t('subscriptions.toasts.createdDesc', {
          username: created.username,
          name: created.name,
        }),
      });
      onSuccess?.(created);
      onClose();
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        if (err.status === 409) {
          form.setErrorMap({ onSubmit: { fields: { name: err.error } } });
          setFormError(err.error);
          return;
        }
        setFormError(err.error);
        return;
      }
      setFormError(t('subscriptions.form.createError'));
    },
  });

  const patchMutation = useMutation({
    mutationFn: (payload: { id: number; patch: Schemas['PatchSubscriptionRequest'] }) =>
      subscriptionsApi.patch(payload.id, payload.patch),
    onSuccess: async (updated) => {
      queryClient.setQueryData(subscriptionsKeys.detail(updated.id), updated);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.links(updated.id) }),
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() }),
        queryClient.invalidateQueries({ queryKey: ['users'] }),
        queryClient.invalidateQueries({ queryKey: ['users', updated.user_id] }),
      ]);
      toast({
        severity: 'success',
        title: t('subscriptions.toasts.updatedTitle'),
        description: t('subscriptions.toasts.updatedDesc', { name: updated.name }),
      });
      onSuccess?.(updated);
      onClose();
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        if (err.status === 409) {
          form.setErrorMap({ onSubmit: { fields: { name: err.error } } });
          setFormError(err.error);
          return;
        }
        setFormError(err.error);
        return;
      }
      setFormError(t('subscriptions.form.updateError'));
    },
  });

  const form = useForm({
    defaultValues: initialValues,
    validators: {
      onSubmit: ({ value }) => {
        const parsed = createSubscriptionFormSchema(mode).safeParse(value);
        if (parsed.success) return undefined;

        const fields: Partial<Record<'userIdStr' | 'name' | 'limitGiB' | 'expireDate', string>> = {};
        for (const issue of parsed.error.issues) {
          const key = issue.path[0];
          if (
            (key === 'userIdStr' || key === 'name' || key === 'limitGiB' || key === 'expireDate') &&
            !fields[key]
          ) {
            fields[key] = translateSubscriptionError(issue.message, t);
          }
        }
        return { fields };
      },
    },
    onSubmit: ({ value }) => {
      setFormError(null);
      if (mode === 'create') {
        createMutation.mutate(buildCreateSubscriptionPayload(value));
        return;
      }
      if (!subscription) return;
      patchMutation.mutate({
        id: subscription.id,
        patch: buildPatchSubscriptionPayload(
          value,
          subscription,
          initialValues.limitGiB,
          initialValues.selectedChainIds,
        ),
      });
    },
  });

  const values = useStore(form.store, (s) => s.values);
  const isDirty = useStore(
    form.store,
    (s) =>
      s.values.userIdStr !== initialValues.userIdStr ||
      s.values.name !== initialValues.name ||
      s.values.status !== initialValues.status ||
      s.values.limitGiB !== initialValues.limitGiB ||
      s.values.resetStrategy !== initialValues.resetStrategy ||
      s.values.expiryMode !== 'untouched' ||
      !areIdArraysEqual(s.values.selectedChainIds, initialValues.selectedChainIds) ||
      s.values.accessGroupIdStr !== initialValues.accessGroupIdStr ||
      s.values.maxDevicesStr !== initialValues.maxDevicesStr ||
      s.values.hwidMode !== initialValues.hwidMode ||
      s.values.note !== initialValues.note ||
      s.values.resetTraffic,
  );

  const computedLimitBytes = computeSubscriptionLimitBytes(values.limitGiB);
  const isPending = createMutation.isPending || patchMutation.isPending;

  const handleToggleChain = (chainId: number) => {
    form.setFieldValue('selectedChainIds', (prev) =>
      prev.includes(chainId) ? prev.filter((id) => id !== chainId) : [...prev, chainId],
    );
  };

  const handleExpireChange = (nextVal: string) => {
    form.setFieldValue('expireDate', nextVal);
    if (form.getFieldMeta('expireDate')?.errorMap.onSubmit) {
      form.setFieldMeta('expireDate', (prev) => ({
        ...prev,
        errorMap: { ...prev.errorMap, onSubmit: undefined },
      }));
    }
    if (nextVal) {
      form.setFieldValue('expiryMode', 'set');
    } else {
      form.setFieldValue('expiryMode', initialValues.expireDate ? 'clear' : 'untouched');
    }
  };

  const handleClearExpiry = () => {
    form.setFieldValue('expireDate', '');
    form.setFieldValue('expiryMode', 'clear');
    if (form.getFieldMeta('expireDate')?.errorMap.onSubmit) {
      form.setFieldMeta('expireDate', (prev) => ({
        ...prev,
        errorMap: { ...prev.errorMap, onSubmit: undefined },
      }));
    }
  };

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    setFormError(null);
    void form.handleSubmit();
  };

  return {
    form,
    initialStatus: initialValues.status,
    expiryMode: values.expiryMode,
    selectedChainIds: values.selectedChainIds,
    accessGroupIdStr: values.accessGroupIdStr,
    maxDevicesStr: values.maxDevicesStr,
    hwidMode: values.hwidMode,
    setAccessGroupIdStr: (v: string) => form.setFieldValue('accessGroupIdStr', v),
    setMaxDevicesStr: (v: string) => form.setFieldValue('maxDevicesStr', v),
    setHWIDMode: (v: Schemas['HWIDMode']) => form.setFieldValue('hwidMode', v),
    handleExpireChange,
    handleClearExpiry,
    handleToggleChain,
    clearChains: () => form.setFieldValue('selectedChainIds', []),
    formError,
    isDirty,
    computedLimitBytes,
    isPending,
    handleSubmit,
  };
}
