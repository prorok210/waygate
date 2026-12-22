import type { Schemas } from '@/api/types';

export const ADMIN_ROLES: readonly Schemas['AdminRole'][] = ['owner', 'operator', 'viewer'];

const ROLE_RANK: Record<Schemas['AdminRole'], number> = {
  viewer: 1,
  operator: 2,
  owner: 3,
};

export function isAdminRole(value: unknown): value is Schemas['AdminRole'] {
  return value === 'owner' || value === 'operator' || value === 'viewer';
}

export function roleAtLeast(
  role: Schemas['AdminRole'] | null | undefined,
  minimum: Schemas['AdminRole'],
): boolean {
  if (!role || !isAdminRole(role)) return false;
  return ROLE_RANK[role] >= ROLE_RANK[minimum];
}

export function isOwnerRole(role: Schemas['AdminRole'] | null | undefined): boolean {
  return role === 'owner';
}

export function isOperatorRole(role: Schemas['AdminRole'] | null | undefined): boolean {
  return roleAtLeast(role, 'operator');
}

export function isViewerRole(role: Schemas['AdminRole'] | null | undefined): boolean {
  return role === 'viewer';
}
