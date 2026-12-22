import { openapiClient, unwrapOpenApi, type RequestOptions } from '@/api/client';

export const clusterApi = {
  pending: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/cluster/pending', options)),
  apply: () => unwrapOpenApi(openapiClient.POST('/api/v1/cluster/apply')),
};
