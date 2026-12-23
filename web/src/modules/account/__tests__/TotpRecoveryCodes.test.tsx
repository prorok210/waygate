import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { AuthProvider } from '@/modules/auth';
import { TotpSecurityCard } from '../ui/TotpSecurityCard';

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function renderCard(initialRecoveryCodesRemaining: number) {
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
            initialAdmin={{ id: 1, username: 'admin-ops', role: 'owner', totp_enabled: true }}
            initialRecoveryCodesRemaining={initialRecoveryCodesRemaining}
          >
            <TotpSecurityCard />
          </AuthProvider>
        </ToastProvider>
      </QueryClientProvider>
    </I18nProvider>,
  );
}

describe('TotpSecurityCard recovery codes', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('warns when remaining count is low, asks confirmation before regenerating, and shows ack dialog', async () => {
    const user = userEvent.setup({ delay: null });
    let regenCalls = 0;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/auth/totp/recovery-codes/regenerate') && init?.method === 'POST') {
        regenCalls += 1;
        return jsonResponse({
          recovery_codes: ['AAAA-1111-BBBB-2222', 'CCCC-3333-DDDD-4444'],
          recovery_codes_remaining: 8,
        });
      }
      if (url.endsWith('/api/v1/auth/me')) {
        return jsonResponse({
          admin: { id: 1, username: 'admin-ops', role: 'owner', totp_enabled: true },
          csrf_token: 'csrf-test',
          elevated_seconds_remaining: 300,
          recovery_codes_remaining: 8,
        });
      }
      return jsonResponse({}, 404);
    });

    renderCard(2);
    expect(screen.getByText('2 remaining')).toBeVisible();
    expect(screen.getByText(/Only 2 recovery code/i)).toBeVisible();

    await user.click(screen.getByRole('button', { name: 'Regenerate Codes' }));
    const confirmDialog = await screen.findByRole('alertdialog');
    expect(confirmDialog).toHaveTextContent('Regenerate Recovery Codes?');
    expect(regenCalls).toBe(0);

    // Canceling pre-confirmation must NOT invalidate existing codes.
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    await waitFor(() => {
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    });
    expect(regenCalls).toBe(0);

    // Confirming triggers the POST and opens the one-time recovery codes ack dialog.
    await user.click(screen.getByRole('button', { name: 'Regenerate Codes' }));
    const confirmDialogAgain = await screen.findByRole('alertdialog');
    const confirmBtn = Array.from(confirmDialogAgain.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === 'Regenerate Codes',
    );
    expect(confirmBtn).toBeDefined();
    await user.click(confirmBtn!);
    expect(regenCalls).toBe(1);
    expect(await screen.findByText('AAAA-1111-BBBB-2222')).toBeVisible();

    const doneBtn = screen.getByRole('button', { name: 'Done' });
    expect(doneBtn).toBeDisabled();
    await user.click(screen.getByLabelText(/I have saved these 2 recovery codes/i));
    expect(doneBtn).toBeEnabled();
    await user.click(doneBtn);

    await waitFor(() => {
      expect(screen.getByText('8 remaining')).toBeVisible();
    });
  });

  it('shows error banner when zero recovery codes remain', () => {
    renderCard(0);
    expect(screen.getByText('0 remaining')).toBeVisible();
    expect(screen.getByText(/No recovery codes remain/i)).toBeVisible();
  });
});
