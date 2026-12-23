import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { createUser } from '@/test/testUtils';
import {
  arrayBufferToBase64Url,
  base64UrlToArrayBuffer,
  isPasskeyCancelledError,
  prepareAssertionOptions,
  prepareCreationOptions,
} from '@/common/webauthn';
import { I18nProvider } from '@/i18n';
import { SoftLockDialog } from '../ui/SoftLockDialog';
import { StepUpDialog } from '../ui/StepUpDialog';

function createTestClient() {
  return new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  });
}

describe('webauthn helpers', () => {
  it('round-trips base64url buffers and prepares creation/assertion options', () => {
    const raw = new Uint8Array([0, 1, 2, 250, 251, 255]);
    const b64 = arrayBufferToBase64Url(raw);
    expect(b64).not.toMatch(/[+/=]/);
    const decoded = new Uint8Array(base64UrlToArrayBuffer(b64));
    expect(Array.from(decoded)).toEqual(Array.from(raw));

    const creation = prepareCreationOptions({
      publicKey: {
        challenge: b64,
        rp: { id: 'localhost', name: 'Waygate' },
        user: { id: b64, name: 'admin', displayName: 'admin' },
        excludeCredentials: [{ type: 'public-key', id: b64 }],
      },
    });
    expect(creation.challenge).toBeInstanceOf(ArrayBuffer);
    expect(creation.user.id).toBeInstanceOf(ArrayBuffer);
    expect(creation.excludeCredentials?.[0]?.id).toBeInstanceOf(ArrayBuffer);

    const assertion = prepareAssertionOptions({
      publicKey: {
        challenge: b64,
        allowCredentials: [{ type: 'public-key', id: b64 }],
      },
    });
    expect(assertion.challenge).toBeInstanceOf(ArrayBuffer);
    expect(assertion.allowCredentials?.[0]?.id).toBeInstanceOf(ArrayBuffer);
  });

  it('detects cancelled passkey prompts', () => {
    expect(isPasskeyCancelledError(new DOMException('cancelled', 'NotAllowedError'))).toBe(true);
    expect(isPasskeyCancelledError(new DOMException('aborted', 'AbortError'))).toBe(true);
    expect(isPasskeyCancelledError(new Error('network'))).toBe(false);
  });
});

