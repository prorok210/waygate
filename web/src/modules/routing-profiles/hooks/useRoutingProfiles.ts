import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { clusterKeys, routingProfilesKeys } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';
import {
  createRoutingProfile,
  deleteRoutingProfile,
  listNodeRoutingProfiles,
  listRoutingProfiles,
  replaceNodeRoutingProfiles,
  updateRoutingProfile,
} from '../api/routingProfiles.api';

export function useRoutingProfilesQuery(enabled = true) {
  return useQuery({
    queryKey: routingProfilesKeys.all(),
    queryFn: listRoutingProfiles,
    enabled,
  });
}

export function useCreateRoutingProfileMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: Schemas['CreateRoutingProfileRequest']) => createRoutingProfile(body),
    onSuccess: async () => {
      await Promise.all([
        qc.invalidateQueries({ queryKey: routingProfilesKeys.all() }),
        qc.invalidateQueries({ queryKey: clusterKeys.pending() }),
      ]);
    },
  });
}

export function useUpdateRoutingProfileMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: number; body: Schemas['PatchRoutingProfileRequest'] }) =>
      updateRoutingProfile(id, body),
    onSuccess: async () => {
      await Promise.all([
        qc.invalidateQueries({ queryKey: routingProfilesKeys.all() }),
        qc.invalidateQueries({ queryKey: clusterKeys.pending() }),
      ]);
    },
  });
}

export function useDeleteRoutingProfileMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => deleteRoutingProfile(id),
    onSuccess: async () => {
      await Promise.all([
        qc.invalidateQueries({ queryKey: routingProfilesKeys.all() }),
        qc.invalidateQueries({ queryKey: clusterKeys.pending() }),
      ]);
    },
  });
}

export function useNodeRoutingProfilesQuery(nodeId: number, enabled = true) {
  return useQuery({
    queryKey: routingProfilesKeys.nodeBindings(nodeId),
    queryFn: () => listNodeRoutingProfiles(nodeId),
    enabled: enabled && nodeId > 0,
  });
}

export function useReplaceNodeRoutingProfilesMutation(nodeId: number) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (bindings: Schemas['NodeRoutingProfileBindingDTO'][]) =>
      replaceNodeRoutingProfiles(nodeId, bindings),
    onSuccess: async () => {
      await Promise.all([
        qc.invalidateQueries({ queryKey: routingProfilesKeys.nodeBindings(nodeId) }),
        qc.invalidateQueries({ queryKey: routingProfilesKeys.all() }),
        qc.invalidateQueries({ queryKey: clusterKeys.pending() }),
      ]);
    },
  });
}
