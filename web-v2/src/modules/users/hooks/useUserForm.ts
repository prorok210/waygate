import { useState } from 'react';
import type { FormEvent } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type {
  CreateUserRequest,
  InitialSubscriptionRequest,
  PatchUserRequest,
  SubscriptionStatus,
  TrafficResetStrategy,
  UserDTO,
  UserStatus,
} from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { subscriptionsKeys } from '@/modules/subscriptions';
import { usersApi, usersKeys } from '../api/users.queries';
import { validateVPNUsername } from '../model/validateVPNUsername';

const GIB = 1024 * 1024 * 1024;

export interface UseUserFormOptions {
  mode: 'create' | 'edit';
  user?: UserDTO | null;
  onClose: () => void;
  onSuccess?: (user: UserDTO) => void;
}

export function useUserForm({ mode, user, onClose, onSuccess }: UseUserFormOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const initialUsername = mode === 'edit' && user ? user.username : '';
  const initialDisplayName = mode === 'edit' && user ? user.display_name : '';
  const initialTelegramId = mode === 'edit' && user ? user.telegram_id : '';
  const initialStatus: UserStatus = mode === 'edit' && user ? user.status : 'active';
  const initialNote = mode === 'edit' && user ? user.note : '';

  const [username, setUsername] = useState(initialUsername);
  const [displayName, setDisplayName] = useState(initialDisplayName);
  const [telegramId, setTelegramId] = useState(initialTelegramId);
  const [status, setStatus] = useState<UserStatus>(initialStatus);
  const [note, setNote] = useState(initialNote);

  const [includeInitialSub, setIncludeInitialSub] = useState(false);
  const [subName, setSubName] = useState('default');
  const [subStatus, setSubStatus] = useState<SubscriptionStatus>('active');
  const [subLimitGiB, setSubLimitGiB] = useState('100');
  const [subResetStrategy, setSubResetStrategy] = useState<TrafficResetStrategy>('none');
  const [subExpireDate, setSubExpireDate] = useState('');
  const [subChainIds, setSubChainIds] = useState<number[]>([]);
  const [subNote, setSubNote] = useState('');

  const [formError, setFormError] = useState<string | null>(null);
  const [usernameError, setUsernameError] = useState<string | undefined>(undefined);
  const [subNameError, setSubNameError] = useState<string | undefined>(undefined);
  const [subLimitError, setSubLimitError] = useState<string | undefined>(undefined);

  const isDirty =
    username !== initialUsername ||
    displayName !== initialDisplayName ||
    telegramId !== initialTelegramId ||
    status !== initialStatus ||
    note !== initialNote ||
    (mode === 'create' && includeInitialSub);

  const createMutation = useMutation({
    mutationFn: (body: CreateUserRequest) => usersApi.create(body),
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
          setUsernameError(err.error);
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
    mutationFn: (payload: { id: number; patch: PatchUserRequest }) =>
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
          setUsernameError(err.error);
          setFormError(err.error);
          return;
        }
        setFormError(err.error);
        return;
      }
      setFormError(t('users.form.updateError'));
    },
  });

  const isPending = createMutation.isPending || patchMutation.isPending;

  const handleUsernameChange = (next: string) => {
    setUsername(next);
    if (usernameError) {
      const check = validateVPNUsername(next);
      setUsernameError(check.valid ? undefined : check.error);
    }
  };

  const handleUsernameBlur = () => {
    if (username.trim()) {
      const check = validateVPNUsername(username);
      setUsernameError(check.valid ? undefined : check.error);
    }
  };

  const toggleSubChain = (chainId: number) => {
    setSubChainIds((prev) =>
      prev.includes(chainId) ? prev.filter((id) => id !== chainId) : [...prev, chainId],
    );
  };

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    setFormError(null);
    setUsernameError(undefined);
    setSubNameError(undefined);
    setSubLimitError(undefined);

    const validation = validateVPNUsername(username);
    if (!validation.valid) {
      setUsernameError(validation.error);
      return;
    }

    const trimmedLimit = subLimitGiB.trim();
    const parsedGiB = trimmedLimit === '' ? Number.NaN : Number(trimmedLimit);
    if (mode === 'create' && includeInitialSub) {
      let subValid = true;
      const trimmedSubName = subName.trim();
      if (trimmedSubName.includes('/') || trimmedSubName.includes('\\')) {
        setSubNameError(t('subscriptions.form.validation.nameSlashes'));
        subValid = false;
      }
      if (trimmedLimit === '') {
        setSubLimitError(t('subscriptions.form.validation.limitEmpty'));
        subValid = false;
      } else if (Number.isNaN(parsedGiB) || !Number.isFinite(parsedGiB) || parsedGiB < 0) {
        setSubLimitError(t('subscriptions.form.validation.limitInvalid'));
        subValid = false;
      }
      if (!subValid) return;
    }

    if (mode === 'create') {
      const body: CreateUserRequest = {
        username: validation.normalized,
        display_name: displayName.trim(),
        telegram_id: telegramId.trim(),
        status,
        note: note.trim(),
      };

      if (includeInitialSub) {
        const limitBytes = parsedGiB === 0 ? 0 : Math.round(parsedGiB * GIB);
        const initialSub: InitialSubscriptionRequest = {
          name: subName.trim() || 'default',
          status: subStatus,
          traffic_limit_bytes: limitBytes,
          traffic_reset_strategy: subResetStrategy,
          chain_ids: subChainIds,
          note: subNote.trim(),
        };
        if (subExpireDate.trim()) {
          initialSub.expire_at = `${subExpireDate.trim()}T00:00:00Z`;
        }
        body.initial_subscription = initialSub;
      }

      createMutation.mutate(body);
      return;
    }

    if (!user) return;
    const patch: PatchUserRequest = {};
    if (validation.normalized !== user.username) patch.username = validation.normalized;
    if (displayName.trim() !== user.display_name) patch.display_name = displayName.trim();
    if (telegramId.trim() !== user.telegram_id) patch.telegram_id = telegramId.trim();
    if (status !== user.status) patch.status = status;
    if (note.trim() !== user.note) patch.note = note.trim();

    patchMutation.mutate({ id: user.id, patch });
  };

  return {
    username,
    handleUsernameChange,
    handleUsernameBlur,
    displayName,
    setDisplayName,
    telegramId,
    setTelegramId,
    status,
    setStatus,
    note,
    setNote,
    includeInitialSub,
    toggleInitialSub: () => setIncludeInitialSub((prev) => !prev),
    subName,
    setSubName: (val: string) => {
      setSubName(val);
      setSubNameError(undefined);
    },
    subStatus,
    setSubStatus,
    subLimitGiB,
    setSubLimitGiB: (val: string) => {
      setSubLimitGiB(val);
      setSubLimitError(undefined);
    },
    subResetStrategy,
    setSubResetStrategy,
    subExpireDate,
    setSubExpireDate,
    subChainIds,
    toggleSubChain,
    subNote,
    setSubNote,
    formError,
    usernameError,
    subNameError,
    subLimitError,
    isDirty,
    isPending,
    handleSubmit,
  };
}
