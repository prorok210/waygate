import { beforeEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ChainDTO, CoreSpecDTO, NodeConfigSnapshotDTO } from '@/api/types';
import { hasDirtyGuardForNode } from '@/modules/live';
import { NodeConfigWorkbench, nodesApi, stableJson } from '@/modules/nodes';
import { selectRadixOption } from '@/test/testUtils';
import { SAMPLE_CORES, makeNode, renderWithProviders } from './testHelpers';

function makeSnapshot(overrides: Partial<NodeConfigSnapshotDTO> = {}): NodeConfigSnapshotDTO {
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

describe('NodeConfigWorkbench (S05?tab=config)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: SAMPLE_CORES });
  });

  it('renders syntax-highlighted tokens, [REDACTED] pill, Drifted badge, and Reveal Secrets warning', async () => {
    const user = userEvent.setup();
    const getConfigSpy = vi
      .spyOn(nodesApi, 'getConfig')
      .mockResolvedValueOnce(makeSnapshot())
      .mockResolvedValueOnce(
        makeSnapshot({
          secrets_masked: false,
          rendered_config: '{\n  "port": 8443,\n  "privateKey": "example-unmasked-key"\n}',
        }),
      );

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    expect(await screen.findByText('Drifted')).toBeInTheDocument();
    expect(screen.getAllByText('[REDACTED]').length).toBeGreaterThan(0);

    await user.click(screen.getAllByRole('button', { name: 'Reveal Secrets' })[0]!);
    await waitFor(() =>
      expect(getConfigSpy).toHaveBeenCalledWith(
        1,
        true,
        expect.objectContaining({ signal: expect.any(AbortSignal) }),
      ),
    );
    expect(await screen.findByText(/SECRETS_REVEALED/i)).toBeInTheDocument();
  });

  it('enforces 256 KiB byte budget on config_template before calling API', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(makeSnapshot());
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig');

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    const textarea = (await screen.findByLabelText(/Config Template Buffer/i)) as HTMLTextAreaElement;
    const huge = 'x'.repeat(262_200);
    await user.clear(textarea);
    await user.click(textarea);
    await user.paste(huge);

    expect(await screen.findByText(/BYTE_BUDGET_EXCEEDED/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeDisabled();
    expect(updateSpy).not.toHaveBeenCalled();
  });

  it('surfaces warning banner with Retry Sync (no success toast) when PUT /config returns 200 applied:false', async () => {
    const user = userEvent.setup();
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

    await user.click(await screen.findByRole('button', { name: /Save & Apply/i }));

    expect(await screen.findByText(/APPLY_DEFERRED/i)).toBeInTheDocument();
    expect(screen.getByText(/agent connection refused/i)).toBeInTheDocument();
    expect(screen.queryByText(/Configuration saved & applied/i)).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Retry Sync' }));
    await waitFor(() => expect(syncSpy).toHaveBeenCalledWith(1));
  });

  it('protects dirty draft from remote node_status SSE updates without clobbering buffer', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(makeSnapshot());

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    const textarea = await screen.findByLabelText(/Config Template Buffer/i);
    await user.type(textarea, ' // local edit');

    expect(screen.getByText('Unsaved Draft')).toBeInTheDocument();

    act(() => {
      hasDirtyGuardForNode(1);
    });

    expect(await screen.findByText(/REMOTE_UPDATE/i)).toBeInTheDocument();
    expect(textarea).toHaveValue('{"inbounds":[{"port":8443,"privateKey":"[REDACTED]"}]} // local edit');
  });

  it('sends dry_run_agent: true inside validateConfig JSON body', async () => {
    const user = userEvent.setup();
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

    await user.click(await screen.findByRole('button', { name: 'Validate (Dry-Run)' }));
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
  });

  it('validates object Core Fields as JSON and supports comma/space entry in string_array fields', async () => {
    const user = userEvent.setup();
    const richCores: CoreSpecDTO[] = [
      {
        ...SAMPLE_CORES[0]!,
        fields: [
          ...SAMPLE_CORES[0]!.fields,
          { name: 'sockopt', label: 'Socket Options', type: 'object' },
          { name: 'short_ids', label: 'Extra Short IDs', type: 'string_array' },
        ],
      },
      SAMPLE_CORES[1]!,
    ];
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: richCores });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        config_mode: 'managed',
        core_config: { client_transport: 'xhttp', sockopt: { accept_proxy_protocol: false } },
      }),
    );
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      config_mode: 'managed',
      core_type: 'xray',
      core_config: {
        client_transport: 'xhttp',
        sockopt: { accept_proxy_protocol: true },
        short_ids: ['a1b2', 'deadbeef'],
      },
      node: makeNode(),
      rendered_hash: 'beef1234',
    });

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: /Core Fields/i }));

    expect(screen.queryByText('Unsaved Draft')).not.toBeInTheDocument();
    expect(stableJson({ a: { x: 1, y: 2 } })).not.toEqual(stableJson({ a: { x: 1, y: 3 } }));

    const sockoptInput = screen.getByLabelText('Socket Options');
    fireEvent.change(sockoptInput, { target: { value: '{invalid' } });
    expect(await screen.findByText(/Invalid JSON object syntax/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Preview' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Validate (Dry-Run)' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeDisabled();
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeDisabled();

    fireEvent.change(sockoptInput, { target: { value: '[1, 2]' } });
    expect(await screen.findByText(/Must be a valid JSON object/i)).toBeInTheDocument();

    fireEvent.change(sockoptInput, { target: { value: '{"accept_proxy_protocol":true}' } });
    expect(screen.queryByText(/INVALID_CORE_FIELD_JSON/i)).not.toBeInTheDocument();
    expect(screen.getByText('Unsaved Draft')).toBeInTheDocument();

    const shortIdsInput = screen.getByLabelText('Extra Short IDs');
    await user.type(shortIdsInput, 'a1b2, ');
    expect(shortIdsInput).toHaveValue('a1b2, ');
    await user.type(shortIdsInput, 'deadbeef');
    expect(shortIdsInput).toHaveValue('a1b2, deadbeef');

    await user.click(screen.getByRole('button', { name: 'Save Only' }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
    expect(updateSpy).toHaveBeenCalledWith(
      1,
      expect.objectContaining({
        core_config: expect.objectContaining({
          sockopt: { accept_proxy_protocol: true },
          short_ids: ['a1b2', 'deadbeef'],
        }),
      }),
    );
  });

  it('clears incompatible core_config keys on xray <-> haproxy switch and clears stale previewResult on edits', async () => {
    const user = userEvent.setup();
    const coresWithDefaults: CoreSpecDTO[] = [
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
        rendered_config: '{\n  "initial": true\n}',
      }),
    );
    vi.spyOn(nodesApi, 'previewConfig').mockResolvedValue({
      node_id: 1,
      core_type: 'xray',
      config_mode: 'managed',
      core_config: { client_transport: 'xhttp', reality_mode: 'self_steal' },
      rendered_config: '{\n  "previewed": true\n}',
      rendered_hash: '11223344',
      structural_hash: '11223344',
      config_format: 'json',
      secrets_masked: true,
    });
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: false,
      config_mode: 'managed',
      core_type: 'haproxy',
      core_config: { sni_routing_mode: 'auto', bind_ipv4: true },
      node: makeNode({ core_type: 'haproxy' }),
      rendered_hash: '55667788',
    });

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: 'Preview' }));
    expect((await screen.findAllByText(/"previewed"/)).length).toBeGreaterThan(0);

    expect(screen.queryByRole('radio', { name: /Template/i })).not.toBeInTheDocument();
    await user.click(screen.getByRole('radio', { name: 'Raw' }));
    expect(screen.queryAllByText(/"previewed"/)).toHaveLength(0);
    await user.click(screen.getByRole('radio', { name: 'Builder' }));

    await user.click(screen.getByRole('radio', { name: 'HAProxy' }));
    await user.click(screen.getByRole('button', { name: 'Save Only' }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
    const firstPayload = updateSpy.mock.calls[0]![1];
    expect(firstPayload.core_type).toBe('haproxy');
    expect(firstPayload.core_config).toEqual({ sni_routing_mode: 'auto', bind_ipv4: true });
    expect(firstPayload.core_config).not.toHaveProperty('client_transport');
    expect(firstPayload.core_config).not.toHaveProperty('reality_mode');
  });

  it('clears incompatible HAProxy core_config keys when switching haproxy -> xray', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        core_type: 'haproxy',
        config_mode: 'managed',
        core_config: { sni_routing_mode: 'always', bind_ipv4: false },
      }),
    );
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: false,
      config_mode: 'managed',
      core_type: 'xray',
      core_config: { client_transport: 'xhttp' },
      node: makeNode({ core_type: 'xray' }),
      rendered_hash: '99aabbcc',
    });

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByRole('radio', { name: 'Xray' }));
    await user.click(screen.getByRole('button', { name: 'Save Only' }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
    const payload = updateSpy.mock.calls[0]![1];
    expect(payload.core_type).toBe('xray');
    expect(payload.core_config).toEqual({ client_transport: 'xhttp' });
    expect(payload.core_config).not.toHaveProperty('sni_routing_mode');
    expect(payload.core_config).not.toHaveProperty('bind_ipv4');
  });

  it('updates candidate diff and blocks actions with EMPTY_CONFIG_TEMPLATE when raw or template buffer is cleared', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        config_mode: 'raw',
        config_template: '{"inbounds":[{"tag":"api-candidate"}]}',
        rendered_config: '{\n  "inbounds": [{"tag": "api-candidate"}]\n}',
        deployed_config: '{\n  "inbounds": [{"tag": "api-deployed"}]\n}',
        secrets_masked: false,
      }),
    );
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig');
    const previewSpy = vi.spyOn(nodesApi, 'previewConfig');
    const validateSpy = vi.spyOn(nodesApi, 'validateConfig');

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    const textarea = (await screen.findByLabelText(/Raw Core Config Buffer/i)) as HTMLTextAreaElement;
    expect(screen.getAllByText(/api-candidate/).length).toBeGreaterThan(0);

    await user.clear(textarea);
    expect(textarea).toHaveValue('');

    expect(screen.queryAllByText(/api-candidate/)).toHaveLength(0);
    expect(screen.getByText(/EMPTY_CONFIG_TEMPLATE/i)).toBeInTheDocument();
    expect(textarea).toHaveAttribute('aria-invalid', 'true');

    expect(screen.getByRole('button', { name: 'Preview' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Validate (Dry-Run)' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeDisabled();
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Reset to Builder' })).toBeEnabled();

    await user.type(textarea, '   ');
    expect(screen.getByText(/EMPTY_CONFIG_TEMPLATE/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeDisabled();

    expect(updateSpy).not.toHaveBeenCalled();
    expect(previewSpy).not.toHaveBeenCalled();
    expect(validateSpy).not.toHaveBeenCalled();

    await user.clear(textarea);
    await user.click(textarea);
    await user.paste('{"inbounds":[{"tag":"fresh-candidate"}]}');
    expect(screen.queryByText(/EMPTY_CONFIG_TEMPLATE/i)).not.toBeInTheDocument();
    expect(screen.getAllByText(/fresh-candidate/).length).toBeGreaterThan(0);
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeEnabled();
  });

  it('normalizes compact single-line JSON rendered_config to match pretty-printed deployed_config when In Sync', async () => {
    const user = userEvent.setup();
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
    const { container } = render(wrapper);

    expect(await screen.findByText('In Sync')).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: /^Diff/i }));
    expect(container.querySelectorAll('[data-diff-type="add"]')).toHaveLength(0);
    expect(container.querySelectorAll('[data-diff-type="del"]')).toHaveLength(0);
  });

  it('blocks Validate, Save Only, and Save & Apply on masked haproxy raw config until Reveal Secrets is clicked (H-01)', async () => {
    const user = userEvent.setup();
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
    const previewSpy = vi.spyOn(nodesApi, 'previewConfig');

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    expect(await screen.findByText(/SECRETS_REDACTED/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Preview' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Validate (Dry-Run)' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeDisabled();
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeDisabled();
    expect(updateSpy).not.toHaveBeenCalled();
    expect(validateSpy).not.toHaveBeenCalled();
    expect(previewSpy).not.toHaveBeenCalled();

    await user.click(screen.getAllByRole('button', { name: 'Reveal Secrets' })[0]!);
    await waitFor(() =>
      expect(getConfigSpy).toHaveBeenCalledWith(
        1,
        true,
        expect.objectContaining({ signal: expect.any(AbortSignal) }),
      ),
    );

    expect(await screen.findByText(/SECRETS_REVEALED/i)).toBeInTheDocument();
    expect(screen.queryByText(/SECRETS_REDACTED/i)).not.toBeInTheDocument();
    expect(screen.getByLabelText(/Raw Core Config Buffer/i)).toHaveValue(
      'frontend wg_in\n  bind *:443\n  default_backend wg_out\n',
    );
    expect(screen.getByRole('button', { name: 'Validate (Dry-Run)' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeEnabled();
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeEnabled();

    await user.click(screen.getByRole('button', { name: /Save & Apply/i }));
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
    const user = userEvent.setup();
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

    expect(await screen.findByText(/SECRETS_REDACTED/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeDisabled();

    await user.click(screen.getAllByRole('button', { name: 'Reveal Secrets' })[0]!);
    const saveApplyBtn = await screen.findByRole('button', { name: /Save & Apply/i });
    expect(saveApplyBtn).toBeEnabled();

    await user.click(saveApplyBtn);
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
    expect(updateSpy).toHaveBeenCalledWith(
      1,
      expect.objectContaining({
        config_mode: 'template',
        config_template: '{"inbounds":[{"port":8443,"privateKey":"real-x25519-test-key"}]}',
      }),
    );
  });

  it('allows authoring new template/raw from managed mode without [REDACTED] and blocks literal [REDACTED] (H-01)', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({ config_mode: 'managed', config_template: '', secrets_masked: true }),
    );
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: false,
      config_mode: 'template',
      core_type: 'xray',
      core_config: { client_transport: 'xhttp' },
      node: makeNode(),
      rendered_hash: 'ee55ff66',
    });

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByRole('radio', { name: 'Raw' }));
    const editor = screen.getByLabelText(/Raw Core Config Buffer/i);
    await user.click(editor);
    await user.paste('{"log":{"loglevel":"warning"}}');

    expect(screen.queryByText(/SECRETS_REDACTED/i)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeEnabled();

    await user.clear(editor);
    await user.click(editor);
    await user.paste('{"privateKey":"[REDACTED]"}');
    expect(screen.getByText(/SECRETS_REDACTED/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeDisabled();

    await user.clear(editor);
    await user.click(editor);
    await user.paste('{"log":{"loglevel":"info"}}');
    expect(screen.queryByText(/SECRETS_REDACTED/i)).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Save Only' }));
    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
  });

  it('rejects 1e3, decimals, and cleared empty input on integer Core Fields without truncating or coercing to 0 (M-01)', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({
      items: [
        {
          ...SAMPLE_CORES[0]!,
          fields: [{ name: 'grpc_window', label: 'gRPC Window', type: 'integer', default: 1024 }],
        },
      ],
    });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({ config_mode: 'managed', config_template: '', core_config: { grpc_window: 1024 } }),
    );
    const previewSpy = vi.spyOn(nodesApi, 'previewConfig');
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      config_mode: 'managed',
      core_type: 'xray',
      core_config: { grpc_window: 2048 },
      node: makeNode(),
      rendered_hash: '11223344',
    });

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: /Core Fields/i }));
    const input = await screen.findByLabelText(/gRPC Window/i);

    fireEvent.change(input, { target: { value: '1e3' } });
    expect(input).toHaveValue('1e3');
    expect(screen.getByText(/INVALID_CORE_FIELD_INTEGER/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /^Preview$/i })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Validate (Dry-Run)' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeDisabled();
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeDisabled();

    fireEvent.change(input, { target: { value: '1.5' } });
    expect(screen.getByText(/INVALID_CORE_FIELD_INTEGER/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeDisabled();

    fireEvent.change(input, { target: { value: '' } });
    expect(input).toHaveValue('');
    expect(screen.getByText(/gRPC Window must be a whole integer/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeDisabled();
    expect(previewSpy).not.toHaveBeenCalled();

    fireEvent.change(input, { target: { value: '2048' } });
    expect(screen.queryByText(/INVALID_CORE_FIELD_INTEGER/i)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeEnabled();
    await user.click(screen.getByRole('button', { name: 'Save Only' }));

    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
    expect(updateSpy).toHaveBeenCalledWith(
      1,
      expect.objectContaining({
        core_config: expect.objectContaining({ grpc_window: 2048 }),
      }),
    );
  });

  it('supports specialized Xray form: Chrome warning, inline REALITY keygen + Apply keys to node, XMux & Sniffing', async () => {
    const user = userEvent.setup();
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
    const patchSpy = vi
      .spyOn(nodesApi, 'patch')
      .mockResolvedValue(makeNode({ reality_short_id: 'cafebabe' }));

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench nodeId={1} node={makeNode()} agentAddr="10.250.0.11:9223" />,
    );
    render(wrapper);

    expect(await screen.findByText(/Xray \(VLESS\) · Specialized Core Form/i)).toBeInTheDocument();

    // Selecting chrome fingerprint displays DPI/SNI warning banner
    await selectRadixOption(user, screen.getByLabelText(/uTLS Fingerprint/i), 'chrome');
    expect(await screen.findByText(/Chrome fingerprint DPI \/ SNI fragmentation risk/i)).toBeInTheDocument();

    // Inline REALITY keypair generation + one-click Apply keys to node
    await user.click(screen.getByRole('button', { name: 'Generate REALITY Keypair' }));
    await waitFor(() => expect(keygenSpy).toHaveBeenCalledTimes(1));
    const keygenCard = await screen.findByTestId('xray-keygen-result');
    expect(within(keygenCard).getByText('example-public-key-inline-0001')).toBeInTheDocument();
    expect(within(keygenCard).getByText('cafebabe')).toBeInTheDocument();

    await user.click(within(keygenCard).getByRole('button', { name: 'Apply keys to node' }));
    await waitFor(() =>
      expect(patchSpy).toHaveBeenCalledWith(1, {
        reality_private_key: 'example-private-key-inline-001',
        reality_public_key: 'example-public-key-inline-0001',
        reality_short_id: 'cafebabe',
      }),
    );

    // Sniffing destOverride chips toggle cleanly
    const tlsChip = screen.getByLabelText('tls');
    await user.click(tlsChip);
    expect(tlsChip).toBeChecked();
  });

  it('supports specialized HAProxy form: bind mutual-off warning and HAProxyActiveRoutesTable derived from chains & nodes', async () => {
    const user = userEvent.setup();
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
    const chain: ChainDTO = {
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

    const { wrapper } = renderWithProviders(
      <NodeConfigWorkbench
        nodeId={2}
        node={haproxyNode}
        chains={[chain]}
        nodes={[haproxyNode, exitNode]}
        agentAddr="10.250.0.10:9223"
      />,
    );
    render(wrapper);

    expect(await screen.findByText(/HAProxy · Specialized Core Form/i)).toBeInTheDocument();

    // Active SNI routes table shows derived downstream SNI & upstream hop
    const routesTable = screen.getByTestId('haproxy-active-routes-table');
    expect(within(routesTable).getByText('cdn.example.com')).toBeInTheDocument();
    expect(within(routesTable).getByText(':443')).toBeInTheDocument();
    expect(within(routesTable).getByText('core-de-02')).toBeInTheDocument();
    expect(within(routesTable).getByRole('link', { name: 'EU XHTTP' })).toHaveAttribute(
      'href',
      '/chains?chain=20',
    );

    // Disabling both IPv4 and IPv6 triggers mutual-off warning
    await user.click(screen.getByLabelText(/Bind IPv4/i));
    await user.click(screen.getByLabelText(/Bind IPv6/i));
    expect(
      await screen.findByText(/At least one of IPv4 or IPv6 bind must remain enabled/i),
    ).toBeInTheDocument();
  });

  it('supports JSON view Format JSON button, live JSON syntax status pill, and single-level Form | JSON | Diff Tabs', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        config_mode: 'managed',
        config_template: '',
        core_config: { client_transport: 'xhttp' },
      }),
    );

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    // Single-level Form | JSON | Diff tabs
    const tablist = await screen.findByRole('tablist', { name: 'Core configuration views' });
    expect(within(tablist).getAllByRole('tab')).toHaveLength(3);

    await user.click(within(tablist).getByRole('tab', { name: 'JSON' }));
    const editor = await screen.findByLabelText(/Structured core_config \(JSON\)/i);

    // Compact JSON formats cleanly on Format JSON click
    fireEvent.change(editor, { target: { value: '{"client_transport":"vision","xhttp_mode":"auto"}' } });
    expect(within(screen.getByTestId('node-core-json-status')).getByText('Valid JSON')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Format JSON' }));
    expect(editor).toHaveValue('{\n  "client_transport": "vision",\n  "xhttp_mode": "auto"\n}');

    // Broken JSON shows Invalid JSON pill and disables Save & Apply
    fireEvent.change(editor, { target: { value: '{"client_transport":' } });
    expect(within(screen.getByTestId('node-core-json-status')).getByText('Invalid JSON')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeDisabled();
  });

  it('supports Load Rendered in JSON editor to seed template buffer from rendered config', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        config_mode: 'template',
        config_template: '{}',
        rendered_config: '{\n  "inbounds": [\n    { "port": 8443 }\n  ]\n}',
        secrets_masked: false,
      }),
    );

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    const editor = await screen.findByLabelText(/Config Template Buffer/i);
    expect(editor).toHaveValue('{}');

    await user.click(screen.getByRole('button', { name: 'Load Rendered' }));
    expect(editor).toHaveValue('{\n  "inbounds": [\n    {\n      "port": 8443\n    }\n  ]\n}');
  });

  it('falls back to GenericCoreFieldsSection for unknown/future core types using CoreSpec.fields', async () => {
    const user = userEvent.setup();
    const customCore: CoreSpecDTO = {
      type: 'singbox',
      display_name: 'sing-box',
      config_format: 'json',
      template_format: 'json',
      default_config: { log_level: 'warn', enable_dns: true },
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
      ],
    };

    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: [...SAMPLE_CORES, customCore] });
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(
      makeSnapshot({
        core_type: 'singbox',
        config_mode: 'managed',
        config_template: '',
        core_config: { log_level: 'warn', enable_dns: true },
      }),
    );
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: true,
      config_mode: 'managed',
      core_type: 'singbox',
      core_config: { log_level: 'info', enable_dns: true },
      node: makeNode({ core_type: 'singbox' }),
      rendered_hash: 'ff00ee11',
    });

    const { wrapper } = renderWithProviders(<NodeConfigWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    expect(await screen.findByText('Core Configuration Fields')).toBeInTheDocument();
    await selectRadixOption(user, screen.getByLabelText('Log Level'), 'info');
    await user.click(screen.getByRole('button', { name: 'Save Only' }));

    await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1));
    expect(updateSpy).toHaveBeenCalledWith(
      1,
      expect.objectContaining({
        core_type: 'singbox',
        core_config: expect.objectContaining({ log_level: 'info', enable_dns: true }),
      }),
    );
  });

  it('shows Validation Failed badge and humanizes Go validation errors without raw BAD_REQUEST pill', async () => {
    const user = userEvent.setup();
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

    await user.click(await screen.findByRole('button', { name: 'Validate (Dry-Run)' }));

    await waitFor(() => {
      expect(screen.getAllByText('Validation Failed')).toHaveLength(2);
    });
    expect(screen.queryByText('Control-Plane Checked')).not.toBeInTheDocument();
    expect(screen.queryByText('VALIDATION_FAILED')).not.toBeInTheDocument();
    expect(screen.queryByText('BAD_REQUEST')).not.toBeInTheDocument();
    expect(
      screen.getByText('Raw Xray JSON config is missing the required "inbounds" array.'),
    ).toBeInTheDocument();
  });
});
