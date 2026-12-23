import { useLocation } from '@tanstack/react-router';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearCsrfToken } from '@/api/client';
import { ToastProvider } from '@/common/ui';
import { I18nProvider, LANG_STORAGE_KEY } from '@/i18n';
import { AuthProvider, BootScreen, useAuth } from '@/modules/auth';
import { SignInPage } from '@/pages/SignInPage';
import { TotpChallengePage } from '@/pages/TotpChallengePage';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';

function jsonResponse(body: unknown, status = 200, headers: Record<string, string> = {}): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json', ...headers },
  });
}

function LocationProbe() {
  const location = useLocation();
  const { status, admin, totpChallenge } = useAuth();
  return (
    <div>
      <span data-testid="location">{`${location.pathname}${location.searchStr}`}</span>
      <span data-testid="auth-status">{status}</span>
      <span data-testid="auth-user">{admin?.username ?? 'none'}</span>
      <span data-testid="has-challenge">{totpChallenge ? 'yes' : 'no'}</span>
    </div>
  );
}

function AuthTestHarness({
  initialPath = '/login',
  skipInitialBoot = true,
  initialPasskeysEnabled = false,
}: {
  initialPath?: string;
  skipInitialBoot?: boolean;
  initialPasskeysEnabled?: boolean;
}) {
  return (
    <I18nProvider initialLang="en">
      <ToastProvider>
        <AuthProvider skipInitialBoot={skipInitialBoot} initialPasskeysEnabled={initialPasskeysEnabled}>
          <TestMemoryRouter
            initialEntries={[initialPath]}
            routes={[
              { path: '/login', element: <SignInPage /> },
              { path: '/login/totp', element: <TotpChallengePage /> },
              { path: '/account', element: <div>Account Security Page</div> },
              { path: '/nodes', element: <div>Nodes Page</div> },
              { path: '/', element: <div>Overview Page</div> },
            ]}
          >
            <LocationProbe />
          </TestMemoryRouter>
        </AuthProvider>
      </ToastProvider>
    </I18nProvider>
  );
}

