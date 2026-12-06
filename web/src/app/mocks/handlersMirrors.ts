import { HttpResponse, http } from 'msw';
import type { CreateMirrorRequest, MirrorPreflightRequest, UpdateMirrorRequest } from '@/api/types';
import { mockNotFound as notFound, parseMockId as parseId } from './handlerUtils';
import {
  checkMockMirror,
  createMockMirror,
  deleteMockMirror,
  getMockMirror,
  listMockMirrors,
  patchMockMirror,
  preflightMockMirror,
  renewMockMirror,
} from './mirrorStore';

export const mirrorHandlers = [
  http.get('/api/v1/mirrors', ({ request }) => {
    const url = new URL(request.url);
    const nodeParam = url.searchParams.get('node_id');
    const statusParam = url.searchParams.get('status') ?? undefined;
    let nodeId: number | undefined;
    if (nodeParam) {
      nodeId = Number.parseInt(nodeParam, 10);
      if (!Number.isFinite(nodeId) || nodeId <= 0) {
        return HttpResponse.json(
          { code: 'bad_request', error: 'node_id must be a positive integer' },
          { status: 400 },
        );
      }
    }
    return HttpResponse.json({ items: listMockMirrors(nodeId, statusParam) });
  }),

  http.post('/api/v1/mirrors/preflight', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<MirrorPreflightRequest>;
    return HttpResponse.json(preflightMockMirror(body));
  }),

  http.post('/api/v1/mirrors', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<CreateMirrorRequest>;
    const res = createMockMirror(body);
    if (!res.mirror) {
      return HttpResponse.json(
        { code: res.code ?? 'bad_request', error: res.error ?? 'invalid mirror' },
        { status: res.status ?? 400 },
      );
    }
    return HttpResponse.json(res.mirror, { status: 201 });
  }),

  http.get('/api/v1/mirrors/:id', ({ params }) => {
    const m = getMockMirror(parseId(params.id));
    return m ? HttpResponse.json(m) : notFound('mirror');
  }),

  http.patch('/api/v1/mirrors/:id', async ({ params, request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<UpdateMirrorRequest>;
    const res = patchMockMirror(parseId(params.id), body);
    if (!res.mirror) {
      return HttpResponse.json(
        { code: res.code ?? 'bad_request', error: res.error ?? 'update failed' },
        { status: res.status ?? 400 },
      );
    }
    return HttpResponse.json(res.mirror);
  }),

  http.delete('/api/v1/mirrors/:id', ({ params, request }) => {
    const cleanupParam = new URL(request.url).searchParams.get('cleanup_dns');
    if (cleanupParam !== null && cleanupParam !== 'true' && cleanupParam !== 'false') {
      return HttpResponse.json(
        { code: 'bad_request', error: 'cleanup_dns must be a boolean' },
        { status: 400 },
      );
    }
    return deleteMockMirror(parseId(params.id)) ? HttpResponse.json({ ok: true }) : notFound('mirror');
  }),

  http.post('/api/v1/mirrors/:id/check', ({ params }) => {
    const updated = checkMockMirror(parseId(params.id));
    return updated ? HttpResponse.json(updated) : notFound('mirror');
  }),

  http.post('/api/v1/mirrors/:id/renew', ({ params }) => {
    const res = renewMockMirror(parseId(params.id));
    if (!res.mirror) {
      return HttpResponse.json(
        { code: res.code ?? 'bad_request', error: res.error ?? 'renew failed' },
        { status: res.status ?? 400 },
      );
    }
    return HttpResponse.json(res.mirror);
  }),
];
