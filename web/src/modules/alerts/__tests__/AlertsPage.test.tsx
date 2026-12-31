import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { alertsApi } from '@/modules/alerts';
import { nodesApi } from '@/modules/nodes';
import { AlertsPage } from '@/pages/AlertsPage';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import { getRadixSelectOptions, selectRadixOption } from '@/test/testUtils';

const subscribeHandlers = new Map<string, Set<(payload: unknown) => void>>();

vi.mock('@/modules/live', () => ({
  useSSE: () => ({
    state: 'live' as const,
    paused: false,
    pause: vi.fn(),
    resume: vi.fn(),
    setPaused: vi.fn(),
    togglePaused: vi.fn(),
    consecutiveErrors: 0,
    reconnectNow: vi.fn(),
    subscribe: (eventType: string, handler: (payload: unknown) => void) => {
      let bucket = subscribeHandlers.get(eventType);
      if (!bucket) {
        bucket = new Set();
        subscribeHandlers.set(eventType, bucket);
      }
      bucket.add(handler);
      return () => {
        bucket?.delete(handler);
      };
    },
  }),
}));

const MOCK_NODES: Schemas['NodeDTO'][] = [
  {
    id: 1,
    name: 'edge-eu-01',
    agent_addr: '10.250.0.10:9443',
    behind_sni_mux: false,
    exit_sni_mux: false,
    core_type: 'xray',
    config_mode: 'managed',
    direct_port: 443,
    cover_tls_port: 8443,
    transit_port: 8444,
    transit_transport: 'xhttp',
    public_ipv4: '192.0.2.10',
    public_ipv6: '2001:db8:1::10',
    publish_ipv6: true,
    public_domain: 'edge-eu.example.com',
    wg_ip: '10.250.0.10',
    host_label_base: 'Edge',
    reality_mode: 'external',
    reality_public_key: 'pk_example',
    reality_short_id: '0123456789abcdef',
    reality_sni: 'cdn.example.com',
    reality_dest: 'cdn.example.com:443',
    client_transport: 'xhttp',
    ipv4_drift: false,
    ipv6_drift: false,
    dns_provider_id: null,
    dns_provider_meta: {},
    enabled: true,
    last_seen_at: '2026-12-01T00:00:00Z',
    last_error: '',
    last_config_hash: 'abc123',
    last_xray_version: '25.1.1',
    last_core_version: '25.1.1',
    created_at: '2026-11-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
];

const MOCK_RULES: Schemas['AlertRuleDTO'][] = [
  {
    id: 1,
    name: 'Node unreachable',
    metric: 'node_down',
    operator: '==',
    threshold: 1,
    duration_sec: 30,
    severity: 'critical',
    enabled: true,
    is_builtin: true,
    builtin_key: 'node_unreachable',
    muted_until: null,
  },
  {
    id: 2,
    name: 'Custom high CPU',
    metric: 'cpu_pct',
    operator: '>',
    threshold: 85,
    duration_sec: 60,
    severity: 'warning',
    enabled: true,
    is_builtin: false,
    builtin_key: null,
    muted_until: '2026-12-02T12:00:00Z',
  },
];

const FUTURE_MUTE_UNTIL = new Date(Date.now() + 2 * 3600 * 1000).toISOString();

const MOCK_EVENTS: Schemas['AlertEventDTO'][] = [
  {
    id: 101,
    rule_id: 1,
    rule_name: 'Node unreachable',
    node_id: 1,
    node_name: 'edge-eu-01',
    source: 'rule',
    severity: 'critical',
    state: 'firing',
    value: 1,
    message: 'Agent heartbeat timed out',
    meta: { host: '192.0.2.10', attempt: '3' },
    fired_at: '2026-12-01T00:10:00Z',
    resolved_at: null,
  },
  {
    id: 102,
    rule_id: null,
    rule_name: '',
    node_id: null,
    node_name: '',
    source: 'webhook',
    severity: 'warning',
    state: 'resolved',
    value: 1,
    message: 'Banned 198.51.100.42 on sshd',
    meta: { jail: 'sshd' },
    fired_at: '2026-12-01T00:05:00Z',
    resolved_at: '2026-12-01T00:08:00Z',
  },
];

const MOCK_MUTES: Schemas['AlertMuteDTO'][] = [
  {
    id: 11,
    rule_id: 2,
    rule_name: 'Custom high CPU',
    node_id: 1,
    node_name: 'edge-eu-01',
    mode: 'duration',
    muted_until: FUTURE_MUTE_UNTIL,
    reason: 'Kernel upgrade window',
    created_by: 'ops-admin',
    created_at: '2026-12-01T00:00:00Z',
  },
];

const MOCK_WEBHOOK: Schemas['SecurityWebhookStatusDTO'] = {
  enabled: true,
  endpoint_path: '/api/v1/alerts/webhook/security',
  auth_header: 'Authorization',
  rate_limit_per_min: 60,
  max_body_bytes: 65536,
};

function renderAlertsPage(initialEntry = '/alerts', lang: 'en' | 'ru' = 'en') {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, gcTime: 0 },
    },
  });

  return {
    queryClient,
    ...render(
      <QueryClientProvider client={queryClient}>
        <I18nProvider initialLang={lang}>
          <ToastProvider>
            <TestMemoryRouter
              initialEntries={[initialEntry]}
              routes={[
                { path: '/alerts', element: <AlertsPage /> },
                { path: '/nodes/$id', element: <div>Node Detail Target</div> },
                { path: '/audit', element: <div>Audit Target</div> },
              ]}
            />
          </ToastProvider>
        </I18nProvider>
      </QueryClientProvider>,
    ),
  };
}

