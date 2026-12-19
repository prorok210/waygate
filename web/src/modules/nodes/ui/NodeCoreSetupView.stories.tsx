import preview from '../../../../.storybook/preview';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { NodeCoreSetupView } from './NodeCoreSetupView';

const baseNode = MOCK_NODES[0]!;

const meta = preview.meta({
  title: 'Nodes/NodeCoreSetupView',
  component: NodeCoreSetupView,
  args: {
    node: {
      ...baseNode,
      core_type: 'none',
      core_configured: false,
      core_running: false,
      installed_cores: [
        { type: 'xray', available: false, service_active: false, managed: false },
        { type: 'haproxy', available: true, version: '2.8.5', service_active: false, managed: false },
      ],
    },
    activatingCore: null,
    installActive: false,
    onActivateCore: () => {},
    onOpenXrayInstall: () => {},
    onOpenSingboxInstall: () => {},
  },
});

export const XrayNotInstalled = meta.story({});

export const XrayInstalledManaged = meta.story({
  args: {
    node: {
      ...baseNode,
      core_type: 'none',
      core_configured: false,
      core_running: false,
      installed_cores: [
        { type: 'xray', available: true, version: '25.5.1', service_active: false, managed: true },
        { type: 'haproxy', available: true, version: '2.8.5', service_active: false, managed: false },
        { type: 'singbox', available: true, version: '1.12.0', service_active: false, managed: true },
      ],
    },
  },
});

export const SingboxOfficialBuild = meta.story({
  args: {
    node: {
      ...baseNode,
      core_type: 'none',
      core_configured: false,
      core_running: false,
      installed_cores: [
        { type: 'xray', available: true, version: '25.5.1', service_active: false, managed: true },
        { type: 'haproxy', available: true, version: '2.8.5', service_active: false, managed: false },
        {
          type: 'singbox',
          available: true,
          version: '1.12.0',
          service_active: false,
          managed: true,
          build_tags: { known: true, has_v2ray_api: false, has_clash_api: true },
        },
      ],
    },
  },
});

export const ActivatingXray = meta.story({
  args: {
    activatingCore: 'xray',
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});
