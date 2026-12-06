import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ApiError } from '@/api/client';
import { providersApi } from '@/modules/providers';
import { renderWithProviders } from '@/test/testUtils';
import { RotateProviderCredentialsDrawer } from '../ui/RotateProviderCredentialsDrawer';
import { SAMPLE_CATALOG, SAMPLE_PROVIDERS, makeNode } from './fixtures';

describe('RotateProviderCredentialsDrawer (S13 3-Step Wizard)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: SAMPLE_CATALOG });
  });

  it('completes 3-step happy path: Create -> Sequential Rebind (preserving meta) -> Retire Legacy', async () => {
    const user = userEvent.setup();
    const nodes = [
      makeNode({ id: 10, name: 'edge-eu-01', ip_provider_id: 1, ip_provider_meta: { server_id: '101' } }),
      makeNode({ id: 11, name: 'edge-eu-02', ip_provider_id: 1, ip_provider_meta: { server_id: '102' } }),
    ];

    const createSpy = vi.spyOn(providersApi, 'create').mockResolvedValue({
      id: 9,
      name: 'hetzner-main-rotated',
      kind: 'hetzner',
      category: 'vm',
      configured_keys: ['api_token'],
      public_config: {},
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    });
    const rebindSpy = vi.fn().mockResolvedValue(makeNode());
    const removeSpy = vi.spyOn(providersApi, 'remove').mockResolvedValue({ ok: true });

    renderWithProviders(
      <RotateProviderCredentialsDrawer
        provider={SAMPLE_PROVIDERS[0]!}
        nodes={nodes}
        onRebindNode={rebindSpy}
        onClose={vi.fn()}
      />,
      { initialEntries: ['/providers'] },
    );

    // Step 1
    await user.type(await screen.findByLabelText(/API Token/i), 'example-rotated-token');
    await user.click(screen.getByRole('button', { name: /Step 1: Create Replacement/i }));

    await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(1));

    // Step 2: shows preserved meta keys and affected nodes
    expect(await screen.findByText('edge-eu-01')).toBeInTheDocument();
    expect(screen.getByText('edge-eu-02')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /Rebind 2 Node\(s\)/i }));

    await waitFor(() => expect(rebindSpy).toHaveBeenCalledTimes(2));
    // Must omit ip_provider_meta so existing meta stays preserved
    expect(rebindSpy).toHaveBeenNthCalledWith(1, 10, { ip_provider_id: 9 });
    expect(rebindSpy).toHaveBeenNthCalledWith(2, 11, { ip_provider_id: 9 });

    // Step 3 unlocked
    const retireBtn = await screen.findByRole('button', { name: /Step 3: Retire Legacy Provider/i });
    await user.click(retireBtn);

    await waitFor(() => expect(removeSpy).toHaveBeenCalledWith(1));
    expect(await screen.findByText(/Credential Rotation Complete/i)).toBeInTheDocument();
  });

  it('halts before Step 3 on partial Step 2 failure and retries only remaining failed/pending nodes', async () => {
    const user = userEvent.setup();
    const nodes = [
      makeNode({ id: 10, name: 'edge-eu-01', ip_provider_id: 1 }),
      makeNode({ id: 11, name: 'edge-eu-02', ip_provider_id: 1 }),
    ];

    vi.spyOn(providersApi, 'create').mockResolvedValue({
      id: 9,
      name: 'hetzner-main-rotated',
      kind: 'hetzner',
      category: 'vm',
      configured_keys: ['api_token'],
      public_config: {},
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    });

    const rebindSpy = vi
      .fn()
      .mockResolvedValueOnce(makeNode({ id: 10 }))
      .mockRejectedValueOnce(new ApiError({ status: 409, code: 'conflict', error: 'rotation in progress' }))
      .mockResolvedValueOnce(makeNode({ id: 11 }));

    const removeSpy = vi.spyOn(providersApi, 'remove').mockResolvedValue({ ok: true });

    renderWithProviders(
      <RotateProviderCredentialsDrawer
        provider={SAMPLE_PROVIDERS[0]!}
        nodes={nodes}
        onRebindNode={rebindSpy}
        onClose={vi.fn()}
      />,
      { initialEntries: ['/providers'] },
    );

    await user.type(await screen.findByLabelText(/API Token/i), 'example-rotated-token');
    await user.click(screen.getByRole('button', { name: /Step 1: Create Replacement/i }));

    await user.click(await screen.findByRole('button', { name: /Rebind 2 Node\(s\)/i }));

    // Halted on node 11: Step 3 must NOT be reachable and DELETE must NOT be called
    expect(await screen.findByText(/Rebind halted on node "edge-eu-02"/i)).toBeInTheDocument();
    expect(removeSpy).not.toHaveBeenCalled();
    expect(screen.queryByRole('button', { name: /Step 3: Retire Legacy Provider/i })).not.toBeInTheDocument();

    // Retry Remaining Nodes calls rebind ONLY for node 11 (node 10 already bound)
    await user.click(screen.getByRole('button', { name: /Retry Remaining Nodes/i }));
    await waitFor(() => expect(rebindSpy).toHaveBeenCalledTimes(3));
    expect(rebindSpy).toHaveBeenLastCalledWith(11, { ip_provider_id: 9 });

    // Now Step 3 unlocks
    expect(await screen.findByRole('button', { name: /Step 3: Retire Legacy Provider/i })).toBeEnabled();
  });
});
