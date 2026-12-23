import { openapiClient, unwrapOpenApi } from '@/api/client';
import type { Schemas } from '@/api/types';

export async function listRoutingProfiles(): Promise<Schemas['RoutingProfileListResponse']> {
  return unwrapOpenApi(openapiClient.GET('/api/v1/routing-profiles'));
}

export async function createRoutingProfile(
  body: Schemas['CreateRoutingProfileRequest'],
): Promise<Schemas['RoutingProfileDTO']> {
  return unwrapOpenApi(openapiClient.POST('/api/v1/routing-profiles', { body }));
}

export async function updateRoutingProfile(
  id: number,
  body: Schemas['PatchRoutingProfileRequest'],
): Promise<Schemas['RoutingProfileDTO']> {
  return unwrapOpenApi(
    openapiClient.PATCH('/api/v1/routing-profiles/{id}', { params: { path: { id } }, body }),
  );
}

export async function deleteRoutingProfile(id: number): Promise<void> {
  await unwrapOpenApi(openapiClient.DELETE('/api/v1/routing-profiles/{id}', { params: { path: { id } } }));
}

export async function listNodeRoutingProfiles(
  nodeId: number,
): Promise<Schemas['NodeRoutingProfileBindingListResponse']> {
  return unwrapOpenApi(
    openapiClient.GET('/api/v1/nodes/{id}/routing-profiles', { params: { path: { id: nodeId } } }),
  );
}

export async function replaceNodeRoutingProfiles(
  nodeId: number,
  bindings: Schemas['NodeRoutingProfileBindingDTO'][],
): Promise<Schemas['NodeRoutingProfileBindingListResponse']> {
  return unwrapOpenApi(
    openapiClient.PUT('/api/v1/nodes/{id}/routing-profiles', {
      params: { path: { id: nodeId } },
      body: { bindings },
    }),
  );
}
