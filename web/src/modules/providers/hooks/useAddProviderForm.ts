import { useMemo, useState } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import { useQuery } from '@tanstack/react-query';
import type { ProviderCategory } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { providersQueries } from '../api/providers.queries';
import {
  ADD_PROVIDER_DEFAULT_VALUES,
  buildCreateProviderPayload,
  createAddProviderFormSchema,
  resolveEffectiveProviderConfig,
} from '../model/provider.schema';
import { useCreateProviderMutation } from './useProviderMutations';

export function translateProviderFormError(code: string, t: ReturnType<typeof useI18n>['t']): string {
  if (code === 'errNameRequired') return t('providers.errNameRequired');
  if (code === 'errKindRequired') return t('providers.errKindRequired');
  if (code === 'errReplacementNameRequired') return t('providers.errReplacementNameRequired');
  if (code === 'errReplacementNameSame') return t('providers.errReplacementNameSame');
  if (code.startsWith('errFieldRequired:')) {
    return t('providers.errFieldRequired', { label: code.slice('errFieldRequired:'.length) });
  }
  return code;
}

export function useAddProviderForm(onOpenChange: (open: boolean) => void) {
  const { t } = useI18n();
  const { toast } = useToast();

  const [apiError, setApiError] = useState<string | null>(null);
  const catalogQuery = useQuery(providersQueries.catalog());

  const createMutation = useCreateProviderMutation({
    onSuccess: (created) => {
      toast({
        severity: 'success',
        title: t('providers.toastCreated', { name: created.name }),
        description: t('providers.toastCreatedDesc', {
          kind: created.kind,
          count: created.configured_keys.length,
        }),
      });
      onOpenChange(false);
    },
    onError: (msg) => {
      setApiError(msg);
    },
  });

  const form = useForm({
    defaultValues: ADD_PROVIDER_DEFAULT_VALUES,
    validators: {
      onSubmit: ({ value }) => {
        const items = catalogQuery.data?.items ?? [];
        const filtered =
          value.categoryFilter === 'all' ? items : items.filter((d) => d.category === value.categoryFilter);
        const descriptor = filtered.find((d) => d.kind === value.selectedKind) ?? filtered[0];

        const parsed = createAddProviderFormSchema(descriptor).safeParse(value);
        if (parsed.success) return undefined;

        const fields: Partial<Record<'name' | 'selectedKind', string>> = {};
        let formMsg: string | undefined;

        for (const issue of parsed.error.issues) {
          const translated = translateProviderFormError(issue.message, t);
          const root = issue.path[0];
          if (root === 'name' && !fields.name) {
            fields.name = translated;
          } else if (root === 'selectedKind' && !fields.selectedKind) {
            fields.selectedKind = translated;
            if (!formMsg) formMsg = translated;
          } else if (!formMsg) {
            formMsg = translated;
          }
        }
        return { form: formMsg, fields };
      },
    },
    onSubmit: ({ value }) => {
      const items = catalogQuery.data?.items ?? [];
      const filtered =
        value.categoryFilter === 'all' ? items : items.filter((d) => d.category === value.categoryFilter);
      const descriptor = filtered.find((d) => d.kind === value.selectedKind) ?? filtered[0];
      if (!descriptor) return;

      setApiError(null);
      createMutation.mutate(buildCreateProviderPayload(value, descriptor));
    },
  });

  const categoryFilter = useStore(form.store, (s) => s.values.categoryFilter);
  const selectedKind = useStore(form.store, (s) => s.values.selectedKind);
  const configValues = useStore(form.store, (s) => s.values.configValues);
  const isDirty = useStore(form.store, (s) =>
    Boolean(s.values.name.trim() || Object.values(s.values.configValues).some((v) => v.trim().length > 0)),
  );
  const formValidationError = useStore(form.store, (s) => {
    const first = s.errors[0];
    return typeof first === 'string' && first.length > 0 ? first : null;
  });

  const descriptors = useMemo(() => {
    const items = catalogQuery.data?.items ?? [];
    if (categoryFilter === 'all') return items;
    return items.filter((d) => d.category === categoryFilter);
  }, [catalogQuery.data, categoryFilter]);

  const activeDescriptor = useMemo(
    () => descriptors.find((d) => d.kind === selectedKind) ?? descriptors[0],
    [descriptors, selectedKind],
  );

  const effectiveConfigValues = useMemo(
    () => resolveEffectiveProviderConfig(activeDescriptor, configValues),
    [activeDescriptor, configValues],
  );

  const setCategoryFilter = (next: 'all' | ProviderCategory) => {
    form.setFieldValue('categoryFilter', next);
    form.setFieldValue('selectedKind', '');
    form.setFieldValue('configValues', {});
    setApiError(null);
  };

  const setSelectedKind = (next: string) => {
    form.setFieldValue('selectedKind', next);
    form.setFieldValue('configValues', {});
    setApiError(null);
  };

  const setConfigFieldValue = (key: string, val: string) => {
    form.setFieldValue('configValues', (prev) => ({ ...prev, [key]: val }));
    setApiError(null);
  };

  return {
    form,
    categoryFilter,
    descriptors,
    activeDescriptor,
    effectiveConfigValues,
    formError: apiError ?? formValidationError,
    clearApiError: () => setApiError(null),
    isDirty,
    isPending: createMutation.isPending,
    setCategoryFilter,
    setSelectedKind,
    setConfigFieldValue,
    handleSubmit: () => {
      void form.handleSubmit();
    },
  };
}
