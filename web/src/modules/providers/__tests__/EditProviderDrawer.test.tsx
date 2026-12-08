import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { providersApi } from '@/modules/providers';
import { renderWithProviders } from '@/test/testUtils';
import { EditProviderDrawer } from '../ui/EditProviderDrawer';
import { ProviderConfigDialog } from '../ui/ProviderConfigDialog';
import { SAMPLE_CATALOG, SAMPLE_PROVIDERS, makeNode } from './fixtures';

const CF_DESCRIPTOR = SAMPLE_CATALOG.find((d) => d.kind === 'cloudflare')!;
const SB_DESCRIPTOR = SAMPLE_CATALOG.find((d) => d.kind === 'sprintbox')!;
const CF_PROVIDER = SAMPLE_PROVIDERS.find((p) => p.kind === 'cloudflare')!;

describe('EditProviderDrawer', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('prefills name and public_config, guards stored secret behind explicit Replace button, disables Save when clean, and patches delta without touching secret', async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    const onUpdated = vi.fn();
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
        boundNodes={[makeNode({ id: 10, name: 'edge-eu-01', dns_provider_id: CF_PROVIDER.id })]}
        onUpdated={onUpdated}
        onClose={onClose}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/Edit Provider · cf-dns/i)).toBeInTheDocument();
    expect(within(dialog).getByTestId('saved-secret-api_token')).toBeInTheDocument();
    expect(within(dialog).getByText('Token saved')).toBeInTheDocument();
    expect(dialog.querySelector('input[type="password"]')).toBeNull();
    expect(within(dialog).getByText('edge-eu-01')).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Save Changes' })).toBeDisabled();

    const nameInput = within(dialog).getByLabelText(/Provider Instance Name/i);
    const zoneInput = within(dialog).getByLabelText(/Default Zone ID/i);
    expect(nameInput).toHaveValue('cf-dns');
    expect(nameInput).toHaveAttribute('autocomplete', 'off');
    expect(zoneInput).toHaveValue('zone-example-001');

    await user.clear(nameInput);
    await user.type(nameInput, 'cf-dns-edited');
    await user.clear(zoneInput);
    await user.type(zoneInput, 'zone-example-002');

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

  it('supports explicit secret replacement with autocomplete="new-password" and cancel restoration', async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <EditProviderDrawer provider={CF_PROVIDER} descriptor={CF_DESCRIPTOR} onClose={vi.fn()} />,
    );

    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Replace API Token' }));

    const secretInput = within(dialog).getByLabelText(/API Token/i);
    expect(secretInput).toHaveAttribute('autocomplete', 'new-password');
    await user.type(secretInput, 'new-rotated-secret');
    expect(within(dialog).getByRole('button', { name: 'Save Changes' })).toBeEnabled();

    await user.click(within(dialog).getByRole('button', { name: 'Cancel replacement' }));
    expect(dialog.querySelector('input[type="password"]')).toBeNull();
    expect(within(dialog).getByTestId('saved-secret-api_token')).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Save Changes' })).toBeDisabled();
  });

  it('runs Test Connection with provider_id (sending "" for cleared fields) and still allows Save Changes when connection test fails', async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();

    const testSpy = vi
      .spyOn(providersApi, 'testConfig')
      .mockResolvedValueOnce({
        ok: true,
        latency_ms: 29,
        detail: 'Cloudflare zone accessible',
        account_hint: 'example.com (zone-example-002)',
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
      <EditProviderDrawer provider={CF_PROVIDER} descriptor={CF_DESCRIPTOR} onClose={onClose} />,
    );

    const dialog = await screen.findByRole('dialog');
    const zoneInput = within(dialog).getByLabelText(/Default Zone ID/i);
    await user.clear(zoneInput);
    await user.type(zoneInput, 'zone-example-002');

    await user.click(within(dialog).getByRole('button', { name: 'Test Connection' }));

    await waitFor(() =>
      expect(testSpy).toHaveBeenCalledWith({
        kind: 'cloudflare',
        config: { zone_id: 'zone-example-002' },
        provider_id: CF_PROVIDER.id,
      }),
    );
    const resultBanner = await within(dialog).findByTestId('provider-test-result');
    expect(within(resultBanner).getByText('Connection verified')).toBeInTheDocument();
    expect(within(resultBanner).getByText('29 ms')).toBeInTheDocument();
    expect(within(resultBanner).getByText('example.com (zone-example-002)')).toBeInTheDocument();

    // Clearing zone_id sends zone_id: "" in both Test Connection and PATCH (partial-merge clear)
    await user.clear(zoneInput);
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
        name: 'cf-dns',
        config: { zone_id: '' },
      }),
    );
    expect(onClose).toHaveBeenCalled();
  });

  it('auto-expands Advanced options when provider has saved advanced public_config values', async () => {
    const sbProvider = {
      id: 7,
      name: 'sb-custom',
      kind: 'sprintbox',
      category: 'vm' as const,
      configured_keys: ['api_token', 'base_url'],
      public_config: { base_url: 'https://cp.example.com/api/v1' },
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    };

    renderWithProviders(
      <EditProviderDrawer provider={sbProvider} descriptor={SB_DESCRIPTOR} onClose={vi.fn()} />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByLabelText(/API Base URL/i)).toHaveValue('https://cp.example.com/api/v1');
  });

  it('separates catalog loading skeleton from permanently missing descriptor warning and disables Test Connection', async () => {
    const legacyManual = {
      id: 99,
      name: 'legacy-manual',
      kind: 'manual',
      category: 'vm' as const,
      configured_keys: [],
      public_config: {},
      created_at: '2026-11-01T00:00:00Z',
      updated_at: '2026-11-01T00:00:00Z',
    };

    const { rerender } = renderWithProviders(
      <EditProviderDrawer
        provider={legacyManual}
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
        provider={legacyManual}
        descriptor={undefined}
        catalogLoading={false}
        onClose={vi.fn()}
      />,
    );

    const missingDialog = await screen.findByRole('dialog');
    expect(within(missingDialog).getByText('Provider schema unavailable')).toBeInTheDocument();
    expect(within(missingDialog).getByRole('button', { name: 'Test Connection' })).toBeDisabled();
  });

  it('shows retryable catalog load error instead of deprecated warning, preserves edits on background updated_at change, and resets state when switching provider instances', async () => {
    const user = userEvent.setup();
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

    // Loaded descriptor: user edits zone_id and clicks Replace; background updated_at change must NOT wipe edits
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
    const zoneInput = within(activeDialog).getByLabelText(/Default Zone ID/i);
    await user.clear(zoneInput);
    await user.type(zoneInput, 'zone-unsaved-draft');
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
    expect(within(activeDialog).getByLabelText(/Default Zone ID/i)).toHaveValue('zone-unsaved-draft');
    expect(within(activeDialog).getByLabelText(/API Token/i)).toBeInTheDocument();

    // Switching to another Cloudflare instance cleanly resets Replace mode, values, and dirty state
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
    expect(within(switchedDialog).getByLabelText(/Default Zone ID/i)).toHaveValue('zone-staging-01');
    expect(switchedDialog.querySelector('input[type="password"]')).toBeNull();
    expect(within(switchedDialog).getByTestId('saved-secret-api_token')).toBeInTheDocument();
    expect(within(switchedDialog).getByRole('button', { name: 'Save Changes' })).toBeDisabled();
  });

  it('auto-expands collapsed Advanced section when a required advanced field fails validation', async () => {
    const user = userEvent.setup();
    const pluginWithRequiredAdvanced = {
      ...CF_DESCRIPTOR,
      kind: 'adv-plugin',
      display_name: 'Adv Plugin',
      source: 'plugin' as const,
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
        descriptor={pluginWithRequiredAdvanced}
        onOpenChange={vi.fn()}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByLabelText(/Account ID/i)).not.toBeInTheDocument();

    await user.type(within(dialog).getByLabelText(/Provider Instance Name/i), 'adv-test');
    await user.type(within(dialog).getByLabelText(/API Token/i), 'adv-secret');
    await user.click(within(dialog).getByRole('button', { name: 'Create Provider' }));

    expect(await within(dialog).findByLabelText(/Account ID/i)).toBeInTheDocument();
  });
});
