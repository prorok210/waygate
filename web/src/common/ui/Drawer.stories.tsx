import { useState } from 'react';
import { expect, fn, screen, waitFor } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { Button, Drawer, type DrawerProps } from './index';

function DrawerDemo(args: DrawerProps) {
  const [open, setOpen] = useState(false);
  return (
    <div>
      <Button variant="secondary" onClick={() => setOpen(true)}>
        Open Inspector
      </Button>
      <Drawer
        {...args}
        open={open}
        onOpenChange={(next) => {
          setOpen(next);
          args.onOpenChange(next);
        }}
      >
        <div className="flex flex-col gap-3">
          <p className="type-body text-fg-secondary">
            Read-only inspection panels stay in Drawers while create/edit forms use centered Dialogs.
          </p>
          <div className="rounded-md border border-line-hairline bg-input p-3">
            <span className="type-mono text-fg">exit-us-03 → 203.0.113.88</span>
          </div>
        </div>
      </Drawer>
    </div>
  );
}

const meta = preview.meta({
  title: 'UI/Drawer',
  component: Drawer,
  args: {
    open: false,
    onOpenChange: fn(),
    title: 'Audit Entry Inspector',
    subtitle: 'ip.rotation.cutover · 2026-12-02 14:54 UTC',
    side: 'right',
    width: 480,
    children: null,
  },
});

export const Inspector = meta.story({
  render: (args) => <DrawerDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole('button', { name: 'Open Inspector' }));
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible(), { timeout: 5_000 });
  },
});
