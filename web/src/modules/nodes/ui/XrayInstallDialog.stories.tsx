import preview from '../../../../.storybook/preview';
import { ApiError } from '@/api/client';
import { XrayInstallDialog } from './XrayInstallDialog';

const meta = preview.meta({
  title: 'Nodes/XrayInstallDialog',
  component: XrayInstallDialog,
  args: {
    open: true,
    nodeName: 'core-de-02',
    submitting: false,
    onOpenChange: () => {},
    onSubmit: () => {},
  },
});

export const FreshInstall = meta.story({
  args: {
    open: true,
    nodeName: 'agent-fresh-01',
    installedVersion: undefined,
    managed: false,
  },
});

export const UpgradeManaged = meta.story({
  args: {
    open: true,
    nodeName: 'core-de-02',
    installedVersion: '25.4.0',
    managed: true,
  },
});

export const ConflictVersionAlreadyInstalled = meta.story({
  args: {
    open: true,
    nodeName: 'core-de-02',
    installedVersion: '25.5.1',
    managed: true,
    submitError: new ApiError({
      status: 409,
      code: 'version_already_installed',
      error: 'xray v25.5.1 is already installed on node',
    }),
  },
});

export const ConflictInstallInProgress = meta.story({
  args: {
    open: true,
    nodeName: 'core-de-02',
    installedVersion: '25.4.0',
    managed: true,
    submitError: new ApiError({
      status: 409,
      code: 'install_in_progress',
      error: 'another core installation job is already active',
    }),
  },
});

export const RussianLocale = meta.story({
  globals: {
    lang: 'ru',
  },
  args: {
    open: true,
    nodeName: 'core-de-02',
    installedVersion: '25.4.0',
    managed: true,
  },
});
