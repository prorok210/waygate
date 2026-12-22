import { z } from 'zod/mini';
import type {
  CreateSubscriptionRequest,
  PatchSubscriptionRequest,
  SubscriptionDTO,
  SubscriptionStatus,
  TrafficResetStrategy,
} from '@/api/types';
import {
  areIdArraysEqual,
  bytesToGiBValue,
  dateInputValueToRFC3339,
  gibToBytes,
  toDateInputValueUTC,
} from './formatters';

export type SubscriptionExpiryMode = 'untouched' | 'set' | 'clear';

export type SubscriptionFormErrorCode =
  'selectUser' | 'nameSlashes' | 'nameLength' | 'limitEmpty' | 'limitInvalid' | 'expireInvalid';

export interface SubscriptionFormValues {
  userIdStr: string;
  name: string;
  status: SubscriptionStatus;
  limitGiB: string;
  resetStrategy: TrafficResetStrategy;
  expireDate: string;
  expiryMode: SubscriptionExpiryMode;
  selectedChainIds: number[];
  note: string;
  resetTraffic: boolean;
}

export function createSubscriptionFormDefaultValues(
  mode: 'create' | 'edit',
  subscription?: SubscriptionDTO | null,
  defaultUserId?: number,
): SubscriptionFormValues {
  return {
    userIdStr:
      mode === 'edit' && subscription
        ? String(subscription.user_id)
        : defaultUserId
          ? String(defaultUserId)
          : '',
    name: mode === 'edit' && subscription ? subscription.name : 'default',
    status: mode === 'edit' && subscription ? subscription.status : 'active',
    limitGiB:
      mode === 'edit' && subscription
        ? subscription.traffic_limit_bytes <= 0
          ? '0'
          : String(Number(bytesToGiBValue(subscription.traffic_limit_bytes).toFixed(2)))
        : '100',
    resetStrategy: mode === 'edit' && subscription ? subscription.traffic_reset_strategy : 'none',
    expireDate: mode === 'edit' && subscription ? toDateInputValueUTC(subscription.expire_at) : '',
    expiryMode: 'untouched',
    selectedChainIds: mode === 'edit' && subscription ? [...subscription.chain_ids] : [],
    note: mode === 'edit' && subscription ? subscription.note : '',
    resetTraffic: false,
  };
}

export function computeSubscriptionLimitBytes(limitGiB: string): number {
  const parsed = Number(limitGiB);
  if (limitGiB.trim() === '' || Number.isNaN(parsed) || parsed <= 0) {
    return 0;
  }
  return gibToBytes(parsed);
}

const utf8Encoder = new TextEncoder();

export function createSubscriptionFormSchema(mode: 'create' | 'edit') {
  return z
    .object({
      userIdStr: z.string(),
      name: z.string(),
      status: z.enum(['active', 'disabled', 'limited', 'expired']),
      limitGiB: z.string(),
      resetStrategy: z.enum(['none', 'day', 'week', 'month']),
      expireDate: z.string(),
      expiryMode: z.enum(['untouched', 'set', 'clear']),
      selectedChainIds: z.array(z.number()),
      note: z.string(),
      resetTraffic: z.boolean(),
    })
    .check(
      z.superRefine((values, ctx) => {
        if (mode === 'create') {
          const uid = Number.parseInt(values.userIdStr, 10);
          if (!Number.isFinite(uid) || uid <= 0) {
            ctx.addIssue({
              code: 'custom',
              path: ['userIdStr'],
              message: 'selectUser' satisfies SubscriptionFormErrorCode,
            });
          }
        }

        const trimmedName = values.name.trim();
        if (trimmedName.includes('/') || trimmedName.includes('\\')) {
          ctx.addIssue({
            code: 'custom',
            path: ['name'],
            message: 'nameSlashes' satisfies SubscriptionFormErrorCode,
          });
        } else if (utf8Encoder.encode(trimmedName).byteLength > 64) {
          ctx.addIssue({
            code: 'custom',
            path: ['name'],
            message: 'nameLength' satisfies SubscriptionFormErrorCode,
          });
        }

        const trimmedLimit = values.limitGiB.trim();
        const parsedLimit = Number(trimmedLimit);
        if (trimmedLimit === '') {
          ctx.addIssue({
            code: 'custom',
            path: ['limitGiB'],
            message: 'limitEmpty' satisfies SubscriptionFormErrorCode,
          });
        } else if (Number.isNaN(parsedLimit) || !Number.isFinite(parsedLimit) || parsedLimit < 0) {
          ctx.addIssue({
            code: 'custom',
            path: ['limitGiB'],
            message: 'limitInvalid' satisfies SubscriptionFormErrorCode,
          });
        }

        if (values.expiryMode === 'set' && !dateInputValueToRFC3339(values.expireDate)) {
          ctx.addIssue({
            code: 'custom',
            path: ['expireDate'],
            message: 'expireInvalid' satisfies SubscriptionFormErrorCode,
          });
        }
      }),
    );
}

export function buildCreateSubscriptionPayload(values: SubscriptionFormValues): CreateSubscriptionRequest {
  const body: CreateSubscriptionRequest = {
    user_id: Number.parseInt(values.userIdStr, 10),
    name: values.name.trim() || 'default',
    status: values.status,
    traffic_limit_bytes: computeSubscriptionLimitBytes(values.limitGiB),
    traffic_reset_strategy: values.resetStrategy,
    chain_ids: values.selectedChainIds,
    note: values.note.trim(),
  };

  if (values.expiryMode === 'set') {
    const iso = dateInputValueToRFC3339(values.expireDate);
    if (iso) body.expire_at = iso;
  }

  return body;
}

export function buildPatchSubscriptionPayload(
  values: SubscriptionFormValues,
  subscription: SubscriptionDTO,
  initialLimitGiB: string,
  initialChainIds: readonly number[],
): PatchSubscriptionRequest {
  const trimmedName = values.name.trim() || 'default';
  const patch: PatchSubscriptionRequest = {};

  if (trimmedName !== subscription.name) patch.name = trimmedName;
  if (values.status !== subscription.status) patch.status = values.status;
  if (values.limitGiB !== initialLimitGiB) {
    patch.traffic_limit_bytes = computeSubscriptionLimitBytes(values.limitGiB);
  }
  if (values.resetStrategy !== subscription.traffic_reset_strategy) {
    patch.traffic_reset_strategy = values.resetStrategy;
  }
  if (values.expiryMode === 'clear') {
    patch.expire_at = null;
  } else if (values.expiryMode === 'set') {
    const iso = dateInputValueToRFC3339(values.expireDate);
    if (iso) patch.expire_at = iso;
  }
  if (!areIdArraysEqual(values.selectedChainIds, initialChainIds)) {
    patch.chain_ids = values.selectedChainIds;
  }
  if (values.note.trim() !== subscription.note) patch.note = values.note.trim();
  if (values.resetTraffic) patch.reset_traffic = true;

  return patch;
}
