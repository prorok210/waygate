import { expect, fn } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { Button, CloseButton, CloseIcon, Plus, Refresh } from './index';

const meta = preview.meta({
  title: 'UI/Button',
  component: Button,
  args: {
    children: 'Sync Node',
    onClick: fn(),
  },
});

export const Primary = meta.story({
  args: {
    variant: 'primary',
    leftIcon: <Plus size={14} />,
    children: 'Add Node',
  },
});

export const Secondary = meta.story({
  args: {
    variant: 'secondary',
    leftIcon: <Refresh size={14} />,
  },
});

export const Ghost = meta.story({
  args: {
    variant: 'ghost',
    children: 'Reset Filters',
  },
});

export const Danger = meta.story({
  args: {
    variant: 'danger',
    leftIcon: <CloseIcon size={14} />,
    children: 'Delete Node',
  },
});

export const DangerOutline = meta.story({
  args: {
    variant: 'danger-outline',
    children: 'Revoke Token',
  },
});

export const DangerGhost = meta.story({
  args: {
    variant: 'danger-ghost',
    size: 'sm',
    leftIcon: <CloseIcon size={14} />,
    children: 'Remove',
  },
});

export const Loading = meta.story({
  args: {
    variant: 'primary',
    loading: true,
    children: 'Applying Config',
  },
  play: async ({ canvas }) => {
    const button = canvas.getByRole('button', { name: 'Applying Config' });
    await expect(button).toHaveAttribute('aria-busy', 'true');
    await expect(button).toBeDisabled();
  },
});

export const Sizes = meta.story({
  render: (args) => (
    <div className="flex flex-wrap items-center gap-3">
      <Button {...args} variant="primary" size="md" />
      <Button {...args} variant="secondary" size="sm" />
      <Button variant="icon-only" size="md" aria-label="Refresh fleet" onClick={args.onClick}>
        <Refresh size={16} />
      </Button>
      <CloseButton aria-label="Close panel" onClick={args.onClick} />
    </div>
  ),
});
