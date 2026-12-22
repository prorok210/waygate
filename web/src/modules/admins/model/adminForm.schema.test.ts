import { describe, expect, it } from 'vitest';
import {
  buildCreateAdminPayload,
  buildResetPasswordPayload,
  createAdminFormSchema,
  createStepUpResetFormSchema,
} from './adminForm.schema';

describe('adminForm.schema', () => {
  describe('createAdminFormSchema', () => {
    it('accepts a valid username, role, and matching 12+ byte password', () => {
      const result = createAdminFormSchema.safeParse({
        username: '  ops@example.com  ',
        role: 'operator',
        password: 'very-strong-password-123',
        confirmPassword: 'very-strong-password-123',
      });
      expect(result.success).toBe(true);
      if (result.success) {
        expect(buildCreateAdminPayload(result.data)).toEqual({
          username: 'ops@example.com',
          password: 'very-strong-password-123',
          role: 'operator',
        });
      }
    });

    it('rejects short username, invalid pattern, short password, NUL byte, and password mismatch', () => {
      const shortRes = createAdminFormSchema.safeParse({
        username: 'a',
        role: 'viewer',
        password: 'short',
        confirmPassword: 'different',
      });
      expect(shortRes.success).toBe(false);
      if (!shortRes.success) {
        const byField = Object.fromEntries(shortRes.error.issues.map((i) => [i.path[0], i.message]));
        expect(byField).toEqual({
          username: 'usernameLength',
          password: 'passwordTooShort',
          confirmPassword: 'passwordsMismatch',
        });
      }

      const patternRes = createAdminFormSchema.safeParse({
        username: 'bad name!',
        role: 'owner',
        password: 'valid-password\u0000123',
        confirmPassword: 'valid-password\u0000123',
      });
      expect(patternRes.success).toBe(false);
      if (!patternRes.success) {
        const byField = Object.fromEntries(patternRes.error.issues.map((i) => [i.path[0], i.message]));
        expect(byField).toEqual({
          username: 'usernamePattern',
          password: 'passwordNul',
        });
      }
    });

    it('rejects empty and >1024 byte passwords', () => {
      const emptyRes = createAdminFormSchema.safeParse({
        username: 'admin-ops',
        role: 'operator',
        password: '   ',
        confirmPassword: '   ',
      });
      expect(emptyRes.success).toBe(false);
      if (!emptyRes.success) {
        expect(emptyRes.error.issues[0]?.message).toBe('passwordEmpty');
      }

      const longPw = 'a'.repeat(1025);
      const longRes = createAdminFormSchema.safeParse({
        username: 'admin-ops',
        role: 'operator',
        password: longPw,
        confirmPassword: longPw,
      });
      expect(longRes.success).toBe(false);
      if (!longRes.success) {
        expect(longRes.error.issues[0]?.message).toBe('passwordTooLong');
      }

      // 'пароль' is 12 UTF-8 bytes but only 6 Unicode code points — must fail min-12-characters rule matching backend
      const cyrillicShort = createAdminFormSchema.safeParse({
        username: 'admin-ops',
        role: 'operator',
        password: 'пароль',
        confirmPassword: 'пароль',
      });
      expect(cyrillicShort.success).toBe(false);
      if (!cyrillicShort.success) {
        expect(cyrillicShort.error.issues[0]?.message).toBe('passwordTooShort');
      }
    });
  });

  describe('createStepUpResetFormSchema', () => {
    it('enforces conditional 6-digit TOTP only when requiresTotp is true', () => {
      const withoutTotp = createStepUpResetFormSchema(false).safeParse({
        newPassword: 'peer-new-password-123',
        confirmPassword: 'peer-new-password-123',
        currentPassword: 'current-password',
        totpCode: '',
      });
      expect(withoutTotp.success).toBe(true);
      if (withoutTotp.success) {
        expect(buildResetPasswordPayload(withoutTotp.data, false)).toEqual({
          new_password: 'peer-new-password-123',
          current_password: 'current-password',
        });
      }

      const missingTotp = createStepUpResetFormSchema(true).safeParse({
        newPassword: 'peer-new-password-123',
        confirmPassword: 'peer-new-password-123',
        currentPassword: 'current-password',
        totpCode: '1234',
      });
      expect(missingTotp.success).toBe(false);
      if (!missingTotp.success) {
        expect(missingTotp.error.issues).toEqual([
          expect.objectContaining({ path: ['totpCode'], message: 'totpRequired' }),
        ]);
      }

      const validWithTotp = createStepUpResetFormSchema(true).safeParse({
        newPassword: 'peer-new-password-123',
        confirmPassword: 'peer-new-password-123',
        currentPassword: 'current-password',
        totpCode: ' 123456 ',
      });
      expect(validWithTotp.success).toBe(true);
      if (validWithTotp.success) {
        expect(buildResetPasswordPayload(validWithTotp.data, true)).toEqual({
          new_password: 'peer-new-password-123',
          current_password: 'current-password',
          totp_code: '123456',
        });
      }
    });

    it('requires currentPassword and matching newPassword', () => {
      const res = createStepUpResetFormSchema(false).safeParse({
        newPassword: 'short',
        confirmPassword: 'other',
        currentPassword: '',
        totpCode: '',
      });
      expect(res.success).toBe(false);
      if (!res.success) {
        const byField = Object.fromEntries(res.error.issues.map((i) => [i.path[0], i.message]));
        expect(byField).toEqual({
          newPassword: 'passwordTooShort',
          confirmPassword: 'passwordsMismatch',
          currentPassword: 'currentPasswordRequired',
        });
      }
    });
  });
});
