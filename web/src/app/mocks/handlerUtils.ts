import { HttpResponse } from 'msw';

export function parseMockId(raw: string | readonly string[] | undefined): number {
  const value = Array.isArray(raw) ? raw[0] : raw;
  const parsed = Number.parseInt(value ?? '', 10);
  return Number.isFinite(parsed) ? parsed : 0;
}

export function mockNotFound(label: string) {
  return HttpResponse.json({ code: 'not_found', error: `${label} not found` }, { status: 404 });
}
