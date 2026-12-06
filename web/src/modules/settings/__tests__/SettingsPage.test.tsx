import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearProbePreferences, readProbePreferences } from '@/common/probePreferences';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { AuthProvider } from '@/modules/auth';
import { SettingsPage } from '@/pages/SettingsPage';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import { selectRadixOption } from '@/test/testUtils';

function renderSettingsPage(initialEntry = '/settings') {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });

  return render(
    <I18nProvider>
      <QueryClientProvider client={queryClient}>
        <ToastProvider>
          <AuthProvider skipInitialBoot>
            <TestMemoryRouter
              initialEntries={[initialEntry]}
              routes={[{ path: '/settings', element: <SettingsPage /> }]}
            />
          </AuthProvider>
        </ToastProvider>
      </QueryClientProvider>
    </I18nProvider>,
  );
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('SettingsPage (S17)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    window.localStorage.clear();
    clearProbePreferences();
  });

  afterEach(() => {
    clearProbePreferences();
    vi.unstubAllGlobals();
  });

  it('supports accessible Tabs keyboard navigation across all 5 settings sections', async () => {
    const user = userEvent.setup();
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings/general')) {
        return jsonResponse({
          profile_title: 'Waygate VPN',
          profile_update_hours: 12,
          sub_base_url: '',
          sub_base_url_placeholder: false,
          sub_mirror_urls: [],
          sub_prefix: '/sub',
        });
      }
      if (url.endsWith('/api/v1/settings')) {
        return jsonResponse({
          default_fingerprint: 'firefox',
          xhttp_path: '/xhttp',
          xhttp_mode: 'stream-one',
          x_padding_bytes: '100-1000',
          clash_template: '',
          singbox_template: '',
          xray_json_template: '',
        });
      }
      if (url.endsWith('/api/v1/health')) {
        return jsonResponse({
          status: 'ok',
          version: 'v2.4.0',
          commit: 'abc1234',
          web_embedded: true,
        });
      }
      return jsonResponse({});
    });

    renderSettingsPage('/settings?tab=general');

    const tablist = screen.getByRole('tablist', { name: 'System settings sections' });
    expect(tablist).toBeInTheDocument();

    const generalTab = screen.getByRole('tab', { name: 'General & Routing' });
    const coreTab = screen.getByRole('tab', { name: 'Core & Templates' });
    const systemTab = screen.getByRole('tab', { name: 'System & Backup' });

    expect(generalTab).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByRole('tabpanel')).toBeInTheDocument();

    generalTab.focus();
    await user.keyboard('{ArrowRight}');
    await waitFor(() => {
      expect(coreTab).toHaveAttribute('aria-selected', 'true');
      expect(coreTab).toHaveFocus();
    });

    await user.keyboard('{End}');
    await waitFor(() => {
      expect(systemTab).toHaveAttribute('aria-selected', 'true');
      expect(systemTab).toHaveFocus();
    });

    await user.keyboard('{Home}');
    await waitFor(() => {
      expect(generalTab).toHaveAttribute('aria-selected', 'true');
      expect(generalTab).toHaveFocus();
    });
  });

  it('displays placeholder warning on general tab, enforces dirty tab guard, and saves general settings', async () => {
    const user = userEvent.setup();
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings/general') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          profile_title: 'Waygate VPN',
          profile_update_hours: 12,
          sub_base_url: 'https://placeholder.example.com',
          sub_base_url_placeholder: true,
          sub_mirror_urls: [],
          sub_prefix: '/sub',
        });
      }
      if (url.endsWith('/api/v1/settings/general') && init?.method === 'PUT') {
        return jsonResponse({
          profile_title: 'Waygate Edge',
          profile_update_hours: 24,
          sub_base_url: 'https://sub.example.com',
          sub_base_url_placeholder: false,
          sub_mirror_urls: ['https://sub-ru.example.com'],
          sub_prefix: '/edge-sub',
        });
      }
      return jsonResponse({});
    });

    renderSettingsPage('/settings?tab=general');

    expect(await screen.findByText(/Subscription base URL uses a placeholder/i)).toBeInTheDocument();

    const titleInput = screen.getByLabelText(/Profile Title/i);
    await user.clear(titleInput);
    await user.type(titleInput, 'Waygate Edge');

    // Dirty guard triggers when switching tabs
    await user.click(screen.getByRole('tab', { name: 'Core & Templates' }));
    expect(screen.getByText('Unsaved Settings')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Keep Editing' }));
    expect(screen.getByRole('tab', { name: 'General & Routing' })).toHaveAttribute('aria-selected', 'true');

    await user.clear(screen.getByLabelText(/Profile Update Interval/i));
    await user.type(screen.getByLabelText(/Profile Update Interval/i), '24');
    await user.clear(screen.getByLabelText(/Subscription Base URL/i));
    await user.type(screen.getByLabelText(/Subscription Base URL/i), 'https://sub.example.com');
    await user.clear(screen.getByLabelText(/Subscription Path Prefix/i));
    await user.type(screen.getByLabelText(/Subscription Path Prefix/i), '/edge-sub');
    await user.type(screen.getByLabelText(/Subscription Mirror URLs/i), 'https://sub-ru.example.com');

    await user.click(screen.getByRole('button', { name: 'Save General Settings' }));

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/settings/general',
        expect.objectContaining({
          method: 'PUT',
          body: JSON.stringify({
            profile_title: 'Waygate Edge',
            profile_update_hours: 24,
            sub_base_url: 'https://sub.example.com',
            sub_mirror_urls: ['https://sub-ru.example.com'],
            sub_prefix: '/edge-sub',
          }),
        }),
      );
    });
  });

  it('validates sub_mirror_urls for https origin, path, and duplicates before API submission', async () => {
    const user = userEvent.setup();
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings/general')) {
        return jsonResponse({
          profile_title: 'Waygate VPN',
          profile_update_hours: 12,
          sub_base_url: 'https://sub.example.com',
          sub_base_url_placeholder: false,
          sub_mirror_urls: [],
          sub_prefix: '/sub',
        });
      }
      return jsonResponse({});
    });

    renderSettingsPage('/settings?tab=general');

    const mirrorsInput = await screen.findByLabelText(/Subscription Mirror URLs/i);
    await user.type(mirrorsInput, 'http://insecure.example.com');
    await user.click(screen.getByRole('button', { name: 'Save General Settings' }));
    expect(await screen.findByText(/Every mirror URL must use https:\/\//i)).toBeInTheDocument();

    await user.clear(mirrorsInput);
    await user.type(mirrorsInput, 'https://sub-ru.example.com/extra');
    await user.click(screen.getByRole('button', { name: 'Save General Settings' }));
    expect(await screen.findByText(/must contain only scheme and host/i)).toBeInTheDocument();

    await user.clear(mirrorsInput);
    await user.type(mirrorsInput, 'https://sub.example.com');
    await user.click(screen.getByRole('button', { name: 'Save General Settings' }));
    expect(await screen.findByText(/must not duplicate the primary base URL/i)).toBeInTheDocument();

    const baseInput = screen.getByLabelText(/Subscription Base URL/i);
    await user.clear(baseInput);
    await user.type(baseInput, 'https://sub.example.com:443');
    await user.clear(mirrorsInput);
    await user.type(mirrorsInput, 'https://sub.example.com');
    await user.click(screen.getByRole('button', { name: 'Save General Settings' }));
    expect(await screen.findByText(/must not duplicate the primary base URL/i)).toBeInTheDocument();

    expect(
      fetchSpy.mock.calls.some(
        ([url, init]) => String(url).endsWith('/api/v1/settings/general') && init?.method === 'PUT',
      ),
    ).toBe(false);
  });

  it('enforces 256 KiB byte budget on all three core templates including xray_json_template before API call', async () => {
    const user = userEvent.setup();
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          default_fingerprint: 'firefox',
          xhttp_path: '/xhttp',
          xhttp_mode: 'stream-one',
          x_padding_bytes: '100-1000',
          clash_template: '',
          singbox_template: '',
          xray_json_template: '',
        });
      }
      return jsonResponse({
        default_fingerprint: 'chrome',
        xhttp_path: '/xhttp',
        xhttp_mode: 'stream-one',
        x_padding_bytes: '100-1000',
        clash_template: '',
        singbox_template: '',
        xray_json_template: '{"outbounds":[]}',
      });
    });

    renderSettingsPage('/settings?tab=core');

    const xrayInput = await screen.findByLabelText(/Xray JSON Template Source/i);
    expect(screen.getAllByText('0.0 KiB / 256.0 KiB')).toHaveLength(3);

    const oversized = 'x'.repeat(256 * 1024 + 50);
    fireEvent.change(xrayInput, { target: { value: oversized } });

    await user.click(screen.getByRole('button', { name: 'Save Core Settings' }));

    expect((await screen.findAllByText(/Xray JSON template exceeds maximum size/i)).length).toBeGreaterThan(
      0,
    );
    expect(fetchSpy).not.toHaveBeenCalledWith('/api/v1/settings', expect.objectContaining({ method: 'PUT' }));

    fireEvent.change(xrayInput, { target: { value: '{"outbounds":[]}' } });
    await user.click(screen.getByRole('button', { name: 'Save Core Settings' }));

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith('/api/v1/settings', expect.objectContaining({ method: 'PUT' }));
    });
  });

  it('renders subscription-page preview inside sandbox="" iframe with Desktop/Mobile toggle and handles 400 sanitizer errors', async () => {
    const user = userEvent.setup();
    let previewCalls = 0;

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings/subscription-page') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          title: 'Waygate Access',
          subtitle: 'Fast connect',
          support_url: 'https://support.example.com',
          announcement: '',
          default_lang: 'en',
          default_theme: 'system',
          enabled_apps: ['happ', 'v2rayng'],
          custom_template_enabled: false,
          custom_template_html: '',
          using_template_file: true,
        });
      }
      if (url.endsWith('/api/v1/settings/subscription-page/preview')) {
        previewCalls += 1;
        return jsonResponse({
          html: '<!doctype html><html><body><h1>Preview</h1></body></html>',
          csp: "default-src 'none'; style-src 'unsafe-inline'",
        });
      }
      if (url.endsWith('/api/v1/settings/subscription-page') && init?.method === 'PUT') {
        return jsonResponse({ code: 'bad_request', error: 'custom template disallows <script> tags' }, 400);
      }
      if (url.endsWith('/api/v1/settings/subscription-page/reset')) {
        return jsonResponse({
          title: 'Waygate',
          subtitle: '',
          support_url: '',
          announcement: '',
          default_lang: 'en',
          default_theme: 'system',
          enabled_apps: ['happ', 'v2rayng', 'hiddify', 'streisand', 'shadowrocket', 'clash'],
          custom_template_enabled: false,
          custom_template_html: '',
          using_template_file: false,
        });
      }
      return jsonResponse({});
    });

    renderSettingsPage('/settings?tab=sub-page');

    expect(await screen.findByText(/External template file is active on disk/i)).toBeInTheDocument();

    const iframe = await screen.findByTitle('Subscription landing page preview');
    expect(iframe).toHaveAttribute('sandbox', '');
    expect(iframe).toHaveAttribute('srcdoc', '<!doctype html><html><body><h1>Preview</h1></body></html>');
    expect(iframe).toHaveAttribute('data-viewport', 'desktop');
    expect(screen.getByText(/default-src 'none'/)).toBeInTheDocument();

    await user.click(screen.getByRole('radio', { name: 'Mobile (390px)' }));
    expect(iframe).toHaveAttribute('data-viewport', 'mobile');

    await user.click(screen.getByLabelText(/Enable Custom HTML Template/i));
    fireEvent.change(screen.getByLabelText(/Custom Go HTML Template/i), {
      target: { value: '<html><script>alert(1)</script></html>' },
    });
    await user.click(screen.getByRole('button', { name: 'Save Page Settings' }));

    expect((await screen.findAllByText('custom template disallows <script> tags')).length).toBeGreaterThan(0);
    expect(previewCalls).toBeGreaterThanOrEqual(1);

    await user.click(screen.getByRole('button', { name: 'Reset to Defaults' }));
    const resetDialog = await screen.findByRole('alertdialog');
    await user.click(within(resetDialog).getByRole('button', { name: 'Reset to Defaults' }));

    await waitFor(() => {
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    });
  });

  it('handles telegram write-only token, clear_token mutual exclusion, negative chat IDs, and 503 notify test', async () => {
    const user = userEvent.setup();
    let notifyAttempt = 0;

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings/telegram') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          enabled: false,
          bot_token_configured: true,
          allowed_chat_ids: [-1001234567890],
          api_base_url: 'https://api.telegram.org',
        });
      }
      if (url.endsWith('/api/v1/settings/telegram') && init?.method === 'PUT') {
        return jsonResponse({
          enabled: false,
          bot_token_configured: false,
          allowed_chat_ids: [-1001234567890, -100999888777],
          api_base_url: 'https://api.telegram.org',
        });
      }
      if (url.endsWith('/api/v1/notify/test')) {
        notifyAttempt += 1;
        if (notifyAttempt === 1) {
          return jsonResponse(
            { code: 'service_unavailable', error: 'telegram notifications are not enabled' },
            503,
          );
        }
        return jsonResponse({ ok: true, sent_to: 2 });
      }
      return jsonResponse({});
    });

    renderSettingsPage('/settings?tab=telegram');

    await waitFor(() => {
      expect(screen.getByText('Token Configured')).toBeInTheDocument();
    });
    expect(screen.getByLabelText(/Bot Token/i)).toHaveValue('');
    expect(screen.getByText('-1001234567890')).toBeInTheDocument();

    await user.type(screen.getByLabelText(/Allowed Chat IDs/i), '-100999888777');
    await user.click(screen.getByRole('button', { name: 'Add Chat ID' }));
    expect(screen.getByText('-100999888777')).toBeInTheDocument();

    // Send test notification -> 503 graceful banner
    await user.click(screen.getByRole('button', { name: 'Send Test Notification' }));
    expect(await screen.findByText('telegram notifications are not enabled')).toBeInTheDocument();

    // Second test -> 200 success toast
    await user.click(screen.getByRole('button', { name: 'Send Test Notification' }));
    expect(await screen.findByText(/Sent test message to 2 chat\(s\)/i)).toBeInTheDocument();

    // Clear stored token clears bot_token and sends clear_token: true without bot_token
    await user.type(screen.getByLabelText(/Bot Token/i), 'temp-token-value');
    await user.click(screen.getByLabelText(/Clear Stored Token/i));
    expect(screen.getByLabelText(/Bot Token/i)).toHaveValue('');

    await user.click(screen.getByRole('button', { name: 'Save Telegram Settings' }));

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/settings/telegram',
        expect.objectContaining({
          method: 'PUT',
          body: JSON.stringify({
            enabled: false,
            allowed_chat_ids: [-1001234567890, -100999888777],
            api_base_url: 'https://api.telegram.org',
            clear_token: true,
          }),
        }),
      );
    });
  });

  it('displays health build info tiles and downloads SQLite backup Blob', async () => {
    const user = userEvent.setup();
    const createObjectUrlSpy = vi.fn().mockReturnValue('blob:sqlite-backup');
    const revokeObjectUrlSpy = vi.fn();
    const origCreate = URL.createObjectURL;
    const origRevoke = URL.revokeObjectURL;
    URL.createObjectURL = createObjectUrlSpy;
    URL.revokeObjectURL = revokeObjectUrlSpy;
    const anchorClickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});

    try {
      const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
        const url = typeof input === 'string' ? input : input.toString();
        if (url.endsWith('/api/v1/health')) {
          return jsonResponse({
            status: 'ok',
            version: 'v2.4.0',
            commit: 'abc1234',
            web_embedded: true,
          });
        }
        if (url.endsWith('/api/v1/system/backup')) {
          return new Response('SQLite format 3!', {
            status: 200,
            headers: {
              'Content-Type': 'application/octet-stream',
              'Content-Disposition': 'attachment; filename="waygate-backup.db"',
              'Content-Length': '16',
            },
          });
        }
        return jsonResponse({});
      });

      renderSettingsPage('/settings?tab=system');

      expect(await screen.findByText('v2.4.0')).toBeInTheDocument();
      expect(screen.getByText('abc1234')).toBeInTheDocument();
      expect(screen.getByText('Embedded (go:embed)')).toBeInTheDocument();

      await user.click(screen.getByRole('button', { name: 'Download Database Snapshot' }));

      await waitFor(() => {
        expect(fetchSpy).toHaveBeenCalledWith(
          '/api/v1/system/backup',
          expect.objectContaining({ method: 'POST' }),
        );
        expect(createObjectUrlSpy).toHaveBeenCalledTimes(1);
        expect(anchorClickSpy).toHaveBeenCalledTimes(1);
        expect(revokeObjectUrlSpy).toHaveBeenCalledWith('blob:sqlite-backup');
      });

      expect(await screen.findByText('Database snapshot downloaded')).toBeInTheDocument();
      expect((await screen.findAllByText(/waygate-backup\.db \(16 B\)/)).length).toBeGreaterThan(0);
    } finally {
      URL.createObjectURL = origCreate;
      URL.revokeObjectURL = origRevoke;
    }
  });

  it('configures default probe node and URL on General & Routing tab with validation and dirty guard', async () => {
    const user = userEvent.setup();
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings/general')) {
        return jsonResponse({
          profile_title: 'Waygate VPN',
          profile_update_hours: 12,
          sub_base_url: '',
          sub_base_url_placeholder: false,
          sub_mirror_urls: [],
          sub_prefix: '/sub',
        });
      }
      if (url.includes('/api/v1/nodes')) {
        return jsonResponse({
          items: [
            {
              id: 3,
              name: 'edge-eu-01',
              agent_addr: '10.250.0.10:9223',
              public_ipv4: '192.0.2.10',
              enabled: true,
            },
          ],
        });
      }
      return jsonResponse({});
    });

    renderSettingsPage('/settings?tab=general');

    const nodeSelect = await screen.findByLabelText(/Default Probe Node/i);
    await selectRadixOption(user, nodeSelect, '3');

    const urlInput = screen.getByLabelText(/Default Probe URL/i);
    await user.type(urlInput, 'ftp://bad.example.com');
    await user.click(screen.getByRole('button', { name: 'Save Probe Settings' }));
    expect(await screen.findByText(/Probe URL must use http:\/\/ or https:\/\//i)).toBeInTheDocument();

    // Editing probe settings without saving triggers dirty guard on tab switch
    await user.click(screen.getByRole('tab', { name: 'Core & Templates' }));
    expect(screen.getByText('Unsaved Settings')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Keep Editing' }));

    await user.clear(urlInput);
    await user.type(urlInput, 'https://probe.example.com/trace');
    await user.click(screen.getByRole('button', { name: 'Save Probe Settings' }));

    expect(await screen.findByText('Probe defaults saved')).toBeInTheDocument();
    expect(readProbePreferences()).toEqual({
      nodeId: 3,
      probeUrl: 'https://probe.example.com/trace',
    });
  });

  it('opens ?tab=mirrors, renders managed mirrors and saves external manual mirror URLs', async () => {
    const user = userEvent.setup();
    let putBody: Record<string, unknown> | null = null;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      const method = (init?.method ?? 'GET').toUpperCase();
      if (url.endsWith('/api/v1/mirrors')) {
        return jsonResponse({
          items: [
            {
              id: 7,
              node_id: 4,
              node_name: 'standby-fi-04',
              node_connection_mode: 'reverse',
              domain: 'fi-sub.example.com',
              url: 'https://fi-sub.example.com:2096',
              listen_mode: 'dedicated_port',
              listen_port: 2096,
              tls_mode: 'custom_pem',
              cert_not_after: '2027-06-01T00:00:00Z',
              cert_issuer: 'Origin CA',
              cert_fingerprint: 'aabbcc',
              has_cert: true,
              enabled: true,
              status: 'active',
              last_check_at: '2026-12-01T00:00:00Z',
              last_latency_ms: 19,
              consecutive_failures: 0,
              last_error: '',
              created_at: '2026-12-01T00:00:00Z',
              updated_at: '2026-12-01T00:00:00Z',
            },
          ],
          total: 1,
        });
      }
      if (url.includes('/api/v1/nodes')) {
        return jsonResponse({
          items: [
            {
              id: 4,
              name: 'standby-fi-04',
              agent_addr: '',
              connection_mode: 'reverse',
              tunnel: { connected: true },
              enabled: true,
            },
          ],
        });
      }
      if (url.endsWith('/api/v1/settings/general') && method === 'PUT') {
        putBody = JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>;
        return jsonResponse(putBody);
      }
      if (url.endsWith('/api/v1/settings/general')) {
        return jsonResponse({
          profile_title: 'Waygate VPN',
          profile_update_hours: 12,
          sub_base_url: 'https://main.example.com',
          sub_base_url_placeholder: false,
          sub_mirror_urls: ['https://static.example.com'],
          sub_prefix: '/sub',
        });
      }
      return jsonResponse({});
    });

    renderSettingsPage('/settings?tab=mirrors');

    const mirrorsTab = screen.getByRole('tab', { name: 'Mirrors' });
    expect(mirrorsTab).toHaveAttribute('aria-selected', 'true');
    const table = await screen.findByRole('table');
    expect(within(table).getByText('https://fi-sub.example.com:2096')).toBeInTheDocument();

    const extCard = screen.getByTestId('external-mirror-urls-card');
    const urlsTextarea = within(extCard).getByLabelText(/Manual Mirror URLs/i);
    await user.clear(urlsTextarea);
    await user.type(urlsTextarea, 'https://manual-cdn.example.com');
    await user.click(within(extCard).getByRole('button', { name: 'Save Manual Mirrors' }));

    await waitFor(() => {
      expect(putBody?.sub_mirror_urls).toEqual(['https://manual-cdn.example.com']);
    });
    expect(await screen.findByText('General settings saved')).toBeInTheDocument();
  });
});
