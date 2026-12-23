import { useEffect } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { AuthProvider, useAuth } from '@/modules/auth';
import { AdminsSettingsTab } from '@/modules/admins';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';

function AuthHarness({
  initialAdmin,
  onStatusChange,
}: {
  initialAdmin: Schemas['AdminIdentity'];
  onStatusChange?: (status: string) => void;
}) {
  const { setSession, status } = useAuth();

  useEffect(() => {
    setSession(initialAdmin, 'csrf-admins-test');
  }, [initialAdmin, setSession]);

  useEffect(() => {
    onStatusChange?.(status);
  }, [status, onStatusChange]);

  return null;
}

function renderAdminsPage(options?: {
  currentAdmin?: Schemas['AdminIdentity'];
  onStatusChange?: (status: string) => void;
}) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, gcTime: 0 },
      mutations: { retry: false },
    },
  });

  const currentAdmin: Schemas['AdminIdentity'] = options?.currentAdmin ?? {
    id: 1,
    username: 'primary-admin',
    role: 'owner',
    totp_enabled: true,
  };

  return render(
    <I18nProvider>
      <QueryClientProvider client={queryClient}>
        <ToastProvider>
          <AuthProvider skipInitialBoot>
            <AuthHarness initialAdmin={currentAdmin} onStatusChange={options?.onStatusChange} />
            <TestMemoryRouter
              initialEntries={['/settings/admins']}
              routes={[{ path: '/settings/admins', element: <AdminsSettingsTab embedded /> }]}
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

describe('AdminsPage (S16)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('lists admins with (You) badge, disables self delete, and disables last-admin delete', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      jsonResponse({
        items: [
          {
            id: 1,
            username: 'primary-admin',
            role: 'owner',
            totp_enabled: true,
            created_at: '2026-12-01T00:00:00Z',
            updated_at: '2026-12-01T00:00:00Z',
          },
          {
            id: 2,
            username: 'sec-ops@example.com',
            role: 'operator',
            totp_enabled: false,
            created_at: '2026-12-01T00:05:00Z',
            updated_at: '2026-12-01T00:05:00Z',
          },
        ],
      }),
    );

    renderAdminsPage();

    await waitFor(() => {
      expect(screen.getAllByText('primary-admin').length).toBeGreaterThan(0);
    });

    expect(screen.getAllByText('(You)').length).toBeGreaterThan(0);
    expect(screen.getAllByText('2FA Enabled').length).toBeGreaterThan(0);
    expect(screen.getAllByText('2FA Disabled').length).toBeGreaterThan(0);

    const selfDeleteButtons = screen.getAllByRole('button', { name: 'Delete admin primary-admin' });
    expect(selfDeleteButtons[0]).toBeDisabled();

    const otherDeleteButtons = screen.getAllByRole('button', {
      name: 'Delete admin sec-ops@example.com',
    });
    expect(otherDeleteButtons[0]).toBeEnabled();
  });

  it('disables delete when only one admin exists', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      jsonResponse({
        items: [
          {
            id: 99,
            username: 'sole-admin',
            role: 'owner',
            totp_enabled: false,
            created_at: '2026-12-01T00:00:00Z',
            updated_at: '2026-12-01T00:00:00Z',
          },
        ],
      }),
    );

    renderAdminsPage({
      currentAdmin: { id: 1, username: 'primary-admin', role: 'owner', totp_enabled: false },
    });

    await waitFor(() => {
      expect(screen.getAllByText('sole-admin').length).toBeGreaterThan(0);
    });

    const deleteButtons = screen.getAllByRole('button', { name: 'Delete admin sole-admin' });
    expect(deleteButtons[0]).toBeDisabled();
  });

  it('surfaces 409 conflict on race delete', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/admins') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          items: [
            {
              id: 1,
              username: 'primary-admin',
              role: 'owner',
              totp_enabled: false,
              created_at: '2026-12-01T00:00:00Z',
              updated_at: '2026-12-01T00:00:00Z',
            },
            {
              id: 2,
              username: 'operator-2',
              role: 'operator',
              totp_enabled: false,
              created_at: '2026-12-01T00:05:00Z',
              updated_at: '2026-12-01T00:05:00Z',
            },
          ],
        });
      }
      if (url.endsWith('/api/v1/admins/2') && init?.method === 'DELETE') {
        return jsonResponse({ code: 'conflict', error: 'cannot delete the last remaining admin' }, 409);
      }
      return jsonResponse({ ok: true });
    });

    renderAdminsPage({
      currentAdmin: { id: 1, username: 'primary-admin', role: 'owner', totp_enabled: false },
    });

    await waitFor(() => {
      expect(screen.getAllByText('operator-2').length).toBeGreaterThan(0);
    });

    await user.click(screen.getAllByRole('button', { name: 'Delete admin operator-2' })[0]!);
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Delete Admin' }));

    expect(await within(dialog).findByText('cannot delete the last remaining admin')).toBeInTheDocument();
  });

  it('creates an admin with validation, handles 503 service_busy retry preserving inputs and 409 conflict', async () => {
    const user = userEvent.setup({ delay: null });
    let createAttempt = 0;

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/admins') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          items: [
            {
              id: 1,
              username: 'primary-admin',
              role: 'owner',
              totp_enabled: true,
              created_at: '2026-12-01T00:00:00Z',
              updated_at: '2026-12-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.endsWith('/api/v1/admins') && init?.method === 'POST') {
        createAttempt += 1;
        if (createAttempt === 1) {
          return jsonResponse({ code: 'service_busy', error: 'authentication workers saturated' }, 503, {
            'Retry-After': '2',
          });
        }
        if (createAttempt === 2) {
          return jsonResponse({ code: 'conflict', error: 'admin with this username already exists' }, 409);
        }
        return jsonResponse(
          {
            id: 3,
            username: 'ops@example.com',
            role: 'operator',
            totp_enabled: false,
            created_at: '2026-12-01T00:10:00Z',
            updated_at: '2026-12-01T00:10:00Z',
          },
          201,
        );
      }
      return jsonResponse({ ok: true });
    });

    renderAdminsPage();

    await waitFor(() => {
      expect(screen.getAllByText('primary-admin').length).toBeGreaterThan(0);
    });

    await user.click(screen.getByRole('button', { name: 'Add Admin' }));
    const dialog = await screen.findByRole('dialog');

    // Invalid username + short Cyrillic password (12 UTF-8 bytes, 6 code points) check
    await user.type(within(dialog).getByLabelText(/Username/i), 'a');
    await user.type(within(dialog).getByLabelText(/^Password/i), 'пароль');
    await user.type(within(dialog).getByLabelText(/Confirm Password/i), 'different');
    await user.click(within(dialog).getByRole('button', { name: 'Create Admin' }));

    expect(within(dialog).getByText(/between 2 and 64 characters/i)).toBeInTheDocument();
    expect(
      within(dialog).getByText(/Password must be at least 12 characters \(currently 6\)\./i),
    ).toBeInTheDocument();

    // Valid inputs -> 503 service_busy keeps inputs intact and shows Retry
    await user.clear(within(dialog).getByLabelText(/Username/i));
    await user.type(within(dialog).getByLabelText(/Username/i), 'duplicate@example.com');
    await user.clear(within(dialog).getByLabelText(/^Password/i));
    await user.type(within(dialog).getByLabelText(/^Password/i), 'very-strong-password-123');
    await user.clear(within(dialog).getByLabelText(/Confirm Password/i));
    await user.type(within(dialog).getByLabelText(/Confirm Password/i), 'very-strong-password-123');
    await user.click(within(dialog).getByRole('button', { name: 'Create Admin' }));

    expect(await within(dialog).findByText('authentication workers saturated')).toBeInTheDocument();
    expect(within(dialog).getByLabelText(/Username/i)).toHaveValue('duplicate@example.com');

    // Retry -> 409 conflict inline
    await user.click(within(dialog).getByRole('button', { name: 'Retry' }));
    expect(
      (await within(dialog).findAllByText('admin with this username already exists')).length,
    ).toBeGreaterThan(0);

    // Fix username -> 201 Created
    await user.clear(within(dialog).getByLabelText(/Username/i));
    await user.type(within(dialog).getByLabelText(/Username/i), 'ops@example.com');
    await user.click(within(dialog).getByRole('button', { name: 'Create Admin' }));

    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/admins',
        expect.objectContaining({
          method: 'POST',
          body: JSON.stringify({
            username: 'ops@example.com',
            password: 'very-strong-password-123',
            role: 'operator',
          }),
        }),
      );
    });
  });

  it('requires step-up current_password + conditional totp_code, handles 400 inline, and clears session on self reset', async () => {
    const user = userEvent.setup({ delay: null });
    let latestStatus = 'booting';
    let resetAttempt = 0;

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/admins') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          items: [
            {
              id: 1,
              username: 'primary-admin',
              role: 'owner',
              totp_enabled: true,
              created_at: '2026-12-01T00:00:00Z',
              updated_at: '2026-12-01T00:00:00Z',
            },
            {
              id: 2,
              username: 'peer-admin',
              role: 'operator',
              totp_enabled: false,
              created_at: '2026-12-01T00:05:00Z',
              updated_at: '2026-12-01T00:05:00Z',
            },
          ],
        });
      }
      if (url.endsWith('/api/v1/admins/2/reset-password')) {
        resetAttempt += 1;
        if (resetAttempt === 1) {
          return jsonResponse({ code: 'invalid_credentials', error: 'invalid current password' }, 400);
        }
        return jsonResponse({ ok: true });
      }
      if (url.endsWith('/api/v1/admins/1/reset-password')) {
        return jsonResponse({ ok: true });
      }
      return jsonResponse({ ok: true });
    });

    renderAdminsPage({
      currentAdmin: { id: 1, username: 'primary-admin', role: 'owner', totp_enabled: true },
      onStatusChange: (status) => {
        latestStatus = status;
      },
    });

    await waitFor(() => {
      expect(screen.getAllByText('peer-admin').length).toBeGreaterThan(0);
    });

    await user.click(screen.getAllByRole('button', { name: 'Reset password for peer-admin' })[0]!);
    const dialog = await screen.findByRole('dialog');

    expect(within(dialog).getByLabelText(/Your TOTP Code/i)).toBeInTheDocument();

    await user.type(within(dialog).getByLabelText(/New Password for peer-admin/i), 'peer-new-password-123');
    await user.type(within(dialog).getByLabelText(/Confirm New Password/i), 'peer-new-password-123');
    await user.type(within(dialog).getByLabelText(/Your Current Password/i), 'wrong-pw');
    await user.type(within(dialog).getByLabelText(/Your TOTP Code/i), '123456');
    await user.click(within(dialog).getByRole('button', { name: 'Reset Password' }));

    expect(await within(dialog).findByText('invalid current password')).toBeInTheDocument();
    expect(screen.getByRole('dialog')).toBeInTheDocument();

    await user.clear(within(dialog).getByLabelText(/Your Current Password/i));
    await user.type(within(dialog).getByLabelText(/Your Current Password/i), 'correct-pw');
    await user.click(within(dialog).getByRole('button', { name: 'Reset Password' }));

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/admins/2/reset-password',
        expect.objectContaining({
          method: 'POST',
          body: JSON.stringify({
            new_password: 'peer-new-password-123',
            current_password: 'correct-pw',
            totp_code: '123456',
          }),
        }),
      );
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
    expect(latestStatus).toBe('authenticated');

    // Now reset own password -> warns and clears session
    await user.click(screen.getAllByRole('button', { name: 'Reset password for primary-admin' })[0]!);
    const selfDialog = await screen.findByRole('dialog');
    expect(within(selfDialog).getByText(/signs you out immediately/i)).toBeInTheDocument();

    await user.type(
      within(selfDialog).getByLabelText(/New Password for primary-admin/i),
      'self-new-password-123',
    );
    await user.type(within(selfDialog).getByLabelText(/Confirm New Password/i), 'self-new-password-123');
    await user.type(within(selfDialog).getByLabelText(/Your Current Password/i), 'correct-pw');
    await user.type(within(selfDialog).getByLabelText(/Your TOTP Code/i), '654321');
    await user.click(within(selfDialog).getByRole('button', { name: 'Reset Password' }));

    await waitFor(() => {
      expect(latestStatus).toBe('unauthenticated');
    });
  });

  it('prevents Escape dismissal while CreateAdminDialog or StepUpResetPasswordDialog mutations are pending', async () => {
    const user = userEvent.setup({ delay: null });
    let resolveCreate!: (value: Response) => void;
    let resolveReset!: (value: Response) => void;

    vi.spyOn(globalThis, 'fetch').mockImplementation((input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/admins') && (!init?.method || init.method === 'GET')) {
        return Promise.resolve(
          jsonResponse({
            items: [
              {
                id: 1,
                username: 'primary-admin',
                role: 'owner',
                totp_enabled: false,
                created_at: '2026-12-01T00:00:00Z',
                updated_at: '2026-12-01T00:00:00Z',
              },
              {
                id: 2,
                username: 'peer-admin',
                role: 'operator',
                totp_enabled: false,
                created_at: '2026-12-01T00:05:00Z',
                updated_at: '2026-12-01T00:05:00Z',
              },
            ],
          }),
        );
      }
      if (url.endsWith('/api/v1/admins') && init?.method === 'POST') {
        return new Promise<Response>((resolve) => {
          resolveCreate = resolve;
        });
      }
      if (url.endsWith('/api/v1/admins/2/reset-password') && init?.method === 'POST') {
        return new Promise<Response>((resolve) => {
          resolveReset = resolve;
        });
      }
      return Promise.resolve(jsonResponse({ ok: true }));
    });

    renderAdminsPage({
      currentAdmin: { id: 1, username: 'primary-admin', role: 'owner', totp_enabled: false },
    });

    await waitFor(() => {
      expect(screen.getAllByText('peer-admin').length).toBeGreaterThan(0);
    });

    // Test CreateAdminDialog pending guard
    await user.click(screen.getByRole('button', { name: 'Add Admin' }));
    const createDialog = await screen.findByRole('dialog');
    await user.type(within(createDialog).getByLabelText(/Username/i), 'pending-admin');
    await user.type(within(createDialog).getByLabelText(/^Password/i), 'strong-password-1234');
    await user.type(within(createDialog).getByLabelText(/Confirm Password/i), 'strong-password-1234');
    await user.click(within(createDialog).getByRole('button', { name: 'Create Admin' }));

    await waitFor(() => {
      expect(within(createDialog).getByRole('button', { name: 'Cancel' })).toBeDisabled();
    });
    await user.keyboard('{Escape}');
    expect(screen.getByRole('dialog')).toBeInTheDocument();

    resolveCreate(
      jsonResponse(
        {
          id: 3,
          username: 'pending-admin',
          role: 'operator',
          totp_enabled: false,
          created_at: '2026-12-01T00:10:00Z',
          updated_at: '2026-12-01T00:10:00Z',
        },
        201,
      ),
    );
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    // Test StepUpResetPasswordDialog pending guard
    await user.click(screen.getAllByRole('button', { name: 'Reset password for peer-admin' })[0]!);
    const resetDialog = await screen.findByRole('dialog');
    await user.type(
      within(resetDialog).getByLabelText(/New Password for peer-admin/i),
      'peer-new-password-123',
    );
    await user.type(within(resetDialog).getByLabelText(/Confirm New Password/i), 'peer-new-password-123');
    await user.type(within(resetDialog).getByLabelText(/Your Current Password/i), 'acting-password-123');
    await user.click(within(resetDialog).getByRole('button', { name: 'Reset Password' }));

    await waitFor(() => {
      expect(within(resetDialog).getByRole('button', { name: 'Cancel' })).toBeDisabled();
    });
    await user.keyboard('{Escape}');
    expect(screen.getByRole('dialog')).toBeInTheDocument();

    resolveReset(jsonResponse({ ok: true }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
  });

  it('exposes accessible Dialog semantics (aria-modal, labelled title, Escape close when idle)', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      jsonResponse({
        items: [
          {
            id: 1,
            username: 'primary-admin',
            role: 'owner',
            totp_enabled: false,
            created_at: '2026-12-01T00:00:00Z',
            updated_at: '2026-12-01T00:00:00Z',
          },
        ],
      }),
    );

    renderAdminsPage({
      currentAdmin: { id: 1, username: 'primary-admin', role: 'owner', totp_enabled: false },
    });

    await waitFor(() => {
      expect(screen.getAllByText('primary-admin').length).toBeGreaterThan(0);
    });

    await user.click(screen.getByRole('button', { name: 'Add Admin' }));
    const createDialog = await screen.findByRole('dialog', { name: 'Add Administrator' });
    expect(createDialog).toHaveAttribute('aria-modal', 'true');

    await user.keyboard('{Escape}');
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    await user.click(screen.getAllByRole('button', { name: 'Reset password for primary-admin' })[0]!);
    const resetDialog = await screen.findByRole('dialog', { name: 'Step-Up Password Reset' });
    expect(resetDialog).toHaveAttribute('aria-modal', 'true');

    await user.keyboard('{Escape}');
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
  });

  it('shows owner-only notice for non-owners without calling GET /api/v1/admins', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch');

    renderAdminsPage({
      currentAdmin: { id: 2, username: 'ops-viewer', role: 'viewer', totp_enabled: false },
    });

    expect(await screen.findByText('Owner role required')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add Admin' })).not.toBeInTheDocument();
    expect(fetchSpy).not.toHaveBeenCalled();
  });

  it('disables role demotion on the last remaining owner and allows updating peer roles', async () => {
    const user = userEvent.setup({ delay: null });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/admins') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          items: [
            {
              id: 1,
              username: 'primary-admin',
              role: 'owner',
              totp_enabled: true,
              created_at: '2026-12-01T00:00:00Z',
              updated_at: '2026-12-01T00:00:00Z',
            },
            {
              id: 2,
              username: 'peer-operator',
              role: 'operator',
              totp_enabled: false,
              created_at: '2026-12-01T00:05:00Z',
              updated_at: '2026-12-01T00:05:00Z',
            },
          ],
        });
      }
      if (url.endsWith('/api/v1/admins/2') && init?.method === 'PATCH') {
        return jsonResponse({
          id: 2,
          username: 'peer-operator',
          role: 'viewer',
          totp_enabled: false,
          created_at: '2026-12-01T00:05:00Z',
          updated_at: '2026-12-01T00:10:00Z',
        });
      }
      return jsonResponse({ ok: true });
    });

    renderAdminsPage();

    await waitFor(() => {
      expect(screen.getAllByText('peer-operator').length).toBeGreaterThan(0);
    });

    const ownerSelects = screen.getAllByRole('combobox', { name: 'Role for primary-admin' });
    expect(ownerSelects[0]).toBeDisabled();

    const peerSelects = screen.getAllByRole('combobox', { name: 'Role for peer-operator' });
    expect(peerSelects[0]).toBeEnabled();
    await user.click(peerSelects[0]!);
    const viewerOpt = await screen.findByRole('option', { name: 'Viewer' });
    await user.click(viewerOpt);

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/admins/2',
        expect.objectContaining({
          method: 'PATCH',
          body: JSON.stringify({ role: 'viewer' }),
        }),
      );
    });
  });

  it('guards CreateAdminDialog against accidental dismissal once form fields are modified', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      jsonResponse({
        items: [
          {
            id: 1,
            username: 'primary-admin',
            role: 'owner',
            totp_enabled: true,
            created_at: '2026-12-01T00:00:00Z',
            updated_at: '2026-12-01T00:00:00Z',
          },
        ],
      }),
    );

    renderAdminsPage();
    await waitFor(() => {
      expect(screen.getAllByText('primary-admin').length).toBeGreaterThan(0);
    });

    await user.click(screen.getByRole('button', { name: 'Add Admin' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText(/Username/i), 'draft-ops');

    // Pressing Escape when dirty triggers Dialog's inline discard confirmation instead of silently closing
    await user.keyboard('{Escape}');
    const confirm = await within(dialog).findByRole('alert');
    expect(within(confirm).getByRole('button', { name: /Discard/i })).toBeInTheDocument();
  });
});
