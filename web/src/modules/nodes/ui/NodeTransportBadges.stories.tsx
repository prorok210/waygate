import { expect, userEvent, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { NodeTransportBadges } from './NodeTransportBadges';

const xrayExtendedRawNode = {
  ...MOCK_NODES[0]!,
  name: 'edge-ws-05',
  client_transport: 'ws',
  transit_transport: 'xhttp',
  config_mode: 'raw',
} as const;

const haproxyRawNode = {
  ...MOCK_NODES[1]!,
  name: 'relay-raw-06',
  config_mode: 'raw',
} as const;

const meta = preview.meta({
  title: 'Nodes/NodeTransportBadges',
  component: NodeTransportBadges,
  args: {
    node: MOCK_NODES[0]!,
  },
});

export const XrayManaged = meta.story({
  args: {
    node: MOCK_NODES[0]!,
  },
});

export const HaproxyL4 = meta.story({
  args: {
    node: MOCK_NODES[1]!,
  },
});

export const VisionTemplateOverride = meta.story({
  args: {
    node: MOCK_NODES[2]!,
  },
});

export const XrayExtendedRawOverride = meta.story({
  args: {
    node: xrayExtendedRawNode,
  },
});

export const HaproxyRawOverride = meta.story({
  args: {
    node: haproxyRawNode,
  },
});

export const AgentOnlyUnconfigured = meta.story({
  args: {
    node: MOCK_NODES[3]!,
  },
});

const allTransportSamples = [...MOCK_NODES, xrayExtendedRawNode, haproxyRawNode];

const renderAllVariants = () => (
  <div className="flex flex-col gap-4">
    {allTransportSamples.map((node) => (
      <div
        key={node.name}
        className="flex items-start gap-4 rounded-md border border-line-divider bg-elevated px-3 py-2.5"
      >
        <span className="type-mono-sm w-32 shrink-0 pt-0.5 text-fg-secondary">{node.name}</span>
        <NodeTransportBadges node={node} />
      </div>
    ))}
  </div>
);

export const AllVariants = meta.story({
  render: renderAllVariants,
  play: async ({ canvasElement }) => {
    const lowerLabels = Array.from(canvasElement.querySelectorAll('.waygate-pill-label-lower'));
    const capLabels = Array.from(canvasElement.querySelectorAll('.waygate-pill-label'));
    await expect(lowerLabels.length).toBeGreaterThanOrEqual(4);
    await expect(capLabels.length).toBeGreaterThanOrEqual(2);
    for (const label of [...lowerLabels, ...capLabels]) {
      await expect(getComputedStyle(label).lineHeight).toBe('12px');
    }
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  render: renderAllVariants,
});

export const CompactTableMultiInbound = meta.story({
  args: {
    node: MOCK_NODES[0]!,
    compact: true,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const trigger = canvas.getByTestId('node-transport-extra-inbounds');
    await expect(trigger).toHaveTextContent('xhttp');
    await expect(canvas.getByTestId('node-transport-extra-overflow')).toHaveTextContent('+2');
    await userEvent.click(trigger);
    const popover = await within(document.body).findByTestId('node-transport-extra-inbounds-popover');
    await expect(popover).toHaveTextContent('vision-2443');
    await expect(popover).toHaveTextContent('cdn-ws');
  },
});
