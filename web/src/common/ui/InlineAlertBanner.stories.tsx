import { fn } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { InlineAlertBanner } from './index';

const meta = preview.meta({
  title: 'UI/InlineAlertBanner',
  component: InlineAlertBanner,
  args: {
    severity: 'warning',
    code: 'HEARTBEAT_DELAYED',
    message: 'exit-us-03 missed 2 consecutive agent heartbeats over wg0.',
  },
});

export const AllSeverities = meta.story({
  render: () => (
    <div className="flex max-w-2xl flex-col gap-3">
      <InlineAlertBanner
        severity="success"
        code="SYNCED"
        message="Cluster configuration applied to all 3 nodes."
      />
      <InlineAlertBanner
        severity="info"
        code="DRY_RUN"
        message="Template validated locally without restarting xray."
      />
      <InlineAlertBanner
        severity="warning"
        code="RATE_LIMITED"
        message="Cloudflare DNS API rate limit encountered during rotation."
        retryAfterSec={30}
        action={{ label: 'Retry', onClick: fn() }}
      />
      <InlineAlertBanner
        severity="error"
        code="APPLY_FAILED"
        message="Agent rejected configuration: invalid reality_short_id length."
        action={{ label: 'Inspect Config', onClick: fn() }}
      />
    </div>
  ),
});
