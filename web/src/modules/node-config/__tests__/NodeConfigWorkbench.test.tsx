import { beforeEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Schemas } from '@/api/types';
import { hasDirtyGuardForNode } from '@/modules/live';
import {
  HAProxyActiveRoutesTable,
  NodeConfigWorkbench,
  computeActiveHAProxyRoutes,
  stableJson,
} from '@/modules/node-config';
import { nodesApi } from '@/modules/nodes';
import { selectRadixOption } from '@/test/testUtils';
import { SAMPLE_CORES, makeNode, renderWithProviders } from '@/test/nodeTestHelpers';

function makeSnapshot(
  overrides: Partial<Schemas['NodeConfigSnapshotDTO']> = {},
): Schemas['NodeConfigSnapshotDTO'] {
  return {
    node_id: 1,
    core_type: 'xray',
    config_mode: 'template',
    config_template: '{"inbounds":[{"port":8443,"privateKey":"[REDACTED]"}]}',
    core_config: { client_transport: 'xhttp' },
    rendered_config: '{\n  "port": 8443,\n  "privateKey": "[REDACTED]",\n  "path": "/wg-xhttp-v2"\n}',
    rendered_hash: 'e4b2c109deadbeef',
    deployed_config: '{\n  "port": 8443,\n  "privateKey": "[REDACTED]",\n  "path": "/wg-xhttp-v1"\n}',
    deployed_hash: 'a91f0c4ecafebabe',
    in_sync: false,
    secrets_masked: true,
    ...overrides,
  };
}

