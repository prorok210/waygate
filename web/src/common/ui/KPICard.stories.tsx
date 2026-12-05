import { fn } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { KPICard } from './index';

const meta = preview.meta({
  title: 'UI/KPICard',
  component: KPICard,
  args: {
    title: 'Active Fleet Throughput',
    valueInteger: '412',
    valueSuffix: 'Mbps',
  },
});

export const Default = meta.story({
  args: {
    delta: { label: '+14% vs 24h avg', tone: 'ok' },
    breakdownRows: [
      { label: 'Healthy nodes', value: '2 / 3', tone: 'ok' },
      { label: 'Degraded nodes', value: '1', tone: 'warn' },
    ],
    drillTo: '/nodes',
    drillLabel: 'Open nodes inventory',
  },
});

export const ActiveInChart = meta.story({
  args: {
    title: 'Cluster CPU Utilization',
    valueInteger: '44',
    valueSuffix: '%',
    inChart: true,
    onSelectChart: fn(),
    breakdownRows: [{ label: 'Peak node', value: 'exit-us-03 (84.6%)', tone: 'warn' }],
  },
});

export const LowercaseDeltaBadge = meta.story({
  args: {
    title: 'Active Subscriptions',
    valueInteger: '2',
    valueSuffix: '/ 3',
    delta: { label: '67% active', tone: 'warn' },
    breakdownRows: [{ label: 'Limited', value: '1', tone: 'warn' }],
  },
});

export const CompactWithoutBreakdown = meta.story({
  args: {
    title: 'Active Nodes',
    valueInteger: 3,
    valueSuffix: '/ 4',
    delta: { label: '75% online', tone: 'warn' },
    meter: { percent: 75, tone: 'warn', live: true },
    to: '/nodes',
  },
});
