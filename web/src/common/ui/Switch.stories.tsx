import { useState } from 'react';
import { expect, fn } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { Switch, type SwitchProps } from './Switch';

function InteractiveSwitch(props: SwitchProps) {
  const [checked, setChecked] = useState(props.checked);
  return (
    <div className="flex items-center gap-3">
      <Switch
        {...props}
        checked={checked}
        onCheckedChange={(next) => {
          setChecked(next);
          props.onCheckedChange(next);
        }}
      />
      <span className="type-body text-fg">{checked ? 'Enabled' : 'Disabled'}</span>
    </div>
  );
}

const meta = preview.meta({
  title: 'UI/Switch',
  component: Switch,
  args: {
    checked: false,
    onCheckedChange: fn(),
    'aria-label': 'Cloudflare Proxied',
  },
});

export const Unchecked = meta.story({
  render: (args) => <InteractiveSwitch {...args} />,
  play: async ({ canvas, userEvent }) => {
    const toggle = canvas.getByRole('switch', { name: 'Cloudflare Proxied' });
    await expect(toggle).toHaveAttribute('aria-checked', 'false');
    await userEvent.click(toggle);
    await expect(toggle).toHaveAttribute('aria-checked', 'true');
  },
});

export const Checked = meta.story({
  render: (args) => <InteractiveSwitch {...args} />,
  args: {
    checked: true,
  },
});

export const Disabled = meta.story({
  args: {
    checked: false,
    disabled: true,
  },
});