describe('NodeConfigWorkbench', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: SAMPLE_CORES });
  });

  it('renders syntax-highlighted editor, conditional Reveal Secrets button, and reveals secrets with toast warning', async () => {
    const user = userEvent.setup({ delay: null });
    const getConfigSpy = vi
      .spyOn(nodesApi, 'getConfig')
      .mockResolvedValueOnce(makeSnapshot())
      .mockResolvedValueOnce(
        makeSnapshot({
          secrets_masked: false,
          config_template: '{"inbounds":[{"port":8443,"privateKey":"example-unmasked-key"}]}',
          rendered_config: '{\n  "port": 8443,\n  "privateKey": "example-unmasked-key"\n}',
        }),
      );

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    expect(await screen.findByTestId('config-code-highlight')).toHaveTextContent('[REDACTED]');

    await user.click(screen.getByRole('button', { name: 'Reveal Secrets' }));
    await waitFor(() =>
      expect(getConfigSpy).toHaveBeenCalledWith(
        1,
        true,
        expect.objectContaining({ signal: expect.any(AbortSignal) }),
      ),
    );
    expect(await screen.findByText(/Secrets revealed for this session/i)).toBeInTheDocument();
  });

  it('enforces 256 KiB byte budget on config_template via toast before calling API', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({ secrets_masked: false, config_template: '{"inbounds":[]}' }),
    );
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig');

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    const textarea = (await screen.findByLabelText(/Template/i)) as HTMLTextAreaElement;
    const huge = `{"pad":"${'x'.repeat(262_200)}"}`;
    fireEvent.change(textarea, { target: { value: huge } });

    await user.click(screen.getByRole('button', { name: /Apply Now/i }));
    expect(await screen.findByText(/Size limit exceeded/i)).toBeInTheDocument();
    expect(updateSpy).not.toHaveBeenCalled();
  });

  it('surfaces warning toast with Retry Sync (no success toast) when PUT /config returns 200 applied:false', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        secrets_masked: false,
        config_template: '{"inbounds":[{"port":8443,"privateKey":"unmasked-test-key"}]}',
      }),
    );
    vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: false,
      apply_error: 'agent connection refused on 10.250.0.11:9223',
      config_mode: 'template',
      core_type: 'xray',
      core_config: { client_transport: 'xhttp' },
      node: makeNode(),
      rendered_hash: 'e4b2c109deadbeef',
    });
    const syncSpy = vi.spyOn(nodesApi, 'sync').mockResolvedValue({
      ok: true,
      node_id: 1,
      config_hash: 'e4b2c109deadbeef',
    });

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: /Apply Now/i }));

    expect(await screen.findByText(/agent connection refused/i)).toBeInTheDocument();
    expect(screen.queryByText(/Configuration saved & applied/i)).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Retry Sync' }));
    await waitFor(() => expect(syncSpy).toHaveBeenCalledWith(1));
  });

  it('protects dirty draft from remote node_status SSE updates without clobbering buffer', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(makeSnapshot());

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    const textarea = await screen.findByLabelText(/Template/i);
    await user.type(textarea, ' // local edit');

    act(() => {
      hasDirtyGuardForNode(1);
    });

    expect(await screen.findByText(/Node status updated on the control plane/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reload Latest' })).toBeInTheDocument();
    expect(textarea).toHaveValue('{"inbounds":[{"port":8443,"privateKey":"[REDACTED]"}]} // local edit');
  });

  it('sends dry_run_agent: true inside validateConfig JSON body', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(makeSnapshot({ config_mode: 'managed' }));
    const validateSpy = vi.spyOn(nodesApi, 'validateConfig').mockResolvedValue({
      valid: true,
      agent_checked: true,
      agent_valid: true,
      config_mode: 'managed',
      core_type: 'xray',
    });

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: 'Test on Agent' }));
    await waitFor(() => expect(validateSpy).toHaveBeenCalledTimes(1));
    expect(validateSpy).toHaveBeenCalledWith(
      1,
      expect.objectContaining({
        core_type: 'xray',
        config_mode: 'managed',
        dry_run_agent: true,
      }),
      true,
    );
    expect(await screen.findByText('Validation passed')).toBeInTheDocument();
  });

  it('renders Builder -> Raw live preview sync and omits legacy Template option on managed nodes', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        core_type: 'xray',
        config_mode: 'managed',
        config_template: '',
        core_config: { client_transport: 'xhttp', reality_mode: 'self_steal' },
        rendered_config: '{\n  "initial": true\n}',
      }),
    );
    const previewSpy = vi.spyOn(nodesApi, 'previewConfig').mockResolvedValue({
      node_id: 1,
      core_type: 'xray',
      config_mode: 'managed',
      core_config: { client_transport: 'vision', reality_mode: 'self_steal' },
      rendered_config: '{\n  "previewed": "vision"\n}',
      rendered_hash: '11223344',
      structural_hash: '11223344',
      config_format: 'json',
      secrets_masked: false,
    });

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    expect(await screen.findByRole('radio', { name: 'Builder' })).toHaveAttribute('aria-checked', 'true');
    expect(screen.queryByRole('radio', { name: /Template/i })).not.toBeInTheDocument();
    expect(screen.getByTestId('workbench-preview-btn')).toBeInTheDocument();

    // Edit Primary inbound via drawer -> switching to Raw silently renders live preview into the Raw editor
    await user.click(await screen.findByTestId('xray-inbound-edit-primary'));
    const drawer = await screen.findByTestId('xray-inbound-drawer-form');
    await selectRadixOption(user, within(drawer).getByLabelText(/Client Transport/i), 'vision');
    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));
    expect(screen.getByText('Unsaved Draft')).toBeInTheDocument();

    await user.click(screen.getByRole('radio', { name: 'Raw' }));
    await waitFor(() => expect(previewSpy).toHaveBeenCalledTimes(1));
    expect(await screen.findByLabelText('Raw')).toHaveValue('{\n  "previewed": "vision"\n}');
    expect(screen.queryByTestId('workbench-preview-btn')).not.toBeInTheDocument();
  });

  it('confirms core driver switch on Apply Now and clears incompatible core_config keys (xray -> haproxy & haproxy -> xray)', async () => {
    const user = userEvent.setup({ delay: null });
    const coresWithDefaults: Schemas['CoreSpecDTO'][] = [
      SAMPLE_CORES[0]!,
      {
        ...SAMPLE_CORES[1]!,
        default_config: { sni_routing_mode: 'auto', bind_ipv4: true },
      },
    ];
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: coresWithDefaults });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        core_type: 'xray',
        config_mode: 'managed',
        config_template: '',
        core_config: { client_transport: 'xhttp', reality_mode: 'self_steal' },
      }),
    );
    const switchCoreSpy = vi.spyOn(nodesApi, 'switchCore').mockResolvedValue({
      ok: true,
      node_id: 1,
      previous_core_type: 'xray',
      core_type: 'haproxy',
      stopped_previous: true,
      active: true,
      installed_cores: [],
      node: makeNode({ core_type: 'haproxy' }),
    });
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      config_mode: 'managed',
      core_type: 'haproxy',
      core_config: { sni_routing_mode: 'auto', bind_ipv4: true },
      node: makeNode({ core_type: 'haproxy' }),
      rendered_hash: '55667788',
    });

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench
        nodeId={1}
        node={makeNode()}
        initialDriver="haproxy"
        agentAddr="10.250.0.11:9223"
      />,
    );
    const { unmount } = render(wrapper);

    await user.click(await screen.findByRole('button', { name: /Apply Now/i }));
    const confirmDialog = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog).getByRole('button', { name: /Switch & Apply/i }));

    await waitFor(() => expect(switchCoreSpy).toHaveBeenCalledWith(1, 'haproxy'));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
    const firstPayload = updateSpy.mock.calls[0]![1];
    expect(firstPayload.core_type).toBe('haproxy');
    expect(firstPayload.core_config).toEqual({ sni_routing_mode: 'auto', bind_ipv4: true });
    expect(firstPayload.core_config).not.toHaveProperty('client_transport');
    expect(firstPayload.core_config).not.toHaveProperty('reality_mode');
    unmount();

    // Reverse direction: haproxy -> xray
    switchCoreSpy.mockClear();
    updateSpy.mockClear();
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        core_type: 'haproxy',
        config_mode: 'managed',
        core_config: { sni_routing_mode: 'always', bind_ipv4: false },
      }),
    );
    switchCoreSpy.mockResolvedValue({
      ok: true,
      node_id: 1,
      previous_core_type: 'haproxy',
      core_type: 'xray',
      stopped_previous: true,
      active: true,
      installed_cores: [],
      node: makeNode({ core_type: 'xray' }),
    });
    updateSpy.mockResolvedValue({
      applied: true,
      config_mode: 'managed',
      core_type: 'xray',
      core_config: { client_transport: 'xhttp' },
      node: makeNode({ core_type: 'xray' }),
      rendered_hash: '99aabbcc',
    });

    render(
      renderWithProviders(
        <NodeConfigWorkbench
          nodeId={1}
          node={makeNode({ core_type: 'haproxy' })}
          initialDriver="xray"
          agentAddr="10.250.0.11:9223"
        />,
      ).wrapper,
    );

    await user.click(await screen.findByRole('button', { name: /Apply Now/i }));
    const confirmDialog2 = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog2).getByRole('button', { name: /Switch & Apply/i }));

    await waitFor(() => expect(switchCoreSpy).toHaveBeenCalledWith(1, 'xray'));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
    const payload = updateSpy.mock.calls[0]![1];
    expect(payload.core_type).toBe('xray');
    expect(payload.core_config).toEqual({ client_transport: 'xhttp' });
    expect(payload.core_config).not.toHaveProperty('sni_routing_mode');
    expect(payload.core_config).not.toHaveProperty('bind_ipv4');
  });

  it('blocks Validate and Apply Now with toast when raw buffer is cleared and restores cleanly once refilled', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        config_mode: 'raw',
        config_template: '{"inbounds":[{"tag":"api-candidate"}]}',
        rendered_config: '{\n  "inbounds": [{"tag": "api-candidate"}]\n}',
        deployed_config: '{\n  "inbounds": [{"tag": "api-deployed"}]\n}',
        secrets_masked: false,
      }),
    );
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      config_mode: 'raw',
      core_type: 'xray',
      core_config: {},
      node: makeNode(),
      rendered_hash: '11223344',
    });
    const validateSpy = vi.spyOn(nodesApi, 'validateConfig');

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    const textarea = (await screen.findByLabelText('Raw')) as HTMLTextAreaElement;
    expect(textarea).toHaveValue('{"inbounds":[{"tag":"api-candidate"}]}');

    await user.clear(textarea);
    expect(textarea).toHaveValue('');
    expect(screen.getByTestId('node-core-json-status')).toHaveAttribute('aria-label', 'Invalid JSON');

    await user.click(screen.getByRole('button', { name: 'Test on Agent' }));
    expect(await screen.findByText('Empty configuration')).toBeInTheDocument();
    expect(validateSpy).not.toHaveBeenCalled();

    await user.click(screen.getByRole('button', { name: /Apply Now/i }));
    expect(updateSpy).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Reset to Defaults' })).toBeEnabled();

    fireEvent.change(textarea, { target: { value: '{"inbounds":[{"tag":"fresh-candidate"}]}' } });
    expect(screen.getByTestId('node-core-json-status')).toHaveAttribute('aria-label', 'Valid JSON');

    await user.click(screen.getByRole('button', { name: /Apply Now/i }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
  });

  it('opens Diff modal with zero add/del lines when compact rendered JSON matches pretty-printed deployed config', async () => {
    const user = userEvent.setup({ delay: null });
    const deployedPretty =
      '{\n  "api": {\n    "tag": "api"\n  },\n  "inbounds": [\n    {\n      "port": 8443\n    }\n  ]\n}';
    const renderedCompact = '{"api":{"tag":"api"},"inbounds":[{"port":8443}]}';

    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        config_mode: 'managed',
        config_template: '',
        rendered_config: renderedCompact,
        rendered_hash: 'd13fea4a00000000',
        deployed_config: deployedPretty,
        deployed_hash: 'd13fea4a00000000',
        in_sync: true,
      }),
    );

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByTestId('workbench-diff-btn'));
    const diffDialog = await screen.findByRole('dialog');
    expect(diffDialog.querySelectorAll('[data-diff-type="add"]')).toHaveLength(0);
    expect(diffDialog.querySelectorAll('[data-diff-type="del"]')).toHaveLength(0);
  });

  it('blocks Validate and Apply Now on masked haproxy raw config until Reveal Secrets is clicked (H-01)', async () => {
    const user = userEvent.setup({ delay: null });
    const getConfigSpy = vi
      .spyOn(nodesApi, 'getConfig')
      .mockResolvedValueOnce(
        makeSnapshot({
          core_type: 'haproxy',
          config_mode: 'raw',
          config_template: '[REDACTED]',
          rendered_config: '[REDACTED]',
          deployed_config: '[REDACTED]',
          secrets_masked: true,
        }),
      )
      .mockResolvedValueOnce(
        makeSnapshot({
          core_type: 'haproxy',
          config_mode: 'raw',
          config_template: 'frontend wg_in\n  bind *:443\n  default_backend wg_out\n',
          rendered_config: 'frontend wg_in\n  bind *:443\n  default_backend wg_out\n',
          deployed_config: 'frontend wg_in\n  bind *:443\n  default_backend wg_out\n',
          secrets_masked: false,
        }),
      );
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      config_mode: 'raw',
      core_type: 'haproxy',
      core_config: {},
      node: makeNode({ core_type: 'haproxy' }),
      rendered_hash: 'aa11bb22',
    });
    const validateSpy = vi.spyOn(nodesApi, 'validateConfig');

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: 'Test on Agent' }));
    expect(await screen.findByText('Secrets are masked')).toBeInTheDocument();
    expect(validateSpy).not.toHaveBeenCalled();

    await user.click(screen.getByRole('button', { name: /Apply Now/i }));
    expect(updateSpy).not.toHaveBeenCalled();

    await user.click(screen.getAllByRole('button', { name: 'Reveal Secrets' })[0]!);
    await waitFor(() =>
      expect(getConfigSpy).toHaveBeenCalledWith(
        1,
        true,
        expect.objectContaining({ signal: expect.any(AbortSignal) }),
      ),
    );

    expect(await screen.findByLabelText('Raw')).toHaveValue(
      'frontend wg_in\n  bind *:443\n  default_backend wg_out\n',
    );

    await user.click(screen.getByRole('button', { name: /Apply Now/i }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
    expect(updateSpy).toHaveBeenCalledWith(
      1,
      expect.objectContaining({
        config_mode: 'raw',
        core_type: 'haproxy',
        config_template: 'frontend wg_in\n  bind *:443\n  default_backend wg_out\n',
        apply: true,
      }),
    );
  });

  it('blocks saving masked xray template until Reveal Secrets and preserves unmasked key (H-01)', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig')
      .mockResolvedValueOnce(
        makeSnapshot({
          core_type: 'xray',
          config_mode: 'template',
          config_template: '{"inbounds":[{"port":8443,"privateKey":"[REDACTED]"}]}',
          secrets_masked: true,
        }),
      )
      .mockResolvedValueOnce(
        makeSnapshot({
          core_type: 'xray',
          config_mode: 'template',
          config_template: '{"inbounds":[{"port":8443,"privateKey":"real-x25519-test-key"}]}',
          rendered_config: '{"inbounds":[{"port":8443,"privateKey":"real-x25519-test-key"}]}',
          secrets_masked: false,
        }),
      );
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      config_mode: 'template',
      core_type: 'xray',
      core_config: { client_transport: 'xhttp' },
      node: makeNode(),
      rendered_hash: 'cc33dd44',
    });

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: /Apply Now/i }));
    expect(await screen.findByText('Secrets are masked')).toBeInTheDocument();
    expect(updateSpy).not.toHaveBeenCalled();

    await user.click(screen.getAllByRole('button', { name: 'Reveal Secrets' })[0]!);
    await waitFor(() =>
      expect(screen.getByLabelText(/Template/i)).toHaveValue(
        '{"inbounds":[{"port":8443,"privateKey":"real-x25519-test-key"}]}',
      ),
    );

    await user.click(screen.getByRole('button', { name: /Apply Now/i }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
    expect(updateSpy).toHaveBeenCalledWith(
      1,
      expect.objectContaining({
        config_mode: 'template',
        config_template: '{"inbounds":[{"port":8443,"privateKey":"real-x25519-test-key"}]}',
      }),
    );
  });

  it('allows authoring new raw config from managed mode without [REDACTED] and blocks literal [REDACTED] (H-01)', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        config_mode: 'managed',
        config_template: '',
        rendered_config: '',
        secrets_masked: true,
      }),
    );
    vi.spyOn(nodesApi, 'previewConfig').mockResolvedValue({
      node_id: 1,
      core_type: 'xray',
      config_mode: 'managed',
      core_config: { client_transport: 'xhttp' },
      rendered_config: '{}',
      rendered_hash: '12345678',
      structural_hash: '12345678',
      config_format: 'json',
      secrets_masked: false,
    });
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      config_mode: 'raw',
      core_type: 'xray',
      core_config: { client_transport: 'xhttp' },
      node: makeNode(),
      rendered_hash: 'ee55ff66',
    });

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByRole('radio', { name: 'Raw' }));
    const editor = await screen.findByLabelText('Raw');

    // Literal [REDACTED] is rejected via toast without calling API
    fireEvent.change(editor, { target: { value: '{"privateKey":"[REDACTED]"}' } });
    await user.click(screen.getByRole('button', { name: /Apply Now/i }));
    expect(await screen.findByText('Secrets are masked')).toBeInTheDocument();
    expect(updateSpy).not.toHaveBeenCalled();

    // Replacing [REDACTED] allows saving cleanly
    fireEvent.change(editor, { target: { value: '{"log":{"loglevel":"info"}}' } });
    await user.click(screen.getByRole('button', { name: /Apply Now/i }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
  });

  it('validates object, string_array, and integer fields in GenericCoreFieldsSection without coercing 1e3 or decimals (M-01)', async () => {
    const user = userEvent.setup({ delay: null });
    const customCore: Schemas['CoreSpecDTO'] = {
      type: 'customcore',
      display_name: 'Custom Core',
      config_format: 'json',
      template_format: 'json',
      default_config: { log_level: 'warn', enable_dns: true, grpc_window: 1024 },
      capabilities: {
        supports_client_termination: true,
        supports_graceful_reload: true,
        supports_l4_passthrough: false,
        supports_live_user_sync: false,
        supports_raw_template: true,
        supports_traffic_stats: false,
      },
      fields: [
        {
          name: 'log_level',
          label: 'Log Level',
          type: 'string',
          default: 'warn',
          options: [
            { label: 'warn', value: 'warn' },
            { label: 'info', value: 'info' },
          ],
        },
        { name: 'enable_dns', label: 'Enable DNS', type: 'boolean', default: true },
        { name: 'sockopt', label: 'Socket Options', type: 'object' },
        { name: 'short_ids', label: 'Extra Short IDs', type: 'string_array' },
        { name: 'grpc_window', label: 'gRPC Window', type: 'integer', default: 1024 },
      ],
    };

    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: [...SAMPLE_CORES, customCore] });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        core_type: 'customcore',
        config_mode: 'managed',
        config_template: '',
        core_config: {
          log_level: 'warn',
          enable_dns: true,
          grpc_window: 1024,
          sockopt: { accept_proxy_protocol: false },
        },
      }),
    );
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      config_mode: 'managed',
      core_type: 'customcore',
      core_config: {
        log_level: 'info',
        enable_dns: true,
        grpc_window: 2048,
        sockopt: { accept_proxy_protocol: true },
        short_ids: ['a1b2', 'deadbeef'],
      },
      node: makeNode({ core_type: 'customcore' }),
      rendered_hash: 'ff00ee11',
    });

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    expect(await screen.findByText('Core Configuration Fields')).toBeInTheDocument();
    expect(stableJson({ a: { x: 1, y: 2 } })).not.toEqual(stableJson({ a: { x: 1, y: 3 } }));

    // Object JSON validation
    const sockoptInput = screen.getByLabelText('Socket Options');
    fireEvent.change(sockoptInput, { target: { value: '{invalid' } });
    expect(await screen.findByText(/Invalid JSON object syntax/i)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /Apply Now/i }));
    expect(updateSpy).not.toHaveBeenCalled();

    fireEvent.change(sockoptInput, { target: { value: '[1, 2]' } });
    expect(await screen.findByText(/Must be a valid JSON object/i)).toBeInTheDocument();

    fireEvent.change(sockoptInput, { target: { value: '{"accept_proxy_protocol":true}' } });

    // Integer strict validation (1e3, 1.5, empty)
    const intInput = screen.getByLabelText(/gRPC Window/i);
    fireEvent.change(intInput, { target: { value: '1e3' } });
    expect(intInput).toHaveValue('1e3');
    await user.click(screen.getByRole('button', { name: /Apply Now/i }));
    expect(updateSpy).not.toHaveBeenCalled();

    fireEvent.change(intInput, { target: { value: '1.5' } });
    await user.click(screen.getByRole('button', { name: /Apply Now/i }));
    expect(updateSpy).not.toHaveBeenCalled();

    fireEvent.change(intInput, { target: { value: '' } });
    expect(screen.getByText(/gRPC Window must be a whole integer/i)).toBeInTheDocument();
    fireEvent.change(intInput, { target: { value: '2048' } });

    // String array entry + select change
    const shortIdsInput = screen.getByLabelText('Extra Short IDs');
    await user.type(shortIdsInput, 'a1b2, deadbeef');
    await selectRadixOption(user, screen.getByLabelText('Log Level'), 'info');

    await user.click(screen.getByRole('button', { name: /Apply Now/i }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
    expect(updateSpy).toHaveBeenCalledWith(
      1,
      expect.objectContaining({
        core_type: 'customcore',
        core_config: expect.objectContaining({
          log_level: 'info',
          grpc_window: 2048,
          sockopt: { accept_proxy_protocol: true },
          short_ids: ['a1b2', 'deadbeef'],
        }),
      }),
    );
  });

  it('supports specialized Xray form without Chrome warning banner: inline REALITY keygen + Apply keys to node & Sniffing chips', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        config_mode: 'managed',
        config_template: '',
        core_config: { client_transport: 'xhttp' },
      }),
    );
    const keygenSpy = vi.spyOn(nodesApi, 'realityKeygen').mockResolvedValue({
      private_key: 'example-private-key-inline-001',
      public_key: 'example-public-key-inline-0001',
      short_id: 'cafebabe',
    });
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue(
      makeNode({
        reality_public_key: 'example-public-key-inline-0001',
        reality_short_id: 'cafebabe',
      }),
    );
    const detailSpy = vi.spyOn(nodesApi, 'detail');

    const { wrapper, queryClient } = renderWithProviders(
      <NodeConfigWorkbench nodeId={1} node={makeNode()} agentAddr="10.250.0.11:9223" />,
    );
    queryClient.setDefaultOptions({ queries: { retry: false, gcTime: 60_000 } });
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');
    queryClient.setQueryData(['nodes', 'detail', 1], {
      node: makeNode(),
      chains: [],
      dns_provider: null,
      latest_ip_checks: [],
      latest_metrics: null,
      mtls_cert: {
        status: 'valid',
        subject_cn: 'core-de-02',
        serial: '01',
        not_before: '',
        not_after: '',
        days_left: 90,
      },
      xray_status: {
        xray_up: true,
        active_users: 0,
        last_config_hash: '',
        last_error: '',
        last_seen_at: null,
        last_xray_version: '25.1.1',
      },
    });
    render(wrapper);

    // Selecting chrome fingerprint must NOT show hardcoded DPI/SNI warning banner
    await selectRadixOption(user, await screen.findByLabelText(/uTLS Fingerprint/i), 'chrome');
    expect(screen.queryByText(/Chrome fingerprint DPI/i)).not.toBeInTheDocument();

    // One-click REALITY keypair generation immediately saves keys to node, syncs cache without refetching detail, and fills public key + short ID
    await user.click(screen.getByRole('button', { name: 'Generate REALITY Keypair' }));
    await waitFor(() => expect(keygenSpy).toHaveBeenCalledTimes(1));
    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(1, {
        reality_private_key: 'example-private-key-inline-001',
        reality_public_key: 'example-public-key-inline-0001',
        reality_short_id: 'cafebabe',
      }),
    );
    expect(screen.getByTestId('xray-reality-public-key')).toHaveAttribute(
      'title',
      'example-public-key-inline-0001',
    );
    expect((screen.getByLabelText(/Default Short IDs/i) as HTMLInputElement).value).toBe('cafebabe');
    expect(
      (queryClient.getQueryData(['nodes', 'detail', 1]) as { node: { reality_short_id: string } }).node
        .reality_short_id,
    ).toBe('cafebabe');
    expect(detailSpy).not.toHaveBeenCalled();
    expect(invalidateSpy).toHaveBeenCalledTimes(2);
    expect(invalidateSpy).toHaveBeenCalledWith({
      queryKey: ['nodes', 'config', 1],
    });
    expect(invalidateSpy).toHaveBeenCalledWith({
      queryKey: ['cluster', 'pending'],
    });
    expect(invalidateSpy).not.toHaveBeenCalledWith({
      queryKey: ['nodes', 'detail', 1],
    });
    expect(screen.queryByRole('button', { name: /Apply keys to node/i })).not.toBeInTheDocument();

    const tlsChip = screen.getByLabelText('tls');
    await user.click(tlsChip);
    expect(tlsChip).toBeChecked();
  });

  it('supports specialized HAProxy form mutual-off bind warning and HAProxyActiveRoutesTable derivation', async () => {
    const user = userEvent.setup({ delay: null });
    const haproxyNode = makeNode({
      id: 2,
      name: 'edge-ha-01',
      core_type: 'haproxy',
      public_ipv4: '192.0.2.10',
    });
    const exitNode = makeNode({
      id: 3,
      name: 'core-de-02',
      core_type: 'xray',
      reality_sni: 'cdn.example.com',
      public_ipv4: '198.51.100.42',
    });
    const chain: Schemas['ChainDTO'] = {
      id: 20,
      name: 'eu-xhttp',
      label: 'EU XHTTP',
      enabled: true,
      egress_mode: 'direct',
      entry_port: 443,
      gateway_id: null,
      hops: [
        {
          id: 1,
          hop_order: 0,
          kind: 'node',
          node_id: 2,
          node_name: 'edge-ha-01',
          gateway_id: null,
          gateway_name: '',
          transit_family: 'wg0',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
        {
          id: 2,
          hop_order: 1,
          kind: 'node',
          node_id: 3,
          node_name: 'core-de-02',
          gateway_id: null,
          gateway_name: '',
          transit_family: 'wg0',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
      ],
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    };

    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        node_id: 2,
        core_type: 'haproxy',
        config_mode: 'managed',
        config_template: '',
        core_config: { bind_ipv4: true, bind_ipv6: true, default_listen_port: 443 },
        rendered_config: 'frontend sni_in_443\n  bind 192.0.2.10:443\n',
        deployed_config: 'frontend sni_in_443\n  bind 192.0.2.10:443\n',
        in_sync: true,
      }),
    );

    const routes = computeActiveHAProxyRoutes({
      nodeId: 2,
      chains: [chain],
      defaultListenPort: 443,
      nodes: [haproxyNode, exitNode],
    });
    const { unmount } = render(renderWithProviders(<HAProxyActiveRoutesTable routes={routes} />).wrapper);
    const routesTable = screen.getByTestId('haproxy-active-routes-table');
    expect(within(routesTable).getByText('cdn.example.com')).toBeInTheDocument();
    expect(within(routesTable).getByText(':443')).toBeInTheDocument();
    expect(within(routesTable).getByText('core-de-02')).toBeInTheDocument();
    expect(within(routesTable).getByRole('link', { name: 'EU XHTTP' })).toHaveAttribute('href', '/chains/20');
    unmount();

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench nodeId={2} node={haproxyNode} agentAddr="10.250.0.10:9223" />,
    );
    render(wrapper);

    await user.click(await screen.findByLabelText(/Bind IPv4/i));
    await user.click(screen.getByLabelText(/Bind IPv6/i));
    expect(
      await screen.findByText(/At least one of IPv4 or IPv6 bind must remain enabled/i),
    ).toBeInTheDocument();
  });

  it('supports Format button and icon-only JSON syntax status indicator in Raw mode', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        config_mode: 'raw',
        config_template: '{"client_transport":"vision","xhttp_mode":"auto"}',
        rendered_config: '{"client_transport":"vision","xhttp_mode":"auto"}',
        secrets_masked: false,
      }),
    );
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig');

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    const editor = await screen.findByLabelText('Raw');
    expect(screen.getByTestId('node-core-json-status')).toHaveAttribute('aria-label', 'Valid JSON');

    await user.click(screen.getByRole('button', { name: 'Format' }));
    expect(editor).toHaveValue('{\n  "client_transport": "vision",\n  "xhttp_mode": "auto"\n}');

    fireEvent.change(editor, { target: { value: '{"client_transport":' } });
    expect(screen.getByTestId('node-core-json-status')).not.toHaveAttribute('aria-label', 'Valid JSON');

    await user.click(screen.getByRole('button', { name: /Apply Now/i }));
    expect(await screen.findByText('Invalid JSON')).toBeInTheDocument();
    expect(updateSpy).not.toHaveBeenCalled();
  });

  it('humanizes Go validation errors into toast without raw BAD_REQUEST pill', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        config_mode: 'raw',
        config_template: '{}',
        rendered_config: '{}',
        secrets_masked: false,
      }),
    );
    vi.spyOn(nodesApi, 'validateConfig').mockResolvedValue({
      valid: false,
      agent_checked: false,
      config_mode: 'raw',
      core_type: 'xray',
      errors: ['sync: node config validation failed: core: invalid raw config: missing inbounds array'],
    });

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: 'Test on Agent' }));

    expect(
      await screen.findByText('Raw Xray JSON config is missing the required "inbounds" array.'),
    ).toBeInTheDocument();
    expect(screen.queryByText('BAD_REQUEST')).not.toBeInTheDocument();
  });

  it('saves configuration with apply:false when clicking Save, showing pending toast and calling onSaveSuccess(false)', async () => {
    const user = userEvent.setup({ delay: null });
    const onSaveSuccess = vi.fn();
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        secrets_masked: false,
        config_template: '{"inbounds":[{"port":8443,"privateKey":"unmasked-test-key"}]}',
      }),
    );
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: false,
      config_mode: 'template',
      core_type: 'xray',
      core_config: { client_transport: 'xhttp' },
      node: makeNode(),
      rendered_hash: 'abcd1234deadbeef',
    });

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" onSaveSuccess={onSaveSuccess} />,
    );
    render(wrapper);

    await user.click(await screen.findByTestId('workbench-save-btn'));

    await waitFor(() => expect(updateSpy).toHaveBeenCalledWith(1, expect.objectContaining({ apply: false })));
    expect(await screen.findByText(/Configuration saved — awaiting Apply/i)).toBeInTheDocument();
    expect(screen.queryByText(/Configuration saved & applied/i)).not.toBeInTheDocument();
    expect(onSaveSuccess).toHaveBeenCalledWith(false);
  });

  it('shows Activate & Apply without deferred Save button during initial core setup', async () => {
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        core_type: 'none',
        config_mode: 'managed',
        config_template: '',
        rendered_config: '',
        rendered_hash: '',
        deployed_config: '',
        deployed_hash: '',
        core_config: {},
      }),
    );

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench
        nodeId={1}
        node={makeNode({ core_type: 'none', core_configured: false })}
        initialDriver="xray"
        agentAddr="10.250.0.11:9223"
      />,
    );
    render(wrapper);

    expect(await screen.findByRole('button', { name: 'Activate & Apply' })).toBeInTheDocument();
    expect(screen.queryByTestId('workbench-save-btn')).not.toBeInTheDocument();
  });

  it('does not mark workbench dirty or show sticky save bar when switching from Builder to Raw without editing', async () => {
    const user = userEvent.setup({ delay: null });
    const onDirtyChange = vi.fn();
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        core_type: 'xray',
        config_mode: 'managed',
        config_template: '',
        core_config: { client_transport: 'xhttp' },
        rendered_config: '{\n  "inbounds": []\n}',
        secrets_masked: false,
      }),
    );
    vi.spyOn(nodesApi, 'previewConfig').mockResolvedValue({
      node_id: 1,
      core_type: 'xray',
      config_mode: 'managed',
      core_config: { client_transport: 'xhttp' },
      rendered_config: '{\n  "inbounds": []\n}',
      rendered_hash: '11223344',
      structural_hash: '11223344',
      config_format: 'json',
      secrets_masked: false,
    });

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" onDirtyChange={onDirtyChange} />,
    );
    render(wrapper);

    await screen.findByRole('radio', { name: 'Builder' });
    await user.click(screen.getByRole('radio', { name: 'Raw' }));
    const editor = await screen.findByLabelText('Raw');

    expect(screen.queryByTestId('sticky-save-bar')).not.toBeInTheDocument();
    expect(onDirtyChange).not.toHaveBeenCalledWith(true);

    // Editing the buffer DOES mark dirty and reveals the sticky save bar.
    fireEvent.change(editor, { target: { value: '{\n  "log": {}\n}' } });
    expect(await screen.findByTestId('sticky-save-bar')).toBeInTheDocument();
    expect(onDirtyChange).toHaveBeenLastCalledWith(true);

    // Switching back to Builder clears the unused Raw override so Builder is clean.
    await user.click(screen.getByRole('radio', { name: 'Builder' }));
    await waitFor(() => {
      expect(screen.queryByTestId('sticky-save-bar')).not.toBeInTheDocument();
      expect(onDirtyChange).toHaveBeenLastCalledWith(false);
    });
  });

  it('ignores stale silent preview responses and preserves captured Raw baseline on undo', async () => {
    const user = userEvent.setup({ delay: null });
    const onDirtyChange = vi.fn();
    let resolvePreview!: (res: Awaited<ReturnType<typeof nodesApi.previewConfig>>) => void;
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        core_type: 'xray',
        config_mode: 'managed',
        config_template: '',
        core_config: { client_transport: 'xhttp' },
        rendered_config: '{\n  "inbounds": []\n}',
        secrets_masked: false,
      }),
    );
    vi.spyOn(nodesApi, 'previewConfig').mockImplementation(
      () =>
        new Promise((resolve) => {
          resolvePreview = resolve;
        }),
    );

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" onDirtyChange={onDirtyChange} />,
    );
    render(wrapper);

    await screen.findByRole('radio', { name: 'Builder' });
    await user.click(screen.getByRole('radio', { name: 'Raw' }));
    const editor = await screen.findByLabelText('Raw');

    // Type before silent preview resolves, then resolve the stale preview response.
    fireEvent.change(editor, { target: { value: '{\n  "edited": true\n}' } });
    expect(await screen.findByTestId('sticky-save-bar')).toBeInTheDocument();
    resolvePreview({
      node_id: 1,
      core_type: 'xray',
      config_mode: 'managed',
      core_config: { client_transport: 'xhttp' },
      rendered_config: '{\n  "stale": true\n}',
      rendered_hash: 'deadbeef',
      structural_hash: 'deadbeef',
      config_format: 'json',
      secrets_masked: false,
    });
    await waitFor(() => {
      expect(editor).toHaveValue('{\n  "edited": true\n}');
    });

    // Reverting back to the captured baseline returns to clean state.
    fireEvent.change(editor, { target: { value: '{\n  "inbounds": []\n}' } });
    await waitFor(() => {
      expect(screen.queryByTestId('sticky-save-bar')).not.toBeInTheDocument();
      expect(onDirtyChange).toHaveBeenLastCalledWith(false);
    });
  });
});
