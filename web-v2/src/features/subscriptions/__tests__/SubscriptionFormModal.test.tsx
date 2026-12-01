import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../../api/client';
import { chainsApi, subscriptionsApi, usersApi } from '../../../api/queries';
import type { ChainDTO, SubscriptionDTO, UserDTO } from '../../../api/types';
import { ToastProvider } from '../../../components/ui';
import { SubscriptionFormModal } from '../SubscriptionFormModal';

const sampleChains: ChainDTO[] = [
  {
    id: 1,
    name: 'eu-relay',
    label: 'EU Relay',
    enabled: true,
    entry_port: 443,
    egress_mode: 'direct',
    gateway_id: null,
    hops: [],
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-10-01T00:00:00Z',
  },
  {
    id: 2,
    name: 'us-direct',
    label: 'US Direct',
    enabled: true,
    entry_port: 8443,
    egress_mode: 'direct',
    gateway_id: null,
    hops: [],
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-10-01T00:00:00Z',
  },
];

const sampleUsers: UserDTO[] = [
  {
    id: 1,
    username: 'alice.ops',
    display_name: 'Alice Vance',
    telegram_id: '@alice',
    status: 'active',
    note: '',
    subscriptions_count: 1,
    active_subscriptions_count: 1,
    total_traffic_used_bytes: 0,
    total_traffic_limit_bytes: 0,
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-10-01T00:00:00Z',
  },
];

function makeSub(overrides: Partial<SubscriptionDTO> = {}): SubscriptionDTO {
  return {
    id: 5,
    user_id: 1,
    username: 'alice.ops',
    user_display_name: 'Alice Vance',
    user_status: 'active',
    name: 'laptop',
    status: 'active',
    sub_token: 'tok_example_05',
    sub_url: 'https://sub.example.com/sub/tok_example_05',
    vless_uuid: '550e8400-e29b-41d4-a716-446655440000',
    xray_email: 'alice.ops/laptop',
    traffic_limit_bytes: 50 * 1024 ** 3,
    traffic_used_bytes: 10 * 1024 ** 3,
    traffic_reset_strategy: 'month',
    last_reset_at: null,
    expire_at: '2027-01-15T00:00:00Z',
    chain_ids: [1],
    chains: [
      {
        chain_id: 1,
        chain_name: 'eu-relay',
        chain_label: 'EU Relay',
        client_uuid: '11111111-2222-4333-8444-555555555555',
      },
    ],
    note: 'Primary laptop',
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-10-01T00:00:00Z',
    ...overrides,
  };
}

function renderModal(props: Partial<React.ComponentProps<typeof SubscriptionFormModal>> = {}) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <ToastProvider>
        <MemoryRouter>
          <SubscriptionFormModal
            open
            onOpenChange={vi.fn()}
            mode="edit"
            subscription={makeSub()}
            users={sampleUsers}
            {...props}
          />
        </MemoryRouter>
      </ToastProvider>
    </QueryClientProvider>,
  );
}

