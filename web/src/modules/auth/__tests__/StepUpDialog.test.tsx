import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError, configureApiClient, openapiClient, setCsrfToken, unwrapOpenApi } from '@/api/client';
import { I18nProvider } from '@/i18n';
import { nodesApi } from '@/modules/nodes';
import { AuthProvider, useAuth } from '../hooks/AuthContext';
import { StepUpDialog } from '../ui/StepUpDialog';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('StepUpDialog & openapiClient step-up retry', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    configureApiClient({});
    setCsrfToken(null);
  });

  it('validates empty fields and submits password + 2FA recovery code', async () => {
    const user = userEvent.setup({ delay: null });
    const onVerify = vi.fn(async () => ({
      ok: true,
      step_up_expires_at: '2026-12-22T03:30:00Z',
      elevated_until: '2026-12-22T03:30:00Z',
      elevated_seconds_remaining: 600,
    }));
    const onSuccess = vi.fn();
    const onCancel = vi.fn();

    render(
      <I18nProvider>
        <StepUpDialog
          open
          requiresTotp
          username="admin"
          onVerify={onVerify}
          onSuccess={onSuccess}
          onCancel={onCancel}
        />
      </I18nProvider>,
    );

    await user.click(screen.getByRole('button', { name: /Verify & Continue/i }));
    expect(await screen.findByText(/Enter your password/i)).toBeInTheDocument();
    expect(screen.getByText(/Enter your 2FA verification code/i)).toBeInTheDocument();
    expect(onVerify).not.toHaveBeenCalled();

    await user.type(screen.getByLabelText(/Current Password/i), 'StrongPass!1234');
    await user.type(screen.getByLabelText(/2FA Code or Recovery Code/i), 'ABCD-EFGH-IJKL-MNOP');
    await user.click(screen.getByRole('button', { name: /Verify & Continue/i }));

    await waitFor(() =>
      expect(onVerify).toHaveBeenCalledWith({
        password: 'StrongPass!1234',
        totp_code: 'ABCD-EFGH-IJKL-MNOP',
      }),
    );
    expect(onSuccess).toHaveBeenCalledWith('2026-12-22T03:30:00Z');
  });

  it('shows inline error on invalid credentials and allows cancellation', async () => {
    const user = userEvent.setup({ delay: null });
    const onCancel = vi.fn();
    const onVerify = vi.fn(async () => {
      throw new ApiError({
        status: 400,
        code: 'invalid_credentials',
        error: 'invalid current password',
      });
    });

    render(
      <I18nProvider>
        <StepUpDialog
          open
          requiresTotp={false}
          username="admin"
          onVerify={onVerify}
          onSuccess={vi.fn()}
          onCancel={onCancel}
        />
      </I18nProvider>,
    );

    await user.type(screen.getByLabelText(/Current Password/i), 'wrong-pass');
    await user.click(screen.getByRole('button', { name: /Verify & Continue/i }));
    expect(await screen.findByText(/Invalid current password/i)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onCancel).toHaveBeenCalledTimes(1);
  });

  it('retries POST /nodes/{id}/config/reveal-secrets transparently after step-up succeeds', async () => {
    setCsrfToken('csrf-test-token');
    const stepUpPrompt = vi.fn(async () => true);
    configureApiClient({ onStepUpRequired: stepUpPrompt });

    let attempt = 0;
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      expect(url).toBe('/api/v1/nodes/7/config/reveal-secrets');
      expect(init?.method).toBe('POST');
      attempt += 1;
      if (attempt === 1) {
        return jsonResponse(
          { code: 'step_up_required', error: 'step-up verification required for this operation' },
          403,
        );
      }
      return jsonResponse({
        node_id: 7,
        core_type: 'xray',
        config_mode: 'managed',
        core_config: {},
        rendered_config: '{"privateKey":"revealed"}',
        secrets_masked: false,
      });
    });

    const snapshot = await nodesApi.getConfig(7, true);
    expect(stepUpPrompt).toHaveBeenCalledTimes(1);
    expect(fetchSpy).toHaveBeenCalledTimes(2);
    expect(snapshot.secrets_masked).toBe(false);
    expect(snapshot.rendered_config).toContain('revealed');
  });

  it('throws step_up_required without retrying when operator cancels step-up prompt', async () => {
    setCsrfToken('csrf-test-token');
    const stepUpPrompt = vi.fn(async () => false);
    configureApiClient({ onStepUpRequired: stepUpPrompt });

    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      jsonResponse(
        { code: 'step_up_required', error: 'step-up verification required for this operation' },
        403,
      ),
    );

    await expect(
      unwrapOpenApi(
        openapiClient.POST('/api/v1/admins', { body: { username: 'op2', password: 'StrongPassword!123' } }),
      ),
    ).rejects.toMatchObject({
      status: 403,
      code: 'step_up_required',
    });
    expect(stepUpPrompt).toHaveBeenCalledTimes(1);
  });

  it('lazy-loads StepUpDialog inside AuthProvider on step_up_required and retries after verification', async () => {
    const user = userEvent.setup({ delay: null });
    let revealAttempts = 0;

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url === '/api/v1/health') {
        return jsonResponse({ status: 'ok', version: '2.0.0' });
      }
      if (url === '/api/v1/auth/me') {
        return jsonResponse({
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: false },
          csrf_token: 'csrf-auth-provider',
        });
      }
      if (url === '/api/v1/auth/step-up') {
        return jsonResponse({ ok: true, step_up_expires_at: '2026-12-22T03:30:00Z' });
      }
      if (url === '/api/v1/nodes/7/config/reveal-secrets') {
        revealAttempts += 1;
        if (revealAttempts === 1) {
          return jsonResponse(
            { code: 'step_up_required', error: 'step-up verification required for this operation' },
            403,
          );
        }
        return jsonResponse({
          node_id: 7,
          core_type: 'xray',
          config_mode: 'managed',
          core_config: {},
          rendered_config: '{"privateKey":"revealed-via-lazy"}',
          secrets_masked: false,
        });
      }
      return jsonResponse({});
    });

    function StatusIndicator() {
      const { status } = useAuth();
      return <div data-testid="auth-boot-status">{status}</div>;
    }

    render(
      <I18nProvider>
        <AuthProvider>
          <StatusIndicator />
        </AuthProvider>
      </I18nProvider>,
    );

    await waitFor(() => expect(screen.getByTestId('auth-boot-status')).toHaveTextContent('authenticated'));

    const pendingReveal = nodesApi.getConfig(7, true);
    expect(await screen.findByRole('heading', { name: /Confirm Operator Identity/i })).toBeInTheDocument();

    await user.type(screen.getByLabelText(/Current Password/i), 'test-pass-phrase');
    await user.click(screen.getByRole('button', { name: /Verify & Continue/i }));

    const snapshot = await pendingReveal;
    expect(revealAttempts).toBe(2);
    expect(snapshot.rendered_config).toContain('revealed-via-lazy');
  });
});
