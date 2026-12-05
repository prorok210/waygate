import preview from '../../../../.storybook/preview';
import type { FleetAggregates } from '../model/fleetStatus';
import { FleetHealthCard } from './FleetHealthCard';

const baseAggregates: FleetAggregates = {
  totalNodes: 3,
  enabledCount: 3,
  disabledCount: 0,
  onlineCount: 2,
  needsAttentionCount: 1,
  inSyncCount: 2,
  xrayTotal: 2,
  xrayUp: 1,
  haproxyTotal: 1,
  haproxyUp: 1,
  unconfiguredTotal: 0,
  unconfiguredUp: 0,
  reportingNodesCount: 2,
  totalRxBps: 48_700_000,
  totalTxBps: 57_600_000,
  totalThroughput: { value: '850.4', unit: 'Mbps', formatted: '850.4 Mbps', numericMbps: 850.4 },
  attentionNodeNames: ['exit-us-03'],
};

const meta = preview.meta({
  title: 'Overview/FleetHealthCard',
  component: FleetHealthCard,
  args: {
    aggregates: baseAggregates,
    gatewaysCount: 2,
    unmutedFiringAlerts: 1,
  },
});

export const ConfiguredOnly = meta.story({});

export const WithAgentOnlyNodes = meta.story({
  args: {
    aggregates: {
      ...baseAggregates,
      totalNodes: 4,
      enabledCount: 4,
      onlineCount: 3,
      inSyncCount: 3,
      unconfiguredTotal: 1,
      unconfiguredUp: 1,
      reportingNodesCount: 3,
    },
    unmutedFiringAlerts: 0,
  },
});

export const AllClearWithAgentOnly = meta.story({
  args: {
    aggregates: {
      ...baseAggregates,
      totalNodes: 4,
      enabledCount: 4,
      onlineCount: 4,
      needsAttentionCount: 0,
      inSyncCount: 4,
      xrayUp: 2,
      unconfiguredTotal: 1,
      unconfiguredUp: 1,
      reportingNodesCount: 4,
      attentionNodeNames: [],
    },
    unmutedFiringAlerts: 0,
  },
});

export const RussianLocale = meta.story({
  args: {
    aggregates: {
      ...baseAggregates,
      totalNodes: 4,
      enabledCount: 4,
      onlineCount: 3,
      inSyncCount: 3,
      unconfiguredTotal: 1,
      unconfiguredUp: 1,
      reportingNodesCount: 3,
    },
    unmutedFiringAlerts: 1,
  },
  globals: {
    locale: 'ru',
  },
});
