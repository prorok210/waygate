import { mutationOptions } from '@tanstack/react-query';
import type { CreateUserRequest, PatchUserRequest } from '@/api/types';
import { usersApi } from './users.queries';

export const usersMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: CreateUserRequest) => usersApi.create(body),
    }),
  patch: () =>
    mutationOptions({
      mutationFn: ({ id, patch }: { id: number; patch: PatchUserRequest }) => usersApi.patch(id, patch),
    }),
  remove: () =>
    mutationOptions({
      mutationFn: (id: number) => usersApi.remove(id),
    }),
};
