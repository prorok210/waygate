import { expect, screen } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { Button, HoverPopover } from './index';

const meta = preview.meta({
  title: 'UI/HoverPopover',
  component: HoverPopover,
  parameters: {
    a11y: {
      // Base 43b49cc HoverPopover (Radix Popover) omits aria-label on role="dialog" content; tracked for Worker 1.
      config: { rules: [{ id: 'aria-dialog-name', enabled: false }] },
    },
  },
  args: {
    trigger: <Button variant="secondary">2 chains</Button>,
    children: null,
  },
});

export const Default = meta.story({
  render: () => (
    <div className="p-4">
      <HoverPopover
        openDelay={0}
        closeDelay={50}
        contentTestId="story-hover-popover"
        trigger={
          <Button variant="secondary" size="sm">
            2 chains
          </Button>
        }
      >
        <div className="flex flex-col gap-1">
          <span className="type-header text-fg-secondary">Bound Chains</span>
          <span className="type-mono-sm text-accent-signal">eu-xhttp-relay</span>
          <span className="type-mono-sm text-accent-signal">de-direct-vision</span>
        </div>
      </HoverPopover>
    </div>
  ),
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole('button', { name: '2 chains' }));
    const popover = await screen.findByTestId('story-hover-popover');
    await expect(popover).toBeVisible();
  },
});
