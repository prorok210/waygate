import { useEffect } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { toSafeSvgDataUrl } from '@/modules/account';
import { AuthProvider, useAuth } from '@/modules/auth';
import { AccountPage } from '@/pages/AccountPage';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';

function AuthTestHarness({
  initialAdmin,
  initialCsrf = 'csrf-initial-1',
  onAuthSnapshot,
}: {
  initialAdmin: Schemas['AdminIdentity'];
  initialCsrf?: string;
  onAuthSnapshot?: (snap: {
    admin: Schemas['AdminIdentity'] | null;
    csrfToken: string | null;
    status: string;
  }) => void;
}) {
  const { setSession, admin, csrfToken, status } = useAuth();

  useEffect(() => {
    setSession(initialAdmin, initialCsrf);
  }, [initialAdmin, initialCsrf, setSession]);

  useEffect(() => {
    onAuthSnapshot?.({ admin, csrfToken, status });
  }, [admin, csrfToken, status, onAuthSnapshot]);

  return null;
}

function renderAccountPage(options?: {
  initialEntry?: string;
  admin?: Schemas['AdminIdentity'];
  initialCsrf?: string;
  onAuthSnapshot?: (snap: {
    admin: Schemas['AdminIdentity'] | null;
    csrfToken: string | null;
    status: string;
  }) => void;
}) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, gcTime: 0 },
      mutations: { retry: false },
    },
  });

  const admin: Schemas['AdminIdentity'] = options?.admin ?? {
    id: 1,
    username: 'ops-admin',
    role: 'owner',
    totp_enabled: false,
  };

  return render(
    <I18nProvider>
      <QueryClientProvider client={queryClient}>
        <ToastProvider>
          <AuthProvider skipInitialBoot>
            <AuthTestHarness
              initialAdmin={admin}
              initialCsrf={options?.initialCsrf}
              onAuthSnapshot={options?.onAuthSnapshot}
            />
            <TestMemoryRouter
              initialEntries={[options?.initialEntry ?? '/account']}
              routes={[{ path: '/account', element: <AccountPage /> }]}
            />
          </AuthProvider>
        </ToastProvider>
      </QueryClientProvider>
    </I18nProvider>,
  );
}

function jsonResponse(body: unknown, status = 200, headers?: Record<string, string>) {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      'Content-Type': 'application/json',
      ...headers,
    },
  });
}

