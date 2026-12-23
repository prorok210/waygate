import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, fn, userEvent, within } from 'storybook/test';
import { ChainQuickPresetsBar } from './ChainQuickPresetsBar';

const meta: Meta<typeof ChainQuickPresetsBar> = {
  title: 'Chains/ChainQuickPresetsBar',
  component: ChainQuickPresetsBar,
  args: {
    onSelectPreset: fn(),
  },
};

export default meta;
type Story = StoryObj<typeof ChainQuickPresetsBar>;

export const Default: Story = {
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('chain-preset-xray-reality'));
    expect(args.onSelectPreset).toHaveBeenCalledWith('xray-reality');
  },
};

export const Disabled: Story = {
  args: {
    disabled: true,
  },
};
