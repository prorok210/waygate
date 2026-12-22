import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { providersApi } from '@/modules/providers';
import { renderWithProviders, selectRadixOption } from '@/test/testUtils';
import { EditProviderDrawer } from '../ui/EditProviderDrawer';
import { ProviderConfigDialog } from '../ui/ProviderConfigDialog';
import { SAMPLE_CATALOG, SAMPLE_PROVIDERS, makeNode } from './fixtures';

const CF_DESCRIPTOR = SAMPLE_CATALOG.find((d) => d.kind === 'cloudflare')!;
const CF_PROVIDER = SAMPLE_PROVIDERS[0]!;

const MOCK_ZONES = [
  { id: 'zone-example-001', name: 'example.com', status: 'active' },
  { id: 'zone-example-002', name: 'edge.example.com', status: 'active' },
  { id: 'zone-staging-01', name: 'staging.example.com', status: 'active' },
];

describe('EditProviderDrawer', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'listZones').mockResolvedValue({ items: MOCK_ZONES });
  });

  it('auto-loads Cloudflare zones with stored provider_id, shows scopes note, guards secret, and patches selected zone without touching token', async () => {
    const user = userEvent.setup({ delay: null });
    const onClose = vi.fn();
    const onUpdated = vi.fn();
    const onSelectNode = vi.fn();
    const boundNode = makeNode({ id: 10, name: 'edge-eu-01', dns_provider_id: CF_PROVIDER.id });
    const updatedDto = {
      ...CF_PROVIDER,
      name: 'cf-dns-edited',
      public_config: { zone_id: 'zone-example-002' },
      updated_at: '2026-12-06T00:00:00Z',
    };
    const patchSpy = vi.spyOn(providersApi, 'patch').mockResolvedValue(updatedDto);

    renderWithProviders(
      <EditProviderDrawer
        provider={CF_PROVIDER}
        descriptor={CF_DESCRIPTOR}
        boundNodes={[boundNode]}
        onSelectNode={onSelectNode}
        onUpdated={onUpdated}
        onClose={onClose}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/Edit Provider · cf-dns-primary/i)).toBeInTheDocument();
    expect(within(dialog).getByTestId('saved-secret-api_token')).toBeInTheDocument();
    expect(within(dialog).getByTestId('cloudflare-token-scopes-note')).toBeInTheDocument();
    expect(within(dialog).getByText('Token configured')).toBeInTheDocument();
    expect(within(dialog).queryByText('••••••••')).not.toBeInTheDocument();
    expect(within(dialog).queryByText(/Locked kind/i)).not.toBeInTheDocument();
    expect(within(dialog).queryByText('Built-in')).not.toBeInTheDocument();
    expect(within(dialog).queryByText('DNS')).not.toBeInTheDocument();
    expect(dialog.querySelector('input[type="password"]')).toBeNull();
    expect(within(dialog).queryByText('edge-eu-01')).not.toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Save Changes' })).toBeDisabled();

    // Bound nodes are shown via hover/click popover with clickable node navigation
    await user.click(within(dialog).getByTestId('provider-bound-nodes-trigger'));
    const nodesPopover = await screen.findByTestId('provider-bound-nodes-popover');
    await user.click(within(nodesPopover).getByRole('button', { name: 'edge-eu-01' }));
    expect(onSelectNode).toHaveBeenCalledWith(boundNode);
    await user.keyboard('{Escape}');

    // Capability badge displays help tooltip on interaction
    await user.click(within(dialog).getByTestId('capability-badge-manage_dns'));
    expect(await screen.findByTestId('capability-help-manage_dns')).toHaveTextContent(
      /updates A\/AAAA DNS records/i,
    );
    await user.keyboard('{Escape}');

    await waitFor(() =>
      expect(providersApi.listZones).toHaveBeenCalledWith(
        { kind: 'cloudflare', provider_id: CF_PROVIDER.id },
        expect.anything(),
      ),
    );

    const nameInput = within(dialog).getByLabelText(/Provider Instance Name/i);
    expect(nameInput).toHaveValue('cf-dns-primary');
    expect(nameInput).toHaveAttribute('autocomplete', 'off');

    await user.clear(nameInput);
    await user.type(nameInput, 'cf-dns-edited');
    await selectRadixOption(user, within(dialog).getByLabelText(/Default Zone/i), /edge\.example\.com/);

    const saveBtn = within(dialog).getByRole('button', { name: 'Save Changes' });
    expect(saveBtn).toBeEnabled();
    await user.click(saveBtn);

    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(CF_PROVIDER.id, {
        name: 'cf-dns-edited',
        config: { zone_id: 'zone-example-002' },
      }),
    );
    expect(onUpdated).toHaveBeenCalledWith(updatedDto);
    expect(onClose).toHaveBeenCalled();
  });

  it('supports explicit secret replacement with autocomplete="new-password" and visible secondary Cancel replacement button', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(
      <EditProviderDrawer provider={CF_PROVIDER} descriptor={CF_DESCRIPTOR} onClose={vi.fn()} />,
    );

    const dialog = await screen.findByRole('dialog');
    const zeroPill = within(dialog).getByTestId('provider-bound-nodes-zero');
    expect(zeroPill).toHaveTextContent('0');
    expect(zeroPill).toHaveClass('waygate-pill', 'h-5', 'px-2.5', 'mono');
    await user.click(within(dialog).getByRole('button', { name: 'Replace API Token' }));

    const secretInput = within(dialog).getByLabelText(/API Token/i);
    expect(secretInput).toHaveAttribute('autocomplete', 'new-password');
    await user.type(secretInput, 'new-rotated-secret');
    expect(within(dialog).getByRole('button', { name: 'Save Changes' })).toBeEnabled();

    const cancelReplaceBtn = within(dialog).getByRole('button', { name: 'Cancel replacement' });
    expect(cancelReplaceBtn.className).toMatch(/border/);
    await user.click(cancelReplaceBtn);
    expect(dialog.querySelector('input[type="password"]')).toBeNull();
    expect(within(dialog).getByTestId('saved-secret-api_token')).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Save Changes' })).toBeDisabled();
  });

  it('runs Test Connection with provider_id (sending "" when zone cleared) and still allows Save Changes when connection test fails', async () => {
    const user = userEvent.setup({ delay: null });
    const onClose = vi.fn();
    const onConnectionTested = vi.fn();

    const testSpy = vi
      .spyOn(providersApi, 'testConfig')
      .mockResolvedValueOnce({
        ok: true,
        latency_ms: 29,
        detail: 'Cloudflare zone accessible',
        account_hint: 'edge.example.com',
      })
      .mockResolvedValueOnce({
        ok: false,
        latency_ms: 51,
        detail: 'Authentication failed (HTTP 401)',
      });
    const patchSpy = vi.spyOn(providersApi, 'patch').mockResolvedValue({
      ...CF_PROVIDER,
      public_config: {},
      configured_keys: ['api_token'],
    });

    renderWithProviders(
      <EditProviderDrawer
        provider={CF_PROVIDER}
        descriptor={CF_DESCRIPTOR}
        onConnectionTested={onConnectionTested}
        onClose={onClose}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(within(dialog).getByLabelText(/Default Zone/i)).toBeEnabled());

    await selectRadixOption(user, within(dialog).getByLabelText(/Default Zone/i), /edge\.example\.com/);
    await user.click(within(dialog).getByRole('button', { name: 'Test Connection' }));

    await waitFor(() =>
      expect(testSpy).toHaveBeenCalledWith({
        kind: 'cloudflare',
        config: { zone_id: 'zone-example-002' },
        provider_id: CF_PROVIDER.id,
      }),
    );
    expect(onConnectionTested).toHaveBeenCalledWith(
      CF_PROVIDER.id,
      expect.objectContaining({ ok: true, latencyMs: 29 }),
      false,
    );
    const resultBanner = await within(dialog).findByTestId('provider-test-result');
    expect(within(resultBanner).getByText('Connection verified')).toBeInTheDocument();
    expect(within(resultBanner).getByText('Cloudflare zone accessible')).toBeInTheDocument();
    expect(within(resultBanner).queryByText('29 ms')).not.toBeInTheDocument();
    expect(within(resultBanner).queryByText('edge.example.com')).not.toBeInTheDocument();

    // Clearing zone sends zone_id: "" in both Test Connection and PATCH (partial-merge clear)
    await selectRadixOption(user, within(dialog).getByLabelText(/Default Zone/i), /Not selected/);
    expect(within(dialog).queryByTestId('provider-test-result')).not.toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Test Connection' }));
    await waitFor(() =>
      expect(testSpy).toHaveBeenLastCalledWith({
        kind: 'cloudflare',
        config: { zone_id: '' },
        provider_id: CF_PROVIDER.id,
      }),
    );
    const failedBanner = await within(dialog).findByTestId('provider-test-result');
    expect(within(failedBanner).getByText(/Authentication failed \(HTTP 401\)/i)).toBeInTheDocument();

    const saveBtn = within(dialog).getByRole('button', { name: 'Save Changes' });
    expect(saveBtn).toBeEnabled();
    await user.click(saveBtn);

    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(CF_PROVIDER.id, {
        name: 'cf-dns-primary',
        config: { zone_id: '' },
      }),
    );
    expect(onClose).toHaveBeenCalled();
  });

  it('auto-expands Advanced options with read-only API Base URL when provider has a saved custom base_url and hides it when unset', async () => {
    const cfCustom = {
      id: 7,
      name: 'cf-custom-url',
      kind: 'cloudflare',
      category: 'dns' as const,
      configured_keys: ['api_token', 'base_url'],
      public_config: {
        base_url: 'https://proxy.example.com/client/v4',
      },
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    };

    const { rerender } = renderWithProviders(
      <EditProviderDrawer provider={cfCustom} descriptor={CF_DESCRIPTOR} onClose={vi.fn()} />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByTestId('saved-secret-api_token')).toBeVisible();
    expect(within(dialog).getByTestId('cloudflare-token-scopes-note')).toBeVisible();
    const baseUrlInput = within(dialog).getByLabelText(/API Base URL/i);
    expect(baseUrlInput).toHaveValue('https://proxy.example.com/client/v4');
    expect(baseUrlInput).toHaveAttribute('readonly');

    // Stored zone loading for a saved custom base_url omits config so backend never requires step-up.
    await waitFor(() =>
      expect(providersApi.listZones).toHaveBeenCalledWith(
        { kind: 'cloudflare', provider_id: cfCustom.id },
        expect.anything(),
      ),
    );

    // Standard provider without custom base_url hides the field completely.
    rerender(<EditProviderDrawer provider={CF_PROVIDER} descriptor={CF_DESCRIPTOR} onClose={vi.fn()} />);
    expect(within(dialog).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument();
  });

  it('separates catalog loading skeleton from permanently missing descriptor warning and disables Test Connection', async () => {
    const unknownProvider = {
      id: 99,
      name: 'unknown-dns',
      kind: 'unknown-dns',
      category: 'dns' as const,
      configured_keys: [],
      public_config: {},
      created_at: '2026-11-01T00:00:00Z',
      updated_at: '2026-11-01T00:00:00Z',
    };

    const { rerender } = renderWithProviders(
      <EditProviderDrawer
        provider={unknownProvider}
        descriptor={undefined}
        catalogLoading={true}
        onClose={vi.fn()}
      />,
    );

    const loadingDialog = await screen.findByRole('dialog');
    expect(within(loadingDialog).getByLabelText('Loading provider schema…')).toBeInTheDocument();
    expect(within(loadingDialog).getByLabelText(/Provider Instance Name/i)).toBeDisabled();
    expect(within(loadingDialog).getByRole('button', { name: 'Test Connection' })).toBeDisabled();

    rerender(
      <EditProviderDrawer
        provider={unknownProvider}
        descriptor={undefined}
        catalogLoading={false}
        onClose={vi.fn()}
      />,
    );

    const missingDialog = await screen.findByRole('dialog');
    expect(within(missingDialog).getByText('Provider schema unavailable')).toBeInTheDocument();
    expect(within(missingDialog).getByRole('button', { name: 'Test Connection' })).toBeDisabled();
  });

  it('shows retryable catalog load error, preserves edits on background updated_at change, and resets state when switching provider instances', async () => {
    const user = userEvent.setup({ delay: null });
    const onRetryCatalog = vi.fn();

    const { rerender } = renderWithProviders(
      <EditProviderDrawer
        provider={CF_PROVIDER}
        descriptor={undefined}
        catalogLoading={false}
        catalogError="500: catalog unavailable"
        onRetryCatalog={onRetryCatalog}
        onClose={vi.fn()}
      />,
    );

    const errDialog = await screen.findByRole('dialog');
    expect(within(errDialog).getByText('Failed to load provider schema')).toBeInTheDocument();
    expect(within(errDialog).queryByText('Provider schema unavailable')).not.toBeInTheDocument();
    await user.click(within(errDialog).getByRole('button', { name: 'Retry' }));
    expect(onRetryCatalog).toHaveBeenCalledTimes(1);

    rerender(
      <EditProviderDrawer
        provider={CF_PROVIDER}
        descriptor={CF_DESCRIPTOR}
        catalogLoading={false}
        catalogError={null}
        onClose={vi.fn()}
      />,
    );
    const activeDialog = await screen.findByRole('dialog');
    await waitFor(() => expect(within(activeDialog).getByLabelText(/Default Zone/i)).toBeEnabled());
    await selectRadixOption(user, within(activeDialog).getByLabelText(/Default Zone/i), /edge\.example\.com/);
    await user.click(within(activeDialog).getByRole('button', { name: 'Replace API Token' }));
    expect(within(activeDialog).getByLabelText(/API Token/i)).toBeInTheDocument();

    rerender(
      <EditProviderDrawer
        provider={{ ...CF_PROVIDER, updated_at: '2026-12-08T12:00:00Z' }}
        descriptor={CF_DESCRIPTOR}
        catalogLoading={false}
        catalogError={null}
        onClose={vi.fn()}
      />,
    );
    expect(within(activeDialog).getByLabelText(/Default Zone/i)).toHaveTextContent(/edge\.example\.com/);
    expect(within(activeDialog).getByLabelText(/API Token/i)).toBeInTheDocument();

    const secondCF = {
      ...CF_PROVIDER,
      id: 42,
      name: 'cf-staging',
      public_config: { zone_id: 'zone-staging-01' },
    };
    rerender(
      <EditProviderDrawer
        provider={secondCF}
        descriptor={CF_DESCRIPTOR}
        catalogLoading={false}
        catalogError={null}
        onClose={vi.fn()}
      />,
    );
    const switchedDialog = await screen.findByRole('dialog');
    await waitFor(() =>
      expect(within(switchedDialog).getByLabelText(/Default Zone/i)).toHaveTextContent(
        /staging\.example\.com/,
      ),
    );
    expect(switchedDialog.querySelector('input[type="password"]')).toBeNull();
    expect(within(switchedDialog).getByTestId('saved-secret-api_token')).toBeInTheDocument();
    expect(within(switchedDialog).getByRole('button', { name: 'Save Changes' })).toBeDisabled();
  });

  it('auto-expands collapsed Advanced section when a required advanced field fails validation', async () => {
    const user = userEvent.setup({ delay: null });
    const customWithRequiredAdvanced = {
      ...CF_DESCRIPTOR,
      kind: 'adv-dns',
      display_name: 'Adv DNS',
      source: 'builtin' as const,
      fields: [
        { key: 'api_token', label: 'API Token', type: 'password' as const, required: true, secret: true },
        {
          key: 'account_id',
          label: 'Account ID',
          type: 'text' as const,
          required: true,
          secret: false,
          advanced: true,
        },
      ],
    };

    renderWithProviders(
      <ProviderConfigDialog
        mode="create"
        open
        descriptor={customWithRequiredAdvanced}
        onOpenChange={vi.fn()}
      />,
    );
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText(/API Token/i), 'adv-tok');
    expect(within(dialog).queryByLabelText(/Account ID/i)).not.toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Create Provider' }));
    expect(await within(dialog).findByLabelText(/Account ID/i)).toBeInTheDocument();
    expect(within(dialog).getAllByText('Account ID is required.').length).toBeGreaterThan(0);
  });

  it('renders selectable allowed custom API origins for base_url and forces fresh API token when endpoint changes', async () => {
    const user = userEvent.setup({ delay: null });
    const selectableDesc = {
      ...CF_DESCRIPTOR,
      fields: CF_DESCRIPTOR.fields.map((field) =>
        field.key === 'base_url'
          ? {
              ...field,
              type: 'select' as const,
              placeholder: 'https://api.cloudflare.com',
              options: ['https://api.cloudflare.com', 'https://cf-proxy.example.com'],
            }
          : field,
      ),
    };
    const patchSpy = vi.spyOn(providersApi, 'patch').mockResolvedValue({
      ...CF_PROVIDER,
      public_config: { ...CF_PROVIDER.public_config, base_url: 'https://cf-proxy.example.com' },
    });

    const listZonesSpy = vi.mocked(providersApi.listZones);
    renderWithProviders(
      <EditProviderDrawer provider={CF_PROVIDER} descriptor={selectableDesc} onClose={vi.fn()} />,
    );
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByTestId('saved-secret-api_token')).toBeInTheDocument();

    // Initial stored zone lookup sends only { kind, provider_id } (no config).
    await waitFor(() =>
      expect(listZonesSpy).toHaveBeenCalledWith(
        { kind: 'cloudflare', provider_id: CF_PROVIDER.id },
        expect.anything(),
      ),
    );
    listZonesSpy.mockClear();

    // Expand Advanced section and pick allowed custom origin.
    await user.click(within(dialog).getByRole('button', { name: /Advanced/i }));
    const baseUrlSelect = within(dialog).getByLabelText(/API Base URL/i);
    await selectRadixOption(user, baseUrlSelect, /https:\/\/cf-proxy\.example\.com/);

    // Switching API Base URL without entering a fresh token MUST NOT fire listZones.
    expect(listZonesSpy).not.toHaveBeenCalled();

    // Secret field expands immediately as required without Cancel Replacement button.
    expect(within(dialog).queryByTestId('saved-secret-api_token')).not.toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: 'Cancel replacement' })).not.toBeInTheDocument();

    // Submitting without fresh token shows validation error and does NOT patch.
    await user.click(within(dialog).getByRole('button', { name: 'Save Changes' }));
    expect(
      await within(dialog).findByText(/Re-enter API Token when changing the API base URL/i),
    ).toBeInTheDocument();
    expect(patchSpy).not.toHaveBeenCalled();

    // Entering fresh token allows PATCH with both base_url and api_token.
    await user.type(within(dialog).getByLabelText(/API Token/i), 'fresh-proxy-cf-token');
    await user.click(within(dialog).getByRole('button', { name: 'Save Changes' }));
    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(CF_PROVIDER.id, {
        name: CF_PROVIDER.name,
        config: {
          api_token: 'fresh-proxy-cf-token',
          base_url: 'https://cf-proxy.example.com',
        },
      }),
    );
  });

  it('emits explicit base_url: "" on listZones when reverting a saved custom base_url back to official default', async () => {
    const user = userEvent.setup({ delay: null });
    const selectableDesc = {
      ...CF_DESCRIPTOR,
      fields: CF_DESCRIPTOR.fields.map((field) =>
        field.key === 'base_url'
          ? {
              ...field,
              type: 'select' as const,
              placeholder: 'https://api.cloudflare.com/client/v4',
              options: ['https://api.cloudflare.com/client/v4', 'https://cf-proxy.example.com/client/v4'],
            }
          : field,
      ),
    };
    const cfWithSavedProxy = {
      ...CF_PROVIDER,
      id: 7,
      name: 'cf-custom-proxy',
      configured_keys: ['api_token', 'base_url'],
      public_config: {
        base_url: 'https://cf-proxy.example.com/client/v4',
      },
    };
    const listZonesSpy = vi.mocked(providersApi.listZones);

    renderWithProviders(
      <EditProviderDrawer provider={cfWithSavedProxy} descriptor={selectableDesc} onClose={vi.fn()} />,
    );
    const dialog = await screen.findByRole('dialog');
    await waitFor(() =>
      expect(listZonesSpy).toHaveBeenCalledWith(
        { kind: 'cloudflare', provider_id: cfWithSavedProxy.id },
        expect.anything(),
      ),
    );
    listZonesSpy.mockClear();

    // Advanced is auto-expanded for saved custom base_url; revert to Default official endpoint.
    const baseUrlSelect = within(dialog).getByLabelText(/API Base URL/i);
    await selectRadixOption(user, baseUrlSelect, /Default \(https:\/\/api\.cloudflare\.com\/client\/v4\)/);
    expect(listZonesSpy).not.toHaveBeenCalled();

    // Enter a fresh official API token and trigger Load zones -> MUST include explicit base_url: "".
    await user.type(within(dialog).getByLabelText(/API Token/i), 'fresh-official-cf-token');
    await user.click(within(dialog).getByRole('button', { name: /Load zones|Reload zones/i }));

    await waitFor(() =>
      expect(listZonesSpy).toHaveBeenCalledWith({
        kind: 'cloudflare',
        config: {
          api_token: 'fresh-official-cf-token',
          base_url: '',
        },
        provider_id: cfWithSavedProxy.id,
      }),
    );
  });

  it('translates catalog description in RU via providers.catalogDescriptions.<kind>', async () => {
    renderWithProviders(
      <ProviderConfigDialog mode="create" open descriptor={CF_DESCRIPTOR} onOpenChange={vi.fn()} />,
      { lang: 'ru' },
    );
    const dialog = await screen.findByRole('dialog');
    expect(
      within(dialog).getByText(
        /Cloudflare API v4 для автоматического обновления A\/AAAA DNS-записей и выпуска ACME DNS-01\./i,
      ),
    ).toBeInTheDocument();
  });
});
