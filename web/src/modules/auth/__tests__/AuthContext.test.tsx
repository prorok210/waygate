import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AuthProvider, useAuth, useOptionalAuth } from '../hooks/AuthContext';

function OptionalAuthProbeView() {
  const auth = useOptionalAuth();
  return (
    <div data-testid="optional-auth-flags">
      {`owner=${auth.isOwner},operator=${auth.isOperator},viewer=${auth.isViewer},mutate=${auth.canMutate}`}
    </div>
  );
}

function AuthProbeView() {
  const { status, returnUrl, clearReturnUrl } = useAuth();
  return (
    <div>
      <span data-testid="auth-status">{status}</span>
      <span data-testid="return-url">{returnUrl ?? 'none'}</span>
      <button type="button" onClick={clearReturnUrl}>
        Clear Return URL
      </button>
    </div>
  );
}

describe('AuthContext captureReturnUrl', () => {
  beforeEach(() => {
    window.history.replaceState({}, '', '/');
  });

  afterEach(() => {
    window.history.replaceState({}, '', '/');
    vi.restoreAllMocks();
  });

  it('ignores /login?reason=expired, /login/totp?next=/nodes, and /totp?next=/nodes while capturing app routes with query params and hash', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/health') {
        return new Response(JSON.stringify({ status: 'ok', version: '2.0.0' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      return new Response(JSON.stringify({ code: 'unauthorized', error: 'Session required' }), {
        status: 401,
        headers: { 'Content-Type': 'application/json' },
      });
    });

    window.history.replaceState({}, '', '/login?reason=expired');
    const first = render(
      <AuthProvider>
        <AuthProbeView />
      </AuthProvider>,
    );
    await waitFor(() => {
      expect(screen.getByTestId('auth-status')).toHaveTextContent('unauthenticated');
    });
    expect(screen.getByTestId('return-url')).toHaveTextContent('none');
    first.unmount();

    window.history.replaceState({}, '', '/login/totp?next=%2Fnodes');
    const totpLogin = render(
      <AuthProvider>
        <AuthProbeView />
      </AuthProvider>,
    );
    await waitFor(() => {
      expect(screen.getByTestId('auth-status')).toHaveTextContent('unauthenticated');
    });
    expect(screen.getByTestId('return-url')).toHaveTextContent('none');
    totpLogin.unmount();

    window.history.replaceState({}, '', '/totp?next=%2Fnodes');
    const second = render(
      <AuthProvider>
        <AuthProbeView />
      </AuthProvider>,
    );
    await waitFor(() => {
      expect(screen.getByTestId('auth-status')).toHaveTextContent('unauthenticated');
    });
    expect(screen.getByTestId('return-url')).toHaveTextContent('none');
    second.unmount();

    window.history.replaceState({}, '', '/nodes?status=offline#top');
    render(
      <AuthProvider>
        <AuthProbeView />
      </AuthProvider>,
    );
    await waitFor(() => {
      expect(screen.getByTestId('auth-status')).toHaveTextContent('unauthenticated');
    });
    expect(screen.getByTestId('return-url')).toHaveTextContent('/nodes?status=offline#top');
  });

  it('excludes bare root "/" from captureReturnUrl while preserving root query/hash and supporting clearReturnUrl', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/health') {
        return new Response(JSON.stringify({ status: 'ok', version: '2.0.0' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      return new Response(JSON.stringify({ code: 'unauthorized', error: 'Session required' }), {
        status: 401,
        headers: { 'Content-Type': 'application/json' },
      });
    });

    window.history.replaceState({}, '', '/');
    const bareRoot = render(
      <AuthProvider>
        <AuthProbeView />
      </AuthProvider>,
    );
    await waitFor(() => {
      expect(screen.getByTestId('auth-status')).toHaveTextContent('unauthenticated');
    });
    expect(screen.getByTestId('return-url')).toHaveTextContent('none');
    bareRoot.unmount();

    window.history.replaceState({}, '', '/?range=6h#overview');
    render(
      <AuthProvider>
        <AuthProbeView />
      </AuthProvider>,
    );
    await waitFor(() => {
      expect(screen.getByTestId('auth-status')).toHaveTextContent('unauthenticated');
    });
    expect(screen.getByTestId('return-url')).toHaveTextContent('/?range=6h#overview');

    fireEvent.click(screen.getByRole('button', { name: 'Clear Return URL' }));
    expect(screen.getByTestId('return-url')).toHaveTextContent('none');
  });

  it('useOptionalAuth fails closed when AuthProvider has no admin and stays permissive without a provider', async () => {
    const outside = render(<OptionalAuthProbeView />);
    expect(screen.getByTestId('optional-auth-flags')).toHaveTextContent(
      'owner=true,operator=true,viewer=false,mutate=true',
    );
    outside.unmount();

    let resolveHealth: ((res: Response) => void) | undefined;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/health') {
        return new Promise<Response>((resolve) => {
          resolveHealth = resolve;
        });
      }
      return new Response(JSON.stringify({ code: 'unauthorized', error: 'Session required' }), {
        status: 401,
        headers: { 'Content-Type': 'application/json' },
      });
    });

    render(
      <AuthProvider>
        <AuthProbeView />
        <OptionalAuthProbeView />
      </AuthProvider>,
    );

    expect(screen.getByTestId('auth-status')).toHaveTextContent('booting');
    expect(screen.getByTestId('optional-auth-flags')).toHaveTextContent(
      'owner=false,operator=false,viewer=false,mutate=false',
    );

    resolveHealth?.(
      new Response(JSON.stringify({ status: 'ok', version: '2.0.0' }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    );

    await waitFor(() => {
      expect(screen.getByTestId('auth-status')).toHaveTextContent('unauthenticated');
    });
    expect(screen.getByTestId('optional-auth-flags')).toHaveTextContent(
      'owner=false,operator=false,viewer=false,mutate=false',
    );
  });
});
