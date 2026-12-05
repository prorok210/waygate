import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { NodeDTO } from '@/api/types';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { NodeCoreStatusCell } from './NodeCoreStatusCell';

const XRAY_RUNNING: NodeDTO = {
  ...MOCK_NODES[0]!,
  core_type: 'xray',
  core_running: true,
  last_xray_version: '25.1.1',
  enabled: true,
};

const XRAY_DOWN: NodeDTO = {
  ...MOCK_NODES[0]!,
  core_type: 'xray',
  core_running: false,
  last_xray_version: '25.1.1',
  enabled: true,
};

const HAPROXY_RUNNING: NodeDTO = {
  ...MOCK_NODES[1]!,
  core_type: 'haproxy',
  core_running: true,
  last_xray_version: '',
  enabled: true,
};

const HAPROXY_DOWN: NodeDTO = {
  ...MOCK_NODES[1]!,
  core_type: 'haproxy',
  core_running: false,
  last_xray_version: '',
  enabled: true,
};

const UNCONFIGURED_NODE: NodeDTO = {
  ...MOCK_NODES[0]!,
  core_type: 'none',
  core_running: false,
  last_xray_version: '',
  enabled: true,
};

const meta = preview.meta({
  title: 'Nodes/NodeCoreStatusCell',
  component: NodeCoreStatusCell,
  args: {
    node: XRAY_RUNNING,
    layout: 'cell',
  },
});

export const CellAndInlineVariants = meta.story({
  render: () => (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-6">
        <NodeCoreStatusCell node={XRAY_RUNNING} layout="cell" />
        <NodeCoreStatusCell node={XRAY_DOWN} layout="cell" />
        <NodeCoreStatusCell node={HAPROXY_RUNNING} layout="cell" />
        <NodeCoreStatusCell node={HAPROXY_DOWN} layout="cell" />
        <NodeCoreStatusCell node={UNCONFIGURED_NODE} layout="cell" />
      </div>
      <div className="flex flex-wrap items-center gap-3">
        <NodeCoreStatusCell node={XRAY_RUNNING} layout="inline" />
        <NodeCoreStatusCell node={XRAY_DOWN} layout="inline" />
        <NodeCoreStatusCell node={HAPROXY_RUNNING} layout="inline" />
        <NodeCoreStatusCell node={HAPROXY_DOWN} layout="inline" />
        <NodeCoreStatusCell node={UNCONFIGURED_NODE} layout="inline" />
      </div>
    </div>
  ),
  play: async ({ canvasElement }) => {
    const labels = Array.from(
      canvasElement.querySelectorAll('.waygate-pill-label, .waygate-pill-label-lower'),
    );
    await expect(labels.length).toBeGreaterThanOrEqual(8);
    const pills = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(pills.length).toBeGreaterThanOrEqual(9);
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <div className="flex flex-wrap items-center gap-4">
      <NodeCoreStatusCell node={XRAY_RUNNING} layout="inline" />
      <NodeCoreStatusCell node={HAPROXY_DOWN} layout="inline" />
      <NodeCoreStatusCell node={UNCONFIGURED_NODE} layout="inline" />
    </div>
  ),
});
