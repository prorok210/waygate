import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MOCK_CORES } from '@/app/mocks/fixtures';
import { NodeConfigWorkbench, nodesApi } from '@/modules/nodes';
import { makeNode, renderWithProviders } from './testHelpers';

describe('SingboxConfigWorkbench', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: MOCK_CORES });
  });

  it('pre-populates starter default inbound when initializing sing-box from none/switch and allows deletion', async () => {
    const user = userEvent.setup({ delay: null });
    const unconfiguredNode = makeNode({
      id: 8,
      name: 'sb-fresh-08',
      core_type: 'none',
      core_configured: false,
      core_running: false,
    });

    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue({
      node_id: 8,
      core_type: 'none',
      config_mode: 'managed',
      config_template: '',
      core_config: {},
      rendered_config: '',
      rendered_hash: '',
      deployed_config: '',
      deployed_hash: '',
      in_sync: false,
      secrets_masked: true,
    });

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench
        nodeId={8}
        agentAddr="10.250.0.8:9223"
        node={unconfiguredNode}
        initialDriver="singbox"
      />,
    );
    render(wrapper);

    expect(await screen.findByTestId('singbox-inbound-row-hy2-8443')).toBeInTheDocument();
    await user.click(screen.getByTestId('singbox-inbound-delete-hy2-8443'));
    expect(screen.queryByTestId('singbox-inbound-row-hy2-8443')).not.toBeInTheDocument();
  });

  it('adds hysteria2 and tuic client inbounds via drawer with ALPN pills, locks protocol on edit, and saves singbox config', async () => {
    const user = userEvent.setup({ delay: null });
    const sbNode = makeNode({
      id: 7,
      name: 'sb-edge-07',
      core_type: 'singbox',
      core_configured: true,
      core_running: true,
      core_config: {
        log_level: 'warn',
        transit_port: 8444,
        transit_transport: 'vision',
        client_inbounds: [],
      },
    });

    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue({
      node_id: 7,
      core_type: 'singbox',
      config_mode: 'managed',
      config_template: '',
      core_config: sbNode.core_config ?? {},
      rendered_config: '{"inbounds":[]}',
      rendered_hash: 'aaa111',
      deployed_config: '{"inbounds":[]}',
      deployed_hash: 'aaa111',
      in_sync: true,
      secrets_masked: true,
    });

    const keygenSpy = vi.spyOn(nodesApi, 'realityKeygen').mockResolvedValue({
      private_key: 'example-private-key-sb-001',
      public_key: 'example-public-key-sb-001',
      short_id: '01020304',
    });

    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      applied_hash: 'bbb222',
      rendered_hash: 'bbb222',
      core_type: 'singbox',
      config_mode: 'managed',
      core_config: {},
      node: sbNode,
    });

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench nodeId={7} agentAddr="10.250.0.7:9223" node={sbNode} initialDriver="singbox" />,
    );
    render(wrapper);

    expect(await screen.findByTestId('singbox-inbounds-section')).toBeInTheDocument();
    expect(screen.getByTestId('singbox-transit-section')).toBeInTheDocument();
    expect(screen.getByTestId('singbox-routing-section')).toBeInTheDocument();

    // Generate REALITY keypair
    await user.click(screen.getByTestId('singbox-generate-keypair-btn'));
    await waitFor(() => expect(keygenSpy).toHaveBeenCalledTimes(1));
    expect(await screen.findByTestId('singbox-reality-public-key')).toBeInTheDocument();

    // Add button has single "+" icon and plain "Add Inbound" label (no double "+")
    const addBtn = screen.getByTestId('singbox-add-inbound-btn');
    expect(addBtn).toHaveTextContent(/^Add Inbound$/);

    // 1. Add Hysteria2 inbound via drawer (auto-default tag hy2-8443, port 8443) + local file:// masquerade + ALPN pill h3
    await user.click(addBtn);
    expect(await screen.findByTestId('singbox-inbound-drawer-form')).toBeInTheDocument();
    await user.type(screen.getByLabelText(/Port Hopping Range/i), '20000-20020');
    await user.click(screen.getByRole('combobox', { name: /^Masquerade$/i }));
    await user.click(await screen.findByRole('option', { name: /Local directory/i }));
    await user.type(screen.getByRole('textbox', { name: /Local directory/i }), '/var/lib/cover-site');
    const advSec = screen.getByTestId('singbox-inbound-advanced-security');
    await user.click(within(advSec).getByText(/Advanced security/i));
    await user.click(screen.getByTestId('tls-alpn-h3'));
    await user.click(screen.getByTestId('singbox-inbound-drawer-apply-btn'));
    expect(await screen.findByTestId('singbox-inbound-row-hy2-8443')).toBeInTheDocument();

    // 2. Add second inbound, switch protocol via Select combobox to TUIC v5 -> tag & port auto-update
    await user.click(screen.getByTestId('singbox-add-inbound-btn'));
    await user.click(screen.getByRole('combobox', { name: /^Protocol$/i }));
    await user.click(await screen.findByRole('option', { name: /TUIC v5/i }));
    expect(screen.getByLabelText(/Inbound Tag/i)).toHaveValue('tuic-9443');
    expect(screen.getByLabelText(/Listen Port/i)).toHaveValue('9443');
    expect(screen.queryByRole('combobox', { name: /^Masquerade$/i })).not.toBeInTheDocument();
    const advProto = screen.getByTestId('singbox-inbound-advanced-protocol');
    await user.click(within(advProto).getByText(/Advanced protocol options/i));
    await user.type(screen.getByLabelText(/Heartbeat Interval/i), '10s');
    await user.click(screen.getByTestId('singbox-inbound-drawer-apply-btn'));
    expect(await screen.findByTestId('singbox-inbound-row-tuic-9443')).toBeInTheDocument();

    // 3. Edit existing inbound -> protocol is locked (shown as read-only badge) and masquerade remains absent on TUIC
    await user.click(screen.getByTestId('singbox-inbound-edit-tuic-9443'));
    expect(await screen.findByTestId('singbox-inbound-protocol-locked')).toHaveTextContent('tuic');
    expect(screen.queryByRole('combobox', { name: /^Protocol$/i })).not.toBeInTheDocument();
    expect(screen.queryByRole('combobox', { name: /^Masquerade$/i })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Cancel' }));

    await user.click(screen.getByRole('button', { name: 'Save & Apply' }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));

    const [, payload] = updateSpy.mock.calls[0]!;
    expect(payload.core_type).toBe('singbox');
    expect(payload.config_mode).toBe('managed');
    const savedInbounds = payload.core_config?.client_inbounds as Array<Record<string, unknown>>;
    expect(savedInbounds).toHaveLength(2);
    expect(savedInbounds[0]).toMatchObject({
      tag: 'hy2-8443',
      protocol: 'hysteria2',
      port: 8443,
      port_hopping: '20000-20020',
      masquerade: 'file:///var/lib/cover-site',
      tls_alpn: ['h3'],
    });
    expect(savedInbounds[1]).toMatchObject({
      tag: 'tuic-9443',
      protocol: 'tuic',
      port: 9443,
      heartbeat: '10s',
    });
  });
});
