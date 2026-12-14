import preview from '../../../../.storybook/preview';
import { buildMockTimeseries } from '@/app/mocks/fixturesOps';
import {
  buildCoreAvailabilityBuckets,
  classifyCoreUptime,
  computeCoreUptimePct,
} from '../model/nodeTelemetry';
import { NodeCoreAvailabilityStrip } from './NodeCoreAvailabilityStrip';

const healthyPoints = buildMockTimeseries(1, '24h').points;
const healthyBuckets = buildCoreAvailabilityBuckets(healthyPoints);
const healthySummary = classifyCoreUptime(computeCoreUptimePct(healthyPoints), healthyBuckets);

const incidentPoints = healthyPoints.map((p, idx) =>
  idx === 8 || idx === 9 ? { ...p, xray_up_ratio: 0 } : idx === 10 ? { ...p, xray_up_ratio: 0.65 } : p,
);
const incidentBuckets = buildCoreAvailabilityBuckets(incidentPoints);
const incidentSummary = classifyCoreUptime(computeCoreUptimePct(incidentPoints), incidentBuckets);

const meta = preview.meta({
  title: 'Nodes/NodeCoreAvailabilityStrip',
  component: NodeCoreAvailabilityStrip,
  args: {
    buckets: healthyBuckets,
    summary: healthySummary,
    range: '24h',
    coreLabel: 'Xray',
    loading: false,
    error: null,
  },
});

export const Healthy100Pct = meta.story({});

export const WithIncidents = meta.story({
  args: {
    buckets: incidentBuckets,
    summary: incidentSummary,
  },
});

export const Loading = meta.story({
  args: {
    loading: true,
    buckets: [],
    summary: null,
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    buckets: incidentBuckets,
    summary: incidentSummary,
  },
});
