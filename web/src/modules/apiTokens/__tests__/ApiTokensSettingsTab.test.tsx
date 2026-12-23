import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { AuthProvider } from '@/modules/auth';
import { ApiTokensSettingsTab } from '../ui/ApiTokensSettingsTab';

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function renderTab(role: 'owner' | 'operator' | 'viewer' = 'owner') {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, gcTime: 0 },
      mutations: { retry: false },
    },
  });
  return render(
    <I18nProvider>
      <QueryClientProvider client={queryClient}>
        <ToastProvider>
          <AuthProvider
            skipInitialBoot
            initialAdmin={{ id: 1, username: 'admin-ops', role, totp_enabled: true }}
          >
            <ApiTokensSettingsTab />
          </AuthProvider>
        </ToastProvider>
      </QueryClientProvider>
    </I18nProvider>,
  );
}

describe('ApiTokensSettingsTab', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('hides token management from non-owners', () => {
    renderTab('operator');
    expect(screen.getByText('Owner role required')).toBeVisible();
  });

  it('creates a scoped API token, reveals it once with ack checkbox, and revokes a token', async () => {
    const user = userEvent.setup({ delay: null });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      const method = init?.method ?? 'GET';
      if (url.endsWith('/api/v1/api-tokens') && method === 'GET') {
        return jsonResponse({
          items: [
            {
              id: 7,
              admin_id: 1,
              name: 'existing-ci',
              token_prefix: 'wg_pat_ex07',
              role: 'operator',
              scopes: ['read:nodes'],
              allowed_cidrs: ['198.51.100.0/24'],
              created_at: '2026-12-01T00:00:00Z',
              last_used_at: null,
              expires_at: null,
              revoked_at: null,
            },
          ],
        });
      }
      if (url.endsWith('/api/v1/api-tokens') && method === 'POST') {
        const body = JSON.parse(String(init?.body ?? '{}')) as {
          name: string;
          role?: string;
          scopes: string[];
          allowed_cidrs?: string[];
          expires_in_days?: number;
        };
        expect(body.name).toBe('deploy-bot');
        expect(body.role).toBe('viewer');
        expect(body.allowed_cidrs).toEqual(['198.51.100.10/32']);
        expect(body.expires_in_days).toBe(90);
        return jsonResponse(
          {
            api_token: {
              id: 8,
              admin_id: 1,
              name: 'deploy-bot',
              token_prefix: 'wg_pat_dep08',
              role: body.role ?? 'viewer',
              scopes: body.scopes,
              allowed_cidrs: body.allowed_cidrs ?? [],
              created_at: '2026-12-02T00:00:00Z',
              last_used_at: null,
              expires_at: '2027-03-02T00:00:00Z',
              revoked_at: null,
            },
            token: 'wg_pat_dep08_EXAMPLE_TEST_VALUE_ONLY',
          },
          201,
        );
      }
      if (url.endsWith('/api/v1/api-tokens/7') && method === 'DELETE') {
        return jsonResponse({ ok: true });
      }
      return jsonResponse({}, 404);
    });

    renderTab('owner');
    expect(await screen.findByText('existing-ci')).toBeVisible();

    await user.click(screen.getByRole('button', { name: 'Create Token' }));
    await user.type(screen.getByLabelText(/Token Name/i), 'deploy-bot');
    await user.type(screen.getByLabelText(/Allowed IP \/ CIDR List/i), '198.51.100.10/32');
    await user.click(screen.getByRole('button', { name: 'Generate Token' }));

    expect(await screen.findByTestId('revealed-api-token')).toHaveTextContent(
      'wg_pat_dep08_EXAMPLE_TEST_VALUE_ONLY',
    );
    const doneBtn = screen.getByRole('button', { name: 'Done' });
    expect(doneBtn).toBeDisabled();
    await user.click(screen.getByLabelText(/I have copied and stored this API token securely/i));
    expect(doneBtn).toBeEnabled();
    await user.click(doneBtn);

    await user.click(screen.getByRole('button', { name: 'Revoke API token existing-ci' }));
    await user.click(screen.getByRole('button', { name: 'Revoke Token' }));

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        expect.stringContaining('/api/v1/api-tokens/7'),
        expect.objectContaining({ method: 'DELETE' }),
      );
    });
  });

  it('rejects invalid CIDR ranges before calling the backend', async () => {
    const user = userEvent.setup({ delay: null });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(jsonResponse({ items: [] }));

    renderTab('owner');
    await screen.findByText('No API tokens issued');
    await user.click(screen.getAllByRole('button', { name: 'Create Token' })[0]!);
    await user.type(screen.getByLabelText(/Token Name/i), 'bad-cidr-bot');
    await user.type(screen.getByLabelText(/Allowed IP \/ CIDR List/i), 'not-an-ip');
    await user.click(screen.getByRole('button', { name: 'Generate Token' }));

    expect(await screen.findByText('Enter valid IPv4/IPv6 addresses or non-/0 CIDR ranges.')).toBeVisible();
    expect(fetchSpy).toHaveBeenCalledTimes(1);
  });

  it('requires explicit confirmation before creating a non-expiring token and allows submitting once checked', async () => {
    const user = userEvent.setup({ delay: null });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      const method = init?.method ?? 'GET';
      if (url.endsWith('/api/v1/api-tokens') && method === 'GET') {
        return jsonResponse({ items: [] });
      }
      if (url.endsWith('/api/v1/api-tokens') && method === 'POST') {
        const body = JSON.parse(String(init?.body ?? '{}')) as {
          name: string;
          role: string;
          scopes: string[];
          expires_in_days?: number;
        };
        expect(body.name).toBe('long-lived-bot');
        expect(body.role).toBe('viewer');
        expect(body.expires_in_days).toBeUndefined();
        return jsonResponse(
          {
            api_token: {
              id: 9,
              admin_id: 1,
              name: 'long-lived-bot',
              token_prefix: 'wg_pat_ll09',
              role: body.role,
              scopes: body.scopes,
              allowed_cidrs: [],
              created_at: '2026-12-02T00:00:00Z',
              last_used_at: null,
              expires_at: null,
              revoked_at: null,
            },
            token: 'wg_pat_ll09_EXAMPLE_TEST_VALUE_ONLY',
          },
          201,
        );
      }
      return jsonResponse({}, 404);
    });

    renderTab('owner');
    await screen.findByText('No API tokens issued');
    await user.click(screen.getAllByRole('button', { name: 'Create Token' })[0]!);
    await user.type(screen.getByLabelText(/Token Name/i), 'long-lived-bot');

    await user.click(screen.getByRole('combobox', { name: /Expiration/i }));
    await user.click(await screen.findByRole('option', { name: 'No expiration' }));

    await user.click(screen.getByRole('button', { name: 'Generate Token' }));
    expect(await screen.findByText('Confirm that you want to create a non-expiring token.')).toBeVisible();
    expect(fetchSpy).toHaveBeenCalledTimes(1);

    await user.click(screen.getByLabelText(/I understand this token will not expire automatically/i));
    await user.click(screen.getByRole('button', { name: 'Generate Token' }));
    expect(await screen.findByTestId('revealed-api-token')).toHaveTextContent(
      'wg_pat_ll09_EXAMPLE_TEST_VALUE_ONLY',
    );
  });
});