describe('Auth screens (S00, S01, S02)', () => {
  beforeEach(() => {
    clearCsrfToken();
    window.localStorage.removeItem(LANG_STORAGE_KEY);
    window.history.replaceState({}, '', '/');
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    clearCsrfToken();
    window.localStorage.removeItem(LANG_STORAGE_KEY);
    window.history.replaceState({}, '', '/');
  });

  it('BootScreen renders two-phase loading status and embedded health pill', () => {
    const { rerender } = render(<BootScreen status="booting" health={null} />);

    expect(screen.getByRole('main')).toHaveAttribute('id', 'main-content');
    expect(screen.getByText('Connecting to control plane…')).toBeInTheDocument();
    expect(screen.getByRole('progressbar')).toHaveAttribute('aria-valuenow', '40');
    expect(screen.queryByRole('status')).not.toBeInTheDocument();

    rerender(
      <BootScreen
        status="booting"
        health={{ status: 'ok', version: '1.4.2', commit: 'abc1234', web_embedded: true }}
      />,
    );

    expect(screen.getByText('Verifying session…')).toBeInTheDocument();
    expect(screen.getByRole('progressbar')).toHaveAttribute('aria-valuenow', '80');
    expect(screen.getByRole('status')).toHaveTextContent('Healthy · v1.4.2 · embedded');
    expect(screen.queryByText(/\/api\/v1\//)).not.toBeInTheDocument();

    rerender(
      <I18nProvider initialLang="ru">
        <BootScreen
          status="booting"
          health={{ status: 'ok', version: '1.4.2', commit: 'abc1234', web_embedded: true }}
        />
      </I18nProvider>,
    );
    expect(screen.getByText('Проверка сессии…')).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('Готов · v1.4.2 · встроенный');
  });

  it('BootScreen unreachable displays error, toggles Check wg0 checklist, and retries boot probe', async () => {
    const user = userEvent.setup({ delay: null });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/health') {
        return jsonResponse({ status: 'ok', version: '2.0.0', commit: 'deadbeef', web_embedded: false });
      }
      if (url === '/api/v1/auth/me') {
        return jsonResponse({ code: 'unauthorized', error: 'Authentication required' }, 401);
      }
      return jsonResponse({}, 404);
    });

    function BootIntegration() {
      const { status, health, bootError, retryBoot } = useAuth();
      if (status === 'unauthenticated') {
        return <div data-testid="boot-resolved">unauthenticated</div>;
      }
      return (
        <BootScreen
          status={status === 'unreachable' ? 'unreachable' : 'booting'}
          health={health}
          bootError={bootError}
          onRetry={retryBoot}
        />
      );
    }

    fetchSpy.mockImplementationOnce(async () =>
      jsonResponse({ code: 'bad_gateway', error: '503 ECONNREFUSED' }, 503),
    );

    render(
      <AuthProvider>
        <BootIntegration />
      </AuthProvider>,
    );

    await waitFor(() => {
      expect(screen.getByText('Control plane unreachable')).toBeInTheDocument();
    });
    expect(screen.getByRole('alert')).toHaveTextContent('Health check failed: 503 ECONNREFUSED');
    expect(screen.getByRole('alert')).not.toHaveTextContent('/api/v1/');

    const wgBtn = screen.getByRole('button', { name: 'Check Private Network' });
    expect(wgBtn).toHaveAttribute('aria-expanded', 'false');
    await user.click(wgBtn);
    expect(wgBtn).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByText(/confirm private\/overlay network connectivity is active/i)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /Retry Connection/i }));
    await waitFor(() => {
      expect(screen.getByTestId('boot-resolved')).toHaveTextContent('unauthenticated');
    });
  });

  it('SignInPage mounts LangSwitcher and switches copy live between EN and RU', async () => {
    const user = userEvent.setup({ delay: null });
    render(<AuthTestHarness initialPath="/login" skipInitialBoot />);

    expect(screen.getByRole('button', { name: 'Sign In' })).toBeInTheDocument();
    const ruRadio = screen.getByRole('radio', { name: /Русский|RU/i });
    await user.click(ruRadio);

    expect(screen.getByRole('button', { name: 'Войти' })).toBeInTheDocument();
    expect(screen.getByLabelText(/Имя пользователя/i)).toBeInTheDocument();

    const enRadio = screen.getByRole('radio', { name: /English|EN/i });
    await user.click(enRadio);
    expect(screen.getByRole('button', { name: 'Sign In' })).toBeInTheDocument();
  });

  it('SignInPage authenticates 1FA, omits CSRF header, renders no HealthFooter, and navigates to returnUrl', async () => {
    const user = userEvent.setup({ delay: null });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/health') {
        return jsonResponse({ status: 'ok', version: '2.0.0', commit: 'abc', web_embedded: true });
      }
      if (url === '/api/v1/auth/me') {
        return jsonResponse({ code: 'unauthorized', error: 'Auth required' }, 401);
      }
      if (url === '/api/v1/auth/login') {
        return jsonResponse({
          authenticated: true,
          totp_required: false,
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: false },
          csrf_token: 'csrf-session-token-1',
        });
      }
      return jsonResponse({}, 404);
    });

    window.history.replaceState({}, '', '/nodes?status=offline');
    render(<AuthTestHarness initialPath="/login" skipInitialBoot={false} />);

    await waitFor(() => {
      expect(screen.getByText('Sign in to continue to /nodes?status=offline')).toBeInTheDocument();
    });

    expect(screen.queryByText(/Healthy ·/)).not.toBeInTheDocument();

    await user.type(screen.getByLabelText(/Username/i), 'ops-admin');
    await user.type(screen.getByLabelText(/Password/i), 'correct-horse-battery');
    await user.click(screen.getByRole('button', { name: 'Sign In' }));

    await waitFor(() => {
      expect(screen.getByTestId('auth-status')).toHaveTextContent('authenticated');
    });

    expect(screen.getByTestId('location')).toHaveTextContent('/nodes?status=offline');
    expect(screen.getByTestId('auth-user')).toHaveTextContent('ops-admin');

    const loginCall = fetchSpy.mock.calls.find(([url]) => String(url) === '/api/v1/auth/login');
    expect(loginCall).toBeDefined();
    const init = loginCall?.[1];
    const headers = (init?.headers ?? {}) as Record<string, string>;
    expect(headers['Content-Type']).toBe('application/json');
    expect(headers['X-Waygate-CSRF']).toBeUndefined();
  });

  it('SignInPage handles 401 invalid credentials, 429 live countdown, and 503 service_busy preserving inputs', async () => {
    let attempt = 0;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      if (String(input) === '/api/v1/auth/login') {
        attempt += 1;
        if (attempt === 1) {
          return jsonResponse({ code: 'invalid_credentials', error: 'invalid username or password' }, 401);
        }
        if (attempt === 2) {
          return jsonResponse(
            { code: 'service_busy', error: 'authentication service busy, please retry' },
            503,
            { 'Retry-After': '2' },
          );
        }
        return jsonResponse({ code: 'rate_limited', error: 'too many authentication attempts' }, 429, {
          'Retry-After': '5',
        });
      }
      return jsonResponse({}, 404);
    });

    render(<AuthTestHarness initialPath="/login" skipInitialBoot />);

    const usernameInput = screen.getByLabelText(/Username/i);
    const passwordInput = screen.getByLabelText(/Password/i);
    const submitBtn = screen.getByRole('button', { name: 'Sign In' });

    fireEvent.change(usernameInput, { target: { value: 'ops-admin' } });
    fireEvent.change(passwordInput, { target: { value: 'wrong-pass-123' } });

    fireEvent.click(submitBtn);
    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('Invalid username or password');
    });
    expect(usernameInput).toHaveValue('ops-admin');

    fireEvent.click(submitBtn);
    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('Authentication service is busy');
    });
    expect(usernameInput).toHaveValue('ops-admin');
    expect(passwordInput).toHaveValue('wrong-pass-123');

    vi.useFakeTimers();
    await act(async () => {
      fireEvent.click(submitBtn);
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(screen.getByRole('alert')).toHaveTextContent('Retry in 5s');
    expect(screen.getByRole('button', { name: 'Try again in 5s' })).toBeDisabled();

    await act(async () => {
      vi.advanceTimersByTime(3000);
    });
    expect(screen.getByRole('alert')).toHaveTextContent('Retry in 2s');

    await act(async () => {
      vi.advanceTimersByTime(2000);
    });
    expect(screen.getByRole('button', { name: 'Sign In' })).toBeEnabled();
  });

  it('SignInPage -> TotpChallengePage 2FA flow stores challenge only in memory and verifies 6-digit code', async () => {
    const user = userEvent.setup({ delay: null });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/auth/login') {
        return jsonResponse({
          authenticated: false,
          totp_required: true,
          challenge_token: 'ephemeral-challenge-xyz',
        });
      }
      if (url === '/api/v1/auth/totp') {
        return jsonResponse({
          authenticated: true,
          totp_required: false,
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true },
          csrf_token: 'csrf-after-2fa',
        });
      }
      return jsonResponse({}, 404);
    });

    render(<AuthTestHarness initialPath="/login" skipInitialBoot />);

    await user.type(screen.getByLabelText(/Username/i), 'ops-admin');
    await user.type(screen.getByLabelText(/Password/i), 'correct-horse-battery');
    await user.click(screen.getByRole('button', { name: 'Sign In' }));

    await waitFor(() => {
      expect(screen.getByTestId('location')).toHaveTextContent('/login/totp');
    });
    expect(screen.getByText('Two-Factor Verification')).toBeInTheDocument();
    expect(screen.getByText('ops-admin')).toBeInTheDocument();

    const codeInput = screen.getByLabelText(/6-Digit Verification Code/i);
    expect(codeInput).toHaveAttribute('inputMode', 'numeric');

    await user.type(codeInput, '482910');
    await user.click(screen.getByRole('button', { name: 'Verify & Sign In' }));

    await waitFor(() => {
      expect(screen.getByTestId('auth-status')).toHaveTextContent('authenticated');
    });
    expect(screen.getByTestId('location')).toHaveTextContent('/');

    const totpCall = fetchSpy.mock.calls.find(([url]) => String(url) === '/api/v1/auth/totp');
    expect(JSON.parse(String(totpCall?.[1]?.body))).toEqual({
      challenge_token: 'ephemeral-challenge-xyz',
      code: '482910',
    });
  });

  it('TotpChallengePage redirects to /login immediately when totpChallenge is absent in memory', async () => {
    render(<AuthTestHarness initialPath="/login/totp" skipInitialBoot />);

    await waitFor(() => {
      expect(screen.getByTestId('location')).toHaveTextContent('/login');
    });
    expect(screen.getByRole('button', { name: 'Sign In' })).toBeInTheDocument();
  });

  it('TotpChallengePage supports recovery mode, fires warning toast, and handles 5-attempt lockout + Back to Sign In', async () => {
    const user = userEvent.setup({ delay: null });
    let totpCalls = 0;

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/auth/login') {
        return jsonResponse({
          authenticated: false,
          totp_required: true,
          challenge_token: 'ephemeral-challenge-recovery',
        });
      }
      if (url === '/api/v1/auth/totp') {
        totpCalls += 1;
        if (totpCalls <= 5) {
          return jsonResponse({ code: 'invalid_totp', error: 'invalid verification code' }, 401);
        }
        return jsonResponse({
          authenticated: true,
          totp_required: false,
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true },
          csrf_token: 'csrf-recovered',
        });
      }
      return jsonResponse({}, 404);
    });

    const firstRender = render(<AuthTestHarness initialPath="/login" skipInitialBoot />);
    await user.type(screen.getByLabelText(/Username/i), 'ops-admin');
    await user.type(screen.getByLabelText(/Password/i), 'secret-pass-123');
    await user.click(screen.getByRole('button', { name: 'Sign In' }));

    await waitFor(() => {
      expect(screen.getByTestId('location')).toHaveTextContent('/login/totp');
    });

    for (let i = 1; i <= 5; i += 1) {
      const input = screen.getByLabelText(/6-Digit Verification Code/i);
      await user.clear(input);
      await user.type(input, '111111');
      await user.click(screen.getByRole('button', { name: 'Verify & Sign In' }));
      await waitFor(() => {
        if (i < 5) {
          expect(screen.getByRole('alert')).toHaveTextContent(`${5 - i} attempt`);
        } else {
          expect(screen.getByRole('alert')).toHaveTextContent('Maximum verification attempts (5) reached');
        }
      });
    }

    expect(screen.getByRole('button', { name: 'Verify & Sign In' })).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Back to Sign In' }));
    await waitFor(() => {
      expect(screen.getByTestId('location')).toHaveTextContent('/login');
    });
    expect(screen.getByTestId('has-challenge')).toHaveTextContent('no');
    firstRender.unmount();

    render(<AuthTestHarness initialPath="/login" skipInitialBoot />);
    await user.type(screen.getByLabelText(/Username/i), 'ops-admin');
    await user.type(screen.getByLabelText(/Password/i), 'secret-pass-123');
    await user.click(screen.getByRole('button', { name: 'Sign In' }));

    await waitFor(() => {
      expect(screen.getByTestId('location')).toHaveTextContent('/login/totp');
    });

    await user.click(screen.getByRole('button', { name: 'Use a recovery code instead' }));
    const recoveryInput = screen.getByLabelText(/Recovery Code/i);
    expect(recoveryInput).toHaveAttribute('inputMode', 'text');

    await user.type(recoveryInput, 'ABCD-EFGH-IJKL-MNOP');
    await user.click(screen.getByRole('button', { name: 'Verify & Sign In' }));

    await waitFor(() => {
      expect(screen.getByTestId('auth-status')).toHaveTextContent('authenticated');
    });
    expect(screen.getByText('Signed in with recovery code')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Account Security' }));
    expect(screen.getByTestId('location')).toHaveTextContent('/account?tab=security');
  });

  it('SignInPage enforces accessible validation, landmarks, and allows pasting into password input', async () => {
    const user = userEvent.setup({ delay: null });
    render(<AuthTestHarness initialPath="/login" skipInitialBoot />);

    expect(screen.getByRole('main')).toHaveAttribute('id', 'main-content');

    await user.click(screen.getByRole('button', { name: 'Sign In' }));
    expect(screen.getByLabelText(/Username/i)).toHaveAttribute('aria-invalid', 'true');
    expect(screen.getByLabelText(/Password/i)).toHaveAttribute('aria-invalid', 'true');
    expect(screen.getAllByRole('alert')).toHaveLength(2);

    const passwordInput = screen.getByLabelText(/Password/i);
    await user.click(passwordInput);
    await user.paste('pasted-strong-passphrase-2026');
    expect(passwordInput).toHaveValue('pasted-strong-passphrase-2026');
  });

  it('TotpChallengePage locks verification on 401 invalid_challenge (expired challenge)', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/auth/login') {
        return jsonResponse({
          authenticated: false,
          totp_required: true,
          challenge_token: 'expired-challenge-token',
        });
      }
      if (url === '/api/v1/auth/totp') {
        return jsonResponse(
          { code: 'invalid_challenge', error: 'login challenge is invalid or expired' },
          401,
        );
      }
      return jsonResponse({}, 404);
    });

    render(<AuthTestHarness initialPath="/login" skipInitialBoot />);
    await user.type(screen.getByLabelText(/Username/i), 'ops-admin');
    await user.type(screen.getByLabelText(/Password/i), 'correct-horse-battery');
    await user.click(screen.getByRole('button', { name: 'Sign In' }));

    await waitFor(() => {
      expect(screen.getByTestId('location')).toHaveTextContent('/login/totp');
    });

    await user.type(screen.getByLabelText(/6-Digit Verification Code/i), '123456');
    await user.click(screen.getByRole('button', { name: 'Verify & Sign In' }));

    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('Login challenge is invalid or expired');
    });
    expect(screen.getByRole('button', { name: 'Verify & Sign In' })).toBeDisabled();
  });

  it('guards SignInPage and TotpChallengePage against same-tick double-submit race', async () => {
    let resolveLogin: ((res: Response) => void) | null = null;
    let resolveTotp: ((res: Response) => void) | null = null;
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
      const url = String(input);
      if (url === '/api/v1/auth/login') {
        return new Promise<Response>((resolve) => {
          resolveLogin = resolve;
        });
      }
      if (url === '/api/v1/auth/totp') {
        return new Promise<Response>((resolve) => {
          resolveTotp = resolve;
        });
      }
      return Promise.resolve(jsonResponse({}, 404));
    });

    render(<AuthTestHarness initialPath="/login" skipInitialBoot />);

    fireEvent.change(screen.getByLabelText(/Username/i), { target: { value: 'ops-admin' } });
    fireEvent.change(screen.getByLabelText(/Password/i), { target: { value: 'correct-horse-battery' } });

    const loginForm = screen.getByRole('button', { name: 'Sign In' }).closest('form')!;
    act(() => {
      fireEvent.submit(loginForm);
      fireEvent.submit(loginForm);
    });

    const loginCalls = fetchSpy.mock.calls.filter(([url]) => String(url) === '/api/v1/auth/login');
    expect(loginCalls).toHaveLength(1);

    await act(async () => {
      resolveLogin?.(
        jsonResponse({
          authenticated: false,
          totp_required: true,
          challenge_token: 'race-challenge-token',
        }),
      );
    });

    await waitFor(() => {
      expect(screen.getByTestId('location')).toHaveTextContent('/login/totp');
    });

    fireEvent.change(screen.getByLabelText(/6-Digit Verification Code/i), { target: { value: '482910' } });
    const totpForm = screen.getByRole('button', { name: 'Verify & Sign In' }).closest('form')!;
    act(() => {
      fireEvent.submit(totpForm);
      fireEvent.submit(totpForm);
    });

    const totpCalls = fetchSpy.mock.calls.filter(([url]) => String(url) === '/api/v1/auth/totp');
    expect(totpCalls).toHaveLength(1);

    await act(async () => {
      resolveTotp?.(
        jsonResponse({
          authenticated: true,
          totp_required: false,
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true },
          csrf_token: 'csrf-race-ok',
        }),
      );
    });

    await waitFor(() => {
      expect(screen.getByTestId('auth-status')).toHaveTextContent('authenticated');
    });
  });

  it('TotpChallengePage pastes whitespace-padded 6-digit TOTP codes without truncation', async () => {
    const user = userEvent.setup({ delay: null });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/auth/login') {
        return jsonResponse({
          authenticated: false,
          totp_required: true,
          challenge_token: 'paste-challenge-token',
        });
      }
      if (url === '/api/v1/auth/totp') {
        return jsonResponse({
          authenticated: true,
          totp_required: false,
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true },
          csrf_token: 'csrf-pasted',
        });
      }
      return jsonResponse({}, 404);
    });

    render(<AuthTestHarness initialPath="/login" skipInitialBoot />);
    await user.type(screen.getByLabelText(/Username/i), 'ops-admin');
    await user.type(screen.getByLabelText(/Password/i), 'correct-horse-battery');
    await user.click(screen.getByRole('button', { name: 'Sign In' }));

    await waitFor(() => {
      expect(screen.getByTestId('location')).toHaveTextContent('/login/totp');
    });

    const codeInput = screen.getByLabelText(/6-Digit Verification Code/i);
    await user.click(codeInput);
    await user.paste(' 482910 ');
    expect(codeInput).toHaveValue('482910');

    await user.click(screen.getByRole('button', { name: 'Verify & Sign In' }));

    await waitFor(() => {
      expect(screen.getByTestId('auth-status')).toHaveTextContent('authenticated');
    });

    const totpCall = fetchSpy.mock.calls.find(([url]) => String(url) === '/api/v1/auth/totp');
    expect(JSON.parse(String(totpCall?.[1]?.body))).toEqual({
      challenge_token: 'paste-challenge-token',
      code: '482910',
    });
  });

  it('SignInPage displays passkey divider below password form in EN and RU', async () => {
    const user = userEvent.setup({ delay: null });
    const pkcDesc = Object.getOwnPropertyDescriptor(window, 'PublicKeyCredential');
    const credsDesc = Object.getOwnPropertyDescriptor(navigator, 'credentials');
    Object.defineProperty(window, 'PublicKeyCredential', { value: class MockPKC {}, configurable: true });
    Object.defineProperty(navigator, 'credentials', {
      value: { create: vi.fn(), get: vi.fn() },
      configurable: true,
    });

    try {
      render(<AuthTestHarness initialPath="/login" skipInitialBoot initialPasskeysEnabled />);

      const signInBtn = screen.getByRole('button', { name: 'Sign In' });
      const divider = screen.getByText('or use passkey');
      const passkeyBtn = screen.getByRole('button', { name: 'Sign in with Passkey' });

      expect(signInBtn.compareDocumentPosition(divider) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
      expect(divider.compareDocumentPosition(passkeyBtn) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

      await user.click(screen.getByRole('radio', { name: /Русский|RU/i }));
      expect(screen.getByText('или войдите по ключу')).toBeInTheDocument();
      expect(screen.queryByText('или введите пароль')).not.toBeInTheDocument();
    } finally {
      if (pkcDesc) {
        Object.defineProperty(window, 'PublicKeyCredential', pkcDesc);
      } else {
        delete (window as unknown as { PublicKeyCredential?: unknown }).PublicKeyCredential;
      }
      if (credsDesc) {
        Object.defineProperty(navigator, 'credentials', credsDesc);
      } else {
        delete (navigator as unknown as { credentials?: unknown }).credentials;
      }
    }
  });
});
