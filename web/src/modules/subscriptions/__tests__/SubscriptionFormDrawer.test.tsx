import type { ComponentProps } from 'react';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { renderWithProviders } from '@/test/testUtils';
import { subscriptionsApi } from '../api/subscriptions.queries';
import { SubscriptionFormDrawer } from '../ui/SubscriptionFormDrawer';

const sampleChains: Schemas['ChainDTO'][] = [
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

const sampleUsers: Schemas['UserDTO'][] = [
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

function makeSub(overrides: Partial<Schemas['SubscriptionDTO']> = {}): Schemas['SubscriptionDTO'] {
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

function renderDrawer(props: Partial<ComponentProps<typeof SubscriptionFormDrawer>> = {}) {
  return renderWithProviders(
    <SubscriptionFormDrawer
      open
      onOpenChange={vi.fn()}
      mode="edit"
      subscription={makeSub()}
      users={sampleUsers}
      chains={sampleChains}
      {...props}
    />,
  );
}

describe('SubscriptionFormDrawer', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('omits expire_at when untouched and sends expire_at: null when Clear Expiry is clicked', async () => {
    const user = userEvent.setup({ delay: null });
    const patchSpy = vi.spyOn(subscriptionsApi, 'patch').mockResolvedValue(makeSub());

    const { rerender } = renderDrawer({ mode: 'edit', subscription: makeSub() });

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
      <SubscriptionFormDrawer
        open
        onOpenChange={vi.fn()}
        mode="edit"
        subscription={makeSub({ id: 6 })}
        users={sampleUsers}
        chains={sampleChains}
      />,
    );

    await user.click(screen.getByRole('button', { name: 'Clear Expiry' }));
    await user.click(screen.getByRole('button', { name: 'Save Changes' }));

    await waitFor(() => {
      expect(patchSpy).toHaveBeenCalledWith(6, { expire_at: null });
    });
  });

  it('supports traffic_limit_bytes: 0 (Unlimited) and chain_ids: [] (unbind all)', async () => {
    const user = userEvent.setup({ delay: null });
    const patchSpy = vi.spyOn(subscriptionsApi, 'patch').mockResolvedValue(makeSub());

    renderDrawer({ mode: 'edit', subscription: makeSub() });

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
    const user = userEvent.setup({ delay: null });
    vi.spyOn(subscriptionsApi, 'create').mockRejectedValue(
      new ApiError({
        status: 409,
        code: 'conflict',
        error: 'subscription name already exists for user',
      }),
    );

    renderDrawer({ mode: 'create', subscription: null, defaultUserId: 1 });

    await user.click(screen.getByRole('button', { name: 'Create Subscription' }));

    const errors = await screen.findAllByText('subscription name already exists for user');
    expect(errors.length).toBeGreaterThanOrEqual(1);
  });

  it('sends RFC3339 expire_at when date is changed and reset_traffic: true when checked', async () => {
    const user = userEvent.setup({ delay: null });
    const patchSpy = vi.spyOn(subscriptionsApi, 'patch').mockResolvedValue(makeSub());

    renderDrawer({ mode: 'edit', subscription: makeSub() });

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
    const user = userEvent.setup({ delay: null });
    const createSpy = vi.spyOn(subscriptionsApi, 'create');
    const patchSpy = vi.spyOn(subscriptionsApi, 'patch').mockResolvedValue(makeSub());

    const { rerender } = renderDrawer({ mode: 'create', subscription: null, defaultUserId: 1 });

    const limitInput = screen.getByLabelText(/Traffic Limit/i);
    await user.clear(limitInput);
    await user.click(screen.getByRole('button', { name: 'Create Subscription' }));

    expect(await screen.findByText('Enter 0 for unlimited or a positive GiB limit.')).toBeInTheDocument();
    expect(createSpy).not.toHaveBeenCalled();

    rerender(
      <SubscriptionFormDrawer
        open
        onOpenChange={vi.fn()}
        mode="edit"
        subscription={makeSub()}
        users={sampleUsers}
        chains={sampleChains}
      />,
    );

    const editLimitInput = screen.getByLabelText(/Traffic Limit/i);
    await user.clear(editLimitInput);
    await user.click(screen.getByRole('button', { name: 'Save Changes' }));

    expect(await screen.findByText('Enter 0 for unlimited or a positive GiB limit.')).toBeInTheDocument();
    expect(patchSpy).not.toHaveBeenCalled();

    await user.click(screen.getByRole('button', { name: 'Unlimited' }));
    expect(editLimitInput).toHaveValue(0);
    await user.click(screen.getByRole('button', { name: 'Save Changes' }));

    await waitFor(() => {
      expect(patchSpy).toHaveBeenCalledWith(5, { traffic_limit_bytes: 0 });
    });
  });

  it('resolves entry_port=0 to HAProxy default_listen_port and Xray 443 in the chain checklist', () => {
    const haproxyNode = {
      id: 91,
      name: 'relay-ha-8443',
      agent_addr: '10.250.0.91:9223',
      behind_sni_mux: false,
      exit_sni_mux: false,
      client_transport: 'xhttp',
      transit_transport: 'xhttp',
      config_mode: 'managed',
      core_type: 'haproxy',
      core_config: { default_listen_port: 8443 },
      cover_tls_port: 9443,
      direct_port: 8443,
      transit_port: 8444,
      dns_provider_id: null,
      dns_provider_meta: {},
      ipv4_drift: false,
      ipv6_drift: false,
      enabled: true,
      host_label_base: '',
      last_config_hash: '',
      last_core_version: '',
      last_xray_version: '',
      last_error: '',
      last_seen_at: null,
      public_domain: '',
      public_ipv4: '198.51.100.91',
      public_ipv6: '',
      publish_ipv6: false,
      reality_dest: '',
      reality_mode: 'self_steal',
      reality_public_key: '',
      reality_short_id: '',
      reality_sni: '',
      wg_ip: '10.250.0.91',
      created_at: '2026-10-01T00:00:00Z',
      updated_at: '2026-10-01T00:00:00Z',
    } as Schemas['NodeDTO'];

    const autoHaChain: Schemas['ChainDTO'] = {
      ...sampleChains[0]!,
      id: 10,
      name: 'ha-auto-chain',
      entry_port: 0,
      hops: [
        {
          id: 101,
          hop_order: 0,
          kind: 'node',
          node_id: 91,
          node_name: 'relay-ha-8443',
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
      ],
    };

    const autoXrayChain: Schemas['ChainDTO'] = {
      ...sampleChains[0]!,
      id: 11,
      name: 'xray-auto-chain',
      entry_port: 0,
      hops: [],
    };

    renderDrawer({
      mode: 'create',
      subscription: null,
      chains: [autoHaChain, autoXrayChain, sampleChains[1]!],
      nodes: [haproxyNode],
    });

    const haRow = screen.getByText('ha-auto-chain').closest('label')!;
    expect(haRow).toHaveTextContent(':8443 (default)');
    expect(haRow.textContent).not.toContain(':0');

    const xrayRow = screen.getByText('xray-auto-chain').closest('label')!;
    expect(xrayRow).toHaveTextContent(':443 (default)');
    expect(xrayRow.textContent).not.toContain(':0');

    const customRow = screen.getByText('us-direct').closest('label')!;
    expect(customRow).toHaveTextContent(':8443');
    expect(customRow.textContent).not.toContain('default');
  });
});
