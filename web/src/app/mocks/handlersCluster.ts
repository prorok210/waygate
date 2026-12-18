import { HttpResponse, http } from 'msw';
import type {
  CreateGatewayRequest,
  PatchGatewayRequest,
  ProbeGatewayRequest,
  ProbeRawGatewayRequest,
} from '@/api/types';
import {
  createMockGateway,
  deleteMockGateway,
  getMockGateway,
  listMockGateways,
  patchMockGateway,
  probeMockRawGateway,
  probeMockSavedGateway,
} from './gatewayStore';
import { mockNotFound as notFound, parseMockId as parseId } from './handlerUtils';
import {
  applyMockClusterPending,
  getMockClusterPending,
  markAllEnabledMockNodesPending,
} from './pendingStore';

export const clusterHandlers = [
  http.get('/api/v1/cluster/pending', () => HttpResponse.json(getMockClusterPending())),
  http.post('/api/v1/cluster/apply', () => {
    const res = applyMockClusterPending();
    if (!res.ok) {
      return HttpResponse.json({ code: res.code, error: res.error }, { status: res.status });
    }
    return HttpResponse.json(res.data);
  }),
  http.get('/api/v1/gateways', () => HttpResponse.json({ items: listMockGateways() })),
  http.post('/api/v1/gateways/probe', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<ProbeRawGatewayRequest>;
    const res = probeMockRawGateway(body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.get('/api/v1/gateways/:id', ({ params }) => {
    const gw = getMockGateway(parseId(params.id));
    return gw ? HttpResponse.json(gw) : notFound('gateway');
  }),
  http.post('/api/v1/gateways', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<CreateGatewayRequest>;
    const res = createMockGateway(body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.patch('/api/v1/gateways/:id', async ({ params, request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<PatchGatewayRequest>;
    const res = patchMockGateway(parseId(params.id), body);
    if (res.status >= 200 && res.status < 300 && body.raw_config !== undefined) {
      markAllEnabledMockNodesPending('config_changed');
    }
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.delete('/api/v1/gateways/:id', ({ params }) =>
    deleteMockGateway(parseId(params.id)) ? HttpResponse.json({ ok: true }) : notFound('gateway'),
  ),
  http.post('/api/v1/gateways/:id/probe', async ({ params, request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<ProbeGatewayRequest>;
    const res = probeMockSavedGateway(parseId(params.id), body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
];
