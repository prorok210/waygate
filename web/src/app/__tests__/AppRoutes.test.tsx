import { QueryClient } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useBlocker, useLocation, useNavigate } from '@tanstack/react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { openapiClient, setCsrfToken, unwrapOpenApi } from '@/api/client';
import { formatLocationHref } from '@/common/router';
import { isAuthPath, resolveOptionalReturnUrl, resolveSafeReturnUrl } from '@/modules/auth';
import { App, AppRoot } from '../App';

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

const SAMPLE_NODE = {
  id: 2,
  name: 'edge-eu-02',
  host_label_base: 'EU Edge',
  core_type: 'xray',
  agent_addr: '10.250.0.12:9223',
  wg_ip: '10.250.0.12',
  public_ipv4: '198.51.100.12',
  public_ipv6: '',
  publish_ipv6: false,
  public_domain: 'edge-eu-02.example.com',
  direct_port: 8443,
  transit_port: 8444,
  cover_tls_port: 9443,
  behind_sni_mux: false,
  enabled: true,
  client_transport: 'xhttp',
  transit_transport: 'xhttp',
  reality_mode: 'self_steal',
  reality_dest: '',
  reality_sni: 'edge-eu-02.example.com',
  reality_short_id: 'a1b2c3d4',
  reality_public_key: 'test-public-key',
  config_mode: 'managed',
  core_config: {},
  config_template: '',
  sync_status: 'in_sync',
  xray_up: true,
  last_seen_at: new Date().toISOString(),
  last_sync_error: '',
  ipv4_drift: false,
  ipv6_drift: false,
  dns_provider_id: null,
  dns_provider_meta: {},
  created_at: new Date().toISOString(),
  updated_at: new Date().toISOString(),
};

const SAMPLE_USER = {
  id: 1,
  username: 'alice',
  display_name: 'Alice Example',
  status: 'active',
  notes: '',
  subscriptions_count: 1,
  active_subscriptions_count: 1,
  last_active_ip: '192.0.2.50',
  created_at: new Date().toISOString(),
  updated_at: new Date().toISOString(),
};

function createTestQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
        gcTime: 0,
      },
    },
  });
}

