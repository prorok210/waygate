import preview from '../../../.storybook/preview';
import { SegmentedQuotaBar } from './index';

const GIB = 1024 ** 3;

const meta = preview.meta({
  title: 'UI/SegmentedQuotaBar',
  component: SegmentedQuotaBar,
  args: {
    usedBytes: 68 * GIB,
    limitBytes: 200 * GIB,
    status: 'active',
    resetPeriod: 'Resets monthly',
  },
});

export const NormalUsage = meta.story({
  render: (args) => (
    <div className="max-w-xs">
      <SegmentedQuotaBar {...args} />
    </div>
  ),
});

export const WarningAndLimited = meta.story({
  render: () => (
    <div className="flex max-w-xs flex-col gap-4">
      <SegmentedQuotaBar usedBytes={82 * GIB} limitBytes={100 * GIB} status="active" resetPeriod="Monthly" />
      <SegmentedQuotaBar usedBytes={50 * GIB} limitBytes={50 * GIB} status="limited" resetPeriod="Monthly" />
      <SegmentedQuotaBar usedBytes={17 * GIB} limitBytes={0} status="active" unlimitedLabel="Unlimited" />
    </div>
  ),
});
