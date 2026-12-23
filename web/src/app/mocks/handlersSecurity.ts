import { HttpResponse, http } from 'msw';
import type { Schemas } from '@/api/types';
import { MOCK_API_TOKENS, MOCK_ENCRYPTION_HEALTH, MOCK_PROXY_CHECK, STORY_NOW } from './fixtures';
import { mockNotFound as notFound, parseMockId as parseId } from './handlerUtils';

let mockApiTokens: Schemas['APITokenDTO'][] = structuredClone(MOCK_API_TOKENS);
let nextMockApiTokenId = MOCK_API_TOKENS.length + 1;

export function resetMockSecurityStore(): void {
  mockApiTokens = structuredClone(MOCK_API_TOKENS);
  nextMockApiTokenId = MOCK_API_TOKENS.length + 1;
}

export const securityHandlers = [
  http.post('/api/v1/auth/step-up/lock', () => HttpResponse.json({ ok: true })),
  http.post('/api/v1/auth/totp/recovery-codes/regenerate', () =>
    HttpResponse.json({
      recovery_codes: [
        '1111-2222-3333-4444',
        '5555-6666-7777-8888',
        'AAAA-1111-BBBB-2222',
        'CCCC-3333-DDDD-4444',
        'EEEE-5555-FFFF-6666',
        '7777-8888-9999-0000',
        'ABCD-EF12-3456-7890',
        '9876-5432-10FE-DCBA',
      ],
      recovery_codes_remaining: 8,
    }),
  ),
  http.get('/api/v1/api-tokens', () => HttpResponse.json({ items: mockApiTokens })),
  http.post('/api/v1/api-tokens', async ({ request }) => {
    const body = (await request.json()) as Schemas['CreateAPITokenRequest'];
    const id = nextMockApiTokenId++;
    const expiresAt = body.expires_at
      ? body.expires_at
      : body.expires_in_days
        ? new Date(Date.parse(STORY_NOW) + body.expires_in_days * 86_400_000).toISOString()
        : null;
    const prefix = `wg_pat_mock${String(id).padStart(2, '0')}`;
    const item: Schemas['APITokenDTO'] = {
      id,
      admin_id: 1,
      name: body.name,
      token_prefix: prefix,
      scopes: body.scopes,
      allowed_cidrs: body.allowed_cidrs ?? [],
      created_at: STORY_NOW,
      last_used_at: null,
      expires_at: expiresAt,
      revoked_at: null,
    };
    mockApiTokens = [item, ...mockApiTokens];
    return HttpResponse.json(
      {
        api_token: item,
        token: `${prefix}_example_mock_secret_value_not_real`,
      },
      { status: 201 },
    );
  }),
  http.delete('/api/v1/api-tokens/:id', ({ params }) => {
    const id = parseId(params.id);
    if (id === null) return notFound('api token not found');
    const found = mockApiTokens.find((t) => t.id === id);
    if (!found) return notFound('api token not found');
    mockApiTokens = mockApiTokens.map((t) => (t.id === id ? { ...t, revoked_at: STORY_NOW } : t));
    return HttpResponse.json({ ok: true });
  }),
  http.get('/api/v1/system/proxy-check', () => HttpResponse.json(MOCK_PROXY_CHECK)),
  http.get('/api/v1/system/encryption-health', () => HttpResponse.json(MOCK_ENCRYPTION_HEALTH)),
];
