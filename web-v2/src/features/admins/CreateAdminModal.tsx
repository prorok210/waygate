import { useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Dialog } from 'radix-ui';
import { ApiError, getUtf8ByteLength } from '../../api/client';
import { adminsApi, queryKeys } from '../../api/queries';
import {
  Button,
  CloseButton,
  FormField,
  InlineAlertBanner,
  SecretInput,
  TextInput,
  useToast,
} from '../../components/ui';
import { useDirtyGuard } from '../../hooks/useDirtyGuard';
import { cn } from '../../lib/cn';
import { validateAdminPassword, validateAdminUsername } from './adminUtils';

export interface CreateAdminModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export function CreateAdminModal({ open, onOpenChange }: CreateAdminModalProps) {
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [fieldErrors, setFieldErrors] = useState<{
    username?: string;
    password?: string;
    confirm?: string;
  }>({});
  const [apiError, setApiError] = useState<{
    code?: string;
    message: string;
    retryAfterSec?: number | null;
  } | null>(null);

  const usernameRef = useRef<HTMLInputElement | null>(null);
  const passwordBoxRef = useRef<HTMLDivElement | null>(null);
  const confirmBoxRef = useRef<HTMLDivElement | null>(null);

  const isDirty = Boolean(username || password || confirmPassword);

  useDirtyGuard({
    isDirty: open && isDirty,
    message: 'You have unsaved administrator details. Discard them?',
  });

