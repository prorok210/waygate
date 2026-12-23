import { HttpResponse, http } from 'msw';
import type { Schemas } from '@/api/types';
import { MOCK_API_TOKENS, MOCK_ENCRYPTION_HEALTH, MOCK_PROXY_CHECK, STORY_NOW } from './fixtures';
import { mockNotFound as notFound, parseMockId as parseId } from './handlerUtils';

let mockApiTokens: Schemas['APITokenDTO'][] = structuredClone(MOCK_API_TOKENS);
let nextMockApiTokenId = MOCK_API_TOKENS.length + 1;

const INITIAL_MOCK_PASSKEYS: Schemas['PasskeyDTO'][] = [
  {
    id: 1,
    label: 'Work Laptop (Touch ID)',
    transports: ['internal', 'hybrid'],
    backup_eligible: true,
    backup_state: true,
    aaguid: '00000000-0000-0000-0000-000000000000',
    created_at: '2026-11-20T09:15:00Z',
    last_used_at: '2026-12-02T14:40:00Z',
  },
  {
    id: 2,
    label: 'YubiKey 5 NFC',
    transports: ['usb', 'nfc'],
    backup_eligible: false,
    backup_state: false,
    aaguid: '2fc0579f-8113-47ea-b116-bb5a8db9202a',
    created_at: '2026-11-28T18:05:00Z',
    last_used_at: null,
  },
];

let mockPasskeys: Schemas['PasskeyDTO'][] = structuredClone(INITIAL_MOCK_PASSKEYS);
let nextMockPasskeyId = INITIAL_MOCK_PASSKEYS.length + 1;

export function resetMockSecurityStore(): void {
  mockApiTokens = structuredClone(MOCK_API_TOKENS);
  nextMockApiTokenId = MOCK_API_TOKENS.length + 1;
  mockPasskeys = structuredClone(INITIAL_MOCK_PASSKEYS);
  nextMockPasskeyId = INITIAL_MOCK_PASSKEYS.length + 1;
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
      role: body.role ?? 'owner',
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
  http.get('/api/v1/auth/passkeys', () => HttpResponse.json({ items: mockPasskeys })),
  http.post('/api/v1/auth/passkeys/register/begin', () =>
    HttpResponse.json({
      challenge_token: 'mock-reg-challenge',
      options: {
        publicKey: {
          challenge: 'bW9jay1jaGFsbGVuZ2U',
          rp: { name: 'Waygate', id: 'localhost' },
          user: { id: 'AAAAAAAAAAE', name: 'admin-ops', displayName: 'admin-ops' },
          pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
        },
      },
    }),
  ),
  http.post('/api/v1/auth/passkeys/register/finish', async ({ request }) => {
    const body = (await request.json()) as Schemas['PasskeyRegisterFinishRequest'];
    const created: Schemas['PasskeyDTO'] = {
      id: nextMockPasskeyId++,
      label: body.label,
      transports: ['internal'],
      backup_eligible: true,
      backup_state: true,
      aaguid: '00000000-0000-0000-0000-000000000000',
      created_at: STORY_NOW,
      last_used_at: null,
    };
    mockPasskeys = [created, ...mockPasskeys];
    return HttpResponse.json(created, { status: 201 });
  }),
  http.delete('/api/v1/auth/passkeys/:id', ({ params }) => {
    const id = parseId(params.id);
    if (id === null) return notFound('passkey not found');
    const found = mockPasskeys.find((p) => p.id === id);
    if (!found) return notFound('passkey not found');
    mockPasskeys = mockPasskeys.filter((p) => p.id !== id);
    return HttpResponse.json({ ok: true });
  }),
  http.post('/api/v1/auth/passkeys/login/begin', () =>
    HttpResponse.json({
      challenge_token: 'mock-login-challenge',
      options: { publicKey: { challenge: 'bW9jay1jaGFsbGVuZ2U', rpId: 'localhost' } },
    }),
  ),
  http.post('/api/v1/auth/passkeys/login/finish', () =>
    HttpResponse.json({
      authenticated: true,
      totp_required: false,
      admin: { id: 1, username: 'admin-ops', role: 'owner', totp_enabled: true },
      csrf_token: 'example-csrf-token-waygate',
    }),
  ),
  http.post('/api/v1/auth/passkeys/step-up/begin', () =>
    HttpResponse.json({
      challenge_token: 'mock-stepup-challenge',
      options: { publicKey: { challenge: 'bW9jay1jaGFsbGVuZ2U', rpId: 'localhost' } },
    }),
  ),
  http.post('/api/v1/auth/passkeys/step-up/finish', () => {
    const exp = new Date(Date.parse(STORY_NOW) + 600_000).toISOString();
    return HttpResponse.json({
      ok: true,
      step_up_expires_at: exp,
      elevated_until: exp,
      elevated_seconds_remaining: 600,
    });
  }),
];
