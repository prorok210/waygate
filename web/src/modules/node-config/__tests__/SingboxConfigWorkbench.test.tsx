import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import { MOCK_CORES } from '@/app/mocks/fixtures';
import { NodeConfigWorkbench } from '@/modules/node-config';
import { nodesApi } from '@/modules/nodes';
import { createUser } from '@/test/testUtils';
import { makeNode, renderWithProviders } from '@/test/nodeTestHelpers';

describe('SingboxConfigWorkbench', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: MOCK_CORES });
  });

  it('pre-populates starter default inbound when initializing sing-box from none/switch and allows deletion', async () => {
    const user = createUser();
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
    const user = createUser();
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
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue({
      ...sbNode,
      reality_public_key: 'example-public-key-sb-001',
      reality_short_id: '01020304',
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

    // Generate REALITY keypair -> patches node identity without polluting sing-box core_config with top-level short_ids
    await user.click(screen.getByTestId('singbox-generate-keypair-btn'));
    await waitFor(() => expect(keygenSpy).toHaveBeenCalledTimes(1));
    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(7, {
        reality_private_key: 'example-private-key-sb-001',
        reality_public_key: 'example-public-key-sb-001',
        reality_short_id: '01020304',
      }),
    );
    await waitFor(() =>
      expect(screen.getByTestId('singbox-reality-public-key')).toHaveAttribute(
        'title',
        'example-public-key-sb-001',
      ),
    );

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
    expect(payload.core_config).not.toHaveProperty('short_ids');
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

  it('supports initial sing-box setup with REALITY keygen, transit inbound, Preview, and Activate & Apply without leaking top-level short_ids', async () => {
    const user = createUser();
    const freshNode = makeNode({
      id: 9,
      name: 'sb-fresh-09',
      core_type: 'none',
      core_configured: false,
      core_running: false,
      public_domain: '',
      reality_public_key: '',
      reality_short_id: '',
      reality_sni: '',
      core_config: {},
    });

    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue({
      node_id: 9,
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

    const keygenSpy = vi.spyOn(nodesApi, 'realityKeygen').mockResolvedValue({
      private_key: 'example-private-key-sb-09',
      public_key: 'example-public-key-sb-09',
      short_id: 'deadbeef01020304',
    });
    const patchedWithKey = {
      ...freshNode,
      reality_public_key: 'example-public-key-sb-09',
      reality_short_id: 'deadbeef01020304',
    };
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue(patchedWithKey);
    const switchCoreSpy = vi.spyOn(nodesApi, 'switchCore').mockResolvedValue({
      ok: true,
      node_id: 9,
      previous_core_type: 'none',
      core_type: 'singbox',
      stopped_previous: false,
      active: true,
      installed_cores: [],
      node: { ...patchedWithKey, core_type: 'singbox' },
    });
    const previewSpy = vi.spyOn(nodesApi, 'previewConfig').mockResolvedValue({
      node_id: 9,
      core_type: 'singbox',
      config_mode: 'managed',
      config_format: 'json',
      core_config: {},
      rendered_config: '{"inbounds":[]}',
      rendered_hash: 'pre111',
      structural_hash: 'pre111',
      secrets_masked: true,
    });
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      applied_hash: 'app222',
      rendered_hash: 'app222',
      core_type: 'singbox',
      config_mode: 'managed',
      core_config: {},
      node: { ...patchedWithKey, core_type: 'singbox', core_configured: true },
    });

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench nodeId={9} agentAddr="10.250.0.9:9223" node={freshNode} initialDriver="singbox" />,
    );
    render(wrapper);

    // Delete starter client inbound so node acts as transit-only relay
    expect(await screen.findByTestId('singbox-inbound-row-hy2-8443')).toBeInTheDocument();
    await user.click(screen.getByTestId('singbox-inbound-delete-hy2-8443'));

    // Generate REALITY keypair
    await user.click(screen.getByTestId('singbox-generate-keypair-btn'));
    await waitFor(() => expect(keygenSpy).toHaveBeenCalledTimes(1));
    await waitFor(() =>
      expect(screen.getByTestId('singbox-reality-public-key')).toHaveAttribute(
        'title',
        'example-public-key-sb-09',
      ),
    );

    // Add a gRPC REALITY transit inbound
    await user.click(screen.getByTestId('singbox-add-transit-inbound-btn'));
    expect(await screen.findByTestId('transit-inbound-drawer-form')).toBeInTheDocument();
    await user.type(screen.getByTestId('transit-inbound-tag-input'), 'grpc-transit');
    await user.click(screen.getByRole('combobox', { name: /^Transport$/i }));
    await user.click(await screen.findByRole('option', { name: 'gRPC' }));
    await user.click(screen.getByTestId('transit-inbound-drawer-apply-btn'));

    // Preview must NOT include top-level short_ids in sing-box core_config
    await user.click(screen.getByTestId('workbench-preview-btn'));
    await waitFor(() => expect(previewSpy).toHaveBeenCalledTimes(1));
    expect(previewSpy.mock.calls[0]?.[1].core_config).not.toHaveProperty('short_ids');

    // Close preview dialog and click Activate & Apply
    await user.keyboard('{Escape}');
    await user.click(screen.getByRole('button', { name: 'Activate & Apply' }));
    await waitFor(() => expect(switchCoreSpy).toHaveBeenCalledWith(9, 'singbox'));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));

    // Existing keypair preserved; only missing reality_sni filled on core switch
    expect(patchSpy).toHaveBeenCalledWith(9, { reality_sni: 'sb-fresh-09.example.com' });
    const [, savePayload] = updateSpy.mock.calls[0]!;
    expect(savePayload.core_type).toBe('singbox');
    expect(savePayload.core_config).not.toHaveProperty('short_ids');
    expect(savePayload.core_config?.transit_inbounds).toEqual([
      expect.objectContaining({
        tag: 'grpc-transit',
        port: 8445,
        transport: 'grpc',
        security_mode: 'reality',
      }),
    ]);
  });

  it('invalidates cached preview, all config snapshots, and pending state without marking a clean sing-box draft dirty after keypair generation', async () => {
    const user = createUser();
    const sbNode = makeNode({
      id: 10,
      name: 'sb-clean-10',
      core_type: 'singbox',
      core_configured: true,
      core_running: true,
      core_config: {
        log_level: 'warn',
        transit_port: 8444,
        transit_transport: 'grpc',
        client_inbounds: [],
      },
    });

    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue({
      node_id: 10,
      core_type: 'singbox',
      config_mode: 'managed',
      config_template: '',
      core_config: sbNode.core_config ?? {},
      rendered_config: '{"inbounds":[]}',
      rendered_hash: 'clean111',
      deployed_config: '{"inbounds":[]}',
      deployed_hash: 'clean111',
      in_sync: true,
      secrets_masked: true,
    });
    vi.spyOn(nodesApi, 'realityKeygen').mockResolvedValue({
      private_key: 'example-private-key-clean-10',
      public_key: 'example-public-key-clean-10',
      short_id: 'aabbccdd',
    });
    vi.spyOn(nodesApi, 'patch').mockResolvedValue({
      ...sbNode,
      reality_public_key: 'example-public-key-clean-10',
      reality_short_id: 'aabbccdd',
    });
    const previewSpy = vi
      .spyOn(nodesApi, 'previewConfig')
      .mockResolvedValueOnce({
        node_id: 10,
        core_type: 'singbox',
        config_mode: 'managed',
        config_format: 'json',
        core_config: sbNode.core_config ?? {},
        rendered_config: '{"tag":"old-preview"}',
        rendered_hash: 'old111',
        structural_hash: 'old111',
        secrets_masked: true,
      })
      .mockResolvedValueOnce({
        node_id: 10,
        core_type: 'singbox',
        config_mode: 'managed',
        config_format: 'json',
        core_config: sbNode.core_config ?? {},
        rendered_config: '{"tag":"new-preview"}',
        rendered_hash: 'new222',
        structural_hash: 'new222',
        secrets_masked: true,
      });

    const { wrapper, queryClient } = renderWithProviders(
      <NodeConfigWorkbench nodeId={10} agentAddr="10.250.0.10:9223" node={sbNode} initialDriver="singbox" />,
    );
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');
    render(wrapper);

    expect(await screen.findByTestId('singbox-transit-section')).toBeInTheDocument();

    // Open preview once to populate previewResult cache
    await user.click(screen.getByTestId('workbench-preview-btn'));
    await waitFor(() => expect(previewSpy).toHaveBeenCalledTimes(1));
    await user.keyboard('{Escape}');

    // Rotate REALITY keypair: clean draft must stay clean, both masked & revealed config caches + pending count invalidate, and Preview re-fetches without short_ids
    await user.click(screen.getByTestId('singbox-generate-keypair-btn'));
    await waitFor(() =>
      expect(screen.getByTestId('singbox-reality-public-key')).toHaveAttribute(
        'title',
        'example-public-key-clean-10',
      ),
    );
    expect(screen.queryByText(/Unsaved draft/i)).not.toBeInTheDocument();
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['nodes', 'config', 10] });
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['cluster', 'pending'] });

    await user.click(screen.getByTestId('workbench-preview-btn'));
    await waitFor(() => expect(previewSpy).toHaveBeenCalledTimes(2));
    expect(previewSpy.mock.calls[1]?.[1].core_config).not.toHaveProperty('short_ids');
  });

  it('edits node-level REALITY SNI, cover_tls_port, and switches to external mode without Raw JSON', async () => {
    const user = createUser();
    const freshSbNode = makeNode({
      id: 11,
      name: 'sb-reality-11',
      core_type: 'singbox',
      core_configured: true,
      core_running: true,
      reality_mode: 'self_steal',
      reality_sni: '',
      reality_dest: '',
      cover_tls_port: 0,
      core_config: {
        log_level: 'warn',
        transit_port: 8444,
        transit_transport: 'vision',
        client_inbounds: [],
      },
    });

    let currentCoreConfig: Record<string, unknown> = { ...(freshSbNode.core_config ?? {}) };
    vi.spyOn(nodesApi, 'getConfig').mockImplementation(async () => ({
      node_id: 11,
      core_type: 'singbox',
      config_mode: 'managed',
      config_template: '',
      core_config: currentCoreConfig,
      rendered_config: '{"inbounds":[]}',
      rendered_hash: 'sb111',
      deployed_config: '{"inbounds":[]}',
      deployed_hash: 'sb111',
      in_sync: true,
      secrets_masked: true,
    }));

    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockImplementation(async (_id, payload) => {
      currentCoreConfig = { ...(payload.core_config ?? {}) };
      return {
        applied: true,
        applied_hash: 'sb222',
        rendered_hash: 'sb222',
        core_type: 'singbox',
        config_mode: 'managed',
        core_config: currentCoreConfig,
        node: freshSbNode,
      };
    });

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench
        nodeId={11}
        agentAddr="10.250.0.11:9223"
        node={freshSbNode}
        initialDriver="singbox"
      />,
    );
    render(wrapper);

    const sniInput = await screen.findByLabelText(/Default REALITY SNI/i);
    const coverInput = screen.getByLabelText(/Cover TLS Port/i);
    expect(sniInput).toHaveValue('');
    expect(coverInput).toHaveValue('');

    // Inline port collision feedback on 10085
    await user.type(coverInput, '10085');
    expect(screen.getByText(/reserved loopback API port/i)).toBeInTheDocument();

    await user.clear(coverInput);
    await user.type(coverInput, '9443');
    await user.type(sniInput, 'cdn.example.com');
    await user.click(screen.getByRole('button', { name: 'Save & Apply' }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
    expect(updateSpy.mock.calls[0]?.[1].core_config).toMatchObject({
      reality_sni: 'cdn.example.com',
      cover_tls_port: 9443,
    });

    // Switch to External mode -> clears cover_tls_port to 0 and saves reality_dest
    await user.click(within(screen.getByTestId('sb-reality-mode')).getByRole('radio', { name: 'External' }));
    expect(screen.queryByLabelText(/Cover TLS Port/i)).not.toBeInTheDocument();
    const destInput = screen.getByLabelText(/Target Dest/i);
    await user.type(destInput, 'cdn.example.com:443');
    await user.click(screen.getByRole('button', { name: 'Save & Apply' }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(2));
    expect(updateSpy.mock.calls[1]?.[1].core_config).toMatchObject({
      reality_mode: 'external',
      reality_sni: 'cdn.example.com',
      reality_dest: 'cdn.example.com:443',
      cover_tls_port: 0,
    });
  });
});
