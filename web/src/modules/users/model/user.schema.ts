import { z } from 'zod/mini';
import type {
  CreateUserRequest,
  InitialSubscriptionRequest,
  PatchUserRequest,
  SubscriptionStatus,
  TrafficResetStrategy,
  UserDTO,
  UserStatus,
} from '@/api/types';
import { validateVPNUsername } from './validateVPNUsername';

const GIB = 1024 * 1024 * 1024;

export type UserInitialSubErrorCode = 'subNameSlashes' | 'subLimitEmpty' | 'subLimitInvalid';

export interface UserFormValues {
  username: string;
  displayName: string;
  telegramId: string;
  status: UserStatus;
  note: string;
  includeInitialSub: boolean;
  subName: string;
  subStatus: SubscriptionStatus;
  subLimitGiB: string;
  subResetStrategy: TrafficResetStrategy;
  subExpireDate: string;
  subChainIds: number[];
  subNote: string;
}

export function createUserFormDefaultValues(mode: 'create' | 'edit', user?: UserDTO | null): UserFormValues {
  return {
    username: mode === 'edit' && user ? user.username : '',
    displayName: mode === 'edit' && user ? user.display_name : '',
    telegramId: mode === 'edit' && user ? user.telegram_id : '',
    status: mode === 'edit' && user ? user.status : 'active',
    note: mode === 'edit' && user ? user.note : '',
    includeInitialSub: false,
    subName: 'default',
    subStatus: 'active',
    subLimitGiB: '100',
    subResetStrategy: 'none',
    subExpireDate: '',
    subChainIds: [],
    subNote: '',
  };
}

export function createUserFormSchema(mode: 'create' | 'edit') {
  return z
    .object({
      username: z.string(),
      displayName: z.string(),
      telegramId: z.string(),
      status: z.enum(['active', 'disabled']),
      note: z.string(),
      includeInitialSub: z.boolean(),
      subName: z.string(),
      subStatus: z.enum(['active', 'disabled', 'limited', 'expired']),
      subLimitGiB: z.string(),
      subResetStrategy: z.enum(['none', 'day', 'week', 'month']),
      subExpireDate: z.string(),
      subChainIds: z.array(z.number()),
      subNote: z.string(),
    })
    .check(
      z.superRefine((values, ctx) => {
        const usernameCheck = validateVPNUsername(values.username);
        if (!usernameCheck.valid && usernameCheck.error) {
          ctx.addIssue({
            code: 'custom',
            path: ['username'],
            message: usernameCheck.error,
          });
        }

        if (mode === 'create' && values.includeInitialSub) {
          const trimmedSubName = values.subName.trim();
          if (trimmedSubName.includes('/') || trimmedSubName.includes('\\')) {
            ctx.addIssue({
              code: 'custom',
              path: ['subName'],
              message: 'subNameSlashes' satisfies UserInitialSubErrorCode,
            });
          }

          const trimmedLimit = values.subLimitGiB.trim();
          const parsedGiB = trimmedLimit === '' ? Number.NaN : Number(trimmedLimit);
          if (trimmedLimit === '') {
            ctx.addIssue({
              code: 'custom',
              path: ['subLimitGiB'],
              message: 'subLimitEmpty' satisfies UserInitialSubErrorCode,
            });
          } else if (Number.isNaN(parsedGiB) || !Number.isFinite(parsedGiB) || parsedGiB < 0) {
            ctx.addIssue({
              code: 'custom',
              path: ['subLimitGiB'],
              message: 'subLimitInvalid' satisfies UserInitialSubErrorCode,
            });
          }
        }
      }),
    );
}

export function buildCreateUserPayload(values: UserFormValues): CreateUserRequest {
  const normalizedUsername = validateVPNUsername(values.username).normalized;
  const body: CreateUserRequest = {
    username: normalizedUsername,
    display_name: values.displayName.trim(),
    telegram_id: values.telegramId.trim(),
    status: values.status,
    note: values.note.trim(),
  };

  if (values.includeInitialSub) {
    const parsedGiB = Number(values.subLimitGiB.trim());
    const limitBytes = parsedGiB === 0 ? 0 : Math.round(parsedGiB * GIB);
    const initialSub: InitialSubscriptionRequest = {
      name: values.subName.trim() || 'default',
      status: values.subStatus,
      traffic_limit_bytes: limitBytes,
      traffic_reset_strategy: values.subResetStrategy,
      chain_ids: values.subChainIds,
      note: values.subNote.trim(),
    };
    if (values.subExpireDate.trim()) {
      initialSub.expire_at = `${values.subExpireDate.trim()}T00:00:00Z`;
    }
    body.initial_subscription = initialSub;
  }

  return body;
}

export function buildPatchUserPayload(values: UserFormValues, user: UserDTO): PatchUserRequest {
  const normalizedUsername = validateVPNUsername(values.username).normalized;
  const patch: PatchUserRequest = {};
  if (normalizedUsername !== user.username) patch.username = normalizedUsername;
  if (values.displayName.trim() !== user.display_name) patch.display_name = values.displayName.trim();
  if (values.telegramId.trim() !== user.telegram_id) patch.telegram_id = values.telegramId.trim();
  if (values.status !== user.status) patch.status = values.status;
  if (values.note.trim() !== user.note) patch.note = values.note.trim();
  return patch;
}
