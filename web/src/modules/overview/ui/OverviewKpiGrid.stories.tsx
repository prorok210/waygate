import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { FleetAggregates } from '../model/fleetStatus';
import type { OverviewTrafficSummary } from '../model/trafficSummary';
import { OverviewKpiGrid } from './OverviewKpiGrid';

const defaultAggregates: FleetAggregates = {
  totalNodes: 4,
  enabledCount: 4,
  disabledCount: 0,
  onlineCount: 3,
  degradedCount: 1,
  unreachableCount: 0,
  pendingCount: 0,
  needsAttentionCount: 1,
  xrayTotal: 2,
  xrayUp: 1,
  haproxyTotal: 1,
  haproxyUp: 1,
  unconfiguredTotal: 1,
  unconfiguredUp: 1,
  reportingNodesCount: 3,
  totalRxBps: 49_020_000,
  totalTxBps: 57_880_000,
  totalThroughput: { value: '855.2', unit: 'Mbps', formatted: '855.2 Mbps', numericMbps: 855.2 },
  attentionNodeNames: ['exit-us-03'],
};

const defaultTraffic: OverviewTrafficSummary = {
  totalUsedBytes: 144_955_146_240,
  activeUsedBytes: 91_268_055_040,
  inactiveUsedBytes: 53_687_091_200,
  totalCount: 3,
  activeCount: 2,
  usedValue: '135',
  usedUnit: 'GiB',
  usedFormatted: '135 GiB',
  activeUsedFormatted: '85.0 GiB',
  inactiveUsedFormatted: '50.0 GiB',
};

const meta = preview.meta({
  title: 'Overview/OverviewKpiGrid',
  component: OverviewKpiGrid,
  args: {
    aggregates: defaultAggregates,
    traffic: defaultTraffic,
    subscriptions: {
      total: 3,
      active: 2,
      limited: 1,
      expiredOrDisabled: 0,
      activeUsers: 2,
      totalUsers: 3,
    },
    alerts: {
      unmutedFiringCount: 1,
      critical: 1,
      warning: 0,
      resolvedCount: 2,
    },
  },
});

export const DefaultCluster = meta.story({
  play: async ({ canvas }) => {
    const throughputLink = canvas.getByText('Cluster Throughput').closest('a');
    await expect(throughputLink).toHaveAttribute('href', '/nodes');
    await expect(canvas.getByText('75% online')).toBeVisible();
    await expect(canvas.getByText('85.0 GiB')).toBeVisible();
    await expect(canvas.getByText('50.0 GiB')).toBeVisible();
    await expect(canvas.queryByText(/Quota Pool/i)).not.toBeInTheDocument();
    await expect(canvas.queryByText(/Unlimited/i)).not.toBeInTheDocument();
  },
});

export const AllHealthyUnlimitedTraffic = meta.story({
  args: {
    aggregates: {
      ...defaultAggregates,
      onlineCount: 4,
      degradedCount: 0,
      needsAttentionCount: 0,
      reportingNodesCount: 4,
      attentionNodeNames: [],
    },
    traffic: {
      totalUsedBytes: 2_319_282_339_840,
      activeUsedBytes: 2_319_282_339_840,
      inactiveUsedBytes: 0,
      totalCount: 12,
      activeCount: 12,
      usedValue: '2.11',
      usedUnit: 'TiB',
      usedFormatted: '2.11 TiB',
      activeUsedFormatted: '2.11 TiB',
      inactiveUsedFormatted: '0 B',
    },
    subscriptions: {
      total: 12,
      active: 12,
      limited: 0,
      expiredOrDisabled: 0,
      activeUsers: 9,
      totalUsers: 9,
    },
    alerts: {
      unmutedFiringCount: 0,
      critical: 0,
      warning: 0,
      resolvedCount: 0,
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('100% online')).toBeVisible();
    await expect(canvas.getByText('2.11')).toBeVisible();
    await expect(canvas.queryByText(/Unlimited/i)).not.toBeInTheDocument();
    await expect(canvas.queryByText(/quota/i)).not.toBeInTheDocument();
  },
});

export const EmptyCluster = meta.story({
  args: {
    aggregates: {
      ...defaultAggregates,
      totalNodes: 0,
      enabledCount: 0,
      disabledCount: 0,
      onlineCount: 0,
      degradedCount: 0,
      needsAttentionCount: 0,
      reportingNodesCount: 0,
      totalRxBps: 0,
      totalTxBps: 0,
      totalThroughput: { value: '0', unit: 'bps', formatted: '0 bps', numericMbps: 0 },
      attentionNodeNames: [],
    },
    traffic: {
      totalUsedBytes: 0,
      activeUsedBytes: 0,
      inactiveUsedBytes: 0,
      totalCount: 0,
      activeCount: 0,
      usedValue: '0',
      usedUnit: 'B',
      usedFormatted: '0 B',
      activeUsedFormatted: '0 B',
      inactiveUsedFormatted: '0 B',
    },
    subscriptions: {
      total: 0,
      active: 0,
      limited: 0,
      expiredOrDisabled: 0,
      activeUsers: 0,
      totalUsers: 0,
    },
    alerts: {
      unmutedFiringCount: 0,
      critical: 0,
      warning: 0,
      resolvedCount: 0,
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('0 nodes')).toBeVisible();
  },
});

export const CriticalOutage = meta.story({
  args: {
    aggregates: {
      ...defaultAggregates,
      totalNodes: 4,
      enabledCount: 3,
      disabledCount: 1,
      onlineCount: 0,
      degradedCount: 1,
      unreachableCount: 2,
      needsAttentionCount: 3,
      reportingNodesCount: 0,
      totalRxBps: 0,
      totalTxBps: 0,
      totalThroughput: { value: '0', unit: 'bps', formatted: '0 bps', numericMbps: 0 },
    },
    alerts: {
      unmutedFiringCount: 4,
      critical: 3,
      warning: 1,
      resolvedCount: 0,
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('0% online')).toBeVisible();
    await expect(canvas.getByText('3 critical')).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('Общий трафик')).toBeVisible();
    await expect(canvas.getByText('Огранич. / неакт.')).toBeVisible();
    await expect(canvas.getByText('75% онлайн')).toBeVisible();
    await expect(canvas.queryByText(/Безлимит/i)).not.toBeInTheDocument();
    await expect(canvas.queryByText(/Лимит квот/i)).not.toBeInTheDocument();
  },
});
