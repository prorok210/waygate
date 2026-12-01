import { describe, expect, it, vi, beforeEach } from 'vitest';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { nodesApi } from '../../../api/queries';
import { hasDirtyGuardForNode } from '../../../api/sse';
import type { CoreSpecDTO, NodeConfigSnapshotDTO } from '../../../api/types';
import { CodeDiffWorkbench } from '../CodeDiffWorkbench';
import { stableJson } from '../configSyntax';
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

describe('CodeDiffWorkbench (S05?tab=config)', () => {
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

    const { wrapper } = renderWithProviders(<CodeDiffWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    expect(await screen.findByText('Drifted')).toBeInTheDocument();
    expect(screen.getAllByText('[REDACTED]').length).toBeGreaterThan(0);

    await user.click(screen.getByRole('button', { name: 'Reveal Secrets' }));
    await waitFor(() => expect(getConfigSpy).toHaveBeenCalledWith(1, true));
    expect(await screen.findByText(/SECRETS_REVEALED/i)).toBeInTheDocument();
  });

  it('enforces 256 KiB byte budget on config_template before calling API', async () => {
    const user = userEvent.setup();
    vi.spyOn(nodesApi, 'getConfig').mockResolvedValue(makeSnapshot());
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig');

    const { wrapper } = renderWithProviders(<CodeDiffWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    const textarea = (await screen.findByLabelText(/Config Template Buffer/i)) as HTMLTextAreaElement;
    // Set large >256 KiB string directly via fireEvent/paste to avoid slow character typing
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

    const { wrapper } = renderWithProviders(<CodeDiffWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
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

    const { wrapper } = renderWithProviders(<CodeDiffWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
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

    const { wrapper } = renderWithProviders(<CodeDiffWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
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

    const { wrapper } = renderWithProviders(<CodeDiffWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: /Core Fields/i }));

    // Nested object dirty check via recursive stableJson
    expect(screen.queryByText('Unsaved Draft')).not.toBeInTheDocument();
    expect(stableJson({ a: { x: 1, y: 2 } })).not.toEqual(stableJson({ a: { x: 1, y: 3 } }));

    const sockoptInput = screen.getByLabelText('Socket Options');
    fireEvent.change(sockoptInput, { target: { value: '{invalid' } });
    expect(await screen.findByText(/Invalid JSON object syntax/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Preview' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Validate (Dry-Run)' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeDisabled();
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeDisabled();

    // Non-object JSON (array) is also rejected
    fireEvent.change(sockoptInput, { target: { value: '[1, 2]' } });
    expect(await screen.findByText(/Must be a valid JSON object/i)).toBeInTheDocument();

    // Valid nested JSON object enables Save and marks draft dirty
    fireEvent.change(sockoptInput, { target: { value: '{"accept_proxy_protocol":true}' } });
    expect(screen.queryByText(/INVALID_CORE_FIELD_JSON/i)).not.toBeInTheDocument();
    expect(screen.getByText('Unsaved Draft')).toBeInTheDocument();

    // Typing comma + space in string_array preserves raw buffer without stripping trailing comma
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

    const { wrapper } = renderWithProviders(<CodeDiffWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    // Trigger Preview, then verify editing clears stale previewResult
    await user.click(await screen.findByRole('button', { name: 'Preview' }));
    expect((await screen.findAllByText(/"previewed"/)).length).toBeGreaterThan(0);

    await user.click(screen.getByRole('button', { name: 'template' }));
    expect(screen.queryAllByText(/"previewed"/)).toHaveLength(0);
    await user.click(screen.getByRole('button', { name: 'managed' }));

    // Switch Core Xray -> HAProxy: Xray keys must be cleared, HAProxy defaults applied
    await user.click(screen.getByRole('button', { name: 'HAProxy' }));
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

    const { wrapper } = renderWithProviders(<CodeDiffWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: 'Xray' }));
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

    const { wrapper } = renderWithProviders(<CodeDiffWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    const textarea = (await screen.findByLabelText(/Raw Core Config Buffer/i)) as HTMLTextAreaElement;
    expect(screen.getAllByText(/api-candidate/).length).toBeGreaterThan(0);

    await user.clear(textarea);
    expect(textarea).toHaveValue('');

    // Candidate diff must reflect empty draft rather than falling back to stale snapshot.rendered_config
    expect(screen.queryAllByText(/api-candidate/)).toHaveLength(0);
    expect(screen.getByText(/EMPTY_CONFIG_TEMPLATE/i)).toBeInTheDocument();
    expect(textarea).toHaveAttribute('aria-invalid', 'true');

    expect(screen.getByRole('button', { name: 'Preview' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Validate (Dry-Run)' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeDisabled();
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Reset to Managed' })).toBeEnabled();

    // Switching to template mode with whitespace-only buffer also blocks actions
    await user.click(screen.getByRole('button', { name: 'template' }));
    const templateTextarea = screen.getByLabelText(/Config Template Buffer/i);
    await user.type(templateTextarea, '   ');
    expect(screen.getByText(/EMPTY_CONFIG_TEMPLATE/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeDisabled();

    expect(updateSpy).not.toHaveBeenCalled();
    expect(previewSpy).not.toHaveBeenCalled();
    expect(validateSpy).not.toHaveBeenCalled();

    // Entering non-empty content clears error banner, updates candidate diff, and re-enables actions
    await user.clear(templateTextarea);
    await user.click(templateTextarea);
    await user.paste('{"inbounds":[{"tag":"fresh-candidate"}]}');
    expect(screen.queryByText(/EMPTY_CONFIG_TEMPLATE/i)).not.toBeInTheDocument();
    expect(screen.getAllByText(/fresh-candidate/).length).toBeGreaterThan(0);
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeEnabled();
  });

  it('normalizes compact single-line JSON rendered_config to match pretty-printed deployed_config when In Sync', async () => {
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

    const { wrapper } = renderWithProviders(<CodeDiffWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    const { container } = render(wrapper);

    expect(await screen.findByText('In Sync')).toBeInTheDocument();
    // Neither side should have diff add/del borders when JSON is semantically identical
    expect(container.querySelectorAll('.border-l-2.border-\\[\\#34D399\\]')).toHaveLength(0);
    expect(container.querySelectorAll('.border-l-2.border-\\[\\#F87171\\]')).toHaveLength(0);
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

    const { wrapper } = renderWithProviders(<CodeDiffWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    expect(await screen.findByText(/SECRETS_REDACTED/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Preview' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Validate (Dry-Run)' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeDisabled();
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeDisabled();
    expect(updateSpy).not.toHaveBeenCalled();
    expect(validateSpy).not.toHaveBeenCalled();
    expect(previewSpy).not.toHaveBeenCalled();

    await user.click(screen.getByRole('button', { name: 'Reveal Secrets' }));
    await waitFor(() => expect(getConfigSpy).toHaveBeenCalledWith(1, true));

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

    const { wrapper } = renderWithProviders(<CodeDiffWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    expect(await screen.findByText(/SECRETS_REDACTED/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Save & Apply/i })).toBeDisabled();

    await user.click(screen.getByRole('button', { name: 'Reveal Secrets' }));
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
      makeSnapshot({
        config_mode: 'managed',
        config_template: '',
        secrets_masked: true,
      }),
    );
    const updateSpy = vi.spyOn(nodesApi, 'updateConfig').mockResolvedValue({
      applied: false,
      config_mode: 'template',
      core_type: 'xray',
      core_config: { client_transport: 'xhttp' },
      node: makeNode(),
      rendered_hash: 'ee55ff66',
    });

    const { wrapper } = renderWithProviders(<CodeDiffWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
    render(wrapper);

    await user.click(await screen.findByRole('button', { name: 'template' }));
    const editor = screen.getByLabelText(/Config Template Buffer/i);
    await user.click(editor);
    await user.paste('{"log":{"loglevel":"warning"}}');

    expect(screen.queryByText(/SECRETS_REDACTED/i)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeEnabled();

    // Typing literal [REDACTED] triggers SECRETS_REDACTED lock even from managed origin
    await user.clear(editor);
    await user.click(editor);
    await user.paste('{"privateKey":"[REDACTED]"}');
    expect(screen.getByText(/SECRETS_REDACTED/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save Only' })).toBeDisabled();

    // Replacing [REDACTED] unlocks again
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
      makeSnapshot({
        config_mode: 'managed',
        config_template: '',
        core_config: { grpc_window: 1024 },
      }),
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

    const { wrapper } = renderWithProviders(<CodeDiffWorkbench nodeId={1} agentAddr="10.250.0.11:9223" />);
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
});
