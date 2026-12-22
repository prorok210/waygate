import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Schemas } from '@/api/types';
import { NodeConfigWorkbench } from '@/modules/node-config';
import { nodesApi } from '@/modules/nodes';
import { selectRadixOption } from '@/test/testUtils';
import { SAMPLE_CORES, makeNode, renderWithProviders } from '@/test/nodeTestHelpers';

function makeManagedSnapshot(
  overrides: Partial<Schemas['NodeConfigSnapshotDTO']> = {},
): Schemas['NodeConfigSnapshotDTO'] {
  return {
    node_id: 1,
    core_type: 'xray',
    config_mode: 'managed',
    config_template: '',
    core_config: { client_transport: 'xhttp', reality_mode: 'self_steal' },
    rendered_config: '{\n  "inbounds": [{"port": 8443, "privateKey": "[REDACTED]"}]\n}',
    rendered_hash: 'e4b2c109deadbeef',
    deployed_config: '{\n  "inbounds": [{"port": 8443, "privateKey": "[REDACTED]"}]\n}',
    deployed_hash: 'e4b2c109deadbeef',
    in_sync: true,
    secrets_masked: true,
    ...overrides,
  };
}

describe('NodeConfigWorkbench — TLS 1.3, None (Loopback), XHTTP Split & Preview', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: SAMPLE_CORES });
  });

  it('switches Security Mode to TLS 1.3, enforces cert/key validation, and saves full TLS + CDN + XHTTP Host payload', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(makeManagedSnapshot());
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      config_mode: 'managed',
      core_type: 'xray',
      core_config: {},
      node: makeNode(),
      rendered_hash: '11223344',
    });

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench nodeId={1} node={makeNode()} agentAddr="10.250.0.11:9223" />,
    );
    render(wrapper);

    await user.click(await screen.findByTestId('xray-inbound-edit-primary'));
    const drawer = await screen.findByTestId('xray-inbound-drawer-form');

    expect(within(drawer).getByLabelText(/SpiderX Path/i)).toBeInTheDocument();
    await user.click(within(drawer).getByRole('radio', { name: 'TLS 1.3' }));

    // REALITY-only inbound controls disappear in TLS 1.3 mode
    expect(within(drawer).queryByLabelText(/SpiderX Path/i)).not.toBeInTheDocument();

    // Fail-closed validation blocks applying when cert path is empty
    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));
    expect(
      await within(drawer).findByText(/TLS Certificate Path is required when security mode is TLS 1\.3/i),
    ).toBeInTheDocument();
    expect(updateSpy).not.toHaveBeenCalled();

    fireEvent.change(within(drawer).getByLabelText(/TLS Certificate Path/i), {
      target: { value: '/etc/ssl/certs/waygate.pem' },
    });
    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));
    expect(
      await within(drawer).findByText(/TLS Private Key Path is required when security mode is TLS 1\.3/i),
    ).toBeInTheDocument();
    expect(updateSpy).not.toHaveBeenCalled();

    fireEvent.change(within(drawer).getByLabelText(/TLS Private Key Path/i), {
      target: { value: '/etc/ssl/private/waygate.key' },
    });
    fireEvent.change(within(drawer).getByLabelText(/CDN \/ Public Host/i), {
      target: { value: 'edge.example.com' },
    });
    fireEvent.change(within(drawer).getByLabelText(/External Port/i), {
      target: { value: '443' },
    });
    fireEvent.change(within(drawer).getByLabelText(/^TLS SNI$/i), {
      target: { value: 'origin.example.com' },
    });
    fireEvent.change(within(drawer).getByLabelText(/XHTTP Host/i), {
      target: { value: 'cdn.example.com' },
    });
    await user.click(within(drawer).getByTestId('tls-alpn-h2'));
    await user.click(within(drawer).getByTestId('tls-alpn-http/1.1'));
    await user.click(within(drawer).getByRole('switch', { name: /Reject Unknown SNI/i }));

    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));
    await user.click(screen.getByRole('button', { name: /Save & Apply/i }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));

    const payload = updateSpy.mock.calls[0]![1];
    expect(payload.core_config).toMatchObject({
      security_mode: 'tls',
      tls_cert_file: '/etc/ssl/certs/waygate.pem',
      tls_key_file: '/etc/ssl/private/waygate.key',
      tls_sni: 'origin.example.com',
      tls_alpn: ['h2', 'http/1.1'],
      tls_reject_unknown_sni: true,
      cdn_host: 'edge.example.com',
      cdn_port: 443,
      xhttp_host: 'cdn.example.com',
    });
  });

  it('guards None (Loopback) against Vision transport and warns when external CDN/public domain is missing', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(makeManagedSnapshot());
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      config_mode: 'managed',
      core_type: 'xray',
      core_config: {},
      node: makeNode({ public_domain: '' }),
      rendered_hash: '22334455',
    });

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench nodeId={1} node={makeNode({ public_domain: '' })} agentAddr="10.250.0.11:9223" />,
    );
    render(wrapper);

    await user.click(await screen.findByTestId('xray-inbound-edit-primary'));
    const drawer = await screen.findByTestId('xray-inbound-drawer-form');

    await user.click(within(drawer).getByRole('radio', { name: 'None (Loopback)' }));
    expect(within(drawer).getByText(/Loopback-only plaintext listener/i)).toBeInTheDocument();
    expect(within(drawer).getByText(/Set CDN \/ Public Host below or Public Domain/i)).toBeInTheDocument();

    // Vision + none shows inline error banner and blocks applying
    await selectRadixOption(user, within(drawer).getByLabelText(/Client Transport/i), 'vision');
    expect(within(drawer).getByText(/VLESS Vision requires TLS or REALITY/i)).toBeInTheDocument();
    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));
    expect(
      await within(drawer).findByText(
        /Client transport "vision" cannot be combined with loopback security mode "none"/i,
      ),
    ).toBeInTheDocument();
    expect(updateSpy).not.toHaveBeenCalled();

    // Switching back to XHTTP, choosing ::1 loopback and CDN host lets save succeed
    await selectRadixOption(user, within(drawer).getByLabelText(/Client Transport/i), 'xhttp');
    await selectRadixOption(user, within(drawer).getByLabelText(/Loopback Listen Address/i), '::1');
    fireEvent.change(within(drawer).getByLabelText(/CDN \/ Public Host/i), {
      target: { value: 'cf-edge.example.com' },
    });
    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));
    await user.click(screen.getByRole('button', { name: /Save & Apply/i }));

    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
    expect(updateSpy.mock.calls[0]![1].core_config).toMatchObject({
      security_mode: 'none',
      none_listen_addr: '::1',
      cdn_host: 'cf-edge.example.com',
    });
  });

  it('configures XHTTP Split in explicit and managed cluster node modes with validation', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(makeManagedSnapshot());
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      config_mode: 'managed',
      core_type: 'xray',
      core_config: {},
      node: makeNode(),
      rendered_hash: '33445566',
    });

    const primaryNode = makeNode({ id: 1, name: 'edge-eu-01' });
    const downloadNode = makeNode({
      id: 2,
      name: 'dl-cdn-de-02',
      public_domain: 'dl-de.example.com',
      public_ipv4: '198.51.100.22',
    });

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench
        nodeId={1}
        node={primaryNode}
        nodes={[primaryNode, downloadNode]}
        agentAddr="10.250.0.11:9223"
      />,
    );
    render(wrapper);

    await user.click(await screen.findByTestId('xray-inbound-edit-primary'));
    const drawer = await screen.findByTestId('xray-inbound-drawer-form');

    const splitSwitch = within(drawer).getByRole('switch', { name: /Enable XHTTP Split/i });
    await user.click(splitSwitch);
    expect(within(drawer).getByTestId('xray-split-download-panel')).toBeInTheDocument();

    // Missing explicit address blocks applying
    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));
    expect(await within(drawer).findByText(/Download Address is required/i)).toBeInTheDocument();
    expect(updateSpy).not.toHaveBeenCalled();

    // Fill explicit endpoint + REALITY toggle
    fireEvent.change(within(drawer).getByLabelText(/Download Address/i), {
      target: { value: 'dl-cdn.example.com' },
    });
    await user.click(within(drawer).getByTestId('split-alpn-h2'));
    await selectRadixOption(user, within(drawer).getByLabelText(/Download Security/i), 'reality');
    expect(within(drawer).getByLabelText(/Download REALITY Public Key/i)).toBeInTheDocument();
    expect(within(drawer).queryByTestId('split-alpn-h2')).not.toBeInTheDocument();

    // Switch to managed cluster node mode and validate missing node_id
    await selectRadixOption(user, within(drawer).getByLabelText(/Split download target source/i), 'node');
    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));
    expect(await within(drawer).findByText(/Select a target cluster node/i)).toBeInTheDocument();

    await selectRadixOption(user, within(drawer).getByLabelText(/Download Node/i), '2');
    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));
    await user.click(screen.getByRole('button', { name: /Save & Apply/i }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));

    expect(updateSpy.mock.calls[0]![1].core_config).toMatchObject({
      xhttp_download: {
        enabled: true,
        target_mode: 'node',
        node_id: 2,
      },
    });
  });

  it('hides XHTTP Split and clears xhttp_download when switching transport away from XHTTP', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeManagedSnapshot({
        core_config: {
          client_transport: 'xhttp',
          reality_mode: 'self_steal',
          xhttp_download: { enabled: true, target_mode: 'node', node_id: 2 },
        },
      }),
    );
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      config_mode: 'managed',
      core_type: 'xray',
      core_config: {},
      node: makeNode(),
      rendered_hash: '44556677',
    });

    const primaryNode = makeNode({ id: 1, name: 'edge-eu-01' });
    const downloadNode = makeNode({
      id: 2,
      name: 'dl-cdn-de-02',
      public_domain: 'dl-de.example.com',
      public_ipv4: '198.51.100.22',
    });

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench
        nodeId={1}
        node={primaryNode}
        nodes={[primaryNode, downloadNode]}
        agentAddr="10.250.0.11:9223"
      />,
    );
    render(wrapper);

    await user.click(await screen.findByTestId('xray-inbound-edit-primary'));
    const drawer = await screen.findByTestId('xray-inbound-drawer-form');
    await selectRadixOption(user, within(drawer).getByLabelText(/Client Transport/i), 'ws');
    expect(within(drawer).queryByRole('switch', { name: /Enable XHTTP Split/i })).not.toBeInTheDocument();
    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));

    await user.click(screen.getByRole('button', { name: /Save & Apply/i }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
    expect(updateSpy.mock.calls[0]![1].core_config).not.toHaveProperty('xhttp_download');
    expect(updateSpy.mock.calls[0]![1].core_config).toMatchObject({ client_transport: 'ws' });
  });

  it('opens tabbed Preview dialog across config.json and subscription formats, supports Reveal Secrets, and shows empty-endpoints warning', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(makeManagedSnapshot());
    const previewSpy = vi
      .spyOn(nodesApi, 'previewConfig')
      .mockResolvedValueOnce({
        node_id: 1,
        core_type: 'xray',
        config_mode: 'managed',
        core_config: { client_transport: 'xhttp', security_mode: 'tls' },
        rendered_config: '{\n  "security": "tls",\n  "privateKey": "[REDACTED]"\n}',
        rendered_hash: 'abcdef1234567890',
        structural_hash: 'abcdef1234567890',
        config_format: 'json',
        secrets_masked: true,
        subscription_previews: {
          vless:
            'vless://00000000-0000-4000-8000-000000000001@edge.example.com:443?security=tls&type=xhttp#Sample',
          clash: 'proxies:\n  - name: "Sample"\n    type: vless\n    tls: true',
          singbox: '{\n  "outbounds": [{"type": "vless", "tls": {"enabled": true}}]\n}',
          xray: '{\n  "outbounds": [{"protocol": "vless", "streamSettings": {"security": "tls"}}]\n}',
          endpoints_count: 1,
          synthetic: true,
        },
      })
      .mockResolvedValueOnce({
        node_id: 1,
        core_type: 'xray',
        config_mode: 'managed',
        core_config: { client_transport: 'xhttp', security_mode: 'tls' },
        rendered_config: '{\n  "security": "tls",\n  "privateKey": "unmasked-secret-sample"\n}',
        rendered_hash: 'abcdef1234567890',
        structural_hash: 'abcdef1234567890',
        config_format: 'json',
        secrets_masked: false,
        subscription_previews: {
          vless: '',
          clash: '',
          singbox: '',
          xray: '',
          endpoints_count: 0,
          synthetic: false,
        },
      });

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench nodeId={1} node={makeNode()} agentAddr="10.250.0.11:9223" />,
    );
    render(wrapper);

    await user.click(await screen.findByTestId('workbench-preview-btn'));
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(previewSpy).toHaveBeenCalledTimes(1));

    const previewView = within(dialog).getByTestId('node-config-preview-view');
    expect(within(previewView).getByTestId('node-config-preview-code')).toHaveTextContent('[REDACTED]');

    // Switch through VLESS -> Clash -> Sing-box -> Xray JSON
    await user.click(within(previewView).getByRole('tab', { name: 'VLESS' }));
    expect(within(previewView).getByText('Sample chain')).toBeInTheDocument();
    expect(within(previewView).getByText('1 endpoint(s)')).toBeInTheDocument();
    expect(within(previewView).getByTestId('node-config-preview-code')).toHaveTextContent(
      'edge.example.com:443?security=tls',
    );

    await user.click(within(previewView).getByRole('tab', { name: 'Clash' }));
    expect(within(previewView).getByTestId('node-config-preview-code')).toHaveTextContent('tls: true');

    await user.click(within(previewView).getByRole('tab', { name: 'Sing-box' }));
    expect(within(previewView).getByTestId('node-config-preview-code')).toHaveTextContent('"outbounds"');

    await user.click(within(previewView).getByRole('tab', { name: 'Xray JSON' }));
    expect(within(previewView).getByTestId('node-config-preview-code')).toHaveTextContent('"streamSettings"');

    // Back to config.json -> click Reveal Secrets re-fetches preview with reveal_secrets: true
    await user.click(within(previewView).getByRole('tab', { name: 'config.json' }));
    await user.click(within(previewView).getByRole('button', { name: 'Reveal Secrets' }));
    await waitFor(() => expect(previewSpy).toHaveBeenCalledTimes(2));
    expect(previewSpy.mock.calls[1]![1].reveal_secrets).toBe(true);
    await waitFor(() =>
      expect(within(previewView).getByTestId('node-config-preview-code')).toHaveTextContent(
        'unmasked-secret-sample',
      ),
    );

    // Second mock returned endpoints_count: 0 -> VLESS tab shows empty-state warning banner
    await user.click(within(previewView).getByRole('tab', { name: 'VLESS' }));
    expect(within(previewView).getByText(/No subscription endpoints emitted/i)).toBeInTheDocument();
  });
});
