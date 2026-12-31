import { screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { MOCK_NODES, MOCK_PROVIDERS } from '@/app/mocks/fixtures';
import { MOCK_PROVIDER_CATALOG } from '@/app/mocks/fixturesProviders';
import { createUser, renderWithProviders } from '@/test/testUtils';
import { ProviderDetailDrawer } from '../ui/ProviderDetailDrawer';

describe('ProviderDetailDrawer', () => {
  it('renders deduplicated config, bound nodes without arrows, and wires Test Connection + Edit', async () => {
    const user = createUser();
    const onTestConnection = vi.fn();
    const onEdit = vi.fn();

    const provider = MOCK_PROVIDERS.find((p) => p.category === 'dns') ?? MOCK_PROVIDERS[0]!;
    const descriptor = MOCK_PROVIDER_CATALOG.find((d) => d.kind === provider.kind);

    renderWithProviders(
      <ProviderDetailDrawer
        provider={provider}
        descriptor={descriptor}
        boundNodes={[MOCK_NODES[0]!]}
        canMutate
        onClose={vi.fn()}
        onTestConnection={onTestConnection}
        onEdit={onEdit}
      />,
      { routes: [{ path: '/nodes/$id', element: <div>Node target</div> }] },
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: provider.name })).toBeInTheDocument();
    expect(within(dialog).getByRole('link', { name: /core-de-02/i })).toHaveAttribute('href', '/nodes/1');
    expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();

    await user.click(within(dialog).getByRole('button', { name: 'Test Connection' }));
    expect(onTestConnection).toHaveBeenCalledWith(provider);

    await user.click(within(dialog).getByTestId('provider-detail-edit-button'));
    expect(onEdit).toHaveBeenCalledWith(provider);
  });

  it('hides Test Connection and Edit in viewer read-only mode', async () => {
    const provider = MOCK_PROVIDERS[0]!;
    renderWithProviders(
      <ProviderDetailDrawer
        provider={provider}
        boundNodes={[]}
        canMutate={false}
        onClose={vi.fn()}
        onTestConnection={vi.fn()}
        onEdit={vi.fn()}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByTestId('provider-detail-edit-button')).not.toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: 'Test Connection' })).not.toBeInTheDocument();
  });
});
