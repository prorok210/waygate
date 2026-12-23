import { HttpResponse, http } from 'msw';
import type { Schemas } from '@/api/types';
import { mockNotFound as notFound, parseMockId as parseId } from './handlerUtils';
import {
  createMockWebhook,
  deleteMockWebhook,
  getMockWebhook,
  listMockWebhookDeliveries,
  listMockWebhooks,
  patchMockWebhook,
  rotateMockWebhookSecret,
  testMockWebhook,
} from './webhookStore';

export const webhookHandlers = [
  http.get('/api/v1/webhooks', () => HttpResponse.json({ items: listMockWebhooks() })),
  http.get('/api/v1/webhooks/:id', ({ params }) => {
    const wh = getMockWebhook(parseId(params.id));
    return wh ? HttpResponse.json(wh) : notFound('webhook');
  }),
  http.post('/api/v1/webhooks', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['CreateEventWebhookRequest']>;
    return HttpResponse.json(createMockWebhook(body), { status: 201 });
  }),
  http.patch('/api/v1/webhooks/:id', async ({ params, request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['PatchEventWebhookRequest']>;
    const updated = patchMockWebhook(parseId(params.id), body);
    return updated ? HttpResponse.json(updated) : notFound('webhook');
  }),
  http.delete('/api/v1/webhooks/:id', ({ params }) =>
    deleteMockWebhook(parseId(params.id)) ? HttpResponse.json({ ok: true }) : notFound('webhook'),
  ),
  http.post('/api/v1/webhooks/:id/rotate-secret', ({ params }) => {
    const rotated = rotateMockWebhookSecret(parseId(params.id));
    return rotated ? HttpResponse.json(rotated) : notFound('webhook');
  }),
  http.post('/api/v1/webhooks/:id/test', ({ params }) => {
    const dlv = testMockWebhook(parseId(params.id));
    return dlv ? HttpResponse.json(dlv) : notFound('webhook');
  }),
  http.get('/api/v1/webhooks/:id/deliveries', ({ params, request }) => {
    const id = parseId(params.id);
    if (!getMockWebhook(id)) return notFound('webhook');
    const url = new URL(request.url);
    const status = url.searchParams.get('status');
    const limit = Math.max(
      1,
      Math.min(200, Number.parseInt(url.searchParams.get('limit') ?? '20', 10) || 20),
    );
    const offset = Math.max(0, Number.parseInt(url.searchParams.get('offset') ?? '0', 10) || 0);
    return HttpResponse.json(listMockWebhookDeliveries(id, status, limit, offset));
  }),
];
