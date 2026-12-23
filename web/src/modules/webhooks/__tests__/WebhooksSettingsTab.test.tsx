import { screen, waitFor, within } from '@testing-library/react';
import { HttpResponse, http } from 'msw';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';
import { server } from '@/app/mocks/node';
import { resetMockWebhookStore } from '@/app/mocks/webhookStore';
import { AuthProvider } from '@/modules/auth';
import { createUser, renderWithProviders } from '@/test/testUtils';
import { WebhooksSettingsTab } from '../ui/WebhooksSettingsTab';

beforeAll(() => {
  server.listen();
});

afterEach(() => {
  server.resetHandlers();
  resetMockWebhookStore();
});

afterAll(() => {
  server.close();
});

function renderTab(role: 'owner' | 'operator' | 'viewer' = 'owner') {
  return renderWithProviders(
    <AuthProvider skipInitialBoot initialAdmin={{ id: 1, username: 'admin-ops', role, totp_enabled: false }}>
      <WebhooksSettingsTab />
    </AuthProvider>,
  );
}

describe('WebhooksSettingsTab', () => {
  it('blocks non-owners with owner-only empty state', () => {
    renderTab('operator');
    expect(screen.getByText('Owner Access Required')).toBeInTheDocument();
  });

  it('creates a webhook, reveals signing secret once, and keeps it hidden on reload', async () => {
    resetMockWebhookStore();
    const user = createUser();
    renderTab('owner');

    expect(await screen.findByText('ops-pager')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Add Webhook' }));
    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByText('node.online')).toBeInTheDocument();
    expect(within(dialog).queryByText(/webhooks\.events\./)).not.toBeInTheDocument();

    await user.type(screen.getByLabelText(/Name/i), 'unit-hook');
    await user.type(screen.getByLabelText(/Endpoint URL/i), 'https://hooks.example.com/unit');
    await user.click(screen.getByRole('button', { name: 'Create Webhook' }));

    const secretEl = await screen.findByTestId('revealed-webhook-secret');
    expect(secretEl.textContent).toContain('whsec_example_mock_secret_');

    // Done button stays disabled until acknowledgement checkbox is checked.
    const doneBtn = screen.getByRole('button', { name: 'Done' });
    expect(doneBtn).toBeDisabled();
    await user.click(screen.getByRole('checkbox', { name: /stored this signing secret/i }));
    expect(doneBtn).toBeEnabled();
    await user.click(doneBtn);

    await waitFor(() => {
      expect(screen.queryByTestId('revealed-webhook-secret')).not.toBeInTheDocument();
    });
    expect(await screen.findByText('unit-hook')).toBeInTheDocument();
  });

  it('opens delivery history drawer and filters by status', async () => {
    resetMockWebhookStore();
    const user = createUser();
    renderTab('owner');

    await screen.findByText('ops-pager');
    await user.click(screen.getByRole('button', { name: 'Deliveries for ops-pager' }));

    expect(await screen.findByText('11111111-1111-4111-8111-111111111101')).toBeInTheDocument();
    expect(screen.getByText('11111111-1111-4111-8111-111111111102')).toBeInTheDocument();

    await user.click(screen.getByRole('combobox', { name: 'Filter deliveries by status' }));
    await user.click(await screen.findByRole('option', { name: 'Retrying' }));
    await waitFor(() => {
      expect(screen.queryByText('11111111-1111-4111-8111-111111111101')).not.toBeInTheDocument();
    });
    expect(screen.getByText('11111111-1111-4111-8111-111111111102')).toBeInTheDocument();
  });

  it('surfaces load error banner with retry', async () => {
    server.use(
      http.get('/api/v1/webhooks', () =>
        HttpResponse.json({ code: 'internal_error', error: 'database unavailable' }, { status: 500 }),
      ),
    );
    renderTab('owner');
    expect(await screen.findByText('database unavailable')).toBeInTheDocument();
  });
});
