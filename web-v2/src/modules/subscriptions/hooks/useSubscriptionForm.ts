import { useMemo, useState } from 'react';
import type { FormEvent } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type {
  CreateSubscriptionRequest,
  PatchSubscriptionRequest,
  SubscriptionDTO,
  SubscriptionStatus,
  TrafficResetStrategy,
} from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { subscriptionsApi, subscriptionsKeys } from '../api/subscriptions.queries';
import {
  areIdArraysEqual,
  bytesToGiBValue,
  dateInputValueToRFC3339,
  gibToBytes,
  toDateInputValueUTC,
} from '../model/formatters';

type ExpiryMode = 'untouched' | 'set' | 'clear';

export interface UseSubscriptionFormOptions {
  mode: 'create' | 'edit';
  subscription?: SubscriptionDTO | null;
  defaultUserId?: number;
  onClose: () => void;
  onSuccess?: (sub: SubscriptionDTO) => void;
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

  const initialUserId =
    mode === 'edit' && subscription
      ? String(subscription.user_id)
      : defaultUserId
        ? String(defaultUserId)
        : '';
  const initialName = mode === 'edit' && subscription ? subscription.name : 'default';
  const initialStatus: SubscriptionStatus = mode === 'edit' && subscription ? subscription.status : 'active';
  const initialLimitGiB =
    mode === 'edit' && subscription
      ? subscription.traffic_limit_bytes <= 0
        ? '0'
        : String(Number(bytesToGiBValue(subscription.traffic_limit_bytes).toFixed(2)))
      : '100';
  const initialResetStrategy: TrafficResetStrategy =
    mode === 'edit' && subscription ? subscription.traffic_reset_strategy : 'none';
  const initialExpireDate =
    mode === 'edit' && subscription ? toDateInputValueUTC(subscription.expire_at) : '';
  const initialChainIds = useMemo(
    () => (mode === 'edit' && subscription ? [...subscription.chain_ids] : []),
    [mode, subscription],
  );
  const initialNote = mode === 'edit' && subscription ? subscription.note : '';

  const [userIdStr, setUserIdStr] = useState(initialUserId);
  const [name, setName] = useState(initialName);
  const [status, setStatus] = useState<SubscriptionStatus>(initialStatus);
  const [limitGiB, setLimitGiB] = useState(initialLimitGiB);
  const [resetStrategy, setResetStrategy] = useState<TrafficResetStrategy>(initialResetStrategy);
  const [expireDate, setExpireDate] = useState(initialExpireDate);
  const [expiryMode, setExpiryMode] = useState<ExpiryMode>('untouched');
  const [selectedChainIds, setSelectedChainIds] = useState<number[]>(initialChainIds);
  const [note, setNote] = useState(initialNote);
  const [resetTraffic, setResetTraffic] = useState(false);

  const [formError, setFormError] = useState<string | null>(null);
  const [nameError, setNameError] = useState<string | undefined>(undefined);
  const [userError, setUserError] = useState<string | undefined>(undefined);
  const [limitError, setLimitError] = useState<string | undefined>(undefined);
  const [expireError, setExpireError] = useState<string | undefined>(undefined);

  const isDirty =
    userIdStr !== initialUserId ||
    name !== initialName ||
    status !== initialStatus ||
    limitGiB !== initialLimitGiB ||
    resetStrategy !== initialResetStrategy ||
    expiryMode !== 'untouched' ||
    !areIdArraysEqual(selectedChainIds, initialChainIds) ||
    note !== initialNote ||
    resetTraffic;

  const parsedLimitNum = Number(limitGiB);
  const computedLimitBytes =
    limitGiB.trim() === '' || Number.isNaN(parsedLimitNum) || parsedLimitNum <= 0
      ? 0
      : gibToBytes(parsedLimitNum);

