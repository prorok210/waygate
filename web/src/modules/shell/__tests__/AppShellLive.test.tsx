import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { setCsrfToken } from '@/api/client';
import type { AlertEventDTO, IPRotationDTO } from '@/api/types';
import { I18nProvider } from '@/i18n';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import { AppShell } from '../index';

const FIRING_RULE_ALERT: AlertEventDTO = {
  id: 42,
  rule_id: 3,
  rule_name: 'node_unreachable',
  node_id: 9,
  node_name: 'exit-us-03',
  source: 'rule',
  severity: 'critical',
  state: 'firing',
  value: 1,
  message: '203.0.113.77 · agent timeout',
  meta: {},
  fired_at: new Date(Date.now() - 120_000).toISOString(),
  resolved_at: null,
};

const FIRING_WEBHOOK_ALERT: AlertEventDTO = {
  id: 43,
  rule_id: null,
  rule_name: 'webhook_security_event',
  node_id: null,
  node_name: '',
  source: 'webhook',
  severity: 'warning',
  state: 'firing',
  value: 1,
  message: 'Global fail2ban notice from 198.51.100.55',
  meta: {},
  fired_at: new Date(Date.now() - 60_000).toISOString(),
  resolved_at: null,
};

const TERMINAL_ROTATION: IPRotationDTO = {
  id: 11,
  node_id: 8,
  node_name: 'edge-eu-01',
  provider_id: null,
  old_ipv4: '192.0.2.10',
  new_ipv4: '192.0.2.15',
  old_ipv6: '',
  new_ipv6: '',
  state: 'completed',
  plan: null,
  rollback: null,
  error: '',
  created_at: new Date(Date.now() - 3600_000).toISOString(),
  updated_at: new Date(Date.now() - 3500_000).toISOString(),
};

const ACTIVE_ROTATION: IPRotationDTO = {
  id: 14,
  node_id: 9,
  node_name: 'exit-us-03',
  provider_id: null,
  old_ipv4: '203.0.113.77',
  new_ipv4: '203.0.113.105',
  old_ipv6: '',
  new_ipv6: '',
  state: 'verifying',
  plan: null,
  rollback: null,
  error: '',
  created_at: new Date().toISOString(),
  updated_at: new Date().toISOString(),
};

function makeQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
        gcTime: 0,
      },
    },
  });
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('AppShell live wiring', () => {
  afterEach(() => {
    setCsrfToken(null);
    vi.restoreAllMocks();
  });

  it('loads firing alerts and rotations, sets ActiveRotationChip href, sorts rotations, and handles Mute 1h', async () => {
    setCsrfToken('csrf-shell-test');
    const user = userEvent.setup({ delay: null });
    const onToast = vi.fn();
    let failMute = false;
    const muteBodies: Array<Record<string, unknown>> = [];

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url === '/api/v1/alerts/events?state=firing&limit=50') {
        return jsonResponse({ items: [FIRING_RULE_ALERT, FIRING_WEBHOOK_ALERT] });
      }
      if (url === '/api/v1/metrics/summary') {
        return jsonResponse({
          nodes: [],
          active_alerts_count: 2,
          active_subscriptions_count: 1,
          collected_at: new Date().toISOString(),
        });
      }
      if (url === '/api/v1/ip/rotations?limit=20') {
        return jsonResponse({ items: [TERMINAL_ROTATION, ACTIVE_ROTATION] });
      }
      if (url === '/api/v1/alerts/mutes' && init?.method === 'POST') {
        muteBodies.push(JSON.parse(String(init.body)) as Record<string, unknown>);
        if (failMute) {
          return jsonResponse({ code: 'bad_request', error: 'Mute rejected by test' }, 400);
        }
        return jsonResponse({
          id: 99,
          rule_id: 3,
          node_id: 9,
          mode: '1h',
          reason: 'Muted 1h from Notifications Center',
          muted_until: new Date(Date.now() + 3600_000).toISOString(),
          created_by: 'ops-admin',
          created_at: new Date().toISOString(),
        });
      }
      return jsonResponse({ items: [] });
    });

    const qc = makeQueryClient();
    render(
      <QueryClientProvider client={qc}>
        <I18nProvider initialLang="en">
          <TestMemoryRouter initialEntries={['/nodes/42/']}>
            <AppShell
              admin={{ id: 1, username: 'ops-admin', totp_enabled: true }}
              sseState="live"
              onReconnectSSE={vi.fn()}
              onSignOut={vi.fn()}
              onToast={onToast}
            >
              <div>Node Detail Body</div>
            </AppShell>
          </TestMemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    );

    expect(screen.queryByText('Infrastructure · Node Detail')).not.toBeInTheDocument();
    const railNav = screen.getByRole('navigation', { name: 'Primary rail navigation' });
    expect(within(railNav).getByRole('link', { name: 'Nodes' })).toHaveAttribute('aria-current', 'page');

    const bellBtn = await screen.findByRole('button', { name: 'Notifications: 2 active' });
    expect(bellBtn).toBeInTheDocument();
    const rotLink = await screen.findByRole('link', { name: /IP Rotation #14 · Verifying/ });
    expect(rotLink).toHaveAttribute('href', '/nodes/9?tab=ip&rotation=14');

    expect(fetchSpy.mock.calls.some(([u]) => String(u) === '/api/v1/nodes')).toBe(false);

    await user.click(bellBtn);
    const dialog = screen.getByRole('dialog', { name: 'Notifications' });
    expect(dialog).toBeInTheDocument();

    const tabpanel = within(dialog).getByRole('tabpanel');
    expect(tabpanel).toHaveAttribute('aria-labelledby', 'notif-tab-all');

    const rotHeadings = within(dialog)
      .getAllByText(/ip_rotations · #/)
      .map((el) => el.textContent);
    expect(rotHeadings).toEqual(['ip_rotations · #14', 'ip_rotations · #11']);

    const muteButtons = within(dialog).getAllByRole('button', { name: 'Mute 1h' });
    expect(muteButtons).toHaveLength(2);
    expect(muteButtons[0]).toBeEnabled();
    expect(muteButtons[1]).toBeDisabled();
    expect(muteButtons[1]).toHaveAttribute(
      'title',
      'Global webhook alerts without a rule or node cannot be muted',
    );

    // Error path: Mute fails -> InlineAlertBanner inside drawer
    failMute = true;
    await user.click(muteButtons[0]!);
    await waitFor(() => {
      expect(within(dialog).getByRole('alert')).toHaveTextContent('Mute rejected by test');
    });
    await user.click(within(dialog).getByRole('button', { name: 'Dismiss' }));
    expect(within(dialog).queryByText('Mute rejected by test')).not.toBeInTheDocument();

    // Success path: Mute 1h sends preset: '1h' WITHOUT duration_sec or until, shows Muted 1h, decrements active count
    failMute = false;
    await user.click(within(dialog).getAllByRole('button', { name: 'Mute 1h' })[0]!);
    await waitFor(() => {
      expect(within(dialog).getByText('Muted 1h')).toBeInTheDocument();
    });
    expect(within(dialog).getByText('1 Active')).toBeInTheDocument();
    expect(screen.getByRole('dialog', { name: 'Notifications' })).toBeInTheDocument();
    expect(onToast).toHaveBeenCalledWith(
      expect.objectContaining({ severity: 'info', title: 'Alert muted for 1 hour' }),
    );

    const lastMuteBody = muteBodies[muteBodies.length - 1];
    expect(lastMuteBody).toEqual({
      rule_id: 3,
      node_id: 9,
      preset: '1h',
      reason: 'Muted 1h from Notifications Center',
    });
    expect(lastMuteBody).not.toHaveProperty('duration_sec');
    expect(lastMuteBody).not.toHaveProperty('until');
  });

  it('lazily loads all 6 CommandPalette entity groups on open, shows loading state, caps large lists, and renders mobile alerts dot', async () => {
    const user = userEvent.setup({ delay: null });
    let resolveNodes!: (res: Response) => void;

    const manyNodes = Array.from({ length: 45 }, (_, idx) => ({
      id: idx + 1,
      name: `edge-node-${String(idx + 1).padStart(2, '0')}`,
      host_label_base: 'Edge',
      core_type: 'xray',
      agent_addr: `10.250.0.${idx + 10}:9223`,
      wg_ip: `10.250.0.${idx + 10}`,
      public_ipv4: `192.0.2.${idx + 10}`,
      public_ipv6: '',
      publish_ipv6: false,
      public_domain: `edge-${idx + 1}.example.com`,
      direct_port: 8443,
      transit_port: 8444,
      cover_tls_port: 9443,
      behind_sni_mux: false,
      enabled: true,
      client_transport: 'xhttp',
      transit_transport: 'xhttp',
      reality_mode: 'self_steal',
      reality_dest: '',
      reality_sni: 'example.com',
      reality_short_id: 'a1b2c3d4',
      reality_public_key: 'pub',
      config_mode: 'managed',
      core_config: {},
      config_template: '',
      sync_status: 'in_sync',
      xray_up: true,
      last_seen_at: null,
      last_sync_error: '',
      ip_provider_id: null,
      dns_provider_id: null,
      ip_provider_meta: {},
      dns_provider_meta: {},
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
    }));

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/alerts/events?state=firing&limit=50') {
        return jsonResponse({ items: [FIRING_RULE_ALERT] });
      }
      if (url === '/api/v1/metrics/summary') {
        return jsonResponse({
          nodes: [],
          active_alerts_count: 1,
          active_subscriptions_count: 1,
          collected_at: new Date().toISOString(),
        });
      }
      if (url === '/api/v1/ip/rotations?limit=20') {
        return jsonResponse({ items: [] });
      }
      if (url === '/api/v1/nodes') {
        return new Promise<Response>((resolve) => {
          resolveNodes = resolve;
        });
      }
      if (url === '/api/v1/gateways') {
        return jsonResponse({
          items: [
            {
              id: 7,
              name: 'gw-tokyo-vless',
              protocol: 'vless',
              summary: { host: '198.51.100.40', port: 443 },
              last_probe_ok: true,
              last_probe_egress_ip: '198.51.100.40',
              last_probe_error: '',
              last_probe_at: null,
              created_at: new Date().toISOString(),
              updated_at: new Date().toISOString(),
            },
          ],
        });
      }
      if (url === '/api/v1/chains') {
        return jsonResponse({
          items: [
            {
              id: 5,
              name: 'eu-relay',
              label: 'EU Relay',
              entry_port: 8443,
              enabled: true,
              hops: [
                {
                  hop_index: 0,
                  kind: 'node',
                  node_id: 1,
                  gateway_id: null,
                  transit_family: 'ipv4',
                  transit_uuid: '',
                },
              ],
              created_at: new Date().toISOString(),
              updated_at: new Date().toISOString(),
            },
          ],
        });
      }
      if (url === '/api/v1/users') {
        return jsonResponse({
          items: [
            {
              id: 3,
              username: 'alice',
              display_name: 'Alice Example',
              status: 'active',
              subscriptions_count: 1,
              active_subscriptions_count: 1,
              created_at: new Date().toISOString(),
              updated_at: new Date().toISOString(),
            },
          ],
        });
      }
      if (url === '/api/v1/subscriptions') {
        return jsonResponse({
          items: [
            {
              id: 88,
              user_id: 3,
              username: 'alice',
              name: 'alice-primary-sub',
              status: 'active',
              xray_email: 'alice@example.com',
              created_at: new Date().toISOString(),
              updated_at: new Date().toISOString(),
            },
          ],
        });
      }
      return jsonResponse({ items: [] });
    });

    const qc = makeQueryClient();
    render(
      <QueryClientProvider client={qc}>
        <I18nProvider initialLang="en">
          <TestMemoryRouter initialEntries={['/unknown-404']}>
            <AppShell
              admin={{ id: 1, username: 'ops-admin', totp_enabled: false }}
              sseState="live"
              onReconnectSSE={vi.fn()}
              onSignOut={vi.fn()}
            >
              <div>404 Body</div>
            </AppShell>
          </TestMemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    );

    expect(screen.queryByText('Waygate · Page Not Found')).not.toBeInTheDocument();

    // Wait for firing alert query to resolve so alerts dot is visible in mobile drawer
    await screen.findByRole('button', { name: 'Notifications: 1 active' });
    await user.click(screen.getByRole('button', { name: 'Open navigation menu' }));
    const mobileNav = screen.getByRole('navigation', { name: 'Mobile primary navigation' });
    const alertsLinkInDrawer = within(mobileNav).getByRole('link', { name: 'Alerts' });
    expect(within(alertsLinkInDrawer).getByTestId('mobile-drawer-alerts-dot')).toBeInTheDocument();
    await user.keyboard('{Escape}');

    await user.keyboard('{Control>}k{/Control}');
    const listbox = screen.getByRole('listbox', { name: 'Command palette results' });
    expect(listbox).toHaveAttribute('aria-busy', 'true');
    expect(within(listbox).getByText('Loading cluster entities…')).toBeInTheDocument();
    expect(within(listbox).queryByRole('option', { name: /Cores & Templates/ })).not.toBeInTheDocument();
    expect(within(listbox).getByRole('option', { name: /^Subscriptions\b/ })).toBeInTheDocument();
    expect(
      within(listbox).getByRole('option', { name: /^Create Chain.*Open Transit Patchbay builder/ }),
    ).toBeInTheDocument();
    expect(within(listbox).queryByRole('option', { name: /\+ Create Chain/ })).not.toBeInTheDocument();

    resolveNodes(jsonResponse({ items: manyNodes }));
    await waitFor(() => {
      expect(listbox).not.toHaveAttribute('aria-busy', 'true');
    });

    expect(within(listbox).getByText(/\+10 more cluster entities hidden/)).toBeInTheDocument();

    const combo = screen.getByRole('combobox');
    await user.type(combo, 'gw-tokyo-vless');
    expect(within(listbox).getByRole('option', { name: /gw-tokyo-vless/ })).toBeInTheDocument();

    await user.clear(combo);
    await user.type(combo, 'alice-primary-sub');
    expect(within(listbox).getByRole('option', { name: /alice-primary-sub/ })).toBeInTheDocument();

    await user.clear(combo);
    await user.type(combo, 'edge-node-45');
    expect(within(listbox).getByRole('option', { name: /edge-node-45/ })).toBeInTheDocument();
  });

  it('respects commandEntities override without firing entity queries', async () => {
    const user = userEvent.setup({ delay: null });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/alerts/events?state=firing&limit=50') {
        return jsonResponse({ items: [] });
      }
      if (url === '/api/v1/metrics/summary') {
        return jsonResponse({
          nodes: [],
          active_alerts_count: 0,
          active_subscriptions_count: 0,
          collected_at: new Date().toISOString(),
        });
      }
      if (url === '/api/v1/ip/rotations?limit=20') {
        return jsonResponse({ items: [] });
      }
      return jsonResponse({ items: [] });
    });

    const qc = makeQueryClient();
    render(
      <QueryClientProvider client={qc}>
        <I18nProvider initialLang="en">
          <TestMemoryRouter initialEntries={['/']}>
            <AppShell
              admin={{ id: 1, username: 'ops-admin', totp_enabled: true }}
              sseState="live"
              onReconnectSSE={vi.fn()}
              onSignOut={vi.fn()}
              commandEntities={[
                {
                  id: 'gw-override',
                  group: 'Gateways',
                  title: 'override-gw',
                  subtitle: 'socks5',
                  to: '/gateways',
                },
              ]}
            >
              <div>Body</div>
            </AppShell>
          </TestMemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    );

    await user.keyboard('{Control>}k{/Control}');
    expect(screen.getByRole('option', { name: /override-gw/ })).toBeInTheDocument();
    expect(fetchSpy.mock.calls.some(([u]) => String(u) === '/api/v1/nodes')).toBe(false);
    expect(fetchSpy.mock.calls.some(([u]) => String(u) === '/api/v1/gateways')).toBe(false);
  });

  it('prunes mutedAlertIds when firing alert resolves and restores Mute 1h button when it re-fires', async () => {
    setCsrfToken('csrf-shell-refire');
    const user = userEvent.setup({ delay: null });
    let currentAlerts: AlertEventDTO[] = [FIRING_RULE_ALERT];

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url === '/api/v1/alerts/events?state=firing&limit=50') {
        return jsonResponse({ items: currentAlerts });
      }
      if (url === '/api/v1/metrics/summary') {
        return jsonResponse({
          nodes: [],
          active_alerts_count: currentAlerts.length,
          active_subscriptions_count: 1,
          collected_at: new Date().toISOString(),
        });
      }
      if (url === '/api/v1/ip/rotations?limit=20') {
        return jsonResponse({ items: [] });
      }
      if (url === '/api/v1/alerts/mutes' && init?.method === 'POST') {
        return jsonResponse({
          id: 101,
          rule_id: 3,
          node_id: 9,
          mode: '1h',
          reason: 'Muted 1h from Notifications Center',
          muted_until: new Date(Date.now() + 3600_000).toISOString(),
          created_by: 'ops-admin',
          created_at: new Date().toISOString(),
        });
      }
      return jsonResponse({ items: [] });
    });

    const qc = makeQueryClient();
    render(
      <QueryClientProvider client={qc}>
        <I18nProvider initialLang="en">
          <TestMemoryRouter initialEntries={['/']}>
            <AppShell
              admin={{ id: 1, username: 'ops-admin', totp_enabled: true }}
              sseState="live"
              onReconnectSSE={vi.fn()}
              onSignOut={vi.fn()}
            >
              <div>Overview Body</div>
            </AppShell>
          </TestMemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    );

    const bellBtn = await screen.findByRole('button', { name: 'Notifications: 1 active' });
    await user.click(bellBtn);
    const dialog = screen.getByRole('dialog', { name: 'Notifications' });

    await user.click(within(dialog).getByRole('button', { name: 'Mute 1h' }));
    await waitFor(() => {
      expect(within(dialog).getByText('Muted 1h')).toBeInTheDocument();
    });

    currentAlerts = [];
    await qc.invalidateQueries({ queryKey: ['alerts', 'events'] });
    await waitFor(() => {
      expect(within(dialog).getByText('All clear · No active alerts')).toBeInTheDocument();
    });

    currentAlerts = [FIRING_RULE_ALERT];
    await qc.invalidateQueries({ queryKey: ['alerts', 'events'] });
    await waitFor(() => {
      expect(within(dialog).getByText('node_unreachable')).toBeInTheDocument();
    });
    expect(within(dialog).queryByText('Muted 1h')).not.toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Mute 1h' })).toBeEnabled();
  });

  it('brackets IPv6 gateway host:port subtitles inside CommandPalette results', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/v1/gateways') {
        return jsonResponse({
          items: [
            {
              id: 77,
              name: 'gw-v6-palette',
              protocol: 'vless',
              summary: { host: '2001:db8::55', port: 443 },
              last_probe_ok: true,
              last_probe_egress_ip: '2001:db8::55',
              last_probe_error: '',
              last_probe_at: null,
              created_at: new Date().toISOString(),
              updated_at: new Date().toISOString(),
            },
          ],
        });
      }
      if (url === '/api/v1/metrics/summary') {
        return jsonResponse({
          nodes: [],
          active_alerts_count: 0,
          active_subscriptions_count: 0,
          collected_at: new Date().toISOString(),
        });
      }
      return jsonResponse({ items: [] });
    });

    const qc = makeQueryClient();
    render(
      <QueryClientProvider client={qc}>
        <I18nProvider initialLang="en">
          <TestMemoryRouter initialEntries={['/']}>
            <AppShell
              admin={{ id: 1, username: 'ops-admin', totp_enabled: false }}
              sseState="live"
              onReconnectSSE={vi.fn()}
              onSignOut={vi.fn()}
            >
              <div>Body</div>
            </AppShell>
          </TestMemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    );

    await user.keyboard('{Control>}k{/Control}');
    const combo = await screen.findByRole('combobox');
    await user.type(combo, 'gw-v6-palette');
    const option = await screen.findByRole('option', { name: /gw-v6-palette/ });
    expect(option).toHaveTextContent('vless · [2001:db8::55]:443');
  });
});
