import type { Schemas } from '@/api/types';

export type ApiTokenScope = Schemas['APITokenScope'];

export type ApiTokenRole = Schemas['APITokenDTO']['role'];

export const API_TOKEN_ROLES: readonly ApiTokenRole[] = ['viewer', 'operator', 'owner'] as const;

export type ApiTokenExpiryPreset = '30' | '90' | '180' | '365' | 'never';

export interface ApiTokenScopeGroup {
  id: 'nodes' | 'chains' | 'users' | 'subscriptions' | 'ops';
  scopes: readonly ApiTokenScope[];
}

export const API_TOKEN_SCOPE_GROUPS: readonly ApiTokenScopeGroup[] = [
  { id: 'nodes', scopes: ['read:nodes', 'write:nodes'] },
  { id: 'chains', scopes: ['read:chains', 'write:chains', 'read:gateways'] },
  { id: 'users', scopes: ['read:users', 'write:users'] },
  { id: 'subscriptions', scopes: ['read:subscriptions', 'write:subscriptions', 'read:mirrors'] },
  { id: 'ops', scopes: ['read:metrics', 'read:alerts', 'read:audit', 'cluster:apply'] },
] as const;

export const API_TOKEN_EXPIRY_PRESETS: readonly ApiTokenExpiryPreset[] = [
  '30',
  '90',
  '180',
  '365',
  'never',
] as const;

export type ApiTokenStatus = 'active' | 'expired' | 'revoked';

export function getApiTokenStatus(token: Schemas['APITokenDTO'], nowMs = Date.now()): ApiTokenStatus {
  if (token.revoked_at) return 'revoked';
  if (token.expires_at) {
    const exp = Date.parse(token.expires_at);
    if (Number.isFinite(exp) && exp <= nowMs) {
      return 'expired';
    }
  }
  return 'active';
}

export function parseAllowedCidrs(raw: string): string[] {
  return raw
    .split(/[\r\n,;\s]+/)
    .map((item) => item.trim())
    .filter((item) => item.length > 0);
}

const IPV4_REGEX = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/;

function isValidIPv4(addr: string): boolean {
  const m = IPV4_REGEX.exec(addr);
  if (!m) return false;
  return m.slice(1).every((oct) => {
    const n = Number(oct);
    return n >= 0 && n <= 255;
  });
}

function isValidCIDRToken(token: string): boolean {
  const slashIdx = token.indexOf('/');
  if (slashIdx === -1) {
    return isValidIPv4(token) || (token.includes(':') && /^[0-9a-fA-F:]+$/.test(token));
  }
  const addr = token.slice(0, slashIdx);
  const prefixRaw = token.slice(slashIdx + 1);
  if (!/^\d+$/.test(prefixRaw)) return false;
  const prefix = Number(prefixRaw);
  if (isValidIPv4(addr)) {
    return prefix > 0 && prefix <= 32;
  }
  if (addr.includes(':') && /^[0-9a-fA-F:]+$/.test(addr)) {
    return prefix > 0 && prefix <= 128;
  }
  return false;
}

export type CreateApiTokenFieldError =
  'nameRequired' | 'nameLength' | 'scopesRequired' | 'invalidCidr' | 'noExpiryConfirmRequired';

export interface CreateApiTokenValidationResult {
  errors: Partial<
    Record<'name' | 'scopes' | 'allowed_cidrs' | 'confirm_no_expiry', CreateApiTokenFieldError>
  >;
  payload: Schemas['CreateAPITokenRequest'] | null;
}

export function validateCreateApiTokenForm(input: {
  name: string;
  role: ApiTokenRole;
  scopes: readonly ApiTokenScope[];
  allowedCidrsRaw: string;
  expiryPreset: ApiTokenExpiryPreset;
  confirmNoExpiry?: boolean;
}): CreateApiTokenValidationResult {
  const errors: CreateApiTokenValidationResult['errors'] = {};
  const trimmedName = input.name.trim();
  if (!trimmedName) {
    errors.name = 'nameRequired';
  } else if (trimmedName.length > 64) {
    errors.name = 'nameLength';
  }

  const uniqueScopes = Array.from(new Set(input.scopes));
  if (uniqueScopes.length === 0) {
    errors.scopes = 'scopesRequired';
  }

  const cidrs = parseAllowedCidrs(input.allowedCidrsRaw);
  if (cidrs.some((c) => !isValidCIDRToken(c))) {
    errors.allowed_cidrs = 'invalidCidr';
  }

  if (input.expiryPreset === 'never' && !input.confirmNoExpiry) {
    errors.confirm_no_expiry = 'noExpiryConfirmRequired';
  }

  if (Object.keys(errors).length > 0) {
    return { errors, payload: null };
  }

  const payload: Schemas['CreateAPITokenRequest'] = {
    name: trimmedName,
    role: input.role,
    scopes: uniqueScopes,
    ...(cidrs.length > 0 ? { allowed_cidrs: cidrs } : {}),
    ...(input.expiryPreset !== 'never' ? { expires_in_days: Number(input.expiryPreset) } : {}),
  };

  return { errors, payload };
}