  const createMutation = useMutation({
    mutationFn: (body: CreateSubscriptionRequest) => subscriptionsApi.create(body),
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
          setNameError(err.error);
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
    mutationFn: (payload: { id: number; patch: PatchSubscriptionRequest }) =>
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
          setNameError(err.error);
          setFormError(err.error);
          return;
        }
        setFormError(err.error);
        return;
      }
      setFormError(t('subscriptions.form.updateError'));
    },
  });

  const isPending = createMutation.isPending || patchMutation.isPending;

  const validateFields = (): boolean => {
    let valid = true;
    setFormError(null);
    setNameError(undefined);
    setUserError(undefined);
    setLimitError(undefined);
    setExpireError(undefined);

    if (mode === 'create') {
      const uid = Number.parseInt(userIdStr, 10);
      if (!Number.isFinite(uid) || uid <= 0) {
        setUserError(t('subscriptions.form.validation.selectUser'));
        valid = false;
      }
    }

    const trimmedName = name.trim();
    if (trimmedName.includes('/') || trimmedName.includes('\\')) {
      setNameError(t('subscriptions.form.validation.nameSlashes'));
      valid = false;
    } else if (new TextEncoder().encode(trimmedName).byteLength > 64) {
      setNameError(t('subscriptions.form.validation.nameLength'));
      valid = false;
    }

    const trimmedLimit = limitGiB.trim();
    if (trimmedLimit === '') {
      setLimitError(t('subscriptions.form.validation.limitEmpty'));
      valid = false;
    } else if (Number.isNaN(parsedLimitNum) || !Number.isFinite(parsedLimitNum) || parsedLimitNum < 0) {
      setLimitError(t('subscriptions.form.validation.limitInvalid'));
      valid = false;
    }

    if (expiryMode === 'set' && !dateInputValueToRFC3339(expireDate)) {
      setExpireError(t('subscriptions.form.validation.expireInvalid'));
      valid = false;
    }

    return valid;
  };

  const handleToggleChain = (chainId: number) => {
    setSelectedChainIds((prev) =>
      prev.includes(chainId) ? prev.filter((id) => id !== chainId) : [...prev, chainId],
    );
  };

  const handleExpireChange = (nextVal: string) => {
    setExpireDate(nextVal);
    setExpireError(undefined);
    if (nextVal) {
      setExpiryMode('set');
    } else {
      setExpiryMode(initialExpireDate ? 'clear' : 'untouched');
    }
  };

  const handleClearExpiry = () => {
    setExpireDate('');
    setExpiryMode('clear');
    setExpireError(undefined);
  };

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    if (!validateFields()) return;

    const trimmedName = name.trim() || 'default';

    if (mode === 'create') {
      const uid = Number.parseInt(userIdStr, 10);
      const body: CreateSubscriptionRequest = {
        user_id: uid,
        name: trimmedName,
        status,
        traffic_limit_bytes: computedLimitBytes,
        traffic_reset_strategy: resetStrategy,
        chain_ids: selectedChainIds,
        note: note.trim(),
      };
      if (expiryMode === 'set') {
        const iso = dateInputValueToRFC3339(expireDate);
        if (iso) body.expire_at = iso;
      }
      createMutation.mutate(body);
      return;
    }

    if (!subscription) return;

    const patch: PatchSubscriptionRequest = {};
    if (trimmedName !== subscription.name) patch.name = trimmedName;
    if (status !== subscription.status) patch.status = status;
    if (limitGiB !== initialLimitGiB) patch.traffic_limit_bytes = computedLimitBytes;
    if (resetStrategy !== subscription.traffic_reset_strategy) patch.traffic_reset_strategy = resetStrategy;
    if (expiryMode === 'clear') {
      patch.expire_at = null;
    } else if (expiryMode === 'set') {
      const iso = dateInputValueToRFC3339(expireDate);
      if (iso) patch.expire_at = iso;
    }
    if (!areIdArraysEqual(selectedChainIds, initialChainIds)) patch.chain_ids = selectedChainIds;
    if (note.trim() !== subscription.note) patch.note = note.trim();
    if (resetTraffic) patch.reset_traffic = true;

    patchMutation.mutate({ id: subscription.id, patch });
  };

  return {
    initialStatus,
    userIdStr,
    setUserIdStr: (val: string) => {
      setUserIdStr(val);
      setUserError(undefined);
    },
    name,
    setName: (val: string) => {
      setName(val);
      setNameError(undefined);
    },
    status,
    setStatus,
    limitGiB,
    setLimitGiB: (val: string) => {
      setLimitGiB(val);
      setLimitError(undefined);
    },
    resetStrategy,
    setResetStrategy,
    expireDate,
    expiryMode,
    handleExpireChange,
    handleClearExpiry,
    selectedChainIds,
    handleToggleChain,
    clearChains: () => setSelectedChainIds([]),
    note,
    setNote,
    resetTraffic,
    setResetTraffic,
    formError,
    nameError,
    userError,
    limitError,
    expireError,
    isDirty,
    computedLimitBytes,
    isPending,
    handleSubmit,
  };
}
