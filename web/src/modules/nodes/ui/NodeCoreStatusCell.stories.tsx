import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import type { NodeDTO } from '@/api/types';
import { NodeCoreStatusCell } from './NodeCoreStatusCell';

const xrayRunning: NodeDTO = {
  ...MOCK_NODES[0]!,
  core_type: 'xray',
  core_configured: true,
  core_running: true,
};

const haproxyRunning: NodeDTO = {
  ...MOCK_NODES[1]!,
  core_type: 'haproxy',
  core_configured: true,
  core_running: true,
};

const xrayDownError: NodeDTO = {
  ...MOCK_NODES[2]!,
  core_type: 'xray',
  core_configured: true,
  core_running: false,
  enabled: true,
};

const haproxyDisabled: NodeDTO = {
  ...MOCK_NODES[1]!,
  id: 5,
  name: 'relay-disabled-05',
  core_type: 'haproxy',
  core_configured: true,
  core_running: false,
  enabled: false,
};

const agentOnly: NodeDTO = {
  ...MOCK_NODES[3]!,
  core_type: 'none',
  core_configured: false,
  core_running: false,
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

export const InlineLayout = meta.story({
  args: {
    node: xrayRunning,
    layout: 'inline',
  },
});

const comparisonCases: Array<{ label: string; node: NodeDTO }> = [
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
    const labels = Array.from(
      canvasElement.querySelectorAll('.waygate-pill-label, .waygate-pill-label-lower'),
    );
    await expect(labels.length).toBe(9);
    const pills = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(pills.length).toBe(9);
    const stateIndicators = Array.from(canvasElement.querySelectorAll('[data-testid^="node-core-state-"]'));
    await expect(stateIndicators.length).toBe(4);
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  render: renderAllStatesComparison,
});
