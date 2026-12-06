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
  buildTestProviderPayload,
  createAddProviderFormSchema,
  resolveEffectiveProviderConfig,
  validateProviderConfigFields,
} from '../model/provider.schema';
import { toConnectionTestState } from '../model/providerHelpers';
import type { ProviderConnectionTestState } from '../model/providerHelpers';
import { useCreateProviderMutation, useTestProviderConfigMutation } from './useProviderMutations';

export function translateProviderFormError(code: string, t: ReturnType<typeof useI18n>['t']): string {
  if (code === 'errNameRequired') return t('providers.errNameRequired');
  if (code === 'errKindRequired') return t('providers.errKindRequired');
  if (code.startsWith('errFieldRequired:')) {
    return t('providers.errFieldRequired', { label: code.slice('errFieldRequired:'.length) });
  }
  return code;
}

export function translateConfigFieldErrors(
  errors: Record<string, string>,
  t: ReturnType<typeof useI18n>['t'],
): Record<string, string> {
  const translated: Record<string, string> = {};
  for (const [key, code] of Object.entries(errors)) {
    translated[key] = translateProviderFormError(code, t);
  }
  return translated;
}

export function useAddProviderForm(onOpenChange: (open: boolean) => void) {
  const { t } = useI18n();
  const { toast } = useToast();

  const [apiError, setApiError] = useState<string | null>(null);
  const [configErrors, setConfigErrors] = useState<Record<string, string>>({});
  const [testState, setTestState] = useState<ProviderConnectionTestState | null>(null);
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

  const testMutation = useTestProviderConfigMutation({
    onSuccess: (result) => {
      setTestState(toConnectionTestState(result));
    },
    onError: (message) => {
      setTestState({ ok: false, detail: message });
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
        if (parsed.success) {
          setConfigErrors({});
          return undefined;
        }

        const fields: Record<string, string> = {};
        const nextConfigErrs: Record<string, string> = {};
        let formMsg: string | undefined;

        for (const issue of parsed.error.issues) {
          const translated = translateProviderFormError(issue.message, t);
          const root = issue.path[0];
          if (root === 'name' && !fields.name) {
            fields.name = translated;
          } else if (root === 'selectedKind' && !fields.selectedKind) {
            fields.selectedKind = translated;
            if (!formMsg) formMsg = translated;
          } else if (root === 'configValues' && typeof issue.path[1] === 'string') {
            const fieldKey = issue.path[1];
            nextConfigErrs[fieldKey] = translated;
            fields[`configValues.${fieldKey}`] = translated;
            const isHiddenAdvanced = descriptor?.fields.some((f) => f.key === fieldKey && f.advanced);
            if (isHiddenAdvanced && !formMsg) formMsg = translated;
          } else if (!formMsg) {
            formMsg = translated;
          }
        }
        setConfigErrors(nextConfigErrs);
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
      setConfigErrors({});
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
    setConfigErrors({});
    setTestState(null);
  };

  const setSelectedKind = (next: string) => {
    form.setFieldValue('selectedKind', next);
    form.setFieldValue('configValues', {});
    setApiError(null);
    setConfigErrors({});
    setTestState(null);
  };

  const setConfigFieldValue = (key: string, val: string) => {
    form.setFieldValue('configValues', (prev) => ({ ...prev, [key]: val }));
    setApiError(null);
    setTestState(null);
    setConfigErrors((prev) => {
      if (!(key in prev)) return prev;
      const next = { ...prev };
      delete next[key];
      return next;
    });
  };

  const handleTestConnection = () => {
    if (!activeDescriptor) {
      setApiError(t('providers.errKindRequired'));
      return;
    }
    const rawErrors = validateProviderConfigFields(activeDescriptor, effectiveConfigValues);
    const translated = translateConfigFieldErrors(rawErrors, t);
    const firstKey = Object.keys(translated)[0];
    if (firstKey) {
      setConfigErrors(translated);
      const isHiddenAdvanced = activeDescriptor.fields.some((f) => f.key === firstKey && f.advanced);
      if (isHiddenAdvanced) {
        setApiError(translated[firstKey]!);
      }
      return;
    }

    setApiError(null);
    setConfigErrors({});
    setTestState(null);
    testMutation.mutate(
      buildTestProviderPayload({
        kind: activeDescriptor.kind,
        descriptor: activeDescriptor,
        configValues: effectiveConfigValues,
      }),
    );
  };

  return {
    form,
    categoryFilter,
    descriptors,
    activeDescriptor,
    effectiveConfigValues,
    configErrors,
    formError: apiError ?? formValidationError,
    testState,
    isTesting: testMutation.isPending,
    clearApiError: () => setApiError(null),
    isDirty,
    isPending: createMutation.isPending,
    setCategoryFilter,
    setSelectedKind,
    setConfigFieldValue,
    handleTestConnection,
    handleSubmit: () => {
      void form.handleSubmit();
    },
  };
}
