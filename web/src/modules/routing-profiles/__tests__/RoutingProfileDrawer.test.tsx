import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { makeNode } from '@/test/nodeTestHelpers';
import { createUser } from '@/test/testUtils';
import { RoutingProfileDrawer } from '../ui/RoutingProfileDrawer';

const MOCK_GATEWAYS: Schemas['GatewayDTO'][] = [
  {
    id: 7,
    name: 'egress-socks-eu',
    protocol: 'socks',
    summary: { host: '198.51.100.7', port: 1080 },
    last_probe_ok: true,
    last_probe_at: null,
    last_probe_rtt_ms: 0,
    last_probe_egress_ip: '',
    last_probe_error: '',
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
];

const MOCK_NODES: Schemas['NodeDTO'][] = [
  makeNode({
    id: 12,
    name: 'backend-xray-12',
    agent_addr: '10.250.0.12:9223',
    public_domain: 'backend-12.example.com',
    public_ipv4: '203.0.113.12',
  }),
];

function renderDrawer(props: Partial<Parameters<typeof RoutingProfileDrawer>[0]> = {}) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } });
  const onOpenChange = vi.fn();
  const onSubmit = vi.fn();
  render(
    <I18nProvider initialLang="en">
      <QueryClientProvider client={qc}>
        <ToastProvider>
          <RoutingProfileDrawer
            open
            editing={null}
            saving={false}
            errorMessage={null}
            gateways={MOCK_GATEWAYS}
            nodes={MOCK_NODES}
            onOpenChange={onOpenChange}
            onSubmit={onSubmit}
            {...props}
          />
        </ToastProvider>
      </QueryClientProvider>
    </I18nProvider>,
  );
  return { onOpenChange, onSubmit };
}

describe('RoutingProfileDrawer', () => {
  it('selects Gateway and Backend Node from live Comboboxes and confirms discard when dirty', async () => {
    const user = createUser();
    const { onOpenChange, onSubmit } = renderDrawer();

    // Closing cleanly without edits skips discard confirmation.
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
    onOpenChange.mockClear();

    await user.type(screen.getByLabelText(/Profile Name/i), 'split-eu');

    // Dirty Cancel shows inline discard alert instead of immediately closing.
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/unsaved changes/i);
    expect(onOpenChange).not.toHaveBeenCalled();
    await user.click(screen.getByRole('button', { name: 'Keep Editing' }));

    // Select Gateway action and pick live gateway from Combobox.
    await user.click(screen.getByLabelText('Action'));
    await user.click(await screen.findByRole('option', { name: 'Gateway' }));
    const gwCombo = screen.getByRole('combobox', { name: /Gateway/i });
    await user.click(gwCombo);
    await user.click(await screen.findByRole('option', { name: /egress-socks-eu/i }));

    await user.click(screen.getByRole('button', { name: 'Create Profile' }));
    await waitFor(() =>
      expect(onSubmit).toHaveBeenCalledWith(
        expect.objectContaining({
          name: 'split-eu',
          core_type: 'xray',
          rules: [expect.objectContaining({ action: 'gateway', gateway_id: 7 })],
        }),
      ),
    );
  });

  it('offers live Backend Node Combobox for HAProxy backend rules', async () => {
    const user = createUser();
    const { onSubmit } = renderDrawer();

    await user.type(screen.getByLabelText(/Profile Name/i), 'ha-edge');
    await user.click(screen.getByLabelText('Core Type'));
    await user.click(await screen.findByRole('option', { name: /HAProxy/i }));
    await user.click(screen.getByLabelText('Action'));
    await user.click(await screen.findByRole('option', { name: 'Backend' }));
    await user.type(screen.getByLabelText(/TLS SNI/i), 'app.example.com');
    const nodeCombo = screen.getByRole('combobox', { name: /Backend Node/i });
    await user.click(nodeCombo);
    await user.click(await screen.findByRole('option', { name: /backend-xray-12/i }));

    await user.click(screen.getByRole('button', { name: 'Create Profile' }));
    await waitFor(() =>
      expect(onSubmit).toHaveBeenCalledWith(
        expect.objectContaining({
          name: 'ha-edge',
          core_type: 'haproxy',
          rules: [
            expect.objectContaining({ action: 'backend', backend_node_id: 12, sni: ['app.example.com'] }),
          ],
        }),
      ),
    );
  });

  it('supports sing-box rule_sets and gateway selection', async () => {
    const user = createUser();
    const { onSubmit } = renderDrawer();

    await user.type(screen.getByLabelText(/Profile Name/i), 'sb-edge');
    await user.click(screen.getByLabelText('Core Type'));
    await user.click(await screen.findByRole('option', { name: /sing-box/i }));
    await user.type(screen.getByLabelText(/Rule Sets/i), 'geosite-category-ads, custom-rs');
    await user.click(screen.getByLabelText('Action'));
    await user.click(await screen.findByRole('option', { name: 'Gateway' }));
    const gwCombo = screen.getByRole('combobox', { name: /Gateway/i });
    await user.click(gwCombo);
    await user.click(await screen.findByRole('option', { name: /egress-socks-eu/i }));

    await user.click(screen.getByRole('button', { name: 'Create Profile' }));
    await waitFor(() =>
      expect(onSubmit).toHaveBeenCalledWith(
        expect.objectContaining({
          name: 'sb-edge',
          core_type: 'singbox',
          rules: [
            expect.objectContaining({
              action: 'gateway',
              gateway_id: 7,
              rule_sets: ['geosite-category-ads', 'custom-rs'],
            }),
          ],
        }),
      ),
    );
  });
});
