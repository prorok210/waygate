import { expect, fn, userEvent } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { RingGauge } from './index';

const meta = preview.meta({
  title: 'UI/RingGauge',
  component: RingGauge,
  args: {
    centerValue: 3,
    centerLabel: 'Nodes',
    slices: [
      { id: 'up', label: 'Healthy', value: 2, color: 'ok' },
      { id: 'degraded', label: 'Degraded', value: 1, color: 'warn' },
    ],
  },
});

export const FleetHealth = meta.story({});

export const MultiCoreSplit = meta.story({
  args: {
    centerValue: '39',
    centerLabel: 'Sessions',
    slices: [
      { id: 'xray', label: 'Xray VLESS', value: 17, color: 'teal' },
      { id: 'haproxy', label: 'HAProxy L4', value: 22, color: 'orchid' },
    ],
  },
});

export const InteractiveSliceClick = meta.story({
  args: {
    onSliceClick: fn(),
  },
  play: async ({ args, canvas }) => {
    const healthyBtn = canvas.getByRole('button', { name: /Healthy/i });
    await userEvent.click(healthyBtn);
    await expect(args.onSliceClick).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'up', label: 'Healthy', value: 2, color: 'ok' }),
    );
  },
});
