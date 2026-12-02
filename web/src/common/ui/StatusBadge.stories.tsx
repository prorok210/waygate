import preview from '../../../.storybook/preview';
import { StatusBadge, type StatusVariant } from './index';

const meta = preview.meta({
  title: 'UI/StatusBadge',
  component: StatusBadge,
  args: {
    variant: 'up',
  },
});

const SHOWCASE_VARIANTS: readonly StatusVariant[] = [
  'up',
  'degraded',
  'unreachable',
  'disabled',
  'in_sync',
  'drifted',
  'active',
  'limited',
  'critical',
  'warning',
  'verifying',
  'xray',
  'haproxy',
];

export const AllStates = meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      {SHOWCASE_VARIANTS.map((variant) => (
        <StatusBadge key={variant} variant={variant} />
      ))}
    </div>
  ),
});

export const Compact = meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      <StatusBadge variant="xray" size="sm" />
      <StatusBadge variant="haproxy" size="sm" />
      <StatusBadge variant="up" size="sm" />
      <StatusBadge variant="degraded" size="sm" />
    </div>
  ),
});
