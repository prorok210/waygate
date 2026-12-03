import preview from '../../../../.storybook/preview';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { NodeTransportBadges } from './NodeTransportBadges';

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

export const AllVariants = meta.story({
  render: () => (
    <div className="flex flex-col gap-3">
      {MOCK_NODES.map((node) => (
        <div key={node.id} className="flex items-center gap-3">
          <span className="type-mono-sm w-28 text-fg-secondary">{node.name}</span>
          <NodeTransportBadges node={node} />
        </div>
      ))}
    </div>
  ),
});
