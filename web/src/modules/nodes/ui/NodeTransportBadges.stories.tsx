import { expect } from 'storybook/test';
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
  play: async ({ canvasElement }) => {
    const pills = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(pills.length).toBeGreaterThanOrEqual(4);
    for (const pill of pills) {
      await expect(getComputedStyle(pill).lineHeight).toBe('12px');
    }
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  args: {
    node: MOCK_NODES[0]!,
  },
});
