import { fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_CHAINS, MOCK_NODES } from '@/app/mocks/fixtures';
import { buildMockNodeDetail } from '@/app/mocks/fixturesNodeDetail';
import { handlers } from '@/app/mocks/handlers';
import { NodeCoreTab } from './NodeCoreTab';

const xrayDetail = buildMockNodeDetail(1)!;
const haproxyDetail = buildMockNodeDetail(2)!;

const meta = preview.meta({
  title: 'Nodes/NodeCoreTab',
  component: NodeCoreTab,
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'xray',
        core_configured: true,
        core_running: true,
        last_core_version: '25.5.1',
        installed_cores: [
          { type: 'xray', available: true, version: '25.5.1', service_active: true, managed: true },
          { type: 'haproxy', available: false, service_active: false, managed: false },
        ],
      },
    },
    chains: MOCK_CHAINS,
    nodes: MOCK_NODES,
    activatingCore: null,
    coreSwitchPending: false,
    syncPending: false,
    restartPending: false,
    coreInstallStatus: null,
    coreInstallActive: false,
    onActivateCore: fn(),
    onDeactivateCore: fn(),
    onSync: fn(),
    onRestart: fn(),
    onOpenXrayInstall: fn(),
    onDismissCoreInstall: fn(),
    onDirtyChange: fn(),
  },
});

export const ActiveXray = meta.story({});

export const ActiveXrayWithInstallProgress = meta.story({
  args: {
    coreInstallActive: true,
    coreInstallStatus: {
      job_id: 'inst-core-tab-1',
      core_type: 'xray',
      state: 'testing',
      version: 'v25.6.0',
      previous_version: 'v25.5.1',
      progress_pct: 72,
    },
  },
});

export const ActiveHAProxy = meta.story({
  args: {
    detail: {
      ...haproxyDetail,
      node: {
        ...haproxyDetail.node,
        core_type: 'haproxy',
        core_configured: true,
        core_running: true,
        last_core_version: '2.8.5',
        installed_cores: [
          { type: 'haproxy', available: true, version: '2.8.5', service_active: true, managed: false },
          { type: 'xray', available: false, service_active: false, managed: false },
        ],
      },
    },
  },
});

export const UnconfiguredCoreSetup = meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'none',
        core_configured: false,
        core_running: false,
        installed_cores: [
          { type: 'xray', available: false, service_active: false, managed: false },
          { type: 'haproxy', available: true, version: '2.8.5', service_active: false, managed: false },
        ],
      },
    },
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});
