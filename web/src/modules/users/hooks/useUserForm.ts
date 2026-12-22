import { useMemo, useState } from 'react';
import type { FormEvent } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { subscriptionsKeys } from '@/modules/subscriptions';
import { usersApi, usersKeys } from '../api/users.queries';
import {
  buildCreateUserPayload,
  buildPatchUserPayload,
  createUserFormDefaultValues,
  createUserFormSchema,
} from '../model/user.schema';
import type { UserInitialSubErrorCode } from '../model/user.schema';
import { validateVPNUsername } from '../model/validateVPNUsername';

export interface UseUserFormOptions {
  mode: 'create' | 'edit';
  user?: Schemas['UserDTO'] | null;
  onClose: () => void;
  onSuccess?: (user: Schemas['UserDTO']) => void;
}

function translateInitialSubError(code: string, t: ReturnType<typeof useI18n>['t']): string {
  switch (code as UserInitialSubErrorCode) {
    case 'subNameSlashes':
      return t('subscriptions.form.validation.nameSlashes');
    case 'subLimitEmpty':
      return t('subscriptions.form.validation.limitEmpty');
    case 'subLimitInvalid':
      return t('subscriptions.form.validation.limitInvalid');
    default:
      return code;
  }
}

export function useUserForm({ mode, user, onClose, onSuccess }: UseUserFormOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const initialValues = useMemo(() => createUserFormDefaultValues(mode, user), [mode, user]);
  const [formError, setFormError] = useState<string | null>(null);

  const createMutation = useMutation({
    mutationFn: (body: Schemas['CreateUserRequest']) => usersApi.create(body),
    onSuccess: async (created) => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['users'] }),
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() }),
      ]);
      toast({
        severity: 'success',
        title: t('users.form.createdTitle'),
        description: t('users.form.createdDesc', { username: created.username }),
      });
      onSuccess?.(created);
      onClose();
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        if (err.status === 409) {
          form.setErrorMap({ onSubmit: { fields: { username: err.error } } });
          setFormError(err.error);
          return;
        }
        setFormError(err.error);
        return;
      }
      setFormError(t('users.form.createError'));
    },
  });

  const patchMutation = useMutation({
    mutationFn: (payload: { id: number; patch: Schemas['PatchUserRequest'] }) =>
      usersApi.patch(payload.id, payload.patch),
    onSuccess: async (updated) => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['users'] }),
        queryClient.invalidateQueries({ queryKey: usersKeys.detail(updated.id) }),
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() }),
      ]);
      toast({
        severity: 'success',
        title: t('users.form.updatedTitle'),
        description: t('users.form.updatedDesc', { username: updated.username }),
      });
      onSuccess?.(updated);
      onClose();
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        if (err.status === 409) {
          form.setErrorMap({ onSubmit: { fields: { username: err.error } } });
          setFormError(err.error);
          return;
        }
        setFormError(err.error);
        return;
      }
      setFormError(t('users.form.updateError'));
    },
  });

  const form = useForm({
    defaultValues: initialValues,
    validators: {
      onSubmit: ({ value }) => {
        const parsed = createUserFormSchema(mode).safeParse(value);
        if (parsed.success) return undefined;

        const fields: Partial<Record<'username' | 'subName' | 'subLimitGiB', string>> = {};
        for (const issue of parsed.error.issues) {
          const key = issue.path[0];
          if (key === 'username' && !fields.username) {
            fields.username = issue.message;
          } else if (key === 'subName' && !fields.subName) {
            fields.subName = translateInitialSubError(issue.message, t);
          } else if (key === 'subLimitGiB' && !fields.subLimitGiB) {
            fields.subLimitGiB = translateInitialSubError(issue.message, t);
          }
        }
        return { fields };
      },
    },
    onSubmit: ({ value }) => {
      setFormError(null);
      if (mode === 'create') {
        createMutation.mutate(buildCreateUserPayload(value));
        return;
      }
      if (!user) return;
      patchMutation.mutate({ id: user.id, patch: buildPatchUserPayload(value, user) });
    },
  });

  const values = useStore(form.store, (s) => s.values);
  const isDirty = useStore(
    form.store,
    (s) =>
      s.values.username !== initialValues.username ||
      s.values.displayName !== initialValues.displayName ||
      s.values.telegramId !== initialValues.telegramId ||
      s.values.status !== initialValues.status ||
      s.values.note !== initialValues.note ||
      (mode === 'create' && s.values.includeInitialSub),
  );

  const isPending = createMutation.isPending || patchMutation.isPending;

  const validateUsernameOnBlur = (value: string): string | undefined => {
    if (!value.trim()) return undefined;
    const check = validateVPNUsername(value);
    return check.valid ? undefined : check.error;
  };

  const toggleSubChain = (chainId: number) => {
    form.setFieldValue('subChainIds', (prev) =>
      prev.includes(chainId) ? prev.filter((id) => id !== chainId) : [...prev, chainId],
    );
  };

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    setFormError(null);
    void form.handleSubmit();
  };

  return {
    form,
    includeInitialSub: values.includeInitialSub,
    subChainIds: values.subChainIds,
    toggleInitialSub: () => form.setFieldValue('includeInitialSub', (prev) => !prev),
    toggleSubChain,
    validateUsernameOnBlur,
    formError,
    isDirty,
    isPending,
    handleSubmit,
  };
}
