import { useMemo, useState } from 'react';
import type { FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { chainsApi, queryKeys, subscriptionsApi, usersApi } from '../../api/queries';
import type {
  CreateSubscriptionRequest,
  PatchSubscriptionRequest,
  SubscriptionDTO,
  SubscriptionStatus,
  TrafficResetStrategy,
  UserDTO,
} from '../../api/types';
import {
  Button,
  FormField,
  InlineAlertBanner,
  Select,
  SlideOverInspector,
  TextInput,
  Textarea,
  useToast,
} from '../../components/ui';
import {
  bytesToGiBValue,
  dateInputValueToRFC3339,
  formatBytesCompact,
  gibToBytes,
  toDateInputValueUTC,
} from './formatters';

export interface SubscriptionFormModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  mode: 'create' | 'edit';
  subscription?: SubscriptionDTO | null;
  defaultUserId?: number;
  users?: UserDTO[];
  onSuccess?: (sub: SubscriptionDTO) => void;
}

type ExpiryMode = 'untouched' | 'set' | 'clear';

interface SubscriptionFormBodyProps {
  mode: 'create' | 'edit';
  subscription?: SubscriptionDTO | null;
  defaultUserId?: number;
  users?: UserDTO[];
  onClose: () => void;
  onSuccess?: (sub: SubscriptionDTO) => void;
}

function areIdArraysEqual(a: readonly number[], b: readonly number[]): boolean {
  if (a.length !== b.length) return false;
  const sortedA = [...a].sort((x, y) => x - y);
  const sortedB = [...b].sort((x, y) => x - y);
  return sortedA.every((val, idx) => val === sortedB[idx]);
}