describe('SubscriptionFormModal', () => {
  beforeEach(() => {
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: sampleChains });
    vi.spyOn(usersApi, 'list').mockResolvedValue({ items: sampleUsers });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('omits expire_at when untouched and sends expire_at: null when Clear Expiry is clicked', async () => {
    const user = userEvent.setup();
    const patchSpy = vi.spyOn(subscriptionsApi, 'patch').mockResolvedValue(makeSub());

    const { rerender } = renderModal({ mode: 'edit', subscription: makeSub() });

    const noteInput = screen.getByLabelText(/Note/);
    await user.clear(noteInput);
    await user.type(noteInput, 'Updated note');
    await user.click(screen.getByRole('button', { name: 'Save Changes' }));

    await waitFor(() => {
      expect(patchSpy).toHaveBeenCalledTimes(1);
    });
    const firstPayload = patchSpy.mock.calls[0]?.[1];
    expect(firstPayload).toEqual({ note: 'Updated note' });
    expect(Object.prototype.hasOwnProperty.call(firstPayload, 'expire_at')).toBe(false);

    patchSpy.mockClear();
    rerender(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <ToastProvider>
          <MemoryRouter>
            <SubscriptionFormModal
              open
              onOpenChange={vi.fn()}
              mode="edit"
              subscription={makeSub({ id: 6 })}
              users={sampleUsers}
            />
          </MemoryRouter>
        </ToastProvider>
      </QueryClientProvider>,
    );

    await user.click(screen.getByRole('button', { name: 'Clear Expiry' }));
    await user.click(screen.getByRole('button', { name: 'Save Changes' }));

    await waitFor(() => {
      expect(patchSpy).toHaveBeenCalledWith(6, { expire_at: null });
    });
  });

  it('supports traffic_limit_bytes: 0 (Unlimited) and chain_ids: [] (unbind all)', async () => {
    const user = userEvent.setup();
    const patchSpy = vi.spyOn(subscriptionsApi, 'patch').mockResolvedValue(makeSub());

    renderModal({ mode: 'edit', subscription: makeSub() });

    await screen.findByText('eu-relay');
    await user.click(screen.getByRole('button', { name: 'Unlimited' }));
    await user.click(screen.getByRole('button', { name: 'Clear All' }));
    await user.click(screen.getByRole('button', { name: 'Save Changes' }));

    await waitFor(() => {
      expect(patchSpy).toHaveBeenCalledWith(5, {
        traffic_limit_bytes: 0,
        chain_ids: [],
      });
    });
  });

  it('displays inline 409 duplicate name conflict error on create', async () => {
    const user = userEvent.setup();
    vi.spyOn(subscriptionsApi, 'create').mockRejectedValue(
      new ApiError({
        status: 409,
        code: 'conflict',
        error: 'subscription name already exists for user',
      }),
    );

    renderModal({ mode: 'create', subscription: null, defaultUserId: 1 });

    await user.click(screen.getByRole('button', { name: 'Create Subscription' }));

    const errors = await screen.findAllByText('subscription name already exists for user');
    expect(errors.length).toBeGreaterThanOrEqual(1);
  });

  it('sends RFC3339 expire_at when date is changed and reset_traffic: true when checked', async () => {
    const user = userEvent.setup();
    const patchSpy = vi.spyOn(subscriptionsApi, 'patch').mockResolvedValue(makeSub());

    renderModal({ mode: 'edit', subscription: makeSub() });

    const expireInput = screen.getByLabelText(/Expiration Date/);
    await user.clear(expireInput);
    await user.type(expireInput, '2027-06-01');
    await user.click(screen.getByRole('checkbox', { name: 'Reset used traffic to 0' }));
    await user.click(screen.getByRole('button', { name: 'Save Changes' }));

    await waitFor(() => {
      expect(patchSpy).toHaveBeenCalledWith(5, {
        expire_at: '2027-06-01T00:00:00Z',
        reset_traffic: true,
      });
    });
  });

  it('rejects cleared Traffic Limit (GiB) instead of silently submitting 0 Unlimited in create and edit modes (M-02)', async () => {
    const user = userEvent.setup();
    const createSpy = vi.spyOn(subscriptionsApi, 'create');
    const patchSpy = vi.spyOn(subscriptionsApi, 'patch').mockResolvedValue(makeSub());

    const { rerender } = renderModal({ mode: 'create', subscription: null, defaultUserId: 1 });

    const limitInput = screen.getByLabelText(/Traffic Limit/i);
    await user.clear(limitInput);
    await user.click(screen.getByRole('button', { name: 'Create Subscription' }));

    expect(await screen.findByText('Enter 0 for unlimited or a positive GiB limit.')).toBeInTheDocument();
    expect(createSpy).not.toHaveBeenCalled();

    // Edit mode also rejects cleared Traffic Limit
    rerender(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <ToastProvider>
          <MemoryRouter>
            <SubscriptionFormModal
              open
              onOpenChange={vi.fn()}
              mode="edit"
              subscription={makeSub()}
              users={sampleUsers}
            />
          </MemoryRouter>
        </ToastProvider>
      </QueryClientProvider>,
    );

    const editLimitInput = screen.getByLabelText(/Traffic Limit/i);
    await user.clear(editLimitInput);
    await user.click(screen.getByRole('button', { name: 'Save Changes' }));

    expect(await screen.findByText('Enter 0 for unlimited or a positive GiB limit.')).toBeInTheDocument();
    expect(patchSpy).not.toHaveBeenCalled();

    // Clicking Unlimited sets explicit '0' and submits cleanly
    await user.click(screen.getByRole('button', { name: 'Unlimited' }));
    await user.click(screen.getByRole('button', { name: 'Save Changes' }));

    await waitFor(() => {
      expect(patchSpy).toHaveBeenCalledWith(5, { traffic_limit_bytes: 0 });
    });
  });
});
