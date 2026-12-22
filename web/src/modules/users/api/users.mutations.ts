import { mutationOptions } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { usersApi } from './users.queries';

export const usersMutations = {
  create: () =>
    mutationOptions({
      mutationFn: (body: Schemas['CreateUserRequest']) => usersApi.create(body),
    }),
  patch: () =>
    mutationOptions({
      mutationFn: ({ id, patch }: { id: number; patch: Schemas['PatchUserRequest'] }) =>
        usersApi.patch(id, patch),
    }),
  remove: () =>
    mutationOptions({
      mutationFn: (id: number) => usersApi.remove(id),
    }),
};
