import { useLocation } from '@tanstack/react-router';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, renderHook, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { clearProbePreferences, readProbePreferences } from '@/common/probePreferences';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { AuthProvider } from '@/modules/auth';
import { ExternalMirrorUrlsCard } from '@/modules/settings';
import { useSubPagePreview } from '@/modules/settings/hooks/useSubPagePreview';
import { stripPreviewScripts } from '@/modules/settings/model/stripPreviewScripts';
import { SettingsPage } from '@/pages/SettingsPage';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import { selectRadixOption } from '@/test/testUtils';

function SubscriptionsRedirectProbe() {
  const loc = useLocation();
  const searchStr = typeof loc.searchStr === 'string' ? loc.searchStr : '';
  return <div data-testid="subscriptions-redirect-target">{`${loc.pathname}${searchStr}`}</div>;
}

const DEFAULT_TEST_OWNER: Schemas['AdminIdentity'] = {
  id: 1,
  username: 'admin-ops',
  role: 'owner',
  totp_enabled: false,
};

function renderSettingsPage(
  initialEntry = '/settings',
  admin: Schemas['AdminIdentity'] | null = DEFAULT_TEST_OWNER,
) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, gcTime: 0 },
      mutations: { retry: false },
    },
  });

  return render(
    <I18nProvider>
      <QueryClientProvider client={queryClient}>
        <ToastProvider>
          <AuthProvider skipInitialBoot initialAdmin={admin}>
            <TestMemoryRouter
              initialEntries={[initialEntry]}
              routes={[
                { path: '/settings', element: <SettingsPage /> },
                { path: '/subscriptions', element: <SubscriptionsRedirectProbe /> },
                { path: '/external-mirrors-test', element: <ExternalMirrorUrlsCard /> },
              ]}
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

  it('supports accessible Tabs keyboard navigation across all 6 settings sections including DNS', async () => {
    const user = userEvent.setup({ delay: null });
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
      if (url.endsWith('/api/v1/system/database')) {
        return jsonResponse({
          status: 'ok',
          engine: 'postgresql',
          server_version: 'PostgreSQL 17.4',
          schema_version: 1,
          pool: {
            max_conns: 20,
            total_conns: 4,
            idle_conns: 3,
            acquired_conns: 1,
          },
        });
      }
      if (url.endsWith('/api/v1/system/proxy-check')) {
        return jsonResponse({
          status: 'ok',
          detected_client_ip: '198.51.100.10',
          remote_addr: '127.0.0.1',
          trust_proxy_client: true,
          via_trusted_proxy: true,
          trusted_proxies_count: 2,
          direct_tls: false,
          forwarded_proto: 'https',
          forwarded_for_present: true,
          effective_https: true,
          secure_cookies_policy: 'auto',
          secure_cookie_resolved: true,
          warnings: [],
        });
      }
      if (url.endsWith('/api/v1/system/encryption-health')) {
        return jsonResponse({
          status: 'ok',
          configured: true,
          active_key_id: 'k2-test',
          strict_v2: true,
          keyring_key_count: 1,
          legacy_v1_rows: 0,
          legacy_v1_by_column: {},
          warnings: [],
        });
      }
      return jsonResponse({});
    });

    renderSettingsPage('/settings?tab=general');

    const tablist = screen.getByRole('tablist', { name: 'System settings sections' });
    expect(tablist).toBeInTheDocument();

    const generalTab = screen.getByRole('tab', { name: 'General' });
    const coreTab = screen.getByRole('tab', { name: 'Client Experience' });
    const dnsTab = screen.getByRole('tab', { name: 'Infrastructure' });
    const systemTab = screen.getByRole('tab', { name: 'Access & System' });
    expect(dnsTab).toBeInTheDocument();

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

  it('displays placeholder warning on general tab, enforces dirty tab guard, and preserves manual mirror URLs on save', async () => {
    const user = userEvent.setup({ delay: null });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings/general') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          profile_title: 'Waygate VPN',
          profile_update_hours: 12,
          sub_base_url: 'https://placeholder.example.com',
          sub_base_url_placeholder: true,
          sub_mirror_urls: ['https://sub-ru.example.com'],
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
    // Manual mirror URLs live in Subscriptions -> Mirrors (no duplicate textarea in General)
    expect(screen.queryByLabelText(/Subscription Mirror URLs/i)).not.toBeInTheDocument();

    const titleInput = screen.getByLabelText(/Profile Title/i);
    await user.clear(titleInput);
    await user.type(titleInput, 'Waygate Edge');

    // Dirty guard triggers when switching tabs
    await user.click(screen.getByRole('tab', { name: 'Client Experience' }));
    expect(screen.getByText('Unsaved Settings')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Keep Editing' }));
    expect(screen.getByRole('tab', { name: 'General' })).toHaveAttribute('aria-selected', 'true');

    await user.clear(screen.getByLabelText(/Profile Update Interval/i));
    await user.type(screen.getByLabelText(/Profile Update Interval/i), '24');
    await user.clear(screen.getByLabelText(/Subscription Base URL/i));
    await user.type(screen.getByLabelText(/Subscription Base URL/i), 'https://sub.example.com');
    await user.clear(screen.getByLabelText(/Subscription Path Prefix/i));
    await user.type(screen.getByLabelText(/Subscription Path Prefix/i), '/edge-sub');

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
    const user = userEvent.setup({ delay: null });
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

    renderSettingsPage('/external-mirrors-test');

    const mirrorsInput = await screen.findByLabelText(/Add Mirror URL/i);
    const addBtn = screen.getByTestId('add-external-mirror-url-button');

    await user.type(mirrorsInput, 'http://insecure.example.com');
    await user.click(addBtn);
    expect(await screen.findByText(/Every mirror URL must use https:\/\//i)).toBeInTheDocument();

    await user.clear(mirrorsInput);
    await user.type(mirrorsInput, 'https://sub-ru.example.com/extra');
    await user.click(addBtn);
    expect(await screen.findByText(/must contain only scheme and host/i)).toBeInTheDocument();

    await user.clear(mirrorsInput);
    await user.type(mirrorsInput, 'https://sub.example.com');
    await user.click(addBtn);
    expect(await screen.findByText(/must not duplicate the primary base URL/i)).toBeInTheDocument();

    await user.clear(mirrorsInput);
    await user.type(mirrorsInput, 'https://sub.example.com:443');
    await user.click(addBtn);
    expect(await screen.findByText(/must not duplicate the primary base URL/i)).toBeInTheDocument();

    expect(
      fetchSpy.mock.calls.some(
        ([url, init]) => String(url).endsWith('/api/v1/settings/general') && init?.method === 'PUT',
      ),
    ).toBe(false);
  });

  it('collapses Go-template overrides under Expert Override by default, shows Customized badge when non-empty, and enforces 256 KiB budget on expand', async () => {
    const user = userEvent.setup({ delay: null });
    let initialClashTemplate = 'proxies: []';
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          default_fingerprint: 'firefox',
          xhttp_path: '/xhttp',
          xhttp_mode: 'stream-one',
          x_padding_bytes: '100-1000',
          clash_template: initialClashTemplate,
          singbox_template: '',
          xray_json_template: '',
        });
      }
      return jsonResponse({
        default_fingerprint: 'chrome',
        xhttp_path: '/xhttp',
        xhttp_mode: 'stream-one',
        x_padding_bytes: '100-1000',
        clash_template: initialClashTemplate,
        singbox_template: '',
        xray_json_template: '{"outbounds":[]}',
      });
    });

    const { unmount } = renderSettingsPage('/settings?tab=core');

    const toggleBtn = await screen.findByTestId('core-expert-override-toggle');
    expect(toggleBtn).toHaveAttribute('aria-expanded', 'false');
    expect(screen.getByTestId('core-expert-override-customized')).toHaveTextContent('Customized');
    expect(screen.queryByLabelText(/Xray JSON Template Source/i)).not.toBeInTheDocument();

    unmount();
    initialClashTemplate = '';
    renderSettingsPage('/settings?tab=core');

    const cleanToggle = await screen.findByTestId('core-expert-override-toggle');
    expect(cleanToggle).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByTestId('core-expert-override-customized')).not.toBeInTheDocument();

    await user.click(cleanToggle);
    expect(cleanToggle).toHaveAttribute('aria-expanded', 'true');

    const xrayInput = await screen.findByLabelText(/Xray JSON Template Source/i);
    expect(screen.getAllByText('0.0 KiB / 256.0 KiB')).toHaveLength(3);

    const oversized = 'x'.repeat(256 * 1024 + 50);
    fireEvent.change(xrayInput, { target: { value: oversized } });

    await user.click(screen.getByRole('button', { name: 'Save Export Settings' }));

    expect((await screen.findAllByText(/Xray JSON template exceeds maximum size/i)).length).toBeGreaterThan(
      0,
    );
    expect(fetchSpy).not.toHaveBeenCalledWith('/api/v1/settings', expect.objectContaining({ method: 'PUT' }));

    fireEvent.change(xrayInput, { target: { value: '{"outbounds":[]}' } });
    await user.click(screen.getByRole('button', { name: 'Save Export Settings' }));

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith('/api/v1/settings', expect.objectContaining({ method: 'PUT' }));
    });
  });

  it('auto-expands Expert Override on template validation failure from collapsed state and stays open with focus while typing', async () => {
    const user = userEvent.setup({ delay: null });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          default_fingerprint: 'firefox',
          xhttp_path: '/xhttp',
          xhttp_mode: 'stream-one',
          x_padding_bytes: '100-1000',
          clash_template: 'invalid\u0000tpl',
          singbox_template: '',
          xray_json_template: '',
        });
      }
      return jsonResponse({
        default_fingerprint: 'firefox',
        xhttp_path: '/xhttp',
        xhttp_mode: 'stream-one',
        x_padding_bytes: '100-1000',
        clash_template: 'port: 7890',
        singbox_template: '',
        xray_json_template: '',
      });
    });

    renderSettingsPage('/settings?tab=core');

    const toggle = await screen.findByTestId('core-expert-override-toggle');
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByTestId('core-expert-override-panel')).not.toBeInTheDocument();

    // Clicking Save with an invalid template while collapsed auto-expands the Expert Override panel
    await user.click(screen.getByRole('button', { name: 'Save Export Settings' }));
    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    expect(await screen.findByText(/cannot contain NUL bytes/i)).toBeInTheDocument();
    expect(fetchSpy).not.toHaveBeenCalledWith('/api/v1/settings', expect.objectContaining({ method: 'PUT' }));

    // Manual toggle still collapses cleanly while invalid, and re-submitting re-expands it
    await user.click(toggle);
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByTestId('core-expert-override-panel')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Save Export Settings' }));
    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    const clashInput = await screen.findByLabelText(/Clash YAML Template Source/i);

    // Typing clears the field error — accordion MUST stay expanded and retain focus mid-typing
    clashInput.focus();
    await user.clear(clashInput);
    await user.type(clashInput, 'port: 7890');
    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByTestId('core-expert-override-panel')).toBeInTheDocument();
    expect(clashInput).toHaveFocus();
    expect(clashInput).toHaveValue('port: 7890');

    await user.click(screen.getByRole('button', { name: 'Save Export Settings' }));
    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith('/api/v1/settings', expect.objectContaining({ method: 'PUT' }));
    });
  });

  it('renders subscription-page preview inside sandbox="" iframe with Desktop/Mobile toggle and handles 400 sanitizer errors', async () => {
    const user = userEvent.setup({ delay: null });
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
          html: '<!doctype html><html><body><h1>Preview</h1><script>localStorage.getItem("wg-theme")</script></body></html>',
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
          enabled_apps: [
            'happ',
            'v2rayng',
            'v2raytun',
            'hiddify',
            'streisand',
            'shadowrocket',
            'clash',
            'singbox',
          ],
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
    const user = userEvent.setup({ delay: null });
    let notifyAttempt = 0;

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings/telegram') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          enabled: false,
          bot_token_configured: true,
          allowed_chat_ids: [-1001234567890],
          allowed_user_ids: [],
          api_base_url: 'https://api.telegram.org',
        });
      }
      if (url.endsWith('/api/v1/settings/telegram') && init?.method === 'PUT') {
        return jsonResponse({
          enabled: false,
          bot_token_configured: false,
          allowed_chat_ids: [-1001234567890, -100999888777],
          allowed_user_ids: [],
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
    expect(screen.queryByLabelText(/Telegram API Base URL/i)).not.toBeInTheDocument();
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

  it('displays pre-configured custom Telegram API base URL as read-only', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings/telegram')) {
        return jsonResponse({
          enabled: true,
          bot_token_configured: true,
          allowed_chat_ids: [-1001234567890],
          allowed_user_ids: [],
          api_base_url: 'https://tg-proxy.example.com',
        });
      }
      return jsonResponse({});
    });

    renderSettingsPage('/settings?tab=telegram');

    const baseUrlInput = await screen.findByLabelText(/Telegram API Base URL/i);
    expect(baseUrlInput).toHaveValue('https://tg-proxy.example.com');
    expect(baseUrlInput).toHaveAttribute('readonly');
  });

  it('displays health build info tiles and PostgreSQL status card with refresh and degraded state', async () => {
    const user = userEvent.setup({ delay: null });
    let dbCallCount = 0;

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
      if (url.endsWith('/api/v1/system/database')) {
        dbCallCount += 1;
        if (dbCallCount === 1) {
          return jsonResponse({
            engine: 'postgresql',
            status: 'ok',
            server_version: '17.4',
            schema_version: 1,
            pool: {
              acquired_conns: 2,
              idle_conns: 4,
              total_conns: 6,
              max_conns: 25,
            },
          });
        }
        return jsonResponse({
          engine: 'postgresql',
          status: 'degraded',
          server_version: '',
          schema_version: 0,
          pool: {
            acquired_conns: 0,
            idle_conns: 0,
            total_conns: 0,
            max_conns: 25,
          },
        });
      }
      return jsonResponse({});
    });

    renderSettingsPage('/settings?tab=system');

    expect(await screen.findByText('v2.4.0')).toBeInTheDocument();
    expect(screen.getByText('abc1234')).toBeInTheDocument();
    expect(screen.getByText('Embedded')).toBeInTheDocument();

    expect(await screen.findByText('PostgreSQL')).toBeInTheDocument();
    expect(screen.getByText('17.4')).toBeInTheDocument();
    expect(screen.getByText('v1')).toBeInTheDocument();
    expect(screen.getByText('2 / 25')).toBeInTheDocument();
    expect(screen.getByText('4 idle · 6 total')).toBeInTheDocument();
    expect(screen.getByText(/pg_dump/i)).toBeInTheDocument();

    const dbRegion = screen.getByRole('region', { name: 'PostgreSQL Database' });
    await user.click(within(dbRegion).getByRole('button', { name: 'Refresh' }));

    await waitFor(() => {
      expect(
        fetchSpy.mock.calls.filter(([input]) =>
          (typeof input === 'string' ? input : input.toString()).endsWith('/api/v1/system/database'),
        ),
      ).toHaveLength(2);
    });

    expect(await screen.findByText('Degraded')).toBeInTheDocument();
    expect(screen.getByText(/reported a degraded state/i)).toBeInTheDocument();
    expect(screen.getByText('0 / 25')).toBeInTheDocument();
  });

  it('renders Proxy & TLS Self-Check and Encryption Health diagnostic cards with warnings and hides them from viewers', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/health')) {
        return jsonResponse({ status: 'ok', version: 'v2.4.0', commit: 'abc1234', web_embedded: true });
      }
      if (url.endsWith('/api/v1/system/database')) {
        return jsonResponse({
          engine: 'postgresql',
          status: 'ok',
          server_version: '17.4',
          schema_version: 1,
          pool: { acquired_conns: 1, idle_conns: 2, total_conns: 3, max_conns: 25 },
        });
      }
      if (url.endsWith('/api/v1/system/proxy-check')) {
        return jsonResponse({
          status: 'warning',
          detected_client_ip: '198.51.100.42',
          remote_addr: '198.51.100.42',
          trust_proxy_client: false,
          via_trusted_proxy: false,
          trusted_proxies_count: 1,
          direct_tls: false,
          forwarded_proto: 'https',
          forwarded_for_present: true,
          effective_https: false,
          secure_cookies_policy: 'never',
          secure_cookie_resolved: false,
          warnings: ['forwarded_headers_untrusted', 'insecure_transport', 'secure_cookies_never'],
        });
      }
      if (url.endsWith('/api/v1/system/encryption-health')) {
        return jsonResponse({
          status: 'warning',
          configured: true,
          active_key_id: 'k2-9f4c1a0b',
          strict_v2: false,
          keyring_key_count: 2,
          legacy_v1_rows: 3,
          legacy_v1_by_column: { 'nodes.reality_private_key_enc': 2, 'providers.config_enc': 1 },
          warnings: ['legacy_v1_present', 'strict_v2_disabled', 'multiple_keyring_keys'],
        });
      }
      return jsonResponse({});
    });

    const { unmount } = renderSettingsPage('/settings?tab=system');

    const proxyCard = await screen.findByRole('region', { name: 'Proxy & TLS Self-Check' });
    expect(await within(proxyCard).findByText('198.51.100.42')).toBeInTheDocument();
    expect(within(proxyCard).getByText(/forwarded_headers_untrusted/)).toBeInTheDocument();
    expect(within(proxyCard).getByText(/secure_cookies_never/)).toBeInTheDocument();

    const encCard = await screen.findByRole('region', { name: 'Encryption Health' });
    expect(await within(encCard).findByText('k2-9f4c1a0b')).toBeInTheDocument();
    expect(within(encCard).getByText('nodes.reality_private_key_enc: 2')).toBeInTheDocument();
    expect(within(encCard).getByText('providers.config_enc: 1')).toBeInTheDocument();
    expect(within(encCard).getByText(/legacy v1 encrypted rows remain/i)).toBeInTheDocument();

    unmount();
    fetchSpy.mockClear();

    renderSettingsPage('/settings?tab=system', {
      id: 9,
      username: 'audit-viewer',
      role: 'viewer',
      totp_enabled: false,
    });

    expect(await screen.findByText('PostgreSQL')).toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'Proxy & TLS Self-Check' })).not.toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'Encryption Health' })).not.toBeInTheDocument();
    const diagnosticCalls = fetchSpy.mock.calls.filter(([input]) => {
      const url = typeof input === 'string' ? input : input.toString();
      return url.endsWith('/api/v1/system/proxy-check') || url.endsWith('/api/v1/system/encryption-health');
    });
    expect(diagnosticCalls).toHaveLength(0);
  });

  it('configures default probe node and URL on General & Routing tab with validation and dirty guard', async () => {
    const user = userEvent.setup({ delay: null });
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
    await user.click(screen.getByRole('tab', { name: 'Client Experience' }));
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

  it('links from General & Routing to /subscriptions?tab=mirrors and redirects legacy /settings?tab=mirrors', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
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

    const user = userEvent.setup({ delay: null });
    const { unmount } = renderSettingsPage('/settings?tab=general');

    const manageLink = await screen.findByRole('link', { name: /Manage mirrors/i });
    expect(manageLink).toHaveAttribute('href', '/subscriptions?tab=mirrors');
    expect(screen.queryByRole('tab', { name: 'Mirrors' })).not.toBeInTheDocument();

    // Clicking Manage mirrors navigates to /subscriptions?tab=mirrors (managed view, NOT defaults)
    await user.click(manageLink);
    expect(await screen.findByTestId('subscriptions-redirect-target')).toHaveTextContent(
      '/subscriptions?tab=mirrors',
    );
    unmount();

    renderSettingsPage('/settings?tab=mirrors');
    const redirected = await screen.findByTestId('subscriptions-redirect-target');
    expect(redirected).toHaveTextContent('/subscriptions?tab=mirrors&section=defaults');
  });

  it('stripPreviewScripts removes inline and external script blocks while preserving styles and SVG', () => {
    const raw =
      '<!doctype html><html><head><style>body{color:#fff}</style><script src="x.js"></script></head><body><svg><path d="M0 0"/></svg><script nonce="abc">\nlocalStorage.getItem("k");\n</script></body></html>';
    expect(stripPreviewScripts(raw)).toBe(
      '<!doctype html><html><head><style>body{color:#fff}</style></head><body><svg><path d="M0 0"/></svg></body></html>',
    );
  });

  it('does not call POST /api/v1/settings/subscription-page/preview when a Viewer opens Subscription Page settings', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings/subscription-page')) {
        return jsonResponse({
          title: 'Waygate Access',
          subtitle: 'Read-only view',
          announcement: '',
          support_url: '',
          default_lang: 'en',
          default_theme: 'dark',
          enabled_apps: ['v2rayng'],
          custom_template_enabled: false,
          custom_template_html: '',
          using_template_file: false,
        });
      }
      if (url.endsWith('/api/v1/settings/subscription-page/preview')) {
        return jsonResponse({ code: 'forbidden', error: 'insufficient permissions' }, 403);
      }
      return jsonResponse({});
    });

    const viewer: Schemas['AdminIdentity'] = {
      id: 7,
      username: 'readonly-viewer',
      role: 'viewer',
      totp_enabled: false,
    };
    renderSettingsPage('/settings?tab=sub-page', viewer);

    expect(await screen.findByDisplayValue('Waygate Access')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Refresh Preview' })).not.toBeInTheDocument();

    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false, gcTime: 0 }, mutations: { retry: false } },
    });
    const { result } = renderHook(() => useSubPagePreview(() => {}), {
      wrapper: ({ children }) => (
        <I18nProvider>
          <QueryClientProvider client={queryClient}>
            <ToastProvider>
              <AuthProvider skipInitialBoot initialAdmin={viewer}>
                {children}
              </AuthProvider>
            </ToastProvider>
          </QueryClientProvider>
        </I18nProvider>
      ),
    });
    act(() => {
      result.current.refreshPreview();
    });

    const previewCalls = fetchSpy.mock.calls.filter(([input]) => {
      const url = typeof input === 'string' ? input : input.toString();
      return url.includes('/api/v1/settings/subscription-page/preview');
    });
    expect(previewCalls).toHaveLength(0);
  });

  it('renders selectable allowed custom API origins on Telegram tab and requires fresh bot_token when changing origin', async () => {
    const user = userEvent.setup({ delay: null });
    let savedBody: Record<string, unknown> | null = null;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings/telegram') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          enabled: true,
          bot_token_configured: true,
          allowed_chat_ids: [-1001234567890],
          api_base_url: 'https://api.telegram.org',
          allowed_custom_api_origins: ['https://tg-proxy.example.com'],
        });
      }
      if (url.endsWith('/api/v1/settings/telegram') && init?.method === 'PUT') {
        savedBody = JSON.parse(String(init.body ?? '{}')) as Record<string, unknown>;
        return jsonResponse({
          enabled: true,
          bot_token_configured: true,
          allowed_chat_ids: [-1001234567890],
          api_base_url: 'https://tg-proxy.example.com',
          allowed_custom_api_origins: ['https://tg-proxy.example.com'],
        });
      }
      return jsonResponse({});
    });

    renderSettingsPage('/settings?tab=telegram', {
      id: 1,
      username: 'owner',
      role: 'owner',
      totp_enabled: false,
    });

    const select = await screen.findByLabelText(/API Base URL/i);
    const clearTokenCheckbox = screen.getByRole('checkbox', { name: /Clear Stored Token/i });
    expect(clearTokenCheckbox).toBeEnabled();

    await selectRadixOption(user, select, /https:\/\/tg-proxy\.example\.com/);

    // Clear Stored Token must be disabled when switching to a custom proxy origin.
    expect(clearTokenCheckbox).toBeDisabled();

    // Switching back to the official origin re-enables Clear Stored Token.
    await selectRadixOption(user, select, /https:\/\/api\.telegram\.org/);
    expect(clearTokenCheckbox).toBeEnabled();

    // Switch back to the custom proxy origin for submission verification.
    await selectRadixOption(user, select, /https:\/\/tg-proxy\.example\.com/);
    expect(clearTokenCheckbox).toBeDisabled();

    // Submitting without a fresh bot token is blocked client-side.
    await user.click(screen.getByRole('button', { name: 'Save Telegram Settings' }));
    expect(
      await screen.findByText(/Re-enter the Telegram bot token when changing the API base URL/i),
    ).toBeInTheDocument();
    expect(savedBody).toBeNull();

    // Providing a fresh bot token submits the new api_base_url + bot_token cleanly.
    await user.type(screen.getByLabelText(/Bot Token/i), '123456:fresh-proxy-token');
    await user.click(screen.getByRole('button', { name: 'Save Telegram Settings' }));
    await waitFor(() =>
      expect(savedBody).toEqual(
        expect.objectContaining({
          api_base_url: 'https://tg-proxy.example.com',
          bot_token: '123456:fresh-proxy-token',
        }),
      ),
    );
  });

  it('guards dirty edits when switching Client Experience sub-sections', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/settings/subscription-page')) {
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
          using_template_file: false,
        });
      }
      if (url.endsWith('/api/v1/settings/subscription-page/preview')) {
        return jsonResponse({ html: '<html></html>', csp: "default-src 'none'" });
      }
      if (url.endsWith('/api/v1/settings/core')) {
        return jsonResponse({
          xhttp_path: '/ws',
          default_fingerprint: 'chrome',
          default_cover_tls_port: 9443,
          default_direct_port: 8443,
          default_transit_port: 8444,
          xray_config_template: '',
          haproxy_config_template: '',
          singbox_config_template: '',
        });
      }
      return jsonResponse({});
    });

    renderSettingsPage('/settings?tab=clients');

    const titleInput = await screen.findByLabelText(/Page Title/i);
    await user.type(titleInput, ' Updated');

    await user.click(screen.getByRole('radio', { name: /Export Templates/i }));
    expect(await screen.findByText('Unsaved Settings')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Keep Editing' }));
    expect(screen.getByRole('radio', { name: /Subscription Page/i })).toBeChecked();
  });
});
