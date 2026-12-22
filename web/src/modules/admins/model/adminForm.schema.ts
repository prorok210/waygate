import { z } from 'zod/mini';
import type { AdminRole, CreateAdminRequest, ResetAdminPasswordRequest } from '@/api/types';
import { isValidTotpCode, validateAdminPassword, validateAdminUsername } from './adminUtils';

export type AdminFormErrorCode =
  | 'usernameLength'
  | 'usernamePattern'
  | 'passwordEmpty'
  | 'passwordNul'
  | 'passwordTooShort'
  | 'passwordTooLong'
  | 'passwordsMismatch'
  | 'currentPasswordRequired'
  | 'totpRequired';

export interface CreateAdminFormValues {
  username: string;
  role: AdminRole;
  password: string;
  confirmPassword: string;
}

export const CREATE_ADMIN_DEFAULT_VALUES: CreateAdminFormValues = {
  username: '',
  role: 'operator',
  password: '',
  confirmPassword: '',
};

function mapPasswordErrorCode(kind: 'empty' | 'nul' | 'too_short' | 'too_long'): AdminFormErrorCode {
  switch (kind) {
    case 'empty':
      return 'passwordEmpty';
    case 'nul':
      return 'passwordNul';
    case 'too_short':
      return 'passwordTooShort';
    case 'too_long':
      return 'passwordTooLong';
  }
}

export const createAdminFormSchema = z
  .object({
    username: z.string(),
    role: z.enum(['owner', 'operator', 'viewer']),
    password: z.string(),
    confirmPassword: z.string(),
  })
  .check(
    z.superRefine((values, ctx) => {
      const userErr = validateAdminUsername(values.username);
      if (userErr === 'length') {
        ctx.addIssue({
          code: 'custom',
          path: ['username'],
          message: 'usernameLength' satisfies AdminFormErrorCode,
        });
      } else if (userErr === 'pattern') {
        ctx.addIssue({
          code: 'custom',
          path: ['username'],
          message: 'usernamePattern' satisfies AdminFormErrorCode,
        });
      }

      const pwErr = validateAdminPassword(values.password);
      if (pwErr) {
        ctx.addIssue({
          code: 'custom',
          path: ['password'],
          message: mapPasswordErrorCode(pwErr.kind),
        });
      }

      if (values.confirmPassword !== values.password) {
        ctx.addIssue({
          code: 'custom',
          path: ['confirmPassword'],
          message: 'passwordsMismatch' satisfies AdminFormErrorCode,
        });
      }
    }),
  );

export function buildCreateAdminPayload(values: CreateAdminFormValues): CreateAdminRequest {
  return {
    username: values.username.trim(),
    password: values.password,
    role: values.role,
  };
}

export interface StepUpResetFormValues {
  newPassword: string;
  confirmPassword: string;
  currentPassword: string;
  totpCode: string;
}

export const STEP_UP_RESET_DEFAULT_VALUES: StepUpResetFormValues = {
  newPassword: '',
  confirmPassword: '',
  currentPassword: '',
  totpCode: '',
};

export function createStepUpResetFormSchema(requiresTotp: boolean) {
  return z
    .object({
      newPassword: z.string(),
      confirmPassword: z.string(),
      currentPassword: z.string(),
      totpCode: z.string(),
    })
    .check(
      z.superRefine((values, ctx) => {
        const pwErr = validateAdminPassword(values.newPassword);
        if (pwErr) {
          ctx.addIssue({
            code: 'custom',
            path: ['newPassword'],
            message: mapPasswordErrorCode(pwErr.kind),
          });
        }

        if (values.confirmPassword !== values.newPassword) {
          ctx.addIssue({
            code: 'custom',
            path: ['confirmPassword'],
            message: 'passwordsMismatch' satisfies AdminFormErrorCode,
          });
        }

        if (!values.currentPassword) {
          ctx.addIssue({
            code: 'custom',
            path: ['currentPassword'],
            message: 'currentPasswordRequired' satisfies AdminFormErrorCode,
          });
        }

        if (requiresTotp && !isValidTotpCode(values.totpCode)) {
          ctx.addIssue({
            code: 'custom',
            path: ['totpCode'],
            message: 'totpRequired' satisfies AdminFormErrorCode,
          });
        }
      }),
    );
}

export function buildResetPasswordPayload(
  values: StepUpResetFormValues,
  requiresTotp: boolean,
): ResetAdminPasswordRequest {
  return {
    new_password: values.newPassword,
    current_password: values.currentPassword,
    ...(requiresTotp ? { totp_code: values.totpCode.trim() } : {}),
  };
}
