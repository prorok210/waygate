import { useState } from 'react';
import { expect, fn, screen, waitFor } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { Button, Dialog, FormField, TextInput, type DialogProps } from './index';

function DialogDemo(args: DialogProps) {
  const [open, setOpen] = useState(false);
  return (
    <div>
      <Button variant="primary" onClick={() => setOpen(true)}>
        Open Dialog
      </Button>
      <Dialog
        {...args}
        open={open}
        onOpenChange={(next) => {
          setOpen(next);
          args.onOpenChange(next);
        }}
        footer={({ requestClose }) => (
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={requestClose}>
              Cancel
            </Button>
            <Button variant="primary" onClick={requestClose}>
              Save Node
            </Button>
          </div>
        )}
      >
        <FormField id="story-node-name" label="Node Name" required>
          <TextInput id="story-node-name" defaultValue="core-de-02" />
        </FormField>
      </Dialog>
    </div>
  );
}

const meta = preview.meta({
  title: 'UI/Dialog',
  component: Dialog,
  args: {
    open: true,
    onOpenChange: fn(),
    title: 'Register Cluster Node',
    description: 'Connect an existing Linux node agent over the wg0 overlay.',
    children: null,
  },
});

export const Default = meta.story({
  render: (args) => <DialogDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole('button', { name: 'Open Dialog' }));
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible(), { timeout: 5_000 });
  },
});

export const DirtyGuard = meta.story({
  args: {
    open: true,
    dirty: true,
    size: 'sm',
  },
  render: (args) => (
    <Dialog
      {...args}
      footer={({ requestClose }) => (
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={requestClose}>
            Cancel
          </Button>
          <Button variant="primary" onClick={requestClose}>
            Apply
          </Button>
        </div>
      )}
    >
      <p className="type-body text-fg-secondary">
        Closing a dirty dialog asks the operator to confirm before discarding edits.
      </p>
    </Dialog>
  ),
});
