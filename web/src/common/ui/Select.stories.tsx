import { useState } from 'react';
import { expect, fn } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { Select, type SelectProps } from './index';

const OPTIONS = [
  { value: 'all', label: 'All Nodes (Cluster · 3)' },
  { value: '1', label: 'core-de-02 (xray)' },
  { value: '2', label: 'edge-eu-01 (haproxy)' },
  { value: '3', label: 'exit-us-03 (xray)' },
] as const;

function SelectDemo(args: SelectProps) {
  const [value, setValue] = useState('all');
  return (
    <div className="max-w-xs">
      <Select
        {...args}
        value={value}
        onValueChange={(next) => {
          setValue(next);
          args.onValueChange?.(next);
        }}
      />
    </div>
  );
}

const meta = preview.meta({
  title: 'UI/Select',
  component: Select,
  args: {
    ariaLabel: 'Select telemetry target',
    options: OPTIONS,
    value: 'all',
    onValueChange: fn(),
  },
});

export const Default = meta.story({
  render: (args) => <SelectDemo {...args} />,
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('combobox', { name: 'Select telemetry target' })).toBeVisible();
  },
});

export const SmallWithError = meta.story({
  args: {
    size: 'sm',
    hasError: true,
    placeholder: 'Choose transport',
    value: '',
    options: [
      { value: 'xhttp', label: 'XHTTP' },
      { value: 'vision', label: 'XTLS Vision' },
    ],
  },
});
