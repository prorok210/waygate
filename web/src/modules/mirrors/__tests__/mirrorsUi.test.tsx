import { act, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { resetMockState } from '@/app/mocks/handlers';
import { server, startServerMocks } from '@/app/mocks/node';
import { renderWithProviders, selectRadixOption } from '@/test/testUtils';
import { mirrorsKeys } from '../api/mirrors.queries';
import { MirrorDefaultsSettingsTab } from '../ui/MirrorDefaultsSettingsTab';
import { MirrorsSettingsTab } from '../ui/MirrorsSettingsTab';
import { NodeMirrorIndicator } from '../ui/NodeMirrorIndicator';

const REVERSE_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[3]!,
  connection_mode: 'reverse',
  tunnel: {
    connected: true,
    transport: 'mtls',
    remote_addr: '198.51.100.84:51234',
    uptime_sec: 1200,
  },
};

const DIRECT_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  connection_mode: 'direct',
};

const MIXED_NODES: Schemas['NodeDTO'][] = [DIRECT_NODE, REVERSE_NODE];

describe('Mirrors UI flows (MSW)', () => {
  beforeAll(() => {
    startServerMocks();
  });

  afterEach(() => {
    server.resetHandlers();
    resetMockState();
  });

  afterAll(() => {
    server.close();
  });

  it('deploys via bound zone + auto-generated Mirror Subdomain, edits on row click, and exposes primary Check plus overflow Edit/Disable/Delete actions without table Renew TLS', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<MirrorsSettingsTab nodes={MIXED_NODES} />, {
      route: '/',
      routes: [
        { path: '/nodes/$id', element: <div>Node detail</div> },
        { path: '/settings', element: <div>Settings</div> },
        { path: '/subscriptions', element: <div>Subscriptions</div> },
      ],
    });

    const table = await screen.findByRole('table');
    expect(within(table).getByText('https://sub-fi.example.com')).toBeInTheDocument();
    expect(within(table).getByText('https://backup-fi.example.com')).toBeInTheDocument();
    // No Renew TLS button on table rows; secondary actions live in the row overflow menu
    expect(within(table).queryByRole('button', { name: /Renew TLS/i })).not.toBeInTheDocument();
    expect(within(table).getAllByRole('button', { name: /Mirror actions for/i })).toHaveLength(3);

    // Filter by domain
    const searchInput = screen.getByPlaceholderText('Filter by domain or node…');
    await user.type(searchInput, 'backup-fi');
    expect(within(table).queryByText('https://sub-fi.example.com')).not.toBeInTheDocument();
    expect(within(table).getByText('https://backup-fi.example.com')).toBeInTheDocument();
    await user.clear(searchInput);
    expect(await within(table).findByText('https://sub-fi.example.com')).toBeInTheDocument();

    // Run manual healthcheck on row 2 directly
    await user.click(screen.getByTestId('mirror-check-2'));
    expect(await screen.findByText(/Healthcheck completed/i)).toBeInTheDocument();

    // Open create drawer -> pre-filled Mirror Subdomain on bound zone, defaults to :443, advanced fields collapsed
    await user.click(screen.getByTestId('add-mirror-button'));
    const subInput = (await screen.findByLabelText(/Mirror Subdomain/i)) as HTMLInputElement;
    expect(subInput.value).toMatch(/^[a-z]+-[a-z]+$/);
    const advToggle = screen.getByTestId('mirror-advanced-toggle');
    expect(advToggle).toHaveAttribute('aria-expanded', 'false');
    await user.click(advToggle);
    expect(advToggle).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByLabelText(/Listen Mode/i)).toBeInTheDocument();
    expect(screen.getByLabelText(/HTTPS Port/i)).toHaveValue(443);
    expect(screen.getByTestId('mirror-dns-proxied-checkbox')).toBeInTheDocument();

    // Regenerate produces a different word subdomain
    const initialSub = subInput.value;
    await user.click(screen.getByTestId('mirror-regenerate-subdomain'));
    expect(subInput.value).not.toBe(initialSub);

    // Subdomain is editable by hand
    await user.clear(subInput);
    await user.type(subInput, 'cedar-edge');
    expect(screen.getByTestId('mirror-url-preview')).toHaveTextContent('https://cedar-edge.example.com');

    // Clean preflight stays quiet (no noisy "Ready to deploy" box when everything is valid)
    expect(screen.queryByTestId('mirror-preflight-result')).not.toBeInTheDocument();

    // Deploy in 1 click using bound zone defaults -> returns promptly in Provisioning state
    await user.click(screen.getByTestId('mirror-submit-button'));
    expect(await screen.findByText(/provisioning in background/i)).toBeInTheDocument();
    const createdRow = (await within(table).findByText('https://cedar-edge.example.com')).closest('tr');
    expect(createdRow).not.toBeNull();
    expect(within(createdRow!).getByText('Provisioning')).toBeInTheDocument();

    // Click table row to inspect existing custom_pem row (#1), then transition to Edit Drawer
    const customPemRow = within(table).getByText('https://sub-fi.example.com').closest('tr')!;
    await user.click(customPemRow);
    expect(await screen.findByTestId('mirror-detail-drawer')).toBeInTheDocument();
    await user.click(screen.getByTestId('mirror-detail-edit-button'));
    expect(
      await screen.findByText('Existing encrypted certificate & private key are stored on server.'),
    ).toBeInTheDocument();
    await user.click(screen.getByTestId('mirror-replace-cert-button'));
    expect(screen.getByLabelText(/Certificate PEM/i)).toBeInTheDocument();
    await user.click(screen.getByTestId('mirror-cancel-replace-cert-button'));
    expect(screen.queryByLabelText(/Certificate PEM/i)).not.toBeInTheDocument();
    expect(screen.queryByTestId('mirror-preflight-result')).not.toBeInTheDocument();
    const editSub = screen.getByLabelText(/Mirror Subdomain/i);
    await user.clear(editSub);
    await user.type(editSub, 'sub-fi-v2');
    await user.click(screen.getByTestId('mirror-submit-button'));
    expect(await within(table).findByText('https://sub-fi-v2.example.com')).toBeInTheDocument();

    // Toggle disabled + delete created Auto-DNS mirror via row overflow menu
    await user.click(
      within(table).getByRole('button', { name: 'Mirror actions for cedar-edge.example.com' }),
    );
    await user.click(await screen.findByRole('menuitem', { name: 'Disable cedar-edge.example.com' }));
    expect(await screen.findByText('Mirror disabled')).toBeInTheDocument();

    await user.click(
      within(table).getByRole('button', { name: 'Mirror actions for cedar-edge.example.com' }),
    );
    await user.click(await screen.findByRole('menuitem', { name: 'Delete cedar-edge.example.com' }));
    const confirmDialog = await screen.findByRole('alertdialog');
    expect(within(confirmDialog).getByTestId('mirror-delete-cleanup-dns')).toBeChecked();
    await user.click(within(confirmDialog).getByRole('button', { name: 'Delete Mirror' }));
    await waitFor(() => {
      expect(within(table).queryByText('https://cedar-edge.example.com')).not.toBeInTheDocument();
    });
  });

  it('supports Renew TLS inside Edit Drawer, manual domain mode, and hides Cloudflare proxy for non-Cloudflare DNS', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<MirrorsSettingsTab nodes={MIXED_NODES} />, {
      route: '/',
      routes: [
        { path: '/nodes/$id', element: <div>Node detail</div> },
        { path: '/settings', element: <div>Settings</div> },
      ],
    });

    const table = await screen.findByRole('table');

    // Click row #2 (ACME DNS-01) -> opens read-only detail drawer, then Edit opens Edit Drawer with Renew TLS
    const acmeRow = within(table).getByText('https://backup-fi.example.com').closest('tr')!;
    await user.click(acmeRow);
    expect(await screen.findByTestId('mirror-detail-drawer')).toBeInTheDocument();
    await user.click(screen.getByTestId('mirror-detail-edit-button'));
    await user.click(await screen.findByTestId('mirror-drawer-renew-tls'));
    expect(await screen.findByText(/TLS certificate renewal completed/i)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Cancel' }));

    // Open drawer, switch to manual domain mode & choose manual DNS (no Cloudflare provider)
    await user.click(screen.getByTestId('add-mirror-button'));
    await screen.findByTestId('mirror-domain-zone-mode');
    await user.click(screen.getByTestId('mirror-switch-manual-domain'));

    const domainInput = screen.getByLabelText(/Mirror Domain/i);
    await user.clear(domainInput);
    await user.type(domainInput, 'alpn-edge.example.com');
    await user.click(screen.getByTestId('mirror-advanced-toggle'));
    await selectRadixOption(user, screen.getByLabelText(/TLS Mode/i), 'acme_alpn01');
    expect(screen.getByLabelText(/HTTPS Port/i)).toHaveValue(443);

    // Switch DNS provider to Manual DNS -> Cloudflare proxy checkbox disappears completely
    await selectRadixOption(user, screen.getByLabelText(/DNS Provider/i), '');
    expect(screen.queryByTestId('mirror-dns-proxied-checkbox')).not.toBeInTheDocument();
    await user.click(screen.getByTestId('mirror-auto-dns-checkbox'));

    await user.click(screen.getByTestId('mirror-submit-button'));
    expect(await within(table).findByText('https://alpn-edge.example.com')).toBeInTheDocument();
  });

  it('auto-selects :443 listen modes by core_type and renders Stage 3 preflight drop-in & exit_sni_mux hints', async () => {
    const user = userEvent.setup({ delay: null });
    const xrayMuxNode: Schemas['NodeDTO'] = {
      ...MOCK_NODES[0]!,
      id: 1,
      connection_mode: 'reverse',
      core_type: 'xray',
      exit_sni_mux: true,
    };
    const haproxyRevNode: Schemas['NodeDTO'] = {
      ...MOCK_NODES[1]!,
      id: 2,
      connection_mode: 'reverse',
      core_type: 'haproxy',
      tunnel: { connected: true, transport: 'mtls', remote_addr: '198.51.100.42:5000', uptime_sec: 500 },
    };
    const xrayNoMuxNode: Schemas['NodeDTO'] = {
      ...MOCK_NODES[2]!,
      id: 3,
      connection_mode: 'reverse',
      core_type: 'xray',
      exit_sni_mux: false,
      behind_sni_mux: false,
      tunnel: { connected: true, transport: 'mtls', remote_addr: '203.0.113.77:5000', uptime_sec: 500 },
    };

    renderWithProviders(<MirrorsSettingsTab nodes={[xrayMuxNode, haproxyRevNode, xrayNoMuxNode]} />, {
      route: '/',
      routes: [{ path: '/settings', element: <div>Settings</div> }],
    });

    await screen.findByRole('table');
    await user.click(screen.getByTestId('add-mirror-button'));
    await screen.findByTestId('mirror-domain-zone-mode');
    await user.click(screen.getByTestId('mirror-advanced-toggle'));

    // Node 1 (xray + exit_sni_mux=true) auto-selects dedicated_port on :2096 (avoids :443 and direct_port :8443)
    expect(screen.getByLabelText(/HTTPS Port/i)).toHaveValue(2096);
    expect(screen.getByLabelText(/HTTPS Port/i)).not.toBeDisabled();
    expect(screen.getByRole('combobox', { name: /Listen Mode/i })).toHaveTextContent(/Dedicated/i);

    // Switch to HAProxy node -> auto-switches to haproxy_sni on locked :443 and stays clean
    await selectRadixOption(user, screen.getByRole('combobox', { name: /Target Node/i }), '2');
    expect(screen.getByRole('combobox', { name: /Listen Mode/i })).toHaveTextContent(/Shared/i);
    expect(screen.getByLabelText(/HTTPS Port/i)).toHaveValue(443);
    expect(screen.getByLabelText(/HTTPS Port/i)).toBeDisabled();
    expect(screen.queryByTestId('mirror-preflight-result')).not.toBeInTheDocument();

    // Switch to Xray node without exit_sni_mux -> auto-switches to dedicated_port:8443; entering :443 flags Xray port collision without CAP_NET_BIND_SERVICE drop-in
    await selectRadixOption(user, screen.getByRole('combobox', { name: /Target Node/i }), '3');
    expect(screen.getByRole('combobox', { name: /Listen Mode/i })).toHaveTextContent(/Dedicated/i);
    const portInput = screen.getByLabelText(/HTTPS Port/i);
    expect(portInput).toHaveValue(8443);
    await user.clear(portInput);
    await user.type(portInput, '443');

    const preflightPanel = await screen.findByTestId('mirror-preflight-result');
    expect(preflightPanel).toHaveTextContent(/occupied by Xray/i);
    expect(screen.queryByTestId('mirror-preflight-cap-dropin')).not.toBeInTheDocument();

    // Blocking preflight error disables primary submit button until resolved
    const submitBtn = screen.getByTestId('mirror-submit-button');
    expect(submitBtn).toBeDisabled();

    await user.clear(portInput);
    await user.type(portInput, '8443');
    await waitFor(() => {
      expect(submitBtn).toBeEnabled();
    });
  });

  it('blocks Deploy Mirror submit when preflight reports a domain conflict and unlocks after regenerating subdomain', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<MirrorsSettingsTab nodes={MIXED_NODES} />, {
      route: '/',
      routes: [{ path: '/settings', element: <div>Settings</div> }],
    });

    await screen.findByRole('table');
    await user.click(screen.getByTestId('add-mirror-button'));
    const subInput = (await screen.findByLabelText(/Mirror Subdomain/i)) as HTMLInputElement;

    // Type an existing mirror subdomain ('sub-fi' -> 'sub-fi.example.com') to trigger domain conflict preflight
    await user.clear(subInput);
    await user.type(subInput, 'sub-fi');

    const preflightPanel = await screen.findByTestId('mirror-preflight-result');
    expect(preflightPanel).toHaveTextContent(/already/i);
    expect(screen.getByTestId('mirror-submit-button')).toBeDisabled();

    await user.click(screen.getByTestId('mirror-regenerate-subdomain'));
    await waitFor(() => {
      expect(screen.getByTestId('mirror-submit-button')).toBeEnabled();
    });
  });

  it('unlocks Deploy Mirror submit when editing cert_pem or key_pem after a custom-PEM preflight error', async () => {
    const user = userEvent.setup({ delay: null });
    server.use(
      http.post('/api/v1/mirrors/preflight', async ({ request }) => {
        const body = (await request.json()) as { tls_mode?: string; cert_pem?: string };
        if (body.tls_mode === 'custom_pem' && !body.cert_pem?.includes('VALID-CERT')) {
          return HttpResponse.json({
            ok: false,
            node_core_type: 'xray',
            tunnel_connected: true,
            errors: ['invalid TLS certificate PEM'],
            warnings: [],
            hints: [],
          });
        }
        return HttpResponse.json({
          ok: true,
          node_core_type: 'xray',
          tunnel_connected: true,
          errors: [],
          warnings: [],
          hints: [],
        });
      }),
    );

    renderWithProviders(<MirrorsSettingsTab nodes={MIXED_NODES} />, {
      route: '/',
      routes: [{ path: '/settings', element: <div>Settings</div> }],
    });

    await screen.findByRole('table');
    await user.click(screen.getByTestId('add-mirror-button'));
    await screen.findByTestId('mirror-domain-zone-mode');
    await user.click(screen.getByTestId('mirror-advanced-toggle'));

    await selectRadixOption(user, screen.getByLabelText(/TLS Mode/i), 'custom_pem');
    const preflightPanel = await screen.findByTestId('mirror-preflight-result');
    expect(preflightPanel).toHaveTextContent(/invalid TLS certificate PEM/i);
    expect(screen.getByTestId('mirror-submit-button')).toBeDisabled();

    // Editing cert_pem clears the stale blocking preflight result and re-enables submit.
    await user.type(screen.getByLabelText(/Certificate PEM/i), 'VALID-CERT');
    expect(screen.getByTestId('mirror-submit-button')).toBeEnabled();
  });

  it('binds Cloudflare zones in Defaults & Zones and saves directly with Save Mirror Settings (auto-closing picker)', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<MirrorDefaultsSettingsTab />, {
      route: '/subscriptions',
      routes: [
        { path: '/settings', element: <div>Settings</div> },
        { path: '/subscriptions', element: <div>Subscriptions</div> },
      ],
    });

    expect(await screen.findByTestId('bound-zone-row-example.com')).toBeInTheDocument();

    // Open zone picker and bind edge.example.com loaded from Cloudflare provider
    await user.click(screen.getByTestId('toggle-zone-picker-button'));
    const edgeOption = await screen.findByTestId('bind-zone-option-edge.example.com');
    await user.click(edgeOption);
    expect(screen.getByTestId('bound-zone-row-edge.example.com')).toBeInTheDocument();

    // Switch naming strategy to word_number and click Save directly without closing picker first
    await selectRadixOption(user, screen.getByLabelText(/Subdomain Naming Style/i), 'word_number');
    expect(screen.getByTestId('mirror-subdomain-preview').textContent).toMatch(/-[0-9]{2}\.example\.com$/);

    const saveBtn = screen.getByTestId('save-mirror-settings-button');
    expect(saveBtn).toHaveTextContent('Save Mirror Settings');
    await user.click(saveBtn);

    expect(await screen.findByText('Mirror settings saved')).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByTestId('mirror-zone-picker')).not.toBeInTheDocument();
    });
  });

  it('smoothly transitions mirror row from Provisioning to Active and Error when mirrors query refreshes after SSE update', async () => {
    const user = userEvent.setup({ delay: null });
    let currentMirror: Schemas['MirrorDTO'] | null = null;

    server.use(
      http.get('/api/v1/mirrors', () => HttpResponse.json({ items: currentMirror ? [currentMirror] : [] })),
      http.post('/api/v1/mirrors', async ({ request }) => {
        const body = (await request.json()) as { domain: string; node_id: number; listen_port?: number };
        const port = body.listen_port ?? 443;
        currentMirror = {
          id: 501,
          node_id: body.node_id,
          node_name: REVERSE_NODE.name,
          node_connection_mode: 'reverse',
          domain: body.domain,
          url: port === 443 ? `https://${body.domain}` : `https://${body.domain}:${port}`,
          listen_mode: 'dedicated_port',
          listen_port: port,
          tls_mode: 'acme_dns01',
          acme_provider: 'letsencrypt',
          auto_dns: true,
          dns_proxied: true,
          has_cert: false,
          enabled: true,
          status: 'provisioning',
          last_latency_ms: 0,
          consecutive_failures: 0,
          last_error: '',
          created_at: '2026-12-09T12:00:00Z',
          updated_at: '2026-12-09T12:00:00Z',
        };
        return HttpResponse.json(currentMirror, { status: 201 });
      }),
    );

    const { queryClient } = renderWithProviders(<MirrorsSettingsTab nodes={MIXED_NODES} />, {
      route: '/',
      routes: [
        { path: '/nodes/$id', element: <div>Node detail</div> },
        { path: '/settings', element: <div>Settings</div> },
      ],
    });

    await screen.findByText('No managed mirrors yet');
    await user.click(screen.getByTestId('add-mirror-button'));
    const subInput = (await screen.findByLabelText(/Mirror Subdomain/i)) as HTMLInputElement;
    await user.clear(subInput);
    await user.type(subInput, 'async-sse');
    await user.click(screen.getByTestId('mirror-submit-button'));

    expect(await screen.findByText(/provisioning in background/i)).toBeInTheDocument();
    const table = await screen.findByRole('table');
    expect(within(table).getByText('https://async-sse.example.com')).toBeInTheDocument();
    expect(within(table).getByText('Provisioning')).toBeInTheDocument();

    // Simulate backend completing async provisioning -> SSE mirrors.updated invalidates ['mirrors']
    currentMirror = {
      ...currentMirror!,
      status: 'active',
      has_cert: true,
      cert_not_after: '2027-03-09T12:00:00Z',
      last_latency_ms: 18,
    };
    await act(async () => {
      await queryClient.invalidateQueries({ queryKey: mirrorsKeys.all() });
    });
    expect(await within(table).findByText('Active')).toBeInTheDocument();

    // Simulate subsequent provisioning failure -> SSE invalidates ['mirrors'] -> Error badge + ACME error visible
    currentMirror = {
      ...currentMirror!,
      status: 'error',
      acme_last_error: 'dns-01 TXT propagation timed out',
      last_error: 'dns-01 TXT propagation timed out',
    };
    await act(async () => {
      await queryClient.invalidateQueries({ queryKey: mirrorsKeys.all() });
    });
    expect(await within(table).findByText('Error')).toBeInTheDocument();
    expect(within(table).getByText('ACME: dns-01 TXT propagation timed out')).toBeInTheDocument();
  });

  it('pluralizes NodeMirrorIndicator aria-label by total mirrors in EN and RU', () => {
    const partialSummary = {
      total: 3,
      active: 1,
      degraded: 1,
      error: 1,
      expiringSoon: 0,
      urls: ['https://m1.example.com', 'https://m2.example.com', 'https://m3.example.com'],
    };
    const singleInactiveSummary = {
      total: 1,
      active: 0,
      degraded: 1,
      error: 0,
      expiringSoon: 0,
      urls: ['https://m1.example.com'],
    };

    const enPartial = renderWithProviders(<NodeMirrorIndicator summary={partialSummary} />, { lang: 'en' });
    expect(screen.getByTestId('node-mirror-indicator')).toHaveAttribute(
      'aria-label',
      '1 active of 3 subscription mirrors',
    );
    enPartial.unmount();

    const enSingle = renderWithProviders(<NodeMirrorIndicator summary={singleInactiveSummary} />, {
      lang: 'en',
    });
    expect(screen.getByTestId('node-mirror-indicator')).toHaveAttribute(
      'aria-label',
      '0 active of 1 subscription mirror',
    );
    enSingle.unmount();

    const ruPartial = renderWithProviders(<NodeMirrorIndicator summary={partialSummary} />, { lang: 'ru' });
    expect(screen.getByTestId('node-mirror-indicator')).toHaveAttribute(
      'aria-label',
      'Активно 1 из 3 зеркал подписок',
    );
    ruPartial.unmount();

    const ruSingle = renderWithProviders(<NodeMirrorIndicator summary={singleInactiveSummary} />, {
      lang: 'ru',
    });
    expect(screen.getByTestId('node-mirror-indicator')).toHaveAttribute(
      'aria-label',
      'Активно 0 из 1 зеркала подписок',
    );
    ruSingle.unmount();
  });
});