function SubscriptionFormBody({
  mode,
  subscription,
  defaultUserId,
  users: providedUsers,
  onClose,
  onSuccess,
}: SubscriptionFormBodyProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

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

  const needsUserSelector = mode === 'create' && !defaultUserId;

  const usersQuery = useQuery({
    queryKey: queryKeys.users.all(),
    queryFn: () => usersApi.list(),
    enabled: needsUserSelector && !providedUsers,
  });

  const chainsQuery = useQuery({
    queryKey: queryKeys.chains.all(),
    queryFn: () => chainsApi.list(),
    retry: false,
  });

  const availableUsers = providedUsers ?? usersQuery.data?.items ?? [];
  const availableChains = chainsQuery.data?.items ?? [];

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
        queryClient.invalidateQueries({ queryKey: ['subscriptions'] }),
        queryClient.invalidateQueries({ queryKey: ['users'] }),
        queryClient.invalidateQueries({ queryKey: queryKeys.users.detail(created.user_id) }),
      ]);
      toast({
        severity: 'success',
        title: 'Subscription created',
        description: `${created.username} / ${created.name} is ready.`,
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
      setFormError('Unable to create subscription.');
    },
  });

  const patchMutation = useMutation({
    mutationFn: (payload: { id: number; patch: PatchSubscriptionRequest }) =>
      subscriptionsApi.patch(payload.id, payload.patch),
    onSuccess: async (updated) => {
      queryClient.setQueryData(queryKeys.subscriptions.detail(updated.id), updated);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: queryKeys.subscriptions.links(updated.id) }),
        queryClient.invalidateQueries({ queryKey: ['subscriptions'] }),
        queryClient.invalidateQueries({ queryKey: ['users'] }),
        queryClient.invalidateQueries({ queryKey: queryKeys.users.detail(updated.user_id) }),
      ]);
      toast({
        severity: 'success',
        title: 'Subscription updated',
        description: `Saved changes to ${updated.name}.`,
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
      setFormError('Unable to update subscription.');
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
        setUserError('Select a user account.');
        valid = false;
      }
    }

    const trimmedName = name.trim();
    if (trimmedName.includes('/') || trimmedName.includes('\\')) {
      setNameError('Subscription name cannot contain "/" or "\\".');
      valid = false;
    } else if (new TextEncoder().encode(trimmedName).byteLength > 64) {
      setNameError('Subscription name must be at most 64 bytes.');
      valid = false;
    }

    const trimmedLimit = limitGiB.trim();
    if (trimmedLimit === '') {
      setLimitError('Enter 0 for unlimited or a positive GiB limit.');
      valid = false;
    } else if (Number.isNaN(parsedLimitNum) || !Number.isFinite(parsedLimitNum) || parsedLimitNum < 0) {
      setLimitError('Traffic limit must be 0 (Unlimited) or a positive number.');
      valid = false;
    }

    if (expiryMode === 'set' && !dateInputValueToRFC3339(expireDate)) {
      setExpireError('Enter a valid expiration date (YYYY-MM-DD).');
      valid = false;
    }

    return valid;
  };

  const handleToggleChain = (chainId: number) => {
    setSelectedChainIds((prev) =>
      prev.includes(chainId) ? prev.filter((id) => id !== chainId) : [...prev, chainId],
    );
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
    if (trimmedName !== subscription.name) {
      patch.name = trimmedName;
    }
    if (status !== subscription.status) {
      patch.status = status;
    }
    if (limitGiB !== initialLimitGiB) {
      patch.traffic_limit_bytes = computedLimitBytes;
    }
    if (resetStrategy !== subscription.traffic_reset_strategy) {
      patch.traffic_reset_strategy = resetStrategy;
    }
    if (expiryMode === 'clear') {
      patch.expire_at = null;
    } else if (expiryMode === 'set') {
      const iso = dateInputValueToRFC3339(expireDate);
      if (iso) patch.expire_at = iso;
    }
    if (!areIdArraysEqual(selectedChainIds, initialChainIds)) {
      patch.chain_ids = selectedChainIds;
    }
    if (note.trim() !== subscription.note) {
      patch.note = note.trim();
    }
    if (resetTraffic) {
      patch.reset_traffic = true;
    }

    patchMutation.mutate({ id: subscription.id, patch });
  };

  return (
    <SlideOverInspector
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={480}
      dirty={isDirty}
      title={mode === 'create' ? 'New Subscription' : `Edit Subscription · ${subscription?.name ?? ''}`}
      subtitle={
        mode === 'edit' && subscription
          ? `${subscription.username} · ${subscription.xray_email}`
          : 'Configure traffic quota, expiry, and routing chains'
      }
      footer={
        <>
          <Button variant="ghost" size="md" disabled={isPending} onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" form="subscription-form" variant="primary" size="md" loading={isPending}>
            {mode === 'create' ? 'Create Subscription' : 'Save Changes'}
          </Button>
        </>
      }
    >
      <form id="subscription-form" onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
        {formError ? <InlineAlertBanner severity="error" message={formError} /> : null}

        {needsUserSelector ? (
          <FormField id="sub-user-id" label="User Account" required error={userError}>
            <Select
              id="sub-user-id"
              name="user_id"
              value={userIdStr}
              hasError={Boolean(userError)}
              onChange={(e) => {
                setUserIdStr(e.target.value);
                setUserError(undefined);
              }}
            >
              <option value="">Select user…</option>
              {availableUsers.map((u) => (
                <option key={u.id} value={String(u.id)}>
                  {u.username}
                  {u.display_name ? ` (${u.display_name})` : ''}
                </option>
              ))}
            </Select>
          </FormField>
        ) : null}

        <FormField
          id="sub-name"
          label="Subscription Name"
          required
          helperText='Device or profile label (e.g. laptop, phone). Blank normalizes to "default".'
          error={nameError}
        >
          <TextInput
            id="sub-name"
            name="name"
            value={name}
            spellCheck={false}
            autoComplete="off"
            placeholder="laptop…"
            hasError={Boolean(nameError)}
            onChange={(e) => {
              setName(e.target.value);
              setNameError(undefined);
            }}
          />
        </FormField>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <FormField id="sub-status" label="Status">
            <Select
              id="sub-status"
              name="status"
              value={status}
              onChange={(e) => setStatus(e.target.value as SubscriptionStatus)}
            >
              <option value="active">Active</option>
              <option value="disabled">Disabled</option>
              {mode === 'edit' && initialStatus === 'limited' ? (
                <option value="limited">Limited (Quota Reached)</option>
              ) : null}
              {mode === 'edit' && initialStatus === 'expired' ? (
                <option value="expired">Expired</option>
              ) : null}
            </Select>
          </FormField>

          <FormField id="sub-reset-strategy" label="Traffic Reset Schedule">
            <Select
              id="sub-reset-strategy"
              name="traffic_reset_strategy"
              value={resetStrategy}
              onChange={(e) => setResetStrategy(e.target.value as TrafficResetStrategy)}
            >
              <option value="none">Never</option>
              <option value="day">Daily</option>
              <option value="week">Weekly</option>
              <option value="month">Monthly (UTC 1st)</option>
            </Select>
          </FormField>
        </div>

        <FormField
          id="sub-traffic-limit"
          label="Traffic Limit (GiB)"
          helperText={
            limitGiB.trim() === ''
              ? 'Enter 0 for unlimited or a positive GiB limit'
              : computedLimitBytes === 0
                ? '0 = Unlimited traffic quota'
                : `Configured limit: ${formatBytesCompact(computedLimitBytes)}`
          }
          error={limitError}
        >
          <div className="flex items-center gap-2">
            <TextInput
              id="sub-traffic-limit"
              name="traffic_limit_gb"
              type="number"
              min="0"
              step="0.5"
              inputMode="decimal"
              value={limitGiB}
              hasError={Boolean(limitError)}
              onChange={(e) => {
                setLimitGiB(e.target.value);
                setLimitError(undefined);
              }}
            />
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                setLimitGiB('0');
                setLimitError(undefined);
              }}
            >
              Unlimited
            </Button>
          </div>
        </FormField>

        <FormField
          id="sub-expire-at"
          label="Expiration Date (UTC)"
          optional
          helperText={
            expiryMode === 'clear'
              ? 'Expiration will be cleared (Never expires)'
              : expireDate
                ? `Expires on ${expireDate} at 00:00 UTC`
                : 'No expiration date (Never)'
          }
          error={expireError}
        >
          <div className="flex items-center gap-2">
            <TextInput
              id="sub-expire-at"
              name="expire_at"
              type="date"
              value={expireDate}
              hasError={Boolean(expireError)}
              onChange={(e) => {
                const nextVal = e.target.value;
                setExpireDate(nextVal);
                setExpireError(undefined);
                if (nextVal) {
                  setExpiryMode('set');
                } else {
                  setExpiryMode(initialExpireDate ? 'clear' : 'untouched');
                }
              }}
            />
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                setExpireDate('');
                setExpiryMode('clear');
                setExpireError(undefined);
              }}
            >
              Clear Expiry
            </Button>
          </div>
        </FormField>

        {mode === 'edit' ? (
          <label className="flex cursor-pointer items-center gap-2.5 rounded-[12px] border border-white/8 bg-[#0D0D14] px-3 py-2.5">
            <input
              type="checkbox"
              checked={resetTraffic}
              onChange={(e) => setResetTraffic(e.target.checked)}
              className="size-4 accent-[#7B61FF]"
            />
            <span className="type-table text-[#F8FAFC]">Reset used traffic to 0</span>
          </label>
        ) : null}

        {/* Routing Chains Multi-Select */}
        <fieldset className="flex flex-col gap-2 rounded-[12px] border border-white/8 bg-[#0D0D14] p-3">
          <legend className="type-table px-1 text-[#F8FAFC]">
            Routing Chains ({selectedChainIds.length} selected)
          </legend>
          {chainsQuery.isLoading ? (
            <p className="type-meta text-[#8B8FA3]">Loading routing chains…</p>
          ) : availableChains.length === 0 ? (
            <p className="type-meta text-[#8B8FA3]">
              No routing chains available. Save without chains or create one in Chains.
            </p>
          ) : (
            <div className="flex max-h-40 flex-col gap-1.5 overflow-y-auto">
              {availableChains.map((chain) => {
                const checked = selectedChainIds.includes(chain.id);
                return (
                  <label
                    key={chain.id}
                    className="flex cursor-pointer items-center justify-between gap-2 rounded-[8px] px-2 py-1.5 hover:bg-[#171721]"
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={() => handleToggleChain(chain.id)}
                        className="size-4 accent-[#7B61FF]"
                      />
                      <span translate="no" className="type-table truncate text-[#F8FAFC]">
                        {chain.name}
                      </span>
                      {chain.label ? (
                        <span className="type-meta truncate text-[#8B8FA3]">· {chain.label}</span>
                      ) : null}
                    </span>
                    <span className="type-mono-sm shrink-0 text-[#8B8FA3]">:{chain.entry_port}</span>
                  </label>
                );
              })}
            </div>
          )}
          <div className="flex items-center justify-between gap-2 border-t border-white/6 pt-2">
            <span className="type-meta text-[#8B8FA3]">Leave empty to unbind all chains</span>
            {selectedChainIds.length > 0 ? (
              <Button variant="ghost" size="sm" onClick={() => setSelectedChainIds([])}>
                Clear All
              </Button>
            ) : null}
          </div>
        </fieldset>

        <FormField id="sub-note" label="Note" optional>
          <Textarea
            id="sub-note"
            name="note"
            rows={3}
            value={note}
            maxLength={512}
            placeholder="Optional operator note…"
            onChange={(e) => setNote(e.target.value)}
          />
        </FormField>
      </form>
    </SlideOverInspector>
  );
}

export function SubscriptionFormModal({
  open,
  onOpenChange,
  mode,
  subscription,
  defaultUserId,
  users,
  onSuccess,
}: SubscriptionFormModalProps) {
  if (!open) return null;

  return (
    <SubscriptionFormBody
      key={`${mode}-${subscription?.id ?? 'new'}-${defaultUserId ?? 'any'}`}
      mode={mode}
      subscription={subscription}
      defaultUserId={defaultUserId}
      users={users}
      onClose={() => onOpenChange(false)}
      onSuccess={onSuccess}
    />
  );
}