function installApiMock(options: { authenticated?: boolean } = {}) {
  let isAuthed = options.authenticated ?? true;

  return vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const url = String(input);
    const method = init?.method ?? 'GET';

    if (url === '/api/v1/health') {
      return jsonResponse({ status: 'ok', version: '2.0.0', web_embedded: true });
    }
    if (url === '/api/v1/auth/me') {
      if (!isAuthed) {
        return jsonResponse({ code: 'unauthorized', error: 'Authentication required' }, 401);
      }
      return jsonResponse({
        admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true },
        csrf_token: 'csrf-token-routes',
      });
    }
    if (url === '/api/v1/auth/logout' && method === 'POST') {
      isAuthed = false;
      return jsonResponse({ ok: true });
    }
    if (url === '/api/v1/metrics/summary') {
      return jsonResponse({
        nodes: [],
        active_alerts_count: 0,
        active_subscriptions_count: 1,
        collected_at: new Date().toISOString(),
      });
    }
    if (url.startsWith('/api/v1/metrics/timeseries')) {
      return jsonResponse({ node_id: 2, range: '24h', points: [] });
    }
    if (url === '/api/v1/cores') {
      return jsonResponse({
        items: [
          {
            type: 'xray',
            display_name: 'Xray (VLESS)',
            config_format: 'json',
            template_format: 'json',
            default_config: { client_transport: 'xhttp' },
            capabilities: {
              supports_client_termination: true,
              supports_graceful_reload: true,
              supports_l4_passthrough: false,
              supports_live_user_sync: true,
              supports_raw_template: true,
              supports_traffic_stats: true,
            },
            fields: [],
          },
          {
            type: 'haproxy',
            display_name: 'HAProxy',
            config_format: 'haproxy',
            template_format: 'haproxy',
            default_config: {},
            capabilities: {
              supports_client_termination: false,
              supports_graceful_reload: true,
              supports_l4_passthrough: true,
              supports_live_user_sync: false,
              supports_raw_template: true,
              supports_traffic_stats: false,
            },
            fields: [],
          },
        ],
      });
    }
    if (url.startsWith('/api/v1/nodes/2/detail') || url.startsWith('/api/v1/nodes/5/detail')) {
      const isNode5 = url.startsWith('/api/v1/nodes/5/detail');
      const node = isNode5 ? { ...SAMPLE_NODE, id: 5, name: 'edge-de-05' } : SAMPLE_NODE;
      return jsonResponse({
        node,
        xray_status: {
          active_users: 0,
          last_config_hash: 'sha256:test',
          last_error: '',
          last_seen_at: new Date().toISOString(),
          last_xray_version: '26.1.0',
          xray_up: true,
        },
        mtls_cert: {
          status: 'valid',
          subject_cn: node.name,
          days_left: 90,
          not_after: new Date(Date.now() + 90 * 86400_000).toISOString(),
        },
        latest_metrics: null,
        latest_ip_checks: [],
        dns_provider: null,
        chains: [],
      });
    }
    if (url.startsWith('/api/v1/nodes/2/config') || url.startsWith('/api/v1/nodes/5/config')) {
      const nodeId = url.startsWith('/api/v1/nodes/5/config') ? 5 : 2;
      return jsonResponse({
        node_id: nodeId,
        core_type: 'xray',
        config_mode: 'managed',
        core_config: {},
        config_template: '',
        rendered_config: '{}',
        effective_hash: 'sha256:test',
        sync_status: 'in_sync',
      });
    }
    if (url === '/api/v1/nodes') {
      return jsonResponse({ items: [SAMPLE_NODE] });
    }
    if (url === '/api/v1/gateways') {
      return jsonResponse({ items: [] });
    }
    if (url.startsWith('/api/v1/providers/catalog')) {
      return jsonResponse({ items: [] });
    }
    if (url.startsWith('/api/v1/providers')) {
      return jsonResponse({ items: [] });
    }
    if (url === '/api/v1/chains/1') {
      return jsonResponse({
        id: 1,
        name: 'eu-primary',
        label: 'EU Primary',
        entry_port: 443,
        egress_mode: 'direct',
        gateway_id: null,
        enabled: true,
        hops: [
          {
            id: 1,
            hop_order: 0,
            kind: 'node',
            node_id: 2,
            node_name: 'edge-eu-02',
            gateway_id: null,
            gateway_name: '',
            transit_family: 'ipv4',
            transit_uuid: '',
          },
        ],
        created_at: new Date().toISOString(),
        updated_at: new Date().toISOString(),
      });
    }
    if (url === '/api/v1/chains') {
      return jsonResponse({ items: [] });
    }
    if (url === '/api/v1/users/1') {
      return jsonResponse({ ...SAMPLE_USER, subscriptions: [] });
    }
    if (url.startsWith('/api/v1/users')) {
      return jsonResponse({ items: [SAMPLE_USER] });
    }
    if (url.startsWith('/api/v1/subscriptions')) {
      return jsonResponse({ items: [] });
    }
    if (url.startsWith('/api/v1/alerts/events')) {
      return jsonResponse({ items: [] });
    }
    if (url === '/api/v1/alerts/rules') {
      return jsonResponse({ items: [] });
    }
    if (url === '/api/v1/alerts/mutes') {
      return jsonResponse({ items: [] });
    }
    if (url === '/api/v1/alerts/webhook/security/status') {
      return jsonResponse({
        enabled: false,
        auth_header: 'X-Waygate-Webhook-Secret',
        endpoint_path: '/api/v1/alerts/webhook/security',
        max_body_bytes: 65536,
        rate_limit_per_min: 60,
      });
    }
    if (url.startsWith('/api/v1/ip/checks')) {
      return jsonResponse({ items: [] });
    }
    if (url.startsWith('/api/v1/audit')) {
      return jsonResponse({ items: [] });
    }
    if (url === '/api/v1/auth/sessions') {
      return jsonResponse({ items: [] });
    }
    if (url === '/api/v1/admins') {
      return jsonResponse({
        items: [
          {
            id: 1,
            username: 'ops-admin',
            role: 'owner',
            totp_enabled: true,
            created_at: new Date().toISOString(),
            updated_at: new Date().toISOString(),
          },
        ],
      });
    }
    if (url === '/api/v1/settings/general') {
      return jsonResponse({
        public_sub_url: 'https://sub.example.com',
        listen_addr: '127.0.0.1:8090',
        sub_listen_addr: '0.0.0.0:8443',
      });
    }
    if (url === '/api/v1/settings') {
      return jsonResponse({
        reality_dest_default: 'example.com:443',
        reality_sni_default: 'example.com',
        xray_json_template: '{}',
        singbox_template: '{}',
        clash_template: '{}',
      });
    }
    if (url === '/api/v1/settings/subscription-page') {
      return jsonResponse({
        title: 'waygate',
        subtitle: 'Client Setup',
        custom_template_html: '',
        apps: [],
      });
    }
    if (url === '/api/v1/settings/telegram') {
      return jsonResponse({
        enabled: false,
        bot_token_configured: false,
        allowed_chat_ids: [],
        allowed_user_ids: [],
        api_base_url: 'https://api.telegram.org',
      });
    }
    return jsonResponse({ items: [] });
  });
}

class MockEventSource {
  static CONNECTING = 0;
  static OPEN = 1;
  static CLOSED = 2;
  readyState = MockEventSource.OPEN;
  onopen: ((ev: Event) => void) | null = null;
  onerror: ((ev: Event) => void) | null = null;
  private listeners = new Map<string, Set<(ev: Event) => void>>();

  constructor(_url: string) {
    setTimeout(() => {
      this.onopen?.(new Event('open'));
    }, 0);
  }

  addEventListener(type: string, fn: (ev: Event) => void) {
    let set = this.listeners.get(type);
    if (!set) {
      set = new Set();
      this.listeners.set(type, set);
    }
    set.add(fn);
  }

  removeEventListener(type: string, fn: (ev: Event) => void) {
    this.listeners.get(type)?.delete(fn);
  }

  close() {
    this.readyState = MockEventSource.CLOSED;
  }
}