describe('SoftLockDialog and StepUpDialog passkey flows', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('SoftLockDialog unlocks via password and advances to TOTP step when required', async () => {
    const user = createUser();
    const onUnlock = vi.fn();
    const onSignOut = vi.fn();

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/auth/login') {
        return new Response(
          JSON.stringify({ authenticated: false, totp_required: true, challenge_token: 'chal-1' }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/auth/totp') {
        return new Response(
          JSON.stringify({
            authenticated: true,
            totp_required: false,
            admin: { id: 1, username: 'admin-ops', role: 'owner', totp_enabled: true },
            csrf_token: 'fresh-csrf',
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      return new Response('{}', { status: 404 });
    });

    render(
      <QueryClientProvider client={createTestClient()}>
        <I18nProvider>
          <SoftLockDialog
            open
            username="admin-ops"
            passkeysEnabled={false}
            onUnlock={onUnlock}
            onSignOut={onSignOut}
          />
        </I18nProvider>
      </QueryClientProvider>,
    );

    await user.type(screen.getByLabelText(/Password/i), 'StrongPass!1234');
    await user.click(screen.getByRole('button', { name: 'Unlock Session' }));

    const totpInput = await screen.findByLabelText(/2FA Code or Recovery Code/i);
    await user.type(totpInput, '123456');
    await user.click(screen.getByRole('button', { name: 'Verify Code' }));

    await waitFor(() => {
      expect(onUnlock).toHaveBeenCalledWith(
        { id: 1, username: 'admin-ops', role: 'owner', totp_enabled: true },
        'fresh-csrf',
      );
    });
    expect(fetchSpy).toHaveBeenCalledTimes(2);
  });

  it('StepUpDialog supports 1-touch passkey verification when available', async () => {
    const user = createUser();
    const onSuccess = vi.fn();
    const onPasskeyVerify = vi.fn(async () => ({
      ok: true,
      step_up_expires_at: '2026-12-23T12:00:00Z',
      elevated_until: '2026-12-23T12:00:00Z',
      elevated_seconds_remaining: 600,
    }));

    render(
      <I18nProvider>
        <StepUpDialog
          open
          requiresTotp={false}
          passkeysAvailable
          onPasskeyVerify={onPasskeyVerify}
          onSuccess={onSuccess}
          onCancel={vi.fn()}
        />
      </I18nProvider>,
    );

    const passkeyBtn = screen.getByRole('button', { name: /Verify with Passkey/i });
    const divider = screen.getByText('or use password');
    expect(passkeyBtn.compareDocumentPosition(divider) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    await user.click(passkeyBtn);
    await waitFor(() => {
      expect(onPasskeyVerify).toHaveBeenCalledTimes(1);
      expect(onSuccess).toHaveBeenCalledWith('2026-12-23T12:00:00Z');
    });
  });

  it('SoftLockDialog unlocks via passkey and shows info/warning alerts for cancel and 429', async () => {
    const user = createUser();
    const onUnlock = vi.fn();
    const origPKC = (window as unknown as { PublicKeyCredential?: unknown }).PublicKeyCredential;
    const origCreds = navigator.credentials;
    class MockPKC {}
    Object.defineProperty(window, 'PublicKeyCredential', {
      value: MockPKC,
      configurable: true,
    });
    const getSpy = vi.fn();
    Object.defineProperty(navigator, 'credentials', {
      value: { create: vi.fn(), get: getSpy },
      configurable: true,
    });

    try {
      const challengeB64 = arrayBufferToBase64Url(new Uint8Array([1, 2, 3, 4]));
      let mode: 'cancel' | 'rate_limit' | 'ok' = 'cancel';
      vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
        const url = String(input);
        if (url === '/api/v1/auth/passkeys/login/begin') {
          if (mode === 'rate_limit') {
            return new Response(JSON.stringify({ code: 'rate_limited', error: 'Too many attempts' }), {
              status: 429,
              headers: { 'Content-Type': 'application/json', 'Retry-After': '30' },
            });
          }
          return new Response(
            JSON.stringify({
              challenge_token: 'pk-chal-1',
              options: { publicKey: { challenge: challengeB64, allowCredentials: [] } },
            }),
            { status: 200, headers: { 'Content-Type': 'application/json' } },
          );
        }
        if (url === '/api/v1/auth/passkeys/login/finish') {
          return new Response(
            JSON.stringify({
              authenticated: true,
              totp_required: false,
              admin: { id: 1, username: 'admin-ops', role: 'owner', totp_enabled: false },
              csrf_token: 'pk-fresh-csrf',
            }),
            { status: 200, headers: { 'Content-Type': 'application/json' } },
          );
        }
        return new Response('{}', { status: 404 });
      });

      getSpy.mockRejectedValueOnce(new DOMException('cancelled', 'NotAllowedError'));

      render(
        <QueryClientProvider client={createTestClient()}>
          <I18nProvider>
            <SoftLockDialog
              open
              username="admin-ops"
              passkeysEnabled
              onUnlock={onUnlock}
              onSignOut={vi.fn()}
            />
          </I18nProvider>
        </QueryClientProvider>,
      );

      const passkeyBtn = screen.getByRole('button', { name: /Verify with Passkey/i });
      const divider = screen.getByText('or use password');
      expect(passkeyBtn.compareDocumentPosition(divider) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
      await user.click(passkeyBtn);
      expect(await screen.findByText(/Passkey request was cancelled or timed out/i)).toBeInTheDocument();
      expect(onUnlock).not.toHaveBeenCalled();

      mode = 'ok';
      const rawBytes = new Uint8Array([5, 6, 7, 8]).buffer;
      const mockCredential = Object.assign(new MockPKC(), {
        id: challengeB64,
        rawId: rawBytes,
        type: 'public-key',
        response: {
          clientDataJSON: rawBytes,
          authenticatorData: rawBytes,
          signature: rawBytes,
          userHandle: null,
        },
        getClientExtensionResults: () => ({}),
      });
      getSpy.mockResolvedValueOnce(mockCredential);
      await user.click(screen.getByRole('button', { name: /Verify with Passkey/i }));
      await waitFor(() => {
        expect(onUnlock).toHaveBeenCalledWith(
          { id: 1, username: 'admin-ops', role: 'owner', totp_enabled: false },
          'pk-fresh-csrf',
        );
      });

      mode = 'rate_limit';
      await user.click(screen.getByRole('button', { name: /Verify with Passkey/i }));
      expect(await screen.findByText(/Too many authentication attempts/i)).toBeInTheDocument();
      expect(screen.getByRole('button', { name: /Try again in 30s/i })).toBeDisabled();
      expect(screen.getByRole('button', { name: /Verify with Passkey/i })).toBeDisabled();
      expect(onUnlock).toHaveBeenCalledTimes(1);
    } finally {
      Object.defineProperty(window, 'PublicKeyCredential', { value: origPKC, configurable: true });
      Object.defineProperty(navigator, 'credentials', { value: origCreds, configurable: true });
    }
  });

  it('SoftLockDialog disables submit while 429 Retry-After countdown ticks down and re-enables at zero', async () => {
    vi.useFakeTimers();
    const onUnlock = vi.fn();
    let shouldLimit = true;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      if (String(input) === '/api/v1/auth/login') {
        if (shouldLimit) {
          return new Response(JSON.stringify({ code: 'rate_limited', error: 'Too many attempts' }), {
            status: 429,
            headers: { 'Content-Type': 'application/json', 'Retry-After': '3' },
          });
        }
        return new Response(
          JSON.stringify({
            authenticated: true,
            totp_required: false,
            admin: { id: 1, username: 'admin-ops', role: 'owner', totp_enabled: false },
            csrf_token: 'post-cooldown-csrf',
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      return new Response('{}', { status: 404 });
    });

    try {
      render(
        <QueryClientProvider client={createTestClient()}>
          <I18nProvider>
            <SoftLockDialog
              open
              username="admin-ops"
              passkeysEnabled={false}
              onUnlock={onUnlock}
              onSignOut={vi.fn()}
            />
          </I18nProvider>
        </QueryClientProvider>,
      );

      fireEvent.change(screen.getByLabelText(/Password/i), { target: { value: 'StrongPass!1234' } });
      await act(async () => {
        fireEvent.click(screen.getByRole('button', { name: 'Unlock Session' }));
      });

      expect(screen.getByRole('button', { name: 'Try again in 3s' })).toBeDisabled();
      expect(onUnlock).not.toHaveBeenCalled();

      await act(async () => {
        vi.advanceTimersByTime(1000);
      });
      expect(screen.getByRole('button', { name: 'Try again in 2s' })).toBeDisabled();

      await act(async () => {
        vi.advanceTimersByTime(2000);
      });
      const submitBtn = screen.getByRole('button', { name: 'Unlock Session' });
      expect(submitBtn).toBeEnabled();

      shouldLimit = false;
      await act(async () => {
        fireEvent.click(submitBtn);
      });
      expect(onUnlock).toHaveBeenCalledWith(
        { id: 1, username: 'admin-ops', role: 'owner', totp_enabled: false },
        'post-cooldown-csrf',
      );
    } finally {
      vi.useRealTimers();
    }
  });
});
