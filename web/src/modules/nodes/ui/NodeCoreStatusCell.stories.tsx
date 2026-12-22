import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import type { Schemas } from '@/api/types';
import { NodeCoreStatusCell } from './NodeCoreStatusCell';

const xrayRunning: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  core_type: 'xray',
  core_configured: true,
  core_running: true,
};

const haproxyRunning: Schemas['NodeDTO'] = {
  ...MOCK_NODES[1]!,
  core_type: 'haproxy',
  core_configured: true,
  core_running: true,
};

const xrayDownError: Schemas['NodeDTO'] = {
  ...MOCK_NODES[2]!,
  core_type: 'xray',
  core_configured: true,
  core_running: false,
  enabled: true,
};

const haproxyDisabled: Schemas['NodeDTO'] = {
  ...MOCK_NODES[1]!,
  id: 5,
  name: 'relay-disabled-05',
  core_type: 'haproxy',
  core_configured: true,
  core_running: false,
  enabled: false,
};

const agentOnly: Schemas['NodeDTO'] = {
  ...MOCK_NODES[3]!,
  core_type: 'none',
  core_configured: false,
  core_running: false,
};

const singboxRunning: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  id: 6,
  name: 'sb-edge-06',
  core_type: 'singbox',
  core_configured: true,
  core_running: true,
};

const singboxDown: Schemas['NodeDTO'] = {
  ...MOCK_NODES[2]!,
  id: 7,
  name: 'sb-down-07',
  core_type: 'singbox',
  core_configured: true,
  core_running: false,
  enabled: true,
};

const meta = preview.meta({
  title: 'Nodes/NodeCoreStatusCell',
  component: NodeCoreStatusCell,
  args: {
    node: xrayRunning,
    layout: 'cell',
  },
});

export const XrayRunning = meta.story({});

export const HAProxyRunning = meta.story({
  args: {
    node: haproxyRunning,
  },
});

export const XrayDown = meta.story({
  args: {
    node: xrayDownError,
  },
});

export const HAProxyDisabled = meta.story({
  args: {
    node: haproxyDisabled,
  },
});

export const AgentOnlyNotConfigured = meta.story({
  args: {
    node: agentOnly,
  },
});

export const SingboxRunning = meta.story({
  args: {
    node: singboxRunning,
  },
});

export const SingboxDown = meta.story({
  args: {
    node: singboxDown,
  },
});

export const InlineLayout = meta.story({
  args: {
    node: xrayRunning,
    layout: 'inline',
  },
});

const comparisonCases: Array<{ label: string; node: Schemas['NodeDTO'] }> = [
  { label: 'Xray Running', node: xrayRunning },
  { label: 'HAProxy Running', node: haproxyRunning },
  { label: 'Xray Down (crit)', node: xrayDownError },
  { label: 'HAProxy Disabled (muted)', node: haproxyDisabled },
  { label: 'Agent only (none)', node: agentOnly },
];

const renderAllStatesComparison = () => (
  <div className="flex flex-col gap-3">
    {comparisonCases.map((item) => (
      <div
        key={item.label}
        className="grid grid-cols-[13rem_10rem_1fr] items-start gap-4 rounded-md border border-line-divider bg-elevated px-3 py-2.5"
      >
        <span className="type-mono-sm pt-0.5 text-fg-secondary">{item.label}</span>
        <NodeCoreStatusCell node={item.node} layout="cell" />
        <NodeCoreStatusCell node={item.node} layout="inline" />
      </div>
    ))}
  </div>
);

export const AllStatesComparison = meta.story({
  render: renderAllStatesComparison,
  play: async ({ canvasElement }) => {
    const inlinePills = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(inlinePills.length).toBe(5);
    const coreCells = Array.from(canvasElement.querySelectorAll('[data-testid^="node-core-cell-"]'));
    await expect(coreCells.length).toBe(5);
    const stateIndicators = Array.from(canvasElement.querySelectorAll('[data-testid^="node-core-state-"]'));
    await expect(stateIndicators.length).toBe(4);
    const unconfiguredCell = canvasElement.querySelector(`[data-testid="node-core-cell-${agentOnly.id}"]`);
    await expect(unconfiguredCell).not.toBeNull();
    await expect(unconfiguredCell?.querySelector('.wg-live-dot')).toBeNull();
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  render: renderAllStatesComparison,
});