describe('AccountPage (S15)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('defaults to security tab and supports keyboard tab navigation via common Tabs', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/auth/passkeys')) {
        return jsonResponse({ items: [] });
      }
      return jsonResponse({
        items: [
          {
            id: 101,
            current: true,
            user_agent: 'WaygateTestBrowser/1.0',
            created_at: '2026-12-01T00:00:00Z',
            last_seen_at: '2026-12-01T00:10:00Z',
            expires_at: '2026-12-02T00:00:00Z',
          },
        ],
      });
    });

    renderAccountPage();

    const tablist = screen.getByRole('tablist', { name: 'Account security sections' });
    expect(tablist).toBeInTheDocument();

    const securityTab = screen.getByRole('tab', { name: 'Password & 2FA' });
    const sessionsTab = screen.getByRole('tab', { name: 'Active Sessions' });
    expect(securityTab).toHaveAttribute('aria-selected', 'true');
    expect(sessionsTab).toHaveAttribute('aria-selected', 'false');
    expect(screen.getByRole('tabpanel')).toBeInTheDocument();

    securityTab.focus();
    await user.keyboard('{ArrowRight}');

    await waitFor(() => {
      expect(sessionsTab).toHaveAttribute('aria-selected', 'true');
      expect(sessionsTab).toHaveFocus();
      expect(screen.getAllByText('WaygateTestBrowser/1.0').length).toBeGreaterThan(0);
    });

    await user.keyboard('{ArrowLeft}');
    await waitFor(() => {
      expect(securityTab).toHaveAttribute('aria-selected', 'true');
      expect(securityTab).toHaveFocus();
    });
  });

  it('prompts dirty guard dialog when switching tabs with unsaved password input', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(jsonResponse({ items: [] }));

    renderAccountPage();

    const currentInput = screen.getByLabelText(/Current Password/i);
    await user.type(currentInput, 'current-secret-1234');

    await user.click(screen.getByRole('tab', { name: 'Active Sessions' }));
    expect(screen.getByText('Unsaved Password Changes')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Keep Editing' }));
    expect(screen.getByRole('tab', { name: 'Password & 2FA' })).toHaveAttribute('aria-selected', 'true');

    await user.click(screen.getByRole('tab', { name: 'Active Sessions' }));
    await user.click(screen.getByRole('button', { name: 'Discard & Switch' }));
    expect(screen.getByRole('tab', { name: 'Active Sessions' })).toHaveAttribute('aria-selected', 'true');
  });

  it('validates password strength, conditionally renders totp_code, and syncs CSRF on change-password', async () => {
    const user = userEvent.setup({ delay: null });
    let latestSnap: {
      admin: Schemas['AdminIdentity'] | null;
      csrfToken: string | null;
      status: string;
    } | null = null;

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/auth/change-password')) {
        return jsonResponse({ ok: true, csrf_token: 'csrf-rotated-pw-999' });
      }
      return jsonResponse({ items: [] });
    });

    const { rerender } = renderAccountPage({
      admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: false },
      onAuthSnapshot: (snap) => {
        latestSnap = snap;
      },
    });

    expect(screen.queryByLabelText(/Current TOTP or Recovery Code/i)).not.toBeInTheDocument();

    await user.type(screen.getByLabelText(/^Current Password/i), 'old-password-12345');
    await user.type(screen.getByLabelText(/^New Password/i), 'пароль');
    await user.type(screen.getByLabelText(/^Confirm New Password/i), 'mismatch');
    await user.click(screen.getByRole('button', { name: /Update Password/i }));

    // 'пароль' is 12 UTF-8 bytes but only 6 Unicode code points — must fail min-12-characters rule matching backend
    expect(
      screen.getByText(/Password must be at least 12 characters \(currently 6\)\./i),
    ).toBeInTheDocument();
    expect(screen.getByText(/Passwords do not match/i)).toBeInTheDocument();
    expect(fetchSpy).not.toHaveBeenCalledWith('/api/v1/auth/change-password', expect.anything());

    await user.clear(screen.getByLabelText(/^New Password/i));
    await user.type(screen.getByLabelText(/^New Password/i), 'strong-new-password-2026');
    await user.clear(screen.getByLabelText(/^Confirm New Password/i));
    await user.type(screen.getByLabelText(/^Confirm New Password/i), 'strong-new-password-2026');
    await user.click(screen.getByRole('button', { name: /Update Password/i }));

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/auth/change-password',
        expect.objectContaining({
          method: 'POST',
          body: JSON.stringify({
            current_password: 'old-password-12345',
            new_password: 'strong-new-password-2026',
          }),
        }),
      );
    });

    await waitFor(() => {
      expect(latestSnap?.csrfToken).toBe('csrf-rotated-pw-999');
    });

    rerender(<div />);
  });

  it('handles TOTP setup QR safely, syncs admin.totp_enabled + CSRF, and enforces blocking 8 recovery codes dialog', async () => {
    const user = userEvent.setup({ delay: null });
    let latestSnap: {
      admin: Schemas['AdminIdentity'] | null;
      csrfToken: string | null;
      status: string;
    } | null = null;

    const recoveryCodes = [
      'AAAA-1111-BBBB-2222',
      'CCCC-3333-DDDD-4444',
      'EEEE-5555-FFFF-6666',
      'GGGG-7777-HHHH-8888',
      'JJJJ-9999-KKKK-0000',
      'LLLL-1234-MMMM-5678',
      'NNNN-2345-PPPP-6789',
      'QQQQ-3456-RRRR-7890',
    ];

    const writeTextSpy = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText: writeTextSpy },
    });

    const createObjectUrlSpy = vi.fn().mockReturnValue('blob:mock-recovery');
    const revokeObjectUrlSpy = vi.fn();
    const origCreate = URL.createObjectURL;
    const origRevoke = URL.revokeObjectURL;
    URL.createObjectURL = createObjectUrlSpy;
    URL.revokeObjectURL = revokeObjectUrlSpy;
    const anchorClickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});

    try {
      vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
        const url = typeof input === 'string' ? input : input.toString();
        if (url.endsWith('/api/v1/auth/totp/setup')) {
          return jsonResponse({
            secret: 'JBSWY3DPEHPK3PXP',
            otpauth_uri: 'otpauth://totp/Waygate:ops-admin?secret=JBSWY3DPEHPK3PXP&issuer=Waygate',
            qr_svg:
              '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10"/></svg>',
          });
        }
        if (url.endsWith('/api/v1/auth/totp/enable')) {
          return jsonResponse({
            totp_enabled: true,
            recovery_codes: recoveryCodes,
            csrf_token: 'csrf-after-totp-enable',
          });
        }
        return jsonResponse({ items: [] });
      });

      renderAccountPage({
        admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: false },
        onAuthSnapshot: (snap) => {
          latestSnap = snap;
        },
      });

      await user.click(screen.getByRole('button', { name: /Set Up 2FA/i }));

      const qrImg = await screen.findByAltText('TOTP enrollment QR code');
      expect(qrImg.getAttribute('src')).toMatch(/^data:image\/svg\+xml;charset=utf-8,/);
      expect(qrImg.parentElement?.className).toContain('bg-white');
      expect(screen.getByText('JBSWY3DPEHPK3PXP')).toBeInTheDocument();

      await user.type(screen.getByLabelText(/Verification Code/i), '654321');
      await user.click(screen.getByRole('button', { name: 'Enable 2FA' }));

      const dialog = await screen.findByRole('alertdialog', { name: 'Save Your Recovery Codes' });
      expect(within(dialog).getByText('Save Your Recovery Codes')).toBeInTheDocument();
      for (const code of recoveryCodes) {
        expect(within(dialog).getByText(code)).toBeInTheDocument();
      }

      await waitFor(() => {
        expect(latestSnap?.admin?.totp_enabled).toBe(true);
        expect(latestSnap?.csrfToken).toBe('csrf-after-totp-enable');
      });

      // Cannot dismiss via Escape, Close, or Cancel before checking acknowledgment and clicking Done
      const doneButton = within(dialog).getByRole('button', { name: 'Done' });
      expect(doneButton).toBeDisabled();

      await user.keyboard('{Escape}');
      expect(screen.getByRole('alertdialog')).toBeInTheDocument();

      // Recovery-codes modal hides Close X and Cancel until the acknowledgement checkbox is checked
      expect(within(dialog).queryByRole('button', { name: 'Close dialog' })).not.toBeInTheDocument();
      expect(within(dialog).queryByRole('button', { name: 'Cancel' })).not.toBeInTheDocument();

      await user.click(within(dialog).getByRole('button', { name: 'Copy All' }));
      expect(writeTextSpy).toHaveBeenCalledWith(recoveryCodes.join('\n'));

      await user.click(within(dialog).getByRole('button', { name: /Download waygate-recovery-codes\.txt/i }));
      expect(createObjectUrlSpy).toHaveBeenCalledTimes(1);
      expect(anchorClickSpy).toHaveBeenCalledTimes(1);
      expect(revokeObjectUrlSpy).toHaveBeenCalledWith('blob:mock-recovery');

      await user.click(within(dialog).getByRole('checkbox'));
      expect(doneButton).toBeEnabled();
      await user.click(doneButton);

      await waitFor(() => {
        expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
      });
    } finally {
      URL.createObjectURL = origCreate;
      URL.revokeObjectURL = origRevoke;
    }
  });

  it('keeps disable 2FA dialog open on 400 error and syncs AuthContext on 200', async () => {
    const user = userEvent.setup({ delay: null });
    let latestSnap: {
      admin: Schemas['AdminIdentity'] | null;
      csrfToken: string | null;
      status: string;
    } | null = null;
    let attempt = 0;

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/auth/totp/disable')) {
        attempt += 1;
        if (attempt === 1) {
          return jsonResponse({ code: 'invalid_credentials', error: 'invalid current password' }, 400);
        }
        return jsonResponse({ totp_enabled: false, csrf_token: 'csrf-after-totp-disable' });
      }
      return jsonResponse({ items: [] });
    });

    renderAccountPage({
      admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true },
      onAuthSnapshot: (snap) => {
        latestSnap = snap;
      },
    });

    expect(screen.getByLabelText(/Current TOTP or Recovery Code/i)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Disable 2FA' }));
    const dialog = await screen.findByRole('alertdialog', {
      name: 'Disable Two-Factor Authentication',
    });

    await user.type(within(dialog).getByLabelText(/Current Password/i), 'wrong-password');
    await user.type(within(dialog).getByLabelText(/Authenticator or Recovery Code/i), '123456');
    await user.click(within(dialog).getByRole('button', { name: 'Disable 2FA' }));

    expect(await within(dialog).findByText('invalid current password')).toBeInTheDocument();
    expect(screen.getByRole('alertdialog')).toBeInTheDocument();

    await user.clear(within(dialog).getByLabelText(/Current Password/i));
    await user.type(within(dialog).getByLabelText(/Current Password/i), 'correct-password');
    await user.click(within(dialog).getByRole('button', { name: 'Disable 2FA' }));

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenLastCalledWith(
        '/api/v1/auth/totp/disable',
        expect.objectContaining({
          body: JSON.stringify({ password: 'correct-password', code: '123456' }),
        }),
      );
      expect(latestSnap?.admin?.totp_enabled).toBe(false);
      expect(latestSnap?.csrfToken).toBe('csrf-after-totp-disable');
    });
  });

  it('lists active sessions, guards current session, revokes single session with string ID, and revokes others', async () => {
    const user = userEvent.setup({ delay: null });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/auth/sessions') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          items: [
            {
              id: 10,
              current: true,
              user_agent: 'CurrentBrowser/2.0',
              created_at: '2026-12-01T00:00:00Z',
              last_seen_at: '2026-12-01T00:10:00Z',
              expires_at: '2026-12-02T00:00:00Z',
            },
            {
              id: 42,
              current: false,
              user_agent: 'OtherDevice/1.0',
              created_at: '2026-11-30T12:00:00Z',
              last_seen_at: '2026-11-30T14:00:00Z',
              expires_at: '2026-12-01T12:00:00Z',
            },
          ],
        });
      }
      if (url.endsWith('/api/v1/auth/sessions/42') && init?.method === 'DELETE') {
        return jsonResponse({ ok: true });
      }
      if (url.endsWith('/api/v1/auth/sessions/revoke-others') && init?.method === 'POST') {
        return jsonResponse({ revoked: 1 });
      }
      return jsonResponse({ ok: true });
    });

    renderAccountPage({ initialEntry: '/account?tab=sessions' });

    await waitFor(() => {
      expect(screen.getAllByText('CurrentBrowser/2.0').length).toBeGreaterThan(0);
    });

    const currentButtons = screen.getAllByRole('button', { name: 'Current session' });
    expect(currentButtons[0]).toBeDisabled();

    const revokeButtons = screen.getAllByRole('button', { name: 'Revoke session 42' });
    await user.click(revokeButtons[0]!);

    const singleDialog = await screen.findByRole('alertdialog');
    await user.click(within(singleDialog).getByRole('button', { name: 'Revoke Session' }));

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/auth/sessions/42',
        expect.objectContaining({ method: 'DELETE' }),
      );
    });

    await user.click(screen.getByRole('button', { name: 'Revoke All Other Sessions' }));
    const othersDialog = await screen.findByRole('alertdialog');
    await user.click(within(othersDialog).getByRole('button', { name: 'Revoke Other Sessions' }));

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/auth/sessions/revoke-others',
        expect.objectContaining({ method: 'POST' }),
      );
    });
  });

  it('counts down 429 Retry-After to 0 and clears the badge instead of reverting to initial value', async () => {
    vi.useFakeTimers();
    try {
      vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
        const url = typeof input === 'string' ? input : input.toString();
        if (url.endsWith('/api/v1/auth/change-password')) {
          return jsonResponse({ code: 'rate_limited', error: 'too many password attempts' }, 429, {
            'Retry-After': '3',
          });
        }
        return jsonResponse({ items: [] });
      });

      renderAccountPage({
        admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: false },
      });

      fireEvent.change(screen.getByLabelText(/^Current Password/i), {
        target: { value: 'old-password-12345' },
      });
      fireEvent.change(screen.getByLabelText(/^New Password/i), {
        target: { value: 'strong-new-password-2026' },
      });
      fireEvent.change(screen.getByLabelText(/^Confirm New Password/i), {
        target: { value: 'strong-new-password-2026' },
      });

      await act(async () => {
        fireEvent.click(screen.getByRole('button', { name: /Update Password/i }));
        await vi.advanceTimersByTimeAsync(0);
      });

      expect(screen.getByText('too many password attempts')).toBeInTheDocument();
      expect(screen.getByText('Retry in 3s')).toBeInTheDocument();

      await act(async () => {
        await vi.advanceTimersByTimeAsync(1000);
      });
      expect(screen.getByText('Retry in 2s')).toBeInTheDocument();

      await act(async () => {
        await vi.advanceTimersByTimeAsync(1000);
      });
      expect(screen.getByText('Retry in 1s')).toBeInTheDocument();

      await act(async () => {
        await vi.advanceTimersByTimeAsync(1000);
      });
      expect(screen.queryByText(/Retry in \d+s/)).not.toBeInTheDocument();
      expect(screen.getByText('too many password attempts')).toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  });

  it('sanitizes SVG QR markup in toSafeSvgDataUrl and strips script/event handlers (L-01)', () => {
    const sanitized = toSafeSvgDataUrl(
      '<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><script>alert(2)</script><foreignObject><div/></foreignObject><rect onclick="alert(3)" width="10" height="10"/></svg>',
    );
    expect(sanitized).not.toBeNull();
    const decoded = decodeURIComponent(sanitized!.replace('data:image/svg+xml;charset=utf-8,', ''));
    expect(decoded).not.toContain('<script');
    expect(decoded).not.toContain('foreignObject');
    expect(decoded).not.toContain('onload=');
    expect(decoded).not.toContain('onclick=');
    expect(decoded).toContain('<rect');

    expect(toSafeSvgDataUrl('<div>not svg</div>')).toBeNull();
    expect(toSafeSvgDataUrl('')).toBeNull();
  });

  it('displays the authenticated admin RBAC role badge', () => {
    renderAccountPage({
      admin: { id: 2, username: 'readonly-auditor', role: 'viewer', totp_enabled: false },
    });

    expect(screen.getByTestId('account-role-badge')).toHaveTextContent('Viewer');
  });

  it('dismisses Disable 2FA confirmation modal on Escape and resets entered inputs', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => jsonResponse({ items: [] }));

    renderAccountPage({
      admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true },
    });

    await user.click(screen.getByRole('button', { name: 'Disable 2FA' }));
    const dialog = await screen.findByRole('alertdialog', {
      name: 'Disable Two-Factor Authentication',
    });

    await user.type(within(dialog).getByLabelText(/Current Password/i), 'typed-secret');
    await user.type(within(dialog).getByLabelText(/Authenticator or Recovery Code/i), '123456');

    await user.keyboard('{Escape}');
    await waitFor(() => {
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: 'Disable 2FA' }));
    const reopened = await screen.findByRole('alertdialog', {
      name: 'Disable Two-Factor Authentication',
    });
    expect(within(reopened).getByLabelText(/Current Password/i)).toHaveValue('');
    expect(within(reopened).getByLabelText(/Authenticator or Recovery Code/i)).toHaveValue('');
  });

  it('blocks Escape dismissal on Disable 2FA modal while disable request is pending', async () => {
    const user = userEvent.setup({ delay: null });
    let resolveDisable!: (res: Response) => void;
    vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
      if (String(input).includes('/totp/disable')) {
        return new Promise<Response>((resolve) => {
          resolveDisable = resolve;
        });
      }
      return Promise.resolve(jsonResponse({ items: [] }));
    });

    renderAccountPage({
      admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true },
    });

    await user.click(screen.getByRole('button', { name: 'Disable 2FA' }));
    const dialog = await screen.findByRole('alertdialog', {
      name: 'Disable Two-Factor Authentication',
    });
    await user.type(within(dialog).getByLabelText(/Current Password/i), 'typed-secret');
    await user.type(within(dialog).getByLabelText(/Authenticator or Recovery Code/i), '123456');
    await user.click(within(dialog).getByRole('button', { name: 'Disable 2FA' }));

    await user.keyboard('{Escape}');
    expect(
      screen.getByRole('alertdialog', { name: 'Disable Two-Factor Authentication' }),
    ).toBeInTheDocument();

    resolveDisable(jsonResponse({ ok: true }));
    await waitFor(() => {
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    });
  });
});