describe('AppRoot & routes integration', () => {
  const originalEventSource = globalThis.EventSource;

  beforeEach(() => {
    window.history.replaceState({}, '', '/');
    globalThis.EventSource = MockEventSource as unknown as typeof EventSource;
  });

  afterEach(() => {
    globalThis.EventSource = originalEventSource;
    setCsrfToken(null);
    window.history.replaceState({}, '', '/');
    vi.restoreAllMocks();
  });

  it('handles S00 BootScreen unreachable -> Retry -> SignInPage -> TotpChallengePage -> ClusterOverviewPage and clears queryClient on Sign Out', async () => {
    const user = userEvent.setup({ delay: null });
    let healthFails = true;
    let authed = false;

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url === '/api/v1/health') {
        if (healthFails) {
          throw new Error('ECONNREFUSED');
        }
        return jsonResponse({ status: 'ok', version: '2.0.0', web_embedded: true });
      }
      if (url === '/api/v1/auth/me') {
        if (!authed) {
          return jsonResponse({ code: 'unauthorized', error: 'Unauthorized' }, 401);
        }
        return jsonResponse({
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true },
          csrf_token: 'csrf-live',
        });
      }
      if (url === '/api/v1/auth/login' && init?.method === 'POST') {
        return jsonResponse({
          authenticated: false,
          totp_required: true,
          challenge_token: 'challenge-abc',
        });
      }
      if (url === '/api/v1/auth/totp' && init?.method === 'POST') {
        authed = true;
        return jsonResponse({
          authenticated: true,
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true },
          csrf_token: 'csrf-post-totp',
        });
      }
      if (url === '/api/v1/auth/logout' && init?.method === 'POST') {
        authed = false;
        return jsonResponse({ ok: true });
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

    const qc = createTestQueryClient();
    const clearSpy = vi.spyOn(qc, 'clear');

    render(<AppRoot queryClient={qc} initialEntries={['/']} />);

    // S00 Unreachable
    expect(await screen.findByRole('heading', { name: 'Control plane unreachable' })).toBeInTheDocument();
    await waitFor(
      () => {
        expect(document.title).toBe('waygate · Control Plane Unreachable');
      },
      { timeout: 5000 },
    );

    // Retry -> S01 SignInPage
    healthFails = false;
    await user.click(screen.getByRole('button', { name: 'Retry Connection' }));
    expect(await screen.findByRole('button', { name: 'Sign In' })).toBeInTheDocument();
    await waitFor(
      () => {
        expect(document.title).toBe('waygate · Sign In');
      },
      { timeout: 5000 },
    );

    // Login -> S02 TotpChallengePage
    await user.type(screen.getByLabelText(/Username/i), 'ops-admin');
    await user.type(screen.getByLabelText(/^Password/i), 'synthetic-pass-123');
    await user.click(screen.getByRole('button', { name: 'Sign In' }));

    expect(await screen.findByRole('heading', { name: 'Two-Factor Verification' })).toBeInTheDocument();
    await waitFor(
      () => {
        expect(document.title).toBe('waygate · Two-Factor Verification');
      },
      { timeout: 5000 },
    );

    // Verify TOTP -> S03 ClusterOverviewPage inside AppShell
    await user.type(screen.getByLabelText(/6-Digit Verification Code/i), '123456');
    await user.click(screen.getByRole('button', { name: 'Verify & Sign In' }));

    expect(
      await screen.findByRole('heading', { name: 'Cluster Overview' }, { timeout: 5000 }),
    ).toBeInTheDocument();
    await waitFor(
      () => {
        expect(document.title).toBe('waygate · Cluster Overview');
      },
      { timeout: 5000 },
    );

    // Sign Out -> clears QueryClient and returns to SignInPage
    await user.click(screen.getByRole('button', { name: 'Admin menu for ops-admin' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Sign Out' }));
    expect(await screen.findByRole('button', { name: 'Sign In' })).toBeInTheDocument();
    expect(clearSpy).toHaveBeenCalled();
  });

  it('redirects unauthenticated deep-link /nodes/2?tab=config to /login preserving returnUrl', async () => {
    window.history.replaceState({}, '', '/nodes/2?tab=config');
    installApiMock({ authenticated: false });

    function LocationProbe() {
      const { pathname, searchStr } = useLocation();
      return <span data-testid="unauth-location">{`${pathname}${searchStr}`}</span>;
    }

    render(
      <AppRoot queryClient={createTestQueryClient()} initialEntries={['/nodes/2?tab=config']}>
        <LocationProbe />
      </AppRoot>,
    );

    expect(await screen.findByRole('button', { name: 'Sign In' })).toBeInTheDocument();
    expect(screen.getByText(/Sign in to continue to \/nodes\/2\?tab=config/)).toBeInTheDocument();
    expect(screen.getByTestId('unauth-location')).toHaveTextContent(
      '/login?returnUrl=%2Fnodes%2F2%3Ftab%3Dconfig',
    );
  });

  const AUTHENTICATED_ROUTE_CHECKS: Array<{ path: string; expectedTitle: string; expectedText: RegExp }> = [
    { path: '/', expectedTitle: 'waygate · Cluster Overview', expectedText: /Cluster Overview/i },
    { path: '/nodes', expectedTitle: 'waygate · Nodes', expectedText: /Cluster Nodes/i },
    { path: '/nodes/2', expectedTitle: 'waygate · Node Detail', expectedText: /edge-eu-02/i },
    { path: '/nodes/2/core/edit', expectedTitle: 'waygate · Node Detail', expectedText: /Configure Xray/i },
    { path: '/cores', expectedTitle: 'waygate · System Settings', expectedText: /Export Templates/i },
    { path: '/gateways', expectedTitle: 'waygate · Gateways', expectedText: /External Gateways/i },
    { path: '/providers', expectedTitle: 'waygate · System Settings', expectedText: /DNS Providers/i },
    {
      path: '/providers/new',
      expectedTitle: 'waygate · System Settings',
      expectedText: /DNS Providers/i,
    },
    { path: '/settings?tab=dns', expectedTitle: 'waygate · System Settings', expectedText: /DNS Providers/i },
    { path: '/chains', expectedTitle: 'waygate · Chains', expectedText: /Chains/i },
    { path: '/chains/1', expectedTitle: 'waygate · Chain Detail', expectedText: /eu-primary/i },
    { path: '/chains?chain=1', expectedTitle: 'waygate · Chain Detail', expectedText: /eu-primary/i },
    {
      path: '/users',
      expectedTitle: 'waygate · Users & Subscriptions',
      expectedText: /^Users$/i,
    },
    { path: '/users/1', expectedTitle: 'waygate · User Detail', expectedText: /alice/i },
    { path: '/subscriptions', expectedTitle: 'waygate · Subscriptions', expectedText: /Subscriptions/i },
    { path: '/alerts', expectedTitle: 'waygate · Alerts', expectedText: /Alerts & Incident Triage/i },
    { path: '/ip-lifecycle', expectedTitle: 'waygate · Nodes', expectedText: /Cluster Nodes/i },
    {
      path: '/ip-lifecycle?node_id=2',
      expectedTitle: 'waygate · Node Detail',
      expectedText: /edge-eu-02/i,
    },
    { path: '/audit', expectedTitle: 'waygate · Audit Log', expectedText: /Audit Log/i },
    { path: '/account', expectedTitle: 'waygate · Account Security', expectedText: /Account Security/i },
    {
      path: '/settings/admins',
      expectedTitle: 'waygate · System Settings',
      expectedText: /Admin Accounts/i,
    },
    {
      path: '/admins',
      expectedTitle: 'waygate · System Settings',
      expectedText: /Admin Accounts/i,
    },
    { path: '/settings', expectedTitle: 'waygate · System Settings', expectedText: /System Settings/i },
    { path: '/unknown-path', expectedTitle: 'waygate · Page Not Found', expectedText: /Route not found/i },
    { path: '/login', expectedTitle: 'waygate · Cluster Overview', expectedText: /Cluster Overview/i },
  ];

  it.each(AUTHENTICATED_ROUTE_CHECKS)('renders authenticated route $path ($expectedTitle)', async (check) => {
    installApiMock({ authenticated: true });

    const { unmount } = render(
      <AppRoot queryClient={createTestQueryClient()} initialEntries={[check.path]} />,
    );

    try {
      await waitFor(
        () => {
          expect(document.title).toBe(check.expectedTitle);
        },
        { timeout: 5000 },
      );
      expect(await screen.findAllByText(check.expectedText, undefined, { timeout: 5000 })).not.toHaveLength(
        0,
      );
    } finally {
      unmount();
    }
  });

  it('opens AddNodeDrawer on /nodes?action=new and ChainDetailPage with Hop 0 populated on /chains/new', async () => {
    installApiMock({ authenticated: true });

    const nodesView = render(
      <AppRoot queryClient={createTestQueryClient()} initialEntries={['/nodes?action=new']} />,
    );
    expect(await screen.findByRole('heading', { name: 'Add Cluster Node' })).toBeInTheDocument();
    await waitFor(
      () => {
        expect(document.title).toBe('waygate · Nodes');
      },
      { timeout: 5000 },
    );
    nodesView.unmount();

    const chainsView = render(
      <AppRoot queryClient={createTestQueryClient()} initialEntries={['/chains/new']} />,
    );
    expect(await screen.findByRole('heading', { name: 'Create Chain' })).toBeInTheDocument();
    await waitFor(
      () => {
        expect(document.title).toBe('waygate · Create Chain');
      },
      { timeout: 5000 },
    );
    // Hop 0 should initialize with SAMPLE_NODE ('edge-eu-02', id 2) on ChainDetailPage
    await waitFor(() => {
      const selects = screen.getAllByRole('combobox');
      expect(selects.some((el) => el.getAttribute('data-value') === '2')).toBe(true);
    });
    chainsView.unmount();
  });

  it('preserves deep-link returnUrl /nodes/5?tab=config#section across S01->S03 and S01->S02->S03, clears returnUrl after landing, and suppresses banner on bare /', async () => {
    const user = userEvent.setup({ delay: null });
    let totpMode = false;
    let sessionAuthed = false;

    function RouterTestProbe() {
      const location = useLocation();
      const navigate = useNavigate();
      return (
        <div className="sr-only">
          <span data-testid="location-spy">{formatLocationHref(location)}</span>
          <button type="button" data-testid="go-login-btn" onClick={() => void navigate({ to: '/login' })}>
            Go To Login
          </button>
        </div>
      );
    }

    const baseFetch = installApiMock({ authenticated: false });
    const prevImpl = baseFetch.getMockImplementation()!;
    baseFetch.mockImplementation(async (input, init) => {
      const url = String(input);
      if (url === '/api/v1/auth/me' && sessionAuthed) {
        return jsonResponse({
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: totpMode },
          csrf_token: totpMode ? 'csrf-s01-s02-s03' : 'csrf-s01-s03',
          elevated_until: null,
          elevated_seconds_remaining: 0,
          recovery_codes_remaining: 0,
          passkeys_enabled: false,
          passkeys_count: 0,
        });
      }
      if (url === '/api/v1/auth/login' && init?.method === 'POST') {
        if (totpMode) {
          return jsonResponse({
            authenticated: false,
            totp_required: true,
            challenge_token: 'challenge-deep-link',
          });
        }
        sessionAuthed = true;
        return jsonResponse({
          authenticated: true,
          totp_required: false,
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: false },
          csrf_token: 'csrf-s01-s03',
        });
      }
      if (url === '/api/v1/auth/totp' && init?.method === 'POST') {
        sessionAuthed = true;
        return jsonResponse({
          authenticated: true,
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true },
          csrf_token: 'csrf-s01-s02-s03',
        });
      }
      return prevImpl(input, init);
    });

    // 1. Bare "/" unauthenticated load -> no "Sign in to continue to /" banner
    window.history.replaceState({}, '', '/');
    const bareRoot = render(<AppRoot queryClient={createTestQueryClient()} initialEntries={['/']} />);
    expect(await screen.findByRole('button', { name: 'Sign In' })).toBeInTheDocument();
    expect(screen.queryByText(/Sign in to continue to/)).not.toBeInTheDocument();
    bareRoot.unmount();

    // 2. S01 -> S03 (no TOTP) preserves /nodes/5?tab=config#section and clears returnUrl afterwards
    window.history.replaceState({}, '', '/nodes/5?tab=config#section');
    const noTotpView = render(
      <AppRoot queryClient={createTestQueryClient()} initialEntries={['/nodes/5?tab=config#section']}>
        <RouterTestProbe />
      </AppRoot>,
    );
    expect(
      await screen.findByText(/Sign in to continue to \/nodes\/5\?tab=config#section/),
    ).toBeInTheDocument();
    await user.type(screen.getByLabelText(/Username/i), 'ops-admin');
    await user.type(screen.getByLabelText(/^Password/i), 'synthetic-pass-123');
    await user.click(screen.getByRole('button', { name: 'Sign In' }));

    await waitFor(() => {
      expect(screen.getByTestId('location-spy')).toHaveTextContent('/nodes/5?tab=config#section');
    });
    expect(await screen.findByRole('heading', { name: 'Xray' })).toBeInTheDocument();
    expect(screen.getByText('edge-de-05')).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Core' })).toHaveAttribute('aria-selected', 'true');

    // Visiting /login later in the same session redirects to / (returnUrl was cleared)
    await user.click(screen.getByTestId('go-login-btn'));
    await waitFor(() => {
      expect(screen.getByTestId('location-spy')).toHaveTextContent('/');
    });
    expect(
      await screen.findByRole('heading', { name: 'Cluster Overview' }, { timeout: 5000 }),
    ).toBeInTheDocument();
    noTotpView.unmount();

    // 3. S01 -> S02 -> S03 (with TOTP) preserves /nodes/5?tab=config#section
    totpMode = true;
    sessionAuthed = false;
    setCsrfToken(null);
    window.history.replaceState({}, '', '/nodes/5?tab=config#section');
    render(
      <AppRoot queryClient={createTestQueryClient()} initialEntries={['/nodes/5?tab=config#section']}>
        <RouterTestProbe />
      </AppRoot>,
    );
    expect(
      await screen.findByText(/Sign in to continue to \/nodes\/5\?tab=config#section/),
    ).toBeInTheDocument();
    await user.type(screen.getByLabelText(/Username/i), 'ops-admin');
    await user.type(screen.getByLabelText(/^Password/i), 'synthetic-pass-123');
    await user.click(screen.getByRole('button', { name: 'Sign In' }));

    expect(await screen.findByRole('heading', { name: 'Two-Factor Verification' })).toBeInTheDocument();
    await user.type(screen.getByLabelText(/6-Digit Verification Code/i), '123456');
    await user.click(screen.getByRole('button', { name: 'Verify & Sign In' }));

    await waitFor(() => {
      expect(screen.getByTestId('location-spy')).toHaveTextContent('/nodes/5?tab=config#section');
    });
    expect(await screen.findByRole('heading', { name: 'Xray' })).toBeInTheDocument();
    expect(screen.getByText('edge-de-05')).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Core' })).toHaveAttribute('aria-selected', 'true');
  });

  it('clears session and queryClient without unhandled rejection when POST /api/v1/auth/logout returns 500', async () => {
    const user = userEvent.setup({ delay: null });
    const baseFetch = installApiMock({ authenticated: true });
    const prevImpl = baseFetch.getMockImplementation()!;
    baseFetch.mockImplementation(async (input, init) => {
      if (String(input) === '/api/v1/auth/logout' && init?.method === 'POST') {
        return jsonResponse({ code: 'internal_error', error: 'Boom' }, 500);
      }
      return prevImpl(input, init);
    });

    const qc = createTestQueryClient();
    const clearSpy = vi.spyOn(qc, 'clear');

    render(<AppRoot queryClient={qc} initialEntries={['/']} />);

    expect(
      await screen.findByRole('heading', { name: 'Cluster Overview' }, { timeout: 5000 }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Admin menu for ops-admin' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Sign Out' }));

    expect(await screen.findByRole('button', { name: 'Sign In' })).toBeInTheDocument();
    expect(clearSpy).toHaveBeenCalled();
  });

  it('redirects authenticated /login?returnUrl=%2Fchains to /chains and sanitizes unsafe returnUrl params', async () => {
    installApiMock({ authenticated: true });

    function LocationProbe() {
      const { pathname, searchStr } = useLocation();
      return <span data-testid="auth-return-loc">{`${pathname}${searchStr}`}</span>;
    }

    const chainsView = render(
      <AppRoot queryClient={createTestQueryClient()} initialEntries={['/login?returnUrl=%2Fchains']}>
        <LocationProbe />
      </AppRoot>,
    );
    await waitFor(() => {
      expect(screen.getByTestId('auth-return-loc')).toHaveTextContent('/chains');
    });
    expect(await screen.findByRole('heading', { name: 'Chains' })).toBeInTheDocument();
    chainsView.unmount();

    for (const unsafeEntry of ['/login?returnUrl=//evil.example.com', '/login?returnUrl=/login']) {
      const unsafeView = render(
        <AppRoot queryClient={createTestQueryClient()} initialEntries={[unsafeEntry]}>
          <LocationProbe />
        </AppRoot>,
      );
      await waitFor(() => {
        expect(screen.getByTestId('auth-return-loc')).toHaveTextContent(/^\/$/);
      });
      unsafeView.unmount();
    }
  });

  it('supports direct /login?returnUrl=%2Fchains flow when unauthenticated (1FA and 2FA)', async () => {
    const user = userEvent.setup({ delay: null });
    let totpMode = false;
    let sessionAuthed = false;

    function LocationProbe() {
      const { pathname, searchStr } = useLocation();
      return <span data-testid="direct-return-loc">{`${pathname}${searchStr}`}</span>;
    }

    const baseFetch = installApiMock({ authenticated: false });
    const prevImpl = baseFetch.getMockImplementation()!;
    baseFetch.mockImplementation(async (input, init) => {
      const url = String(input);
      if (url === '/api/v1/auth/me' && sessionAuthed) {
        return jsonResponse({
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: totpMode },
          csrf_token: totpMode ? 'csrf-direct-2fa' : 'csrf-direct-1fa',
          elevated_until: null,
          elevated_seconds_remaining: 0,
          recovery_codes_remaining: 0,
          passkeys_enabled: false,
          passkeys_count: 0,
        });
      }
      if (url === '/api/v1/auth/login' && init?.method === 'POST') {
        if (totpMode) {
          return jsonResponse({
            authenticated: false,
            totp_required: true,
            challenge_token: 'challenge-direct-return',
          });
        }
        sessionAuthed = true;
        return jsonResponse({
          authenticated: true,
          totp_required: false,
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: false },
          csrf_token: 'csrf-direct-1fa',
        });
      }
      if (url === '/api/v1/auth/totp' && init?.method === 'POST') {
        sessionAuthed = true;
        return jsonResponse({
          authenticated: true,
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true },
          csrf_token: 'csrf-direct-2fa',
        });
      }
      return prevImpl(input, init);
    });

    // Direct 1FA with ?returnUrl=%2Fchains
    window.history.replaceState({}, '', '/login?returnUrl=%2Fchains');
    const oneFaView = render(
      <AppRoot queryClient={createTestQueryClient()} initialEntries={['/login?returnUrl=%2Fchains']}>
        <LocationProbe />
      </AppRoot>,
    );
    expect(await screen.findByText('Sign in to continue to /chains')).toBeInTheDocument();
    await user.type(screen.getByLabelText(/Username/i), 'ops-admin');
    await user.type(screen.getByLabelText(/^Password/i), 'synthetic-pass-123');
    await user.click(screen.getByRole('button', { name: 'Sign In' }));

    await waitFor(() => {
      expect(screen.getByTestId('direct-return-loc')).toHaveTextContent('/chains');
    });
    oneFaView.unmount();

    // Direct 2FA with ?returnUrl=%2Fchains
    totpMode = true;
    sessionAuthed = false;
    setCsrfToken(null);
    window.history.replaceState({}, '', '/login?returnUrl=%2Fchains');
    render(
      <AppRoot queryClient={createTestQueryClient()} initialEntries={['/login?returnUrl=%2Fchains']}>
        <LocationProbe />
      </AppRoot>,
    );
    expect(await screen.findByText('Sign in to continue to /chains')).toBeInTheDocument();
    await user.type(screen.getByLabelText(/Username/i), 'ops-admin');
    await user.type(screen.getByLabelText(/^Password/i), 'synthetic-pass-123');
    await user.click(screen.getByRole('button', { name: 'Sign In' }));

    expect(await screen.findByRole('heading', { name: 'Two-Factor Verification' })).toBeInTheDocument();
    await user.type(screen.getByLabelText(/6-Digit Verification Code/i), '123456');
    await user.click(screen.getByRole('button', { name: 'Verify & Sign In' }));

    await waitFor(() => {
      expect(screen.getByTestId('direct-return-loc')).toHaveTextContent('/chains');
    });
  });

  it('signs out from /nodes strictly to /login without ?returnUrl= in MemoryRouter and resets suppression for subsequent unauthenticated navigation', async () => {
    const user = userEvent.setup({ delay: null });
    const baseFetch = installApiMock({ authenticated: true });
    let authed = true;
    const prevImpl = baseFetch.getMockImplementation()!;
    baseFetch.mockImplementation(async (input, init) => {
      const url = String(input);
      if (url === '/api/v1/auth/me') {
        if (!authed) {
          return jsonResponse({ code: 'unauthorized', error: 'Authentication required' }, 401);
        }
      }
      if (url === '/api/v1/auth/logout' && init?.method === 'POST') {
        authed = false;
        return jsonResponse({ ok: true });
      }
      return prevImpl(input, init);
    });

    function SignOutProbe() {
      const location = useLocation();
      const navigate = useNavigate();
      return (
        <div className="sr-only">
          <span data-testid="signout-location">{formatLocationHref(location)}</span>
          <button type="button" data-testid="go-chains-btn" onClick={() => void navigate({ to: '/chains' })}>
            Go Chains
          </button>
        </div>
      );
    }

    const qc = createTestQueryClient();
    const clearSpy = vi.spyOn(qc, 'clear');

    window.history.replaceState({}, '', '/nodes');
    render(
      <AppRoot queryClient={qc} initialEntries={['/nodes']}>
        <SignOutProbe />
      </AppRoot>,
    );

    expect(await screen.findByRole('heading', { name: 'Cluster Nodes' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Admin menu for ops-admin' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Sign Out' }));

    expect(await screen.findByRole('button', { name: 'Sign In' })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByTestId('signout-location')).toHaveTextContent(/^\/login$/);
    });
    expect(screen.queryByText(/Sign in to continue to/)).not.toBeInTheDocument();
    expect(clearSpy).toHaveBeenCalled();

    // Navigating unauthenticated to a protected route later must re-enable ?returnUrl=
    await user.click(screen.getByTestId('go-chains-btn'));
    await waitFor(() => {
      expect(screen.getByTestId('signout-location')).toHaveTextContent('/login?returnUrl=%2Fchains');
    });
    expect(await screen.findByText('Sign in to continue to /chains')).toBeInTheDocument();
  });

  it('signs out from /nodes strictly to /login without ?returnUrl= in BrowserRouter (<App />)', async () => {
    const user = userEvent.setup({ delay: null });
    installApiMock({ authenticated: true });
    window.history.replaceState({}, '', '/nodes');

    render(<App queryClient={createTestQueryClient()} />);

    expect(await screen.findByRole('heading', { name: 'Cluster Nodes' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Admin menu for ops-admin' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Sign Out' }));

    expect(await screen.findByRole('button', { name: 'Sign In' })).toBeInTheDocument();
    await waitFor(() => {
      expect(`${window.location.pathname}${window.location.search}`).toBe('/login');
    });
    expect(screen.queryByText(/Sign in to continue to/)).not.toBeInTheDocument();
  });

  it('opens SoftLockDialog on mid-session 401 without unmounting /nodes or losing draft state, and supports sign out', async () => {
    const user = userEvent.setup({ delay: null });
    const baseFetch = installApiMock({ authenticated: true });
    let return401OnNodes = false;
    const prevImpl = baseFetch.getMockImplementation()!;
    baseFetch.mockImplementation(async (input, init) => {
      if (String(input) === '/api/v1/nodes' && return401OnNodes) {
        return jsonResponse({ code: 'unauthorized', error: 'Session expired' }, 401);
      }
      return prevImpl(input, init);
    });

    function ExpiryProbe() {
      const { pathname, searchStr } = useLocation();
      return (
        <div className="sr-only">
          <span data-testid="expiry-location">{`${pathname}${searchStr}`}</span>
          <input aria-label="Draft field" defaultValue="unsaved-draft" />
          <button
            type="button"
            data-testid="trigger-401-btn"
            onClick={() => {
              void unwrapOpenApi(openapiClient.GET('/api/v1/nodes')).catch(() => undefined);
            }}
          >
            Trigger 401
          </button>
        </div>
      );
    }

    window.history.replaceState({}, '', '/nodes');
    render(
      <AppRoot queryClient={createTestQueryClient()} initialEntries={['/nodes']}>
        <ExpiryProbe />
      </AppRoot>,
    );

    expect(await screen.findByRole('heading', { name: 'Cluster Nodes' })).toBeInTheDocument();

    return401OnNodes = true;
    await user.click(screen.getByTestId('trigger-401-btn'));

    expect(await screen.findByRole('heading', { name: 'Session Locked' })).toBeInTheDocument();
    expect(screen.getByTestId('expiry-location')).toHaveTextContent('/nodes');
    expect(screen.getByLabelText('Draft field')).toHaveValue('unsaved-draft');

    await user.click(screen.getByRole('button', { name: 'Sign Out' }));
    expect(await screen.findByRole('button', { name: 'Sign In' })).toBeInTheDocument();
  });

  it('preserves queryClient cache on same-admin SoftLock unlock and clears cache + navigates home on admin switch', async () => {
    const user = userEvent.setup({ delay: null });
    const baseFetch = installApiMock({ authenticated: true });
    let return401OnNodes = false;
    let nextLoginAdmin = { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: false };
    const prevImpl = baseFetch.getMockImplementation()!;
    baseFetch.mockImplementation(async (input, init) => {
      const url = String(input);
      if (url === '/api/v1/nodes' && return401OnNodes) {
        return jsonResponse({ code: 'unauthorized', error: 'Session expired' }, 401);
      }
      if (url === '/api/v1/auth/login' && init?.method === 'POST') {
        return401OnNodes = false;
        return jsonResponse({
          authenticated: true,
          totp_required: false,
          admin: nextLoginAdmin,
          csrf_token: `csrf-unlock-${nextLoginAdmin.id}`,
        });
      }
      if (url === '/api/v1/auth/me') {
        return jsonResponse({
          admin: nextLoginAdmin,
          csrf_token: `csrf-unlock-${nextLoginAdmin.id}`,
          elevated_until: null,
          elevated_seconds_remaining: 0,
          recovery_codes_remaining: 0,
          passkeys_enabled: false,
          passkeys_count: 0,
        });
      }
      return prevImpl(input, init);
    });

    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false, gcTime: 60_000 } },
    });
    queryClient.setQueryData(['draft-sentinel'], { kept: true });
    const clearSpy = vi.spyOn(queryClient, 'clear');

    function UnlockProbe() {
      const { pathname } = useLocation();
      useBlocker({
        shouldBlockFn: () => true,
        enableBeforeUnload: false,
      });
      return (
        <div className="sr-only">
          <span data-testid="unlock-location">{pathname}</span>
          <input aria-label="Unsaved note" defaultValue="keep-me" />
          <button
            type="button"
            data-testid="expire-btn"
            onClick={() => {
              void unwrapOpenApi(openapiClient.GET('/api/v1/nodes')).catch(() => undefined);
            }}
          >
            Expire
          </button>
        </div>
      );
    }

    window.history.replaceState({}, '', '/nodes');
    render(
      <AppRoot queryClient={queryClient} initialEntries={['/nodes']}>
        <UnlockProbe />
      </AppRoot>,
    );

    expect(await screen.findByRole('heading', { name: 'Cluster Nodes' })).toBeInTheDocument();

    // Same-admin unlock preserves cache, route, and unsaved draft
    return401OnNodes = true;
    await user.click(screen.getByTestId('expire-btn'));
    expect(await screen.findByRole('heading', { name: 'Session Locked' })).toBeInTheDocument();
    await user.type(screen.getByLabelText(/Password/i), 'synthetic-pass-123');
    await user.click(screen.getByRole('button', { name: 'Unlock Session' }));

    await waitFor(() => {
      expect(screen.queryByRole('heading', { name: 'Session Locked' })).not.toBeInTheDocument();
    });
    expect(clearSpy).not.toHaveBeenCalled();
    expect(queryClient.getQueryData(['draft-sentinel'])).toEqual({ kept: true });
    expect(screen.getByTestId('unlock-location')).toHaveTextContent('/nodes');
    expect(screen.getByLabelText('Unsaved note')).toHaveValue('keep-me');

    // Switched-admin unlock clears queryClient cache and navigates to /
    nextLoginAdmin = { id: 2, username: 'viewer-two', role: 'viewer', totp_enabled: false };
    return401OnNodes = true;
    await user.click(screen.getByTestId('expire-btn'));
    expect(await screen.findByRole('heading', { name: 'Session Locked' })).toBeInTheDocument();
    const userInput = screen.getByLabelText(/Username/i);
    await user.clear(userInput);
    await user.type(userInput, 'viewer-two');
    await user.type(screen.getByLabelText(/Password/i), 'other-pass-123');
    await user.click(screen.getByRole('button', { name: 'Unlock Session' }));

    await waitFor(() => {
      expect(clearSpy).toHaveBeenCalledTimes(1);
      expect(screen.getByTestId('unlock-location')).toHaveTextContent(/^\/$/);
    });
    expect(queryClient.getQueryData(['draft-sentinel'])).toBeUndefined();
  });

  it('hardens returnUrl against ASCII control characters and case-insensitive auth paths', () => {
    const controlCases = [
      '/\t/evil.example.com',
      '/\n/evil.example.com',
      '/\r/evil.example.com',
      '/nodes\u0000',
      '/nodes\u007F',
    ];
    for (const candidate of controlCases) {
      expect(resolveSafeReturnUrl(candidate)).toBe('/');
      expect(resolveOptionalReturnUrl(candidate)).toBeNull();
    }

    const authCases = ['/LOGIN', '/Login/totp', '/TOTP', '/Totp/recovery', '/LOGIN?returnUrl=/nodes'];
    for (const candidate of authCases) {
      const pathOnly = candidate.split(/[?#]/, 1)[0] ?? '';
      expect(isAuthPath(pathOnly)).toBe(true);
      expect(resolveSafeReturnUrl(candidate)).toBe('/');
      expect(resolveOptionalReturnUrl(candidate)).toBeNull();
    }

    expect(resolveSafeReturnUrl('/nodes/2?tab=config#top')).toBe('/nodes/2?tab=config#top');
    expect(resolveOptionalReturnUrl('/nodes/2?tab=config#top')).toBe('/nodes/2?tab=config#top');
  });

  it('localizes DocumentTitleSync dynamically when switching language to RU and redirects /cores to Settings Core & Templates', async () => {
    const user = userEvent.setup({ delay: null });
    installApiMock({ authenticated: true });

    try {
      render(<AppRoot queryClient={createTestQueryClient()} initialEntries={['/cores']} />);

      expect(await screen.findByRole('heading', { name: 'System Settings' })).toBeInTheDocument();
      expect(screen.getByRole('tab', { name: 'Client Experience' })).toHaveAttribute('aria-selected', 'true');
      await waitFor(
        () => {
          expect(document.title).toBe('waygate · System Settings');
        },
        { timeout: 5000 },
      );

      const ruButton = screen.getByRole('radio', { name: 'Русский' });
      await user.click(ruButton);

      await waitFor(() => {
        expect(document.title).toBe('waygate · Настройки системы');
      });
      expect(await screen.findByRole('heading', { name: 'Настройки системы' })).toBeInTheDocument();
    } finally {
      window.localStorage.removeItem('waygate.lang');
      document.documentElement.lang = 'en';
    }
  });

  it('redirects /mirrors to /subscriptions?tab=mirrors', async () => {
    installApiMock({ authenticated: true });
    function MirrorsLocationProbe() {
      const location = useLocation();
      return <span data-testid="mirrors-redirect-loc">{formatLocationHref(location)}</span>;
    }

    render(
      <AppRoot queryClient={createTestQueryClient()} initialEntries={['/mirrors']}>
        <MirrorsLocationProbe />
      </AppRoot>,
    );

    await waitFor(() => {
      expect(screen.getByTestId('mirrors-redirect-loc')).toHaveTextContent('/subscriptions?tab=mirrors');
    });
    expect(await screen.findByRole('tab', { name: 'Mirrors' })).toHaveAttribute('aria-selected', 'true');
  });
});
