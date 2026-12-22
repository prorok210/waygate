import { describe, expect, it } from 'vitest';
import { ADMIN_ROLES, isAdminRole, isOperatorRole, isOwnerRole, isViewerRole, roleAtLeast } from './rbac';

describe('auth rbac helpers', () => {
  it('validates only the three canonical admin roles', () => {
    expect(ADMIN_ROLES).toEqual(['owner', 'operator', 'viewer']);
    expect(isAdminRole('owner')).toBe(true);
    expect(isAdminRole('operator')).toBe(true);
    expect(isAdminRole('viewer')).toBe(true);
    expect(isAdminRole('admin')).toBe(false);
    expect(isAdminRole('')).toBe(false);
    expect(isAdminRole(null)).toBe(false);
  });

  it('enforces role hierarchy fail-closed', () => {
    expect(roleAtLeast('owner', 'owner')).toBe(true);
    expect(roleAtLeast('owner', 'operator')).toBe(true);
    expect(roleAtLeast('owner', 'viewer')).toBe(true);

    expect(roleAtLeast('operator', 'owner')).toBe(false);
    expect(roleAtLeast('operator', 'operator')).toBe(true);
    expect(roleAtLeast('operator', 'viewer')).toBe(true);

    expect(roleAtLeast('viewer', 'owner')).toBe(false);
    expect(roleAtLeast('viewer', 'operator')).toBe(false);
    expect(roleAtLeast('viewer', 'viewer')).toBe(true);

    expect(roleAtLeast(null, 'viewer')).toBe(false);
    expect(roleAtLeast(undefined, 'viewer')).toBe(false);
  });

  it('exposes accurate convenience role predicates', () => {
    expect(isOwnerRole('owner')).toBe(true);
    expect(isOwnerRole('operator')).toBe(false);
    expect(isOperatorRole('owner')).toBe(true);
    expect(isOperatorRole('operator')).toBe(true);
    expect(isOperatorRole('viewer')).toBe(false);
    expect(isViewerRole('viewer')).toBe(true);
    expect(isViewerRole('operator')).toBe(false);
  });
});
