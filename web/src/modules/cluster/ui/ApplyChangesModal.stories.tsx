import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { ApplyChangesModal } from './ApplyChangesModal';

const mixedPending: Schemas['ClusterPendingChangesResponse'] = {
  has_pending: true,
  pending_count: 3,
  disruptive_count: 2,
  nodes: [
    {
      node_id: 3,
      node_name: 'exit-eu-01',
      core_type: 'xray',
      restart_mode: 'restart',
      disruptive: true,
      reason: 'config_changed',
    },
    {
      node_id: 2,
      node_name: 'relay-sb-02',
      core_type: 'singbox',
      restart_mode: 'reload_disruptive',
      disruptive: true,
      reason: 'not_applied',
    },
    {
      node_id: 1,
      node_name: 'entry-ha-03',
      core_type: 'haproxy',
      restart_mode: 'reload_graceful',
      disruptive: false,
      reason: 'config_changed',
    },
  ],
};

const meta = preview.meta({
  title: 'Cluster/ApplyChangesModal',
  component: ApplyChangesModal,
  args: {
    open: true,
    pending: mixedPending,
    applying: false,
    applyError: null,
    onOpenChange: () => {},
    onConfirmApply: () => {},
  },
});

export const MixedCoresReverseTopo = meta.story({});

export const GracefulHAProxyOnly = meta.story({
  args: {
    pending: {
      has_pending: true,
      pending_count: 1,
      disruptive_count: 0,
      nodes: [mixedPending.nodes[2]!],
    },
  },
});

export const PartialFailureRetry = meta.story({
  args: {
    applyError:
      'cluster reconcile failed on node relay-sb-02 (apply): dial tcp 198.51.100.20:9223: connect: connection refused',
    pending: {
      has_pending: true,
      pending_count: 2,
      disruptive_count: 1,
      nodes: [
        {
          ...mixedPending.nodes[1]!,
          last_error: 'dial tcp 198.51.100.20:9223: connect: connection refused',
        },
        mixedPending.nodes[2]!,
      ],
    },
  },
});

export const EmptyState = meta.story({
  args: {
    pending: {
      has_pending: false,
      pending_count: 0,
      disruptive_count: 0,
      nodes: [],
    },
  },
});

export const ApplyingLoading = meta.story({
  args: {
    applying: true,
  },
});

export const MobileViewport = meta.story({
  globals: {
    viewport: { value: 'mobile' },
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});

export const ObservedDrift = meta.story({
  args: {
    pending: {
      has_pending: true,
      pending_count: 2,
      disruptive_count: 1,
      nodes: [
        {
          node_id: 3,
          node_name: 'exit-eu-01',
          core_type: 'xray',
          restart_mode: 'restart',
          disruptive: true,
          reason: 'observed_drift',
        },
        {
          node_id: 1,
          node_name: 'entry-ha-03',
          core_type: 'haproxy',
          restart_mode: 'reload_graceful',
          disruptive: false,
          reason: 'observed_drift',
        },
      ],
    },
  },
});
