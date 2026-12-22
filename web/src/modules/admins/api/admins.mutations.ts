import { mutationOptions } from '@tanstack/react-query';
import type { CreateAdminRequest, ResetAdminPasswordRequest, UpdateAdminRoleRequest } from '@/api/types';
import { adminsApi } from './admins.queries';

export const adminsMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: CreateAdminRequest) => adminsApi.create(body),
    }),
  updateRole: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body: UpdateAdminRoleRequest }) =>
        adminsApi.updateRole(id, body),
    }),
  remove: () =>
    mutationOptions({
      mutationFn: (id: number) => adminsApi.remove(id),
    }),
  resetPassword: () =>
    mutationOptions({
      mutationFn: ({ id, body }: { id: number; body: ResetAdminPasswordRequest }) =>
        adminsApi.resetPassword(id, body),
    }),
};
