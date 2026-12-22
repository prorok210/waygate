import { mutationOptions } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { adminsApi } from './admins.queries';

export const adminsMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: Schemas['CreateAdminRequest']) => adminsApi.create(body),
    }),
  updateRole: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body: Schemas['UpdateAdminRoleRequest'] }) =>
        adminsApi.updateRole(id, body),
    }),
  remove: () =>
    mutationOptions({
      mutationFn: (id: number) => adminsApi.remove(id),
    }),
  resetPassword: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body: Schemas['ResetAdminPasswordRequest'] }) =>
        adminsApi.resetPassword(id, body),
    }),
};
