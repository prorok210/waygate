import { useState } from 'react';
import { expect, fn } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { SegmentedControl, type SegmentedControlProps } from './index';

const RANGES = [
  { value: '1h', label: '1h' },
  { value: '6h', label: '6h' },
  { value: '24h', label: '24h' },
  { value: '7d', label: '7d' },
] as const;

function SegmentedControlDemo(args: SegmentedControlProps<string>) {
  const [value, setValue] = useState<string>(args.value);
  return (
    <SegmentedControl
      {...args}
      value={value}
      onValueChange={(next) => {
        setValue(next);
        args.onValueChange(next);
      }}
    />
  );
}

const meta = preview.meta({
  title: 'UI/SegmentedControl',
  component: SegmentedControl,
  args: {
    value: '1h',
    onValueChange: fn(),
    options: RANGES,
    'aria-label': 'Telemetry range',
  },
});

export const Default = meta.story({
  render: (args) => <SegmentedControlDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    const opt24h = canvas.getByRole('radio', { name: '24h' });
    await userEvent.click(opt24h);
    await expect(opt24h).toHaveAttribute('aria-checked', 'true');
  },
});

export const MixedCaseAndLowercase = meta.story({
  render: () => (
    <SegmentedControlDemo
      aria-label="Sniffing protocol"
      value="http"
      onValueChange={fn()}
      size="sm"
      options={[
        { value: 'http', label: 'http' },
        { value: 'tls', label: 'tls' },
        { value: 'Auto', label: 'Auto' },
      ]}
    />
  ),
  play: async ({ canvasElement }) => {
    const httpRadio = canvasElement.querySelector('.waygate-pill-label-lower');
    await expect(httpRadio).not.toBeNull();
  },
});

export const Underline = meta.story({
  render: () => (
    <div className="border-b border-line-divider">
      <SegmentedControlDemo
        variant="underline"
        aria-label="Configuration mode"
        value="managed"
        onValueChange={fn()}
        options={[
          { value: 'managed', label: 'Builder' },
          { value: 'raw', label: 'Raw' },
        ]}
      />
    </div>
  ),
  play: async ({ canvas, userEvent }) => {
    const rawRadio = canvas.getByRole('radio', { name: 'Raw' });
    await userEvent.click(rawRadio);
    await expect(rawRadio).toHaveAttribute('aria-checked', 'true');
  },
});
