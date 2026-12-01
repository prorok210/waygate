import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, apiClient } from '../../../api/client';
import { alertsApi, nodesApi } from '../../../api/queries';
import type {
  AlertEventDTO,
  AlertMuteDTO,
  AlertRuleDTO,
  NodeDTO,
  SecurityWebhookStatusDTO,
} from '../../../api/types';
import { ToastProvider } from '../../../components/ui';
import { AlertsPage } from '../AlertsPage';

const subscribeHandlers = new Map<string, Set<(payload: unknown) => void>>();

vi.mock('../../../api/sse', () => ({
  useSSE: () => ({
    state: 'live' as const,
    lastEventAt: null,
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

const MOCK_NODES: NodeDTO[] = [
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
    ip_provider_id: null,
    ip_provider_meta: {},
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

const MOCK_RULES: AlertRuleDTO[] = [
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

const MOCK_EVENTS: AlertEventDTO[] = [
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

const MOCK_MUTES: AlertMuteDTO[] = [
  {
    id: 11,
    rule_id: 2,
    rule_name: 'Custom high CPU',
    node_id: 1,
    node_name: 'edge-eu-01',
    mode: 'duration',
    muted_until: '2026-12-02T12:00:00Z',
    reason: 'Kernel upgrade window',
    created_by: 'ops-admin',
    created_at: '2026-12-01T00:00:00Z',
  },
];

const MOCK_WEBHOOK: SecurityWebhookStatusDTO = {
  enabled: true,
  endpoint_path: '/api/v1/alerts/webhook/security',
  auth_header: 'Authorization',
  rate_limit_per_min: 60,
  max_body_bytes: 65536,
};

function renderAlertsPage(initialEntry = '/alerts') {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });

  return {
    queryClient,
    ...render(
      <QueryClientProvider client={queryClient}>
        <ToastProvider>
          <MemoryRouter initialEntries={[initialEntry]}>
            <Routes>
              <Route path="/alerts" element={<AlertsPage />} />
              <Route path="/nodes/:id" element={<div>Node Detail Target</div>} />
              <Route path="/audit" element={<div>Audit Target</div>} />
            </Routes>
          </MemoryRouter>
        </ToastProvider>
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
    vi.spyOn(apiClient, 'get').mockImplementation(async (path: string) => {
      if (path === '/api/v1/alerts/webhook/security/status') {
        return MOCK_WEBHOOK;
      }
      throw new Error(`Unexpected apiClient.get path: ${path}`);
    });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: MOCK_NODES });
  });

  afterEach(() => {
    vi.restoreAllMocks();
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
    const user = userEvent.setup();
    renderAlertsPage('/alerts?tab=events');

    await screen.findByText(/Showing 2 alert events/);
    await user.selectOptions(screen.getByLabelText('Filter by node'), '1');
    expect(screen.getByText(/Showing 1 alert events \(window capped at 100\)/)).toBeInTheDocument();

    await user.selectOptions(screen.getByLabelText('Event state'), 'firing');
    await waitFor(() => {
      expect(alertsApi.listEvents).toHaveBeenCalledWith(
        expect.objectContaining({ state: 'firing', limit: 100 }),
      );
    });
  });

  it('enforces built-in rule metric/operator immutability, disabled delete, and handles 409 delete conflict', async () => {
    const user = userEvent.setup();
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

    // Edit built-in rule -> metric & operator disabled
    await within(builtinRow).getByRole('button', { name: 'Edit' }).click();
    expect(screen.getByLabelText(/Metric/)).toBeDisabled();
    expect(screen.getByLabelText(/Operator/)).toBeDisabled();
    expect(screen.getAllByText(/Immutable on built-in rules/).length).toBeGreaterThan(0);

    await user.click(screen.getByRole('button', { name: 'Cancel' }));

    // Clear mute on custom rule -> tri-state muted_until: null
    const customRow = rows.find((r) => within(r).queryByText('Custom high CPU'))!;
    await within(customRow).getByRole('button', { name: 'Clear Mute' }).click();
    await waitFor(() => {
      expect(patchRuleSpy).toHaveBeenCalledWith(2, { muted_until: null });
    });

    // Trigger custom delete returning 409 -> shows conflict-409 ConfirmDialog
    await within(customRow).getByRole('button', { name: 'Delete' }).click();
    await user.click(screen.getByRole('button', { name: 'Delete Rule' }));
    await waitFor(() => {
      expect(removeRuleSpy).toHaveBeenCalledWith(2);
    });
    expect(await screen.findByText('Cannot Delete Built-in Alert Rule')).toBeInTheDocument();
  });

  it('exposes all 11 AlertMetric and 5 AlertOperator options in custom rule builder', async () => {
    const user = userEvent.setup();
    renderAlertsPage('/alerts?tab=rules');

    await screen.findByRole('heading', { name: 'Alert Rules' });
    await user.click(screen.getAllByRole('button', { name: '+ New Custom Rule' })[0]!);

    const metricSelect = screen.getByLabelText(/Metric/) as HTMLSelectElement;
    const operatorSelect = screen.getByLabelText(/Operator/) as HTMLSelectElement;
    const severitySelect = screen.getByLabelText(/Severity/) as HTMLSelectElement;

    expect(metricSelect.options).toHaveLength(11);
    expect(operatorSelect.options).toHaveLength(5);
    expect(severitySelect.options).toHaveLength(3);
    expect(Array.from(metricSelect.options).map((o) => o.value)).toEqual([
      'cpu_pct',
      'mem_used_pct',
      'net_rx_bps',
      'net_tx_bps',
      'disk_used_pct',
      'load1',
      'node_down',
      'xray_down',
      'transit_down',
      'ip_unhealthy',
      'cert_expiry_days',
    ]);
  });

  it('validates MuteModal target, preset omission, and custom <= 30d exclusive bounds', async () => {
    const user = userEvent.setup();
    const createMuteSpy = vi.spyOn(alertsApi, 'createMute').mockResolvedValue(MOCK_MUTES[0]!);

    renderAlertsPage('/alerts?tab=mutes');
    await screen.findByText(/Active Mutes only/);
    expect(screen.getByRole('link', { name: /Open Audit Log/ })).toHaveAttribute(
      'href',
      '/audit?target_kind=alert_mute',
    );

    await user.click(screen.getAllByRole('button', { name: '+ Create Mute' })[0]!);

    // Submitting without rule_id or node_id fails client validation
    await user.click(screen.getByRole('button', { name: 'Create Mute' }));
    expect(
      await screen.findByText('Select at least one target: an alert rule, a node, or both.'),
    ).toBeInTheDocument();

    // Select node_id + custom 0 and > 30d duration fail validation and render role="alert" banner
    await user.selectOptions(screen.getByLabelText(/Target Node/), '1');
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

    // Non-custom preset omits duration_sec / until
    await user.click(screen.getByRole('radio', { name: 'Until Resolved' }));
    await user.click(screen.getByRole('button', { name: 'Create Mute' }));
    await waitFor(() => {
      expect(createMuteSpy).toHaveBeenCalledWith({
        preset: 'until_resolved',
        node_id: 1,
      });
    });
  });

  it('renders all 5 SecurityWebhookStatusDTO fields, calls /api/v1/alerts/webhook/security/status, and shows synthetic curl snippet', async () => {
    renderAlertsPage('/alerts?tab=webhook');

    expect(await screen.findByText('Security Webhook Receiver')).toBeInTheDocument();
    expect(apiClient.get).toHaveBeenCalledWith('/api/v1/alerts/webhook/security/status');
    expect(screen.getByText('/api/v1/alerts/webhook/security')).toBeInTheDocument();
    expect(screen.getByText('Authorization')).toBeInTheDocument();
    expect(screen.getByText('60')).toBeInTheDocument();
    expect(screen.getByText('65,536')).toBeInTheDocument();
    expect(
      screen.getByText(/https:\/\/admin\.example\.com\/api\/v1\/alerts\/webhook\/security/),
    ).toBeInTheDocument();
  });

  it('navigates to /nodes/:id when clicking node link in Events DataTable without being clobbered by onRowClick', async () => {
    const user = userEvent.setup();
    renderAlertsPage('/alerts?tab=events');

    const table = await screen.findByRole('table');
    const nodeLink = within(table).getByRole('link', { name: 'Node unreachable' });
    await user.click(nodeLink);

    expect(await screen.findByText('Node Detail Target')).toBeInTheDocument();
    expect(screen.queryByText('Alert Event #101')).not.toBeInTheDocument();
  });

  it('wires tab id/aria-controls/aria-labelledby and closes Unmute dialog cleanly on API error', async () => {
    const user = userEvent.setup();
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

  it('submits MuteModal Custom -> Until Timestamp default (:00Z) and timezone-less UTC input cleanly under non-UTC timezone offset', async () => {
    const user = userEvent.setup();
    const createMuteSpy = vi.spyOn(alertsApi, 'createMute').mockResolvedValue(MOCK_MUTES[0]!);
    const tzSpy = vi.spyOn(Date.prototype, 'getTimezoneOffset').mockReturnValue(-180);
    const realDateParse = Date.parse;
    const parseSpy = vi.spyOn(Date, 'parse').mockImplementation((str: string) => realDateParse(str));

    try {
      renderAlertsPage('/alerts?tab=mutes');
      await screen.findByText(/Active Mutes only/);

      // 1. Default Until Timestamp has explicit :00Z and submits cleanly under UTC+3 offset
      await user.click(screen.getAllByRole('button', { name: '+ Create Mute' })[0]!);
      await user.selectOptions(screen.getByLabelText(/Alert Rule/), '1');
      await user.click(screen.getByRole('radio', { name: 'Custom' }));
      await user.click(screen.getByRole('radio', { name: 'Until Timestamp' }));

      const untilInput = screen.getByLabelText(/Mute Until/) as HTMLInputElement;
      expect(untilInput.value).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:00Z$/);

      await user.click(screen.getByRole('button', { name: 'Create Mute' }));
      await waitFor(() => {
        expect(createMuteSpy).toHaveBeenCalledWith({
          preset: 'custom',
          rule_id: 1,
          until: new Date(untilInput.value).toISOString(),
        });
      });

      // 2. Timezone-less ISO input is normalized as UTC (appending Z) before Date.parse
      await user.click(screen.getAllByRole('button', { name: '+ Create Mute' })[0]!);
      await user.selectOptions(screen.getByLabelText(/Alert Rule/), '1');
      await user.click(screen.getByRole('radio', { name: 'Custom' }));
      await user.click(screen.getByRole('radio', { name: 'Until Timestamp' }));

      const naiveUtc = new Date(Date.now() + 2 * 3600 * 1000).toISOString().slice(0, 16);
      const nextUntilInput = screen.getByLabelText(/Mute Until/);
      await user.clear(nextUntilInput);
      await user.type(nextUntilInput, naiveUtc);
      await user.click(screen.getByRole('button', { name: 'Create Mute' }));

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

  it('supports Unmute Now confirmation in Active Mutes tab and custom until timestamp validation', async () => {
    const user = userEvent.setup();
    const removeMuteSpy = vi.spyOn(alertsApi, 'removeMute').mockResolvedValue({ ok: true });
    const createMuteSpy = vi.spyOn(alertsApi, 'createMute').mockResolvedValue(MOCK_MUTES[0]!);

    renderAlertsPage('/alerts?tab=mutes');
    const table = await screen.findByRole('table');
    await within(table).getByRole('button', { name: 'Unmute Now' }).click();
    await user.click(screen.getAllByRole('button', { name: 'Unmute Now' }).pop()!);
    await waitFor(() => {
      expect(removeMuteSpy).toHaveBeenCalledWith(11);
    });

    await user.click(screen.getAllByRole('button', { name: '+ Create Mute' })[0]!);
    await user.selectOptions(screen.getByLabelText(/Alert Rule/), '1');
    await user.click(screen.getByRole('radio', { name: 'Custom' }));
    await user.click(screen.getByRole('radio', { name: 'Until Timestamp' }));

    const futureIso = new Date(Date.now() + 2 * 24 * 3600 * 1000).toISOString();
    const untilInput = screen.getByLabelText(/Mute Until/);
    await user.clear(untilInput);
    await user.type(untilInput, futureIso);
    await user.click(screen.getByRole('button', { name: 'Create Mute' }));

    await waitFor(() => {
      expect(createMuteSpy).toHaveBeenCalledWith({
        preset: 'custom',
        rule_id: 1,
        until: futureIso,
      });
    });
  });

  it('rejects empty Threshold and Pending Duration (sec) in RuleBuilderModal while allowing explicit 0', async () => {
    const user = userEvent.setup();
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

    // Create mode: empty threshold -> blocked
    await user.click(screen.getAllByRole('button', { name: '+ New Custom Rule' })[0]!);
    await user.type(screen.getByLabelText(/Rule Name/), 'empty-num-rule');

    const thresholdInput = screen.getByLabelText(/Threshold/);
    const durationInput = screen.getByLabelText(/Pending Duration \(sec\)/);

    await user.clear(thresholdInput);
    await user.click(screen.getByRole('button', { name: 'Create Rule' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Threshold is required.');
    expect(createRuleSpy).not.toHaveBeenCalled();

    // Restore explicit '0' threshold, clear duration -> blocked
    await user.type(thresholdInput, '0');
    await user.clear(durationInput);
    await user.click(screen.getByRole('button', { name: 'Create Rule' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Pending duration (sec) is required.');
    expect(createRuleSpy).not.toHaveBeenCalled();

    // Negative duration -> blocked
    await user.type(durationInput, '-1');
    await user.click(screen.getByRole('button', { name: 'Create Rule' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Pending duration (sec) must be an integer greater than or equal to 0.',
    );
    expect(createRuleSpy).not.toHaveBeenCalled();

    // Explicit '0' threshold and '0' duration -> accepted and submitted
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

    // Edit mode: empty threshold or duration -> patchRule not called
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
});
