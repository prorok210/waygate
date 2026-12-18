import preview from '../../../../.storybook/preview';
import type { ClusterPendingChangesResponse } from '@/api/types';
import { PendingChangesBar } from './PendingChangesBar';

const multiDisruptivePending: ClusterPendingChangesResponse = {
  has_pending: true,
  pending_count: 4,
  disruptive_count: 3,
  nodes: [
    {
      node_id: 1,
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
      node_id: 3,
      node_name: 'entry-ha-03',
      core_type: 'haproxy',
      restart_mode: 'reload_graceful',
      disruptive: false,
      reason: 'config_changed',
    },
    {
      node_id: 4,
      node_name: 'entry-xr-04',
      core_type: 'xray',
      restart_mode: 'restart',
      disruptive: true,
      reason: 'config_changed',
      last_error: 'dial tcp 198.51.100.40:9223: connect: connection refused',
    },
  ],
};

const gracefulOnlyPending: ClusterPendingChangesResponse = {
  has_pending: true,
  pending_count: 1,
  disruptive_count: 0,
  nodes: [
    {
      node_id: 3,
      node_name: 'entry-ha-03',
      core_type: 'haproxy',
      restart_mode: 'reload_graceful',
      disruptive: false,
      reason: 'config_changed',
    },
  ],
};

const meta = preview.meta({
  title: 'Cluster/PendingChangesBar',
  component: PendingChangesBar,
  args: {
    pending: multiDisruptivePending,
    applying: false,
    onOpenModal: () => {},
  },
});

export const DisruptiveWithOverflow = meta.story({});

export const GracefulOnly = meta.story({
  args: {
    pending: gracefulOnlyPending,
  },
});

export const EmptyHidden = meta.story({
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

export const LongNamesOverflow = meta.story({
  args: {
    pending: {
      has_pending: true,
      pending_count: 5,
      disruptive_count: 4,
      nodes: [
        {
          ...multiDisruptivePending.nodes[0]!,
          node_name: 'edge-eu-central-frankfurt-primary-ingress-01.example.com',
        },
        {
          ...multiDisruptivePending.nodes[1]!,
          node_name: 'relay-ap-southeast-singapore-backup-node-02.example.com',
        },
        {
          ...multiDisruptivePending.nodes[2]!,
          node_name: 'entry-us-east-virginia-haproxy-passthrough-03.example.com',
        },
        {
          ...multiDisruptivePending.nodes[3]!,
          node_name: 'exit-nl-amsterdam-high-capacity-node-04.example.com',
        },
        {
          node_id: 5,
          node_name: 'exit-fi-helsinki-secondary-node-05.example.com',
          core_type: 'xray',
          restart_mode: 'restart',
          disruptive: true,
          reason: 'config_changed',
        },
      ],
    },
  },
});

export const MobileViewport = meta.story({
  globals: {
    viewport: { value: 'mobile' },
  },
  decorators: [
    (Story) => (
      <div className="w-[375px] max-w-full">
        <Story />
      </div>
    ),
  ],
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});
