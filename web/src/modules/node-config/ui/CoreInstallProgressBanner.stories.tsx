import preview from '../../../../.storybook/preview';
import { CoreInstallProgressBanner } from './CoreInstallProgressBanner';

const meta = preview.meta({
  title: 'Nodes/CoreInstallProgressBanner',
  component: CoreInstallProgressBanner,
  args: {
    status: {
      job_id: 'inst-story-01',
      core_type: 'xray',
      state: 'verifying',
      version: 'v25.5.1',
      previous_version: 'v25.4.0',
      progress_pct: 55,
    },
  },
});

export const ActiveVerifying = meta.story({});

export const ActiveRestartingReinstall = meta.story({
  args: {
    status: {
      job_id: 'inst-story-02',
      core_type: 'xray',
      state: 'restarting',
      version: 'v25.5.1',
      previous_version: 'v25.5.1',
      reinstall: true,
      progress_pct: 92,
    },
  },
});

export const SucceededUpgrade = meta.story({
  args: {
    status: {
      job_id: 'inst-story-03',
      core_type: 'xray',
      state: 'succeeded',
      version: 'v25.5.1',
      previous_version: 'v25.4.0',
      progress_pct: 100,
    },
    onDismiss: () => {},
  },
});

export const RolledBack = meta.story({
  args: {
    status: {
      job_id: 'inst-story-04',
      core_type: 'xray',
      state: 'rolled_back',
      version: 'v25.5.1',
      previous_version: 'v25.4.0',
      progress_pct: 100,
      error: 'candidate xray -test validation failed: exit status 23',
    },
    onDismiss: () => {},
  },
});

export const Failed = meta.story({
  args: {
    status: {
      job_id: 'inst-story-05',
      core_type: 'xray',
      state: 'failed',
      version: 'v25.5.1',
      progress_pct: 35,
      error: 'download failed: unexpected HTTP 404 from release asset URL',
    },
    onDismiss: () => {},
  },
});

export const RussianRolledBack = meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    status: {
      job_id: 'inst-story-06',
      core_type: 'xray',
      state: 'rolled_back',
      version: 'v25.5.1',
      previous_version: 'v25.4.0',
      progress_pct: 100,
      error: 'candidate xray -test validation failed: exit status 23',
    },
    onDismiss: () => {},
  },
});

export const SingboxFailed = meta.story({
  args: {
    status: {
      job_id: 'inst-story-07',
      core_type: 'singbox',
      state: 'failed',
      version: '1.12.2',
      progress_pct: 50,
      error: 'agent: artifact SHA-256 mismatch',
    },
    onDismiss: () => {},
  },
});
