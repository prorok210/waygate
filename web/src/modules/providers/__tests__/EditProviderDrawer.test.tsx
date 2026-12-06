import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { providersApi } from '@/modules/providers';
import { renderWithProviders } from '@/test/testUtils';
import { EditProviderDrawer } from '../ui/EditProviderDrawer';
import { SAMPLE_CATALOG, SAMPLE_PROVIDERS, makeNode } from './fixtures';

const CF_DESCRIPTOR = SAMPLE_CATALOG.find((d) => d.kind === 'cloudflare')!;
const SB_DESCRIPTOR = SAMPLE_CATALOG.find((d) => d.kind === 'sprintbox')!;
const CF_PROVIDER = SAMPLE_PROVIDERS.find((p) => p.kind === 'cloudflare')!;

describe('EditProviderDrawer', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('prefills name and public_config, shows keep-secret hint, and patches non-secret updates without overwriting secret', async () => {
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
    expect(within(dialog).getByText('Leave empty to keep the current secret')).toBeInTheDocument();
    expect(within(dialog).getByText('edge-eu-01')).toBeInTheDocument();

    const nameInput = within(dialog).getByLabelText(/Provider Instance Name/i);
    const zoneInput = within(dialog).getByLabelText(/Default Zone ID/i);
    expect(nameInput).toHaveValue('cf-dns');
    expect(zoneInput).toHaveValue('zone-example-001');

    await user.clear(nameInput);
    await user.type(nameInput, 'cf-dns-edited');
    await user.clear(zoneInput);
    await user.type(zoneInput, 'zone-example-002');

    await user.click(within(dialog).getByRole('button', { name: 'Save Changes' }));

    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(CF_PROVIDER.id, {
        name: 'cf-dns-edited',
        config: { zone_id: 'zone-example-002' },
      }),
    );
    expect(onUpdated).toHaveBeenCalledWith(updatedDto);
    expect(onClose).toHaveBeenCalled();
  });

  it('runs Test Connection with provider_id and still allows Save Changes when connection test fails', async () => {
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

    // Editing another field clears stale test state, failing test does not block Save Changes.
    await user.clear(zoneInput);
    expect(within(dialog).queryByTestId('provider-test-result')).not.toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Test Connection' }));
    const failedBanner = await within(dialog).findByTestId('provider-test-result');
    expect(within(failedBanner).getByText(/Authentication failed \(HTTP 401\)/i)).toBeInTheDocument();

    const saveBtn = within(dialog).getByRole('button', { name: 'Save Changes' });
    expect(saveBtn).toBeEnabled();
    await user.click(saveBtn);

    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(CF_PROVIDER.id, {
        name: 'cf-dns',
        config: {},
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
});
