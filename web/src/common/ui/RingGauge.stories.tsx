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

export const InstrumentDialTrio = meta.story({
  render: () => (
    <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
      <div className="waygate-card flex justify-center rounded-lg border border-line-hairline bg-surface p-4">
        <RingGauge
          percent={42}
          centerValue="42%"
          centerLabel="CPU"
          subtitle="4 cores · 1.24 load"
          tone="teal"
          autoEscalate
          sizeVariant="lg"
        />
      </div>
      <div className="waygate-card flex justify-center rounded-lg border border-line-hairline bg-surface p-4">
        <RingGauge
          percent={78}
          centerValue="78%"
          centerLabel="RAM"
          subtitle="12.5 / 16 GiB"
          tone="info"
          autoEscalate
          sizeVariant="lg"
        />
      </div>
      <div className="waygate-card flex justify-center rounded-lg border border-line-hairline bg-surface p-4">
        <RingGauge
          percent={93}
          centerValue="93%"
          centerLabel="Disk"
          subtitle="148 / 160 GiB"
          tone="teal"
          autoEscalate
          sizeVariant="lg"
        />
      </div>
    </div>
  ),
  play: async ({ canvas }) => {
    await expect(canvas.getByText('42%')).toBeVisible();
    await expect(canvas.getByText('78%')).toBeVisible();
    await expect(canvas.getByText('93%')).toBeVisible();
  },
});
