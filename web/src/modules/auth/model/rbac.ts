import type { AdminRole } from '@/api/types';

export const ADMIN_ROLES: readonly AdminRole[] = ['owner', 'operator', 'viewer'];

const ROLE_RANK: Record<AdminRole, number> = {
  viewer: 1,
  operator: 2,
  owner: 3,
};

export function isAdminRole(value: unknown): value is AdminRole {
  return value === 'owner' || value === 'operator' || value === 'viewer';
}

export function roleAtLeast(role: AdminRole | null | undefined, minimum: AdminRole): boolean {
  if (!role || !isAdminRole(role)) return false;
  return ROLE_RANK[role] >= ROLE_RANK[minimum];
}

export function isOwnerRole(role: AdminRole | null | undefined): boolean {
  return role === 'owner';
}

export function isOperatorRole(role: AdminRole | null | undefined): boolean {
  return roleAtLeast(role, 'operator');
}

export function isViewerRole(role: AdminRole | null | undefined): boolean {
  return role === 'viewer';
}
