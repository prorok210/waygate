import { fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { MOCK_METRICS_SUMMARY } from '@/app/mocks/fixturesOps';
import { buildSortedFleetRows } from '../model/fleetStatus';
import { LiveFleetList } from './LiveFleetList';

const metricsById = new Map(MOCK_METRICS_SUMMARY.nodes.map((m) => [m.node_id, m]));
const mixedRows = buildSortedFleetRows(MOCK_NODES, metricsById);

const meta = preview.meta({
  title: 'Overview/LiveFleetList',
  component: LiveFleetList,
  args: {
    rows: mixedRows,
    totalNodesCount: MOCK_NODES.length,
    enabledNodesCount: MOCK_NODES.filter((n) => n.enabled).length,
    scope: 'all' as const,
    onScopeChange: fn(),
    washedNodeIds: new Set<number>(),
    reducedMotion: true,
    busyActions: {},
    rowErrors: {},
    onSyncNode: fn(),
    onRequestRestart: fn(),
  },
});

export const MixedWithAgentOnly = meta.story({});

export const EmptyFiltered = meta.story({
  args: {
    rows: [],
    totalNodesCount: MOCK_NODES.length,
    enabledNodesCount: 0,
    scope: 'enabled' as const,
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});
