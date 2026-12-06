import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { summarizeClusterIPStatus } from '@/modules/ip';
import { MOCK_IP_CHECKS, MOCK_IP_ROTATIONS } from '@/app/mocks/fixturesOps';
import { IPHealthCard } from './IPHealthCard';

const mixedSummary = summarizeClusterIPStatus(MOCK_IP_CHECKS, MOCK_IP_ROTATIONS);
const healthySummary = summarizeClusterIPStatus(
  MOCK_IP_CHECKS.filter((c) => c.ok),
  [],
);
const emptySummary = summarizeClusterIPStatus([], []);

const meta = preview.meta({
  title: 'Overview/IPHealthCard',
  component: IPHealthCard,
  args: {
    summary: mixedSummary,
  },
});

export const MixedFailingAndActiveRotation = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByText('exit-us-03')).toBeVisible();
    await expect(canvas.getByText(/#801/)).toBeVisible();
    await expect(canvas.queryByRole('button', { name: /Run IP Checks/i })).not.toBeInTheDocument();
  },
});

export const AllHealthy = meta.story({
  args: {
    summary: healthySummary,
  },
});

export const NoChecksRecorded = meta.story({
  args: {
    summary: emptySummary,
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});
