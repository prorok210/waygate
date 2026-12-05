import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { FleetAggregates } from '../model/fleetStatus';
import { FleetHealthCard } from './FleetHealthCard';

const mixedAggregates: FleetAggregates = {
  totalNodes: 4,
  enabledCount: 4,
  disabledCount: 0,
  onlineCount: 2,
  degradedCount: 1,
  unreachableCount: 1,
  pendingCount: 0,
  needsAttentionCount: 2,
  xrayTotal: 3,
  xrayUp: 1,
  haproxyTotal: 1,
  haproxyUp: 1,
  unconfiguredTotal: 0,
  unconfiguredUp: 0,
  reportingNodesCount: 2,
  totalRxBps: 48_700_000,
  totalTxBps: 57_600_000,
  totalThroughput: { value: '850.4', unit: 'Mbps', formatted: '850.4 Mbps', numericMbps: 850.4 },
  attentionNodeNames: ['exit-us-03', 'relay-eu-02'],
};

const meta = preview.meta({
  title: 'Overview/FleetHealthCard',
  component: FleetHealthCard,
  args: {
    aggregates: mixedAggregates,
    gatewaysCount: 2,
    failingGatewaysCount: 0,
    unmutedFiringAlerts: 1,
  },
});

export const MixedHealthStates = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByText('In Sync')).toBeVisible();
    await expect(canvas.getByText('Degraded')).toBeVisible();
    await expect(canvas.getByText('Unreachable')).toBeVisible();
    await expect(canvas.queryByText('Pending Poll')).not.toBeInTheDocument();
    await expect(canvas.queryByText('Disabled')).not.toBeInTheDocument();
    await expect(canvas.queryByText(/Xray/i)).not.toBeInTheDocument();
    await expect(canvas.getByRole('link', { name: /External Gateways/i })).toBeVisible();
  },
});

export const AllInSync = meta.story({
  args: {
    aggregates: {
      ...mixedAggregates,
      totalNodes: 4,
      enabledCount: 4,
      onlineCount: 4,
      degradedCount: 0,
      unreachableCount: 0,
      pendingCount: 0,
      needsAttentionCount: 0,
      xrayUp: 3,
      reportingNodesCount: 4,
      attentionNodeNames: [],
    },
    gatewaysCount: 1,
    failingGatewaysCount: 0,
    unmutedFiringAlerts: 0,
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('All monitored services operating normally')).toBeVisible();
    await expect(canvas.getByText('In Sync')).toBeVisible();
    await expect(canvas.queryByText('Degraded')).not.toBeInTheDocument();
    await expect(canvas.queryByText('Unreachable')).not.toBeInTheDocument();
  },
});

export const WithPendingDisabledAndFailingGateway = meta.story({
  args: {
    aggregates: {
      ...mixedAggregates,
      totalNodes: 5,
      enabledCount: 4,
      disabledCount: 1,
      onlineCount: 2,
      degradedCount: 0,
      unreachableCount: 1,
      pendingCount: 1,
      needsAttentionCount: 2,
    },
    gatewaysCount: 3,
    failingGatewaysCount: 1,
    unmutedFiringAlerts: 2,
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('Pending Poll')).toBeVisible();
    await expect(canvas.getByText('Disabled')).toBeVisible();
    await expect(canvas.getByText('1/3 failing')).toBeVisible();
  },
});

export const EmptyFleet = meta.story({
  args: {
    aggregates: {
      totalNodes: 0,
      enabledCount: 0,
      disabledCount: 0,
      onlineCount: 0,
      degradedCount: 0,
      unreachableCount: 0,
      pendingCount: 0,
      needsAttentionCount: 0,
      xrayTotal: 0,
      xrayUp: 0,
      haproxyTotal: 0,
      haproxyUp: 0,
      unconfiguredTotal: 0,
      unconfiguredUp: 0,
      reportingNodesCount: 0,
      totalRxBps: 0,
      totalTxBps: 0,
      totalThroughput: { value: '0', unit: 'bps', formatted: '0 bps', numericMbps: 0 },
      attentionNodeNames: [],
    },
    gatewaysCount: 0,
    failingGatewaysCount: 0,
    unmutedFiringAlerts: 0,
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('No nodes registered yet')).toBeVisible();
    await expect(canvas.getByText('None')).toBeVisible();
    await expect(canvas.queryByRole('img')).not.toBeInTheDocument();
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('Распределение узлов')).toBeVisible();
    await expect(canvas.getByText('Синхронизированы')).toBeVisible();
    await expect(canvas.getByText('Внешние шлюзы')).toBeVisible();
  },
});
