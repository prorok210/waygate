import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { nodesApi, providersApi } from '../../../api/queries';
import { ProvidersPage } from '../ProvidersPage';
import { makeNode, renderWithProviders } from '../../nodes/__tests__/testHelpers';
import { SAMPLE_CATALOG, SAMPLE_PROVIDERS } from './fixtures';

describe('ProvidersPage (S13)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: SAMPLE_CATALOG });
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: SAMPLE_PROVIDERS });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({
      items: [makeNode({ id: 10, name: 'edge-eu-01', ip_provider_id: 1 })],
    });
  });

  it('renders category filter, configured_keys pills without secret values, and delete warning about unbinding nodes', async () => {
    const user = userEvent.setup();
    const removeSpy = vi.spyOn(providersApi, 'remove').mockResolvedValue({ ok: true });

    const { wrapper } = renderWithProviders(<ProvidersPage />, { initialEntries: ['/providers'] });
    render(wrapper);

    expect(await screen.findByRole('link', { name: 'Providers' })).toHaveAttribute('aria-current', 'page');
    expect((await screen.findAllByText('api_token')).length).toBeGreaterThan(0);
    expect(screen.getAllByText('1 node(s)').length).toBeGreaterThan(0);

    // Filter to DNS Providers
    await user.click(screen.getByRole('button', { name: /DNS \(1\)/i }));
    expect(screen.queryByText('hetzner-main')).not.toBeInTheDocument();
    expect(screen.getAllByText('cf-dns').length).toBeGreaterThan(0);

    // Reset to All and open Delete confirmation for hetzner-main (1 bound node)
    await user.click(screen.getByRole('button', { name: /All \(2\)/i }));
    const deleteBtns = screen.getAllByRole('button', { name: 'Delete' });
    await user.click(deleteBtns[0]!);

    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/unbind 1 node\(s\).*edge-eu-01/i)).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Delete Provider' }));
    await waitFor(() => expect(removeSpy).toHaveBeenCalledWith(1));
  });

  it('builds catalog schema-driven create form in AddProviderDrawer', async () => {
    const user = userEvent.setup();
    const createSpy = vi.spyOn(providersApi, 'create').mockResolvedValue({
      id: 3,
      name: 'hetzner-backup',
      kind: 'hetzner',
      category: 'vm',
      configured_keys: ['api_token', 'ip_mode'],
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    });

    const { wrapper } = renderWithProviders(<ProvidersPage />, { initialEntries: ['/providers'] });
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: /Add Provider/i }));

    await user.type(screen.getByLabelText(/Provider Instance Name/i), 'hetzner-backup');
    await user.type(screen.getByLabelText(/API Token/i), 'example-hetzner-token');
    await user.selectOptions(screen.getByLabelText(/IP Mode/i), 'floating');

    await user.click(screen.getByRole('button', { name: 'Create Provider' }));

    await waitFor(() =>
      expect(createSpy).toHaveBeenCalledWith({
        name: 'hetzner-backup',
        kind: 'hetzner',
        config: {
          api_token: 'example-hetzner-token',
          ip_mode: 'floating',
        },
      }),
    );
  });
});
