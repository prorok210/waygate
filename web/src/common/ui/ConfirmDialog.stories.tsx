import { useState } from 'react';
import { expect, fn, screen, waitFor } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { Button, ConfirmDialog, type ConfirmDialogProps } from './index';

function ConfirmDialogDemo(args: ConfirmDialogProps) {
  const [open, setOpen] = useState(false);
  return (
    <div>
      <Button variant="danger" onClick={() => setOpen(true)}>
        Trigger Delete
      </Button>
      <ConfirmDialog
        {...args}
        open={open}
        onOpenChange={(next) => {
          setOpen(next);
          args.onOpenChange(next);
        }}
      />
    </div>
  );
}

const meta = preview.meta({
  title: 'UI/ConfirmDialog',
  component: ConfirmDialog,
  args: {
    open: false,
    onOpenChange: fn(),
    variant: 'destructive',
    title: 'Delete Node exit-us-03',
    description: 'This removes the node record from control plane management.',
    confirmLabel: 'Delete Node',
    cancelLabel: 'Cancel',
    onConfirm: fn(),
  },
});

export const Destructive = meta.story({
  render: (args) => <ConfirmDialogDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole('button', { name: 'Trigger Delete' }));
    const dialog = await screen.findByRole('alertdialog');
    await waitFor(() => expect(dialog).toBeVisible());
  },
});

export const Conflict409 = meta.story({
  args: {
    open: true,
    variant: 'conflict-409',
    title: 'Node Referenced by Active Chains',
    description: 'Unbind this node from all routing chains before removing it.',
    blockingItems: [
      { label: 'eu-xhttp-relay', to: '/chains/1' },
      { label: 'de-direct-vision', to: '/chains/2' },
    ],
  },
});