describe('AlertsPage (S11)', () => {
  beforeEach(() => {
    subscribeHandlers.clear();
    vi.spyOn(alertsApi, 'listEvents').mockResolvedValue({ items: MOCK_EVENTS });
    vi.spyOn(alertsApi, 'listRules').mockResolvedValue({ items: MOCK_RULES });
    vi.spyOn(alertsApi, 'listMutes').mockResolvedValue({ items: MOCK_MUTES });
    vi.spyOn(alertsApi, 'webhookStatus').mockResolvedValue(MOCK_WEBHOOK);
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: MOCK_NODES });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('uses New Rule as header primary CTA, renders Muted until badge on muted firing rows, and excludes muted from firing count', async () => {
    const mutedFiringEvent: Schemas['AlertEventDTO'] = {
      id: 104,
      rule_id: 2,
      rule_name: 'Custom high CPU',
      node_id: 1,
      node_name: 'edge-eu-01',
      source: 'rule',
      severity: 'warning',
      state: 'firing',
      value: 91,
      message: 'CPU above 85% for 60s',
      meta: {},
      fired_at: '2026-12-01T00:11:00Z',
      resolved_at: null,
    };
    vi.mocked(alertsApi.listEvents).mockResolvedValue({ items: [...MOCK_EVENTS, mutedFiringEvent] });

    renderAlertsPage('/alerts?tab=events');

    const newRuleBtn = await screen.findByRole('button', { name: 'New Rule' });
    expect(newRuleBtn).toHaveAttribute('data-variant', 'primary');

    const table = await screen.findByRole('table');
    // 2 firing events total (id 101 unmuted + id 104 muted) -> firing count excludes muted -> 1 firing
    expect(screen.getByText(/1 firing in window/)).toBeInTheDocument();

    const rows = within(table).getAllByRole('row');
    const mutedRow = rows.find((r) => within(r).queryByText('Custom high CPU'))!;
    expect(within(mutedRow).getByText('Muted')).toBeInTheDocument();
    expect(within(mutedRow).queryByText('Firing')).not.toBeInTheDocument();
    expect(within(mutedRow).getByText(/Muted until/)).toBeInTheDocument();
    expect(within(mutedRow).queryByRole('button', { name: 'Mute' })).not.toBeInTheDocument();

    const unmutedRow = rows.find((r) => within(r).queryByText('Node unreachable'))!;
    expect(within(unmutedRow).getByText('Firing')).toBeInTheDocument();
    expect(within(unmutedRow).getByRole('button', { name: 'Mute' })).toBeInTheDocument();

    // U4: Resolved row renders neither Mute button nor Muted badge
    const resolvedRow = rows.find((r) => within(r).queryByText(/Banned 198\.51\.100\.42/))!;
    expect(within(resolvedRow).getByText('Resolved')).toBeInTheDocument();
    expect(within(resolvedRow).queryByRole('button', { name: 'Mute' })).not.toBeInTheDocument();
    expect(within(resolvedRow).queryByText(/Muted/)).not.toBeInTheDocument();
  });

  it('U3 & U4: keeps firing KPIs non-zero when filtering state=resolved and hides Mute Target in inspector for resolved alerts', async () => {
    const user = userEvent.setup({ delay: null });
    vi.mocked(alertsApi.listEvents).mockImplementation(async (params) => {
      if (params?.state === 'resolved') {
        return { items: MOCK_EVENTS.filter((e) => e.state === 'resolved') };
      }
      if (params?.state === 'firing') {
        return { items: MOCK_EVENTS.filter((e) => e.state === 'firing') };
      }
      return { items: MOCK_EVENTS };
    });

    renderAlertsPage('/alerts?tab=events');

    await screen.findByText(/Showing 2 alert events/);
    await selectRadixOption(user, screen.getByLabelText('Event state'), 'resolved');

    await waitFor(() => {
      expect(screen.getByText(/Showing 1 alert event \(/)).toBeInTheDocument();
    });

    // Page-level firing KPIs and Events tab badge remain 1 from unfiltered firing query
    expect(screen.getByText(/1 firing in window/)).toBeInTheDocument();
    const eventsTab = screen.getByRole('tab', { name: /Events/ });
    expect(within(eventsTab).getByText('1')).toBeInTheDocument();

    // Opening inspector for the resolved event must NOT show Mute Target
    const table = screen.getByRole('table');
    await user.click(within(table).getByRole('button', { name: 'Details' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('Alert Event #102')).toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: 'Mute Target' })).not.toBeInTheDocument();
  });

  it('U7: triggers dirty discard confirmation when clicking Cancel on a modified Drawer', async () => {
    const user = userEvent.setup({ delay: null });
    renderAlertsPage('/alerts?tab=mutes');
    await screen.findByText(/Active Mutes only/);

    await user.click(screen.getAllByRole('button', { name: 'Create Mute' })[0]!);
    const dialog = screen.getByRole('dialog', { name: 'Create Alert Mute' });

    await user.type(within(dialog).getByLabelText(/Reason/), 'Planned kernel maintenance');
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));

    // Dirty guard appears instead of silently closing
    expect(within(dialog).getByRole('alert')).toHaveTextContent('You have unsaved changes. Discard them?');
    await user.click(within(dialog).getByRole('button', { name: 'Keep Editing' }));
    expect(screen.getByRole('dialog', { name: 'Create Alert Mute' })).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await user.click(within(dialog).getByRole('button', { name: 'Discard Changes' }));
    expect(screen.queryByRole('dialog', { name: 'Create Alert Mute' })).not.toBeInTheDocument();
  });

  it('syncs ?tab=events&event=101 URL deep-link, renders fired_at, and shows capped-window footer', async () => {
    renderAlertsPage('/alerts?tab=events&event=101');

    expect(await screen.findByText('Alert Event #101')).toBeInTheDocument();
    expect(screen.getAllByText('2026-12-01 00:10:00 UTC').length).toBeGreaterThan(0);
    expect(screen.getByText(/Showing 2 alert events \(window capped at 100\)/)).toBeInTheDocument();
    expect(screen.getByText(/"192\.0\.2\.10"/)).toBeInTheDocument();
  });

  it('invalidates alert queries when SSE alert_transition fires', async () => {
    const listEventsSpy = vi.mocked(alertsApi.listEvents);
    renderAlertsPage('/alerts?tab=events');

    await screen.findByText(/Showing 2 alert events/);
    const initialCalls = listEventsSpy.mock.calls.length;

    const handlers = subscribeHandlers.get('alert_transition');
    expect(handlers?.size).toBe(1);

    act(() => {
      handlers?.forEach((fn) =>
        fn({
          event_id: 103,
          rule_id: 1,
          node_id: 1,
          state: 'firing',
          severity: 'critical',
          active_alerts_count: 2,
          ts: '2026-12-01T00:12:00Z',
        }),
      );
    });

    await waitFor(() => {
      expect(listEventsSpy.mock.calls.length).toBeGreaterThan(initialCalls);
    });
  });

  it('filters events client-side by node_id and rule_id while passing server params', async () => {
    const user = userEvent.setup({ delay: null });
    renderAlertsPage('/alerts?tab=events');

    await screen.findByText(/Showing 2 alert events/);
    await selectRadixOption(user, screen.getByLabelText('Filter by node'), '1');
    expect(screen.getByText(/Showing 1 alert event \(window capped at 100\)/)).toBeInTheDocument();

    await selectRadixOption(user, screen.getByLabelText('Event state'), 'firing');
    await waitFor(() => {
      expect(alertsApi.listEvents).toHaveBeenCalledWith(
        expect.objectContaining({ state: 'firing', limit: 100 }),
        expect.anything(),
      );
    });
  });

  it('enforces built-in rule metric/operator immutability, disabled delete, and handles 409 delete conflict', async () => {
    const user = userEvent.setup({ delay: null });
    const removeRuleSpy = vi.spyOn(alertsApi, 'removeRule').mockRejectedValueOnce(
      new ApiError({
        status: 409,
        code: 'conflict',
        error: 'built-in alert rules cannot be deleted; disable them instead',
      }),
    );
    const patchRuleSpy = vi.spyOn(alertsApi, 'patchRule').mockResolvedValue({
      ...MOCK_RULES[1]!,
      muted_until: null,
    });

    renderAlertsPage('/alerts?tab=rules');
    const table = await screen.findByRole('table');
    const rows = within(table).getAllByRole('row');
    const builtinRow = rows.find((r) => within(r).queryByText('Node unreachable'))!;
    const deleteBuiltinBtn = within(builtinRow).getByRole('button', { name: 'Delete' });
    expect(deleteBuiltinBtn).toBeDisabled();
    expect(deleteBuiltinBtn).toHaveAttribute(
      'title',
      'Built-in alert rules cannot be deleted; disable them instead',
    );

    await within(builtinRow).getByRole('button', { name: 'Edit' }).click();
    expect(screen.getByLabelText(/Metric/)).toBeDisabled();
    expect(screen.getByLabelText(/Operator/)).toBeDisabled();
    expect(screen.getAllByText(/Immutable on built-in rules/).length).toBeGreaterThan(0);

    await user.click(screen.getByRole('button', { name: 'Cancel' }));

    const customRow = rows.find((r) => within(r).queryByText('Custom high CPU'))!;
    await within(customRow).getByRole('button', { name: 'Clear Mute' }).click();
    await waitFor(() => {
      expect(patchRuleSpy).toHaveBeenCalledWith(2, { muted_until: null });
    });

    await within(customRow).getByRole('button', { name: 'Delete' }).click();
    await user.click(screen.getByRole('button', { name: 'Delete Rule' }));
    await waitFor(() => {
      expect(removeRuleSpy).toHaveBeenCalledWith(2);
    });
    expect(await screen.findByText('Cannot Delete Built-in Alert Rule')).toBeInTheDocument();
  });

  it('exposes all 12 AlertMetric and 5 AlertOperator options in custom rule builder Drawer', async () => {
    const user = userEvent.setup({ delay: null });
    renderAlertsPage('/alerts?tab=rules');

    await screen.findByRole('heading', { name: 'Alert Rules' });
    await user.click(screen.getByRole('button', { name: 'New Rule' }));

    const metricOptions = await getRadixSelectOptions(user, screen.getByLabelText(/Metric/));
    const operatorOptions = await getRadixSelectOptions(user, screen.getByLabelText(/Operator/));
    const severityOptions = await getRadixSelectOptions(user, screen.getByLabelText(/Severity/));

    expect(metricOptions).toHaveLength(14);
    expect(operatorOptions).toHaveLength(5);
    expect(severityOptions).toHaveLength(3);
    expect(metricOptions.map((o) => o.value)).toEqual([
      'cpu_pct',
      'mem_used_pct',
      'net_rx_bps',
      'net_tx_bps',
      'disk_used_pct',
      'load1',
      'node_down',
      'xray_down',
      'transit_down',
      'transit_degraded',
      'ip_unhealthy',
      'cert_expiry_days',
      'mirror_down',
      'mirror_cert_expiry_days',
    ]);
  });

  it('validates MuteDrawer target, preset omission, and custom <= 30d exclusive bounds', async () => {
    const user = userEvent.setup({ delay: null });
    const createMuteSpy = vi.spyOn(alertsApi, 'createMute').mockResolvedValue(MOCK_MUTES[0]!);

    renderAlertsPage('/alerts?tab=mutes');
    await screen.findByText(/Active Mutes only/);
    expect(screen.getByRole('link', { name: /Open Audit Log/ })).toHaveAttribute(
      'href',
      '/audit?target_kind=alert_mute',
    );

    await user.click(screen.getAllByRole('button', { name: 'Create Mute' })[0]!);

    await user.click(screen.getByRole('button', { name: 'Create Mute' }));
    expect(
      await screen.findByText('Select at least one target: an alert rule, a node, or both.'),
    ).toBeInTheDocument();

    await selectRadixOption(user, screen.getByLabelText(/Target Node/), '1');
    await user.click(screen.getByRole('radio', { name: 'Custom' }));
    const durationInput = screen.getByLabelText(/Duration \(seconds\)/);

    await user.clear(durationInput);
    await user.type(durationInput, '0');
    await user.click(screen.getByRole('button', { name: 'Create Mute' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Custom duration must be an integer between 1 and 2,592,000 seconds (30 days).',
    );

    await user.clear(durationInput);
    await user.type(durationInput, '2592001');
    await user.click(screen.getByRole('button', { name: 'Create Mute' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Custom duration must be an integer between 1 and 2,592,000 seconds (30 days).',
    );
    expect(createMuteSpy).not.toHaveBeenCalled();

    await user.click(screen.getByRole('radio', { name: 'Until Resolved' }));
    await user.click(screen.getByRole('button', { name: 'Create Mute' }));
    await waitFor(() => {
      expect(createMuteSpy).toHaveBeenCalledWith({
        preset: 'until_resolved',
        node_id: 1,
      });
    });
  });

  it('renders all 5 SecurityWebhookStatusDTO fields via alertsQueries.webhookStatus and shows synthetic curl snippet', async () => {
    renderAlertsPage('/alerts?tab=webhook');

    expect(await screen.findByText('Security Webhook Receiver')).toBeInTheDocument();
    expect(alertsApi.webhookStatus).toHaveBeenCalled();
    expect(screen.getByText('/api/v1/alerts/webhook/security')).toBeInTheDocument();
    expect(screen.getByText('Authorization')).toBeInTheDocument();
    expect(screen.getByText('60')).toBeInTheDocument();
    expect(screen.getByText('65,536')).toBeInTheDocument();
    expect(
      screen.getByText(/https:\/\/admin\.example\.com\/api\/v1\/alerts\/webhook\/security/),
    ).toBeInTheDocument();
  });

  it('navigates to /nodes/:id when clicking node link in Events DataTable without being clobbered by onRowClick', async () => {
    const user = userEvent.setup({ delay: null });
    renderAlertsPage('/alerts?tab=events');

    const table = await screen.findByRole('table');
    const nodeLink = within(table).getByRole('link', { name: 'Node unreachable' });
    await user.click(nodeLink);

    expect(await screen.findByText('Node Detail Target')).toBeInTheDocument();
    expect(screen.queryByText('Alert Event #101')).not.toBeInTheDocument();
  });

  it('wires tab id/aria-controls/aria-labelledby on Radix Tabs and closes Unmute dialog cleanly on API error', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(alertsApi, 'removeMute').mockRejectedValueOnce(
      new ApiError({ status: 500, code: 'internal_error', error: 'database busy' }),
    );

    renderAlertsPage('/alerts?tab=mutes');
    const mutesTab = await screen.findByRole('tab', { name: 'Active Mutes' });
    expect(mutesTab).toHaveAttribute('id', 'alerts-tab-mutes');
    expect(mutesTab).toHaveAttribute('aria-controls', 'alerts-panel-mutes');
    const mutesPanel = screen.getByRole('tabpanel');
    expect(mutesPanel).toHaveAttribute('id', 'alerts-panel-mutes');
    expect(mutesPanel).toHaveAttribute('aria-labelledby', 'alerts-tab-mutes');

    const table = await within(mutesPanel).findByRole('table');
    await within(table).getByRole('button', { name: 'Unmute Now' }).click();
    expect(screen.getByRole('alertdialog')).toBeInTheDocument();

    await user.click(screen.getAllByRole('button', { name: 'Unmute Now' }).pop()!);
    await waitFor(() => {
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    });
  });

  it('submits MuteDrawer Custom -> Until Timestamp default (:00Z) and timezone-less UTC input cleanly under non-UTC timezone offset', async () => {
    const user = userEvent.setup({ delay: null });
    const createMuteSpy = vi.spyOn(alertsApi, 'createMute').mockResolvedValue(MOCK_MUTES[0]!);
    const tzSpy = vi.spyOn(Date.prototype, 'getTimezoneOffset').mockReturnValue(-180);
    const realDateParse = Date.parse;
    const parseSpy = vi.spyOn(Date, 'parse').mockImplementation((str: string) => realDateParse(str));

    try {
      renderAlertsPage('/alerts?tab=mutes');
      await screen.findByText(/Active Mutes only/);

      await user.click(screen.getAllByRole('button', { name: 'Create Mute' })[0]!);
      const firstDialog = screen.getByRole('dialog', { name: 'Create Alert Mute' });
      await selectRadixOption(user, within(firstDialog).getByLabelText(/Alert Rule/), '1');
      await user.click(within(firstDialog).getByRole('radio', { name: 'Custom' }));
      await user.click(within(firstDialog).getByRole('radio', { name: 'Until Timestamp' }));

      const untilInput = within(firstDialog).getByLabelText(/Mute Until/) as HTMLInputElement;
      expect(untilInput.value).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:00Z$/);

      await user.click(within(firstDialog).getByRole('button', { name: 'Create Mute' }));
      await waitFor(() => {
        expect(createMuteSpy).toHaveBeenCalledWith({
          preset: 'custom',
          rule_id: 1,
          until: new Date(untilInput.value).toISOString(),
        });
      });

      await user.click(screen.getAllByRole('button', { name: 'Create Mute' })[0]!);
      const secondDialog = screen.getByRole('dialog', { name: 'Create Alert Mute' });
      await selectRadixOption(user, within(secondDialog).getByLabelText(/Alert Rule/), '1');
      await user.click(within(secondDialog).getByRole('radio', { name: 'Custom' }));
      await user.click(within(secondDialog).getByRole('radio', { name: 'Until Timestamp' }));

      const naiveUtc = new Date(Date.now() + 2 * 3600 * 1000).toISOString().slice(0, 16);
      const nextUntilInput = within(secondDialog).getByLabelText(/Mute Until/);
      await user.clear(nextUntilInput);
      await user.type(nextUntilInput, naiveUtc);
      await user.click(within(secondDialog).getByRole('button', { name: 'Create Mute' }));

      await waitFor(() => {
        expect(parseSpy).toHaveBeenCalledWith(`${naiveUtc}Z`);
        expect(createMuteSpy).toHaveBeenLastCalledWith({
          preset: 'custom',
          rule_id: 1,
          until: new Date(realDateParse(`${naiveUtc}Z`)).toISOString(),
        });
      });
    } finally {
      tzSpy.mockRestore();
      parseSpy.mockRestore();
    }
  });

  it('rejects empty Threshold and Pending Duration (sec) in RuleBuilderDrawer while allowing explicit 0', async () => {
    const user = userEvent.setup({ delay: null });
    const createRuleSpy = vi.spyOn(alertsApi, 'createRule').mockResolvedValue({
      ...MOCK_RULES[1]!,
      id: 99,
      name: 'empty-num-rule',
      threshold: 0,
      duration_sec: 0,
    });
    const patchRuleSpy = vi.spyOn(alertsApi, 'patchRule').mockResolvedValue(MOCK_RULES[1]!);

    renderAlertsPage('/alerts?tab=rules');
    await screen.findByRole('heading', { name: 'Alert Rules' });

    await user.click(screen.getByRole('button', { name: 'New Rule' }));
    await user.type(screen.getByLabelText(/Rule Name/), 'empty-num-rule');

    const thresholdInput = screen.getByLabelText(/Threshold/);
    const durationInput = screen.getByLabelText(/Pending Duration \(sec\)/);

    await user.clear(thresholdInput);
    await user.click(screen.getByRole('button', { name: 'Create Rule' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Threshold is required.');
    expect(createRuleSpy).not.toHaveBeenCalled();

    await user.type(thresholdInput, '0');
    await user.clear(durationInput);
    await user.click(screen.getByRole('button', { name: 'Create Rule' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Pending duration (sec) is required.');
    expect(createRuleSpy).not.toHaveBeenCalled();

    await user.type(durationInput, '-1');
    await user.click(screen.getByRole('button', { name: 'Create Rule' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Pending duration (sec) must be an integer greater than or equal to 0.',
    );
    expect(createRuleSpy).not.toHaveBeenCalled();

    await user.clear(durationInput);
    await user.type(durationInput, '0');
    await user.click(screen.getByRole('button', { name: 'Create Rule' }));
    await waitFor(() => {
      expect(createRuleSpy).toHaveBeenCalledWith({
        name: 'empty-num-rule',
        metric: 'cpu_pct',
        operator: '>',
        threshold: 0,
        duration_sec: 0,
        severity: 'warning',
        enabled: true,
      });
    });

    const table = await screen.findByRole('table');
    const customRow = within(table)
      .getAllByRole('row')
      .find((r) => within(r).queryByText('Custom high CPU'))!;
    await within(customRow).getByRole('button', { name: 'Edit' }).click();

    await user.clear(screen.getByLabelText(/Threshold/));
    await user.click(screen.getByRole('button', { name: 'Save Rule' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Threshold is required.');
    expect(patchRuleSpy).not.toHaveBeenCalled();
  });

  it('renders always-visible inline Severity/State/Node filters and Search without toolbar Reset or raw selects', async () => {
    const user = userEvent.setup({ delay: null });
    renderAlertsPage('/alerts?tab=events');

    await screen.findByText(/Showing 2 alert events/);
    expect(screen.queryByRole('button', { name: /^Filters/i })).not.toBeInTheDocument();
    expect(document.querySelector('select')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    await selectRadixOption(user, screen.getByLabelText('Event severity'), 'warning');
    expect(screen.getByText(/Showing 1 alert event \(/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Reset' })).not.toBeInTheDocument();

    await selectRadixOption(user, screen.getByLabelText('Event severity'), 'all');
    expect(screen.getByText(/Showing 2 alert events/)).toBeInTheDocument();

    const searchInput = screen.getByRole('textbox', { name: 'Search alert events' });
    await user.type(searchInput, 'sshd');
    expect(screen.getByText(/Showing 1 alert event \(/)).toBeInTheDocument();
    await user.clear(searchInput);
    expect(screen.getByText(/Showing 2 alert events/)).toBeInTheDocument();
  });

  it('localizes MuteDrawer duration presets in Russian locale', async () => {
    const user = userEvent.setup({ delay: null });
    renderAlertsPage('/alerts?tab=mutes', 'ru');
    const createBtns = await screen.findAllByRole('button', { name: 'Заглушить' });
    await user.click(createBtns[0]!);
    const dialog = await screen.findByRole('dialog');
    for (const label of ['15 мин', '1ч', '8ч', '24ч', 'До решения', 'Вручную']) {
      expect(within(dialog).getByRole('radio', { name: label })).toBeInTheDocument();
    }
  });

  it('keeps non-action columns left-aligned in Alert Events and Alert Rules tables', async () => {
    const eventsView = renderAlertsPage('/alerts?tab=events');
    const eventsTable = await screen.findByRole('table');
    const eventHeaders = within(eventsTable).getAllByRole('columnheader');
    for (const th of eventHeaders.slice(0, -1)) {
      expect(th.className).not.toContain('text-right');
      expect(th.className).not.toContain('text-center');
    }
    const eventCells = within(within(eventsTable).getAllByRole('row')[1]!).getAllByRole('cell');
    for (const td of eventCells.slice(0, -1)) {
      expect(td.className).not.toContain('text-right');
      expect(td.className).not.toContain('text-center');
    }
    eventsView.unmount();

    renderAlertsPage('/alerts?tab=rules');
    const rulesTable = await screen.findByRole('table');
    const ruleHeaders = within(rulesTable).getAllByRole('columnheader');
    for (const th of ruleHeaders.slice(0, -1)) {
      expect(th.className).not.toContain('text-right');
      expect(th.className).not.toContain('text-center');
    }
    const ruleCells = within(within(rulesTable).getAllByRole('row')[1]!).getAllByRole('cell');
    for (const td of ruleCells.slice(0, -1)) {
      expect(td.className).not.toContain('text-right');
      expect(td.className).not.toContain('text-center');
    }
  });
});