  const resetForm = () => {
    setUsername('');
    setPassword('');
    setConfirmPassword('');
    setFieldErrors({});
    setApiError(null);
  };

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && createMutation.isPending) {
      return;
    }
    if (!nextOpen) {
      resetForm();
    }
    onOpenChange(nextOpen);
  };

  const createMutation = useMutation({
    mutationFn: () =>
      adminsApi.create({
        username: username.trim(),
        password,
      }),
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.admins() });
      toast({
        severity: 'success',
        title: 'Administrator created',
        description: `Account "${created.username}" is ready for sign-in.`,
      });
      resetForm();
      onOpenChange(false);
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        if (err.status === 409) {
          setFieldErrors((prev) => ({
            ...prev,
            username: err.error || 'An administrator with this username already exists.',
          }));
        }
        setApiError({
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec,
        });
        return;
      }
      setApiError({
        message: err instanceof Error ? err.message : 'Unable to create administrator.',
      });
    },
  });

  const submitCreate = () => {
    const nextErrors: typeof fieldErrors = {};
    const userErr = validateAdminUsername(username);
    if (userErr) {
      nextErrors.username = userErr;
    }

    const pwErr = validateAdminPassword(password);
    if (pwErr) {
      nextErrors.password = pwErr;
    }

    if (confirmPassword !== password) {
      nextErrors.confirm = 'Passwords do not match.';
    }

    setFieldErrors(nextErrors);

    if (Object.keys(nextErrors).length > 0) {
      if (nextErrors.username) {
        usernameRef.current?.focus();
      } else if (nextErrors.password) {
        passwordBoxRef.current?.querySelector('input')?.focus();
      } else if (nextErrors.confirm) {
        confirmBoxRef.current?.querySelector('input')?.focus();
      }
      return;
    }

    setApiError(null);
    createMutation.mutate();
  };

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    submitCreate();
  };

  const isServiceBusy = apiError?.code === 'service_busy' || apiError?.code === 'service_unavailable';

  return (
    <Dialog.Root open={open} onOpenChange={handleOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-[rgba(4,4,8,0.72)] backdrop-blur-[2px]" />
        <Dialog.Content
          onEscapeKeyDown={(event) => {
            if (createMutation.isPending) {
              event.preventDefault();
            }
          }}
          onInteractOutside={(event) => {
            if (createMutation.isPending) {
              event.preventDefault();
            }
          }}
          className={cn(
            'fixed top-1/2 left-1/2 z-50 w-[calc(100vw-24px)] max-w-[460px] -translate-x-1/2 -translate-y-1/2',
            'max-h-[calc(100vh-32px)] overflow-y-auto overscroll-contain',
            'rounded-[20px] border border-white/14 bg-[#171721] p-6 shadow-[0_16px_40px_rgba(0,0,0,0.68)]',
            'focus-visible:outline-none',
          )}
        >
          <div className="flex items-start justify-between gap-3">
            <div className="flex flex-col gap-1">
              <Dialog.Title className="type-heading-display text-[#F8FAFC]">Add Administrator</Dialog.Title>
              <Dialog.Description className="type-body text-[#A0A4B8]">
                Create a new administrator account with full control-plane access.
              </Dialog.Description>
            </div>
            <CloseButton
              aria-label="Close create administrator dialog"
              disabled={createMutation.isPending}
              onClick={() => handleOpenChange(false)}
            />
          </div>

          {apiError ? (
            <div className="mt-4">
              <InlineAlertBanner
                severity={isServiceBusy ? 'warning' : 'error'}
                code={apiError.code}
                message={apiError.message}
                retryAfterSec={apiError.retryAfterSec}
                action={
                  isServiceBusy
                    ? {
                        label: 'Retry',
                        loading: createMutation.isPending,
                        onClick: submitCreate,
                      }
                    : undefined
                }
              />
            </div>
          ) : null}

          <form onSubmit={handleSubmit} className="mt-4 flex flex-col gap-3.5" noValidate>
            <FormField
              id="create-admin-username"
              label="Username"
              required
              error={fieldErrors.username}
              helperText="2–64 characters: letters, digits, or _ . - @"
            >
              <TextInput
                ref={usernameRef}
                id="create-admin-username"
                name="username"
                value={username}
                onChange={(event) => {
                  setUsername(event.target.value);
                  if (fieldErrors.username) setFieldErrors((prev) => ({ ...prev, username: undefined }));
                }}
                autoComplete="off"
                spellCheck={false}
                placeholder="ops-admin…"
                hasError={Boolean(fieldErrors.username)}
              />
            </FormField>

            <div ref={passwordBoxRef}>
              <FormField
                id="create-admin-password"
                label="Password"
                required
                error={fieldErrors.password}
                helperText={
                  password.length > 0
                    ? `${getUtf8ByteLength(password)} / 1,024 UTF-8 bytes (minimum 12 bytes)`
                    : '12–1,024 UTF-8 bytes'
                }
              >
                <SecretInput
                  id="create-admin-password"
                  name="password"
                  value={password}
                  onChange={(event) => {
                    setPassword(event.target.value);
                    if (fieldErrors.password) setFieldErrors((prev) => ({ ...prev, password: undefined }));
                  }}
                  autoComplete="new-password"
                  placeholder="Minimum 12 characters…"
                  hasError={Boolean(fieldErrors.password)}
                />
              </FormField>
            </div>

            <div ref={confirmBoxRef}>
              <FormField
                id="create-admin-confirm-password"
                label="Confirm Password"
                required
                error={fieldErrors.confirm}
              >
                <SecretInput
                  id="create-admin-confirm-password"
                  name="confirm_password"
                  value={confirmPassword}
                  onChange={(event) => {
                    setConfirmPassword(event.target.value);
                    if (fieldErrors.confirm) setFieldErrors((prev) => ({ ...prev, confirm: undefined }));
                  }}
                  autoComplete="new-password"
                  placeholder="Re-enter password…"
                  hasError={Boolean(fieldErrors.confirm)}
                />
              </FormField>
            </div>

            <div className="mt-2 flex flex-wrap items-center justify-end gap-2">
              <Button
                variant="secondary"
                size="md"
                disabled={createMutation.isPending}
                onClick={() => handleOpenChange(false)}
              >
                Cancel
              </Button>
              <Button type="submit" variant="primary" size="md" loading={createMutation.isPending}>
                Create Admin
              </Button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
