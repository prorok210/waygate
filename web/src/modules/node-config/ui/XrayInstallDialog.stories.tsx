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
    locale: 'ru',
  },
  args: {
    open: true,
    nodeName: 'core-de-02',
    installedVersion: '25.4.0',
    managed: true,
  },
});

const MOCK_SINGBOX_CATALOG = {
  items: [
    {
      version: '1.12.2',
      tag: 'v1.12.2',
      published_at: '2026-12-10T10:00:00Z',
      latest: true,
      prerelease: false,
      asset_name: 'sing-box-1.12.2-linux-amd64.tar.gz',
      sha256: 'a3f9c81e72b04d6f81c2e5a9b4d70f3e6c8a1b2d9e4f7a0c3b6d8e1f49b2d710',
      download_url:
        'https://github.com/SagerNet/sing-box/releases/download/v1.12.2/sing-box-1.12.2-linux-amd64.tar.gz',
    },
    {
      version: '1.11.4',
      tag: 'v1.11.4',
      published_at: '2026-10-14T10:00:00Z',
      latest: false,
      prerelease: false,
      asset_name: 'sing-box-1.11.4-linux-amd64.tar.gz',
      sha256: '9c1d4e7f2a8b5c0d3e6f9a2b5c8d1e4f7a0b3c6d9e2f5a8b1c4d7e0f3a6b9c84',
      download_url:
        'https://github.com/SagerNet/sing-box/releases/download/v1.11.4/sing-box-1.11.4-linux-amd64.tar.gz',
    },
  ],
  loading: false,
  error: false,
  arch: 'amd64',
  repo: 'SagerNet/sing-box',
  includePrerelease: false,
  onIncludePrereleaseChange: () => {},
  onRefresh: () => {},
};

export const SingboxReleasePicker = meta.story({
  args: {
    open: true,
    nodeName: 'edge-eu-01',
    coreType: 'singbox',
    installedVersion: '1.11.4',
    managed: true,
    releaseCatalog: MOCK_SINGBOX_CATALOG,
  },
});

export const GitHubUnavailableFallback = meta.story({
  args: {
    open: true,
    nodeName: 'edge-eu-01',
    coreType: 'singbox',
    releaseCatalog: {
      items: [],
      loading: false,
      error: true,
      arch: 'amd64',
      includePrerelease: false,
      onIncludePrereleaseChange: () => {},
      onRefresh: () => {},
    },
  },
});
