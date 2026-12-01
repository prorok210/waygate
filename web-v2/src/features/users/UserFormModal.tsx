import { useState } from 'react';
import type { FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { chainsApi, queryKeys, usersApi } from '../../api/queries';
import type {
  CreateUserRequest,
  InitialSubscriptionRequest,
  PatchUserRequest,
  SubscriptionStatus,
  TrafficResetStrategy,
  UserDTO,
  UserStatus,
} from '../../api/types';
import { Chevron } from '../../components/icons';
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
import { validateVPNUsername } from './validateVPNUsername';

export interface UserFormModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  mode: 'create' | 'edit';
  user?: UserDTO | null;
  onSuccess?: (user: UserDTO) => void;
}

const GIB = 1024 * 1024 * 1024;

interface UserFormBodyProps {
  mode: 'create' | 'edit';
  user?: UserDTO | null;
  onClose: () => void;
  onSuccess?: (user: UserDTO) => void;
}

function UserFormBody({ mode, user, onClose, onSuccess }: UserFormBodyProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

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

  // Collapsible initial subscription section (create mode only)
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

  const chainsQuery = useQuery({
    queryKey: queryKeys.chains.all(),
    queryFn: () => chainsApi.list(),
    enabled: mode === 'create' && includeInitialSub,
    retry: false,
  });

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
        queryClient.invalidateQueries({ queryKey: ['subscriptions'] }),
      ]);
      toast({
        severity: 'success',
        title: 'User created',
        description: `Account ${created.username} is ready.`,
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
      setFormError('Unable to create user.');
    },
  });

  const patchMutation = useMutation({
    mutationFn: (payload: { id: number; patch: PatchUserRequest }) =>
      usersApi.patch(payload.id, payload.patch),
    onSuccess: async (updated) => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['users'] }),
        queryClient.invalidateQueries({ queryKey: queryKeys.users.detail(updated.id) }),
        queryClient.invalidateQueries({ queryKey: ['subscriptions'] }),
      ]);
      toast({
        severity: 'success',
        title: 'User updated',
        description: `Saved changes to ${updated.username}.`,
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
      setFormError('Unable to update user.');
    },
  });

  const isPending = createMutation.isPending || patchMutation.isPending;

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
        setSubNameError('Subscription name cannot contain "/" or "\\".');
        subValid = false;
      }
      if (trimmedLimit === '') {
        setSubLimitError('Enter 0 for unlimited or a positive GiB limit.');
        subValid = false;
      } else if (Number.isNaN(parsedGiB) || !Number.isFinite(parsedGiB) || parsedGiB < 0) {
        setSubLimitError('Traffic limit must be 0 (Unlimited) or a positive number.');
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
    if (validation.normalized !== user.username) {
      patch.username = validation.normalized;
    }
    if (displayName.trim() !== user.display_name) {
      patch.display_name = displayName.trim();
    }
    if (telegramId.trim() !== user.telegram_id) {
      patch.telegram_id = telegramId.trim();
    }
    if (status !== user.status) {
      patch.status = status;
    }
    if (note.trim() !== user.note) {
      patch.note = note.trim();
    }

    patchMutation.mutate({ id: user.id, patch });
  };

  const toggleSubChain = (chainId: number) => {
    setSubChainIds((prev) =>
      prev.includes(chainId) ? prev.filter((id) => id !== chainId) : [...prev, chainId],
    );
  };

  return (
    <SlideOverInspector
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={480}
      dirty={isDirty}
      title={mode === 'create' ? 'New User' : `Edit User · ${user?.username ?? ''}`}
      subtitle={
        mode === 'create'
          ? 'Create a VPN account and optional initial subscription'
          : 'Update user metadata or account status'
      }
      footer={
        <>
          <Button variant="ghost" size="md" disabled={isPending} onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" form="user-form" variant="primary" size="md" loading={isPending}>
            {mode === 'create' ? 'Create User' : 'Save Changes'}
          </Button>
        </>
      }
    >
      <form id="user-form" onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
        {formError ? <InlineAlertBanner severity="error" message={formError} /> : null}

        <FormField
          id="user-username"
          label="Username"
          required
          helperText="Allowed: letters, digits, '_', '.', '-', '@'. Reserved: egress, transit, chain."
          error={usernameError}
        >
          <TextInput
            id="user-username"
            name="username"
            value={username}
            spellCheck={false}
            autoComplete="off"
            placeholder="alice.ops…"
            hasError={Boolean(usernameError)}
            onChange={(e) => {
              const next = e.target.value;
              setUsername(next);
              if (usernameError) {
                const check = validateVPNUsername(next);
                setUsernameError(check.valid ? undefined : check.error);
              }
            }}
            onBlur={() => {
              if (username.trim()) {
                const check = validateVPNUsername(username);
                setUsernameError(check.valid ? undefined : check.error);
              }
            }}
          />
        </FormField>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <FormField id="user-display-name" label="Display Name" optional>
            <TextInput
              id="user-display-name"
              name="display_name"
              value={displayName}
              maxLength={128}
              autoComplete="off"
              placeholder="Alice Vance…"
              onChange={(e) => setDisplayName(e.target.value)}
            />
          </FormField>

          <FormField id="user-telegram-id" label="Telegram ID" optional>
            <TextInput
              id="user-telegram-id"
              name="telegram_id"
              value={telegramId}
              spellCheck={false}
              maxLength={64}
              autoComplete="off"
              placeholder="@alice_ops…"
              onChange={(e) => setTelegramId(e.target.value)}
            />
          </FormField>
        </div>

        <FormField id="user-status" label="Account Status">
          <Select
            id="user-status"
            name="status"
            value={status}
            onChange={(e) => setStatus(e.target.value as UserStatus)}
          >
            <option value="active">Active</option>
            <option value="disabled">Disabled</option>
          </Select>
        </FormField>

        <FormField id="user-note" label="Note" optional>
          <Textarea
            id="user-note"
            name="note"
            rows={3}
            value={note}
            maxLength={512}
            placeholder="Optional operator note…"
            onChange={(e) => setNote(e.target.value)}
          />
        </FormField>

        {mode === 'create' ? (
          <div className="rounded-[12px] border border-white/8 bg-[#0D0D14]">
            <button
              type="button"
              aria-expanded={includeInitialSub}
              onClick={() => setIncludeInitialSub((prev) => !prev)}
              className="flex w-full items-center justify-between gap-2 px-3.5 py-3 text-left"
            >
              <span className="type-table text-[#F8FAFC]">Create initial subscription (optional)</span>
              <Chevron size={14} direction={includeInitialSub ? 'down' : 'right'} />
            </button>

            {includeInitialSub ? (
              <div className="flex flex-col gap-3.5 border-t border-white/6 p-3.5">
                <FormField id="init-sub-name" label="Subscription Name" error={subNameError}>
                  <TextInput
                    id="init-sub-name"
                    name="initial_subscription_name"
                    value={subName}
                    spellCheck={false}
                    placeholder="default…"
                    hasError={Boolean(subNameError)}
                    onChange={(e) => {
                      setSubName(e.target.value);
                      setSubNameError(undefined);
                    }}
                  />
                </FormField>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <FormField id="init-sub-status" label="Status">
                    <Select
                      id="init-sub-status"
                      value={subStatus}
                      onChange={(e) => setSubStatus(e.target.value as SubscriptionStatus)}
                    >
                      <option value="active">Active</option>
                      <option value="disabled">Disabled</option>
                    </Select>
                  </FormField>

                  <FormField
                    id="init-sub-limit"
                    label="Limit (GiB)"
                    helperText={
                      subLimitGiB.trim() === ''
                        ? 'Enter 0 for unlimited or a positive GiB limit'
                        : Number(subLimitGiB) === 0
                          ? '0 = Unlimited traffic quota'
                          : '0 = Unlimited'
                    }
                    error={subLimitError}
                  >
                    <div className="flex items-center gap-2">
                      <TextInput
                        id="init-sub-limit"
                        type="number"
                        min="0"
                        step="0.5"
                        inputMode="decimal"
                        value={subLimitGiB}
                        hasError={Boolean(subLimitError)}
                        onChange={(e) => {
                          setSubLimitGiB(e.target.value);
                          setSubLimitError(undefined);
                        }}
                      />
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        onClick={() => {
                          setSubLimitGiB('0');
                          setSubLimitError(undefined);
                        }}
                      >
                        Unlimited
                      </Button>
                    </div>
                  </FormField>
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <FormField id="init-sub-reset" label="Reset Schedule">
                    <Select
                      id="init-sub-reset"
                      value={subResetStrategy}
                      onChange={(e) => setSubResetStrategy(e.target.value as TrafficResetStrategy)}
                    >
                      <option value="none">Never</option>
                      <option value="day">Daily</option>
                      <option value="week">Weekly</option>
                      <option value="month">Monthly (UTC 1st)</option>
                    </Select>
                  </FormField>

                  <FormField id="init-sub-expire" label="Expiry Date (UTC)" optional>
                    <TextInput
                      id="init-sub-expire"
                      type="date"
                      value={subExpireDate}
                      onChange={(e) => setSubExpireDate(e.target.value)}
                    />
                  </FormField>
                </div>

                {(chainsQuery.data?.items ?? []).length > 0 ? (
                  <fieldset className="flex flex-col gap-1.5">
                    <legend className="type-meta mb-1 text-[#A0A4B8]">Routing Chains</legend>
                    <div className="flex max-h-32 flex-col gap-1 overflow-y-auto rounded-[8px] border border-white/6 bg-[#111118] p-2">
                      {(chainsQuery.data?.items ?? []).map((chain) => (
                        <label
                          key={chain.id}
                          className="flex cursor-pointer items-center gap-2 rounded px-1.5 py-1 hover:bg-[#171721]"
                        >
                          <input
                            type="checkbox"
                            checked={subChainIds.includes(chain.id)}
                            onChange={() => toggleSubChain(chain.id)}
                            className="size-4 accent-[#7B61FF]"
                          />
                          <span translate="no" className="type-table text-[#F8FAFC]">
                            {chain.name}
                          </span>
                        </label>
                      ))}
                    </div>
                  </fieldset>
                ) : null}

                <FormField id="init-sub-note" label="Subscription Note" optional>
                  <TextInput
                    id="init-sub-note"
                    value={subNote}
                    maxLength={512}
                    placeholder="Optional note…"
                    onChange={(e) => setSubNote(e.target.value)}
                  />
                </FormField>
              </div>
            ) : null}
          </div>
        ) : null}
      </form>
    </SlideOverInspector>
  );
}

export function UserFormModal({ open, onOpenChange, mode, user, onSuccess }: UserFormModalProps) {
  if (!open) return null;

  return (
    <UserFormBody
      key={`${mode}-${user?.id ?? 'new'}`}
      mode={mode}
      user={user}
      onClose={() => onOpenChange(false)}
      onSuccess={onSuccess}
    />
  );
}
