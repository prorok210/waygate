import { expect, fn, waitFor } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { handlers } from '@/app/mocks/handlers';
import { MOCK_MIRRORS } from '@/app/mocks/mirrorStore';
import { MirrorDeleteDialog } from './MirrorDeleteDialog';
import { MirrorFormDrawer } from './MirrorFormDrawer';
import { MirrorsSettingsTab } from './MirrorsSettingsTab';
import { MirrorsTable } from './MirrorsTable';
import { NodeMirrorsCard } from './NodeMirrorsCard';

const REVERSE_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[3]!,
  connection_mode: 'reverse',
  tunnel: {
    connected: true,
    transport: 'mtls',
    remote_addr: '198.51.100.84:51234',
    uptime_sec: 14400,
  },
};

const DIRECT_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  connection_mode: 'direct',
};

const STORY_NODES: Schemas['NodeDTO'][] = [DIRECT_NODE, REVERSE_NODE];

const ALL_STATUS_MIRRORS: Schemas['MirrorDTO'][] = [
  MOCK_MIRRORS[0]!,
  {
    ...MOCK_MIRRORS[0]!,
    id: 3,
    domain: 'prov-fi.example.com',
    url: 'https://prov-fi.example.com:2096',
    status: 'provisioning',
    last_check_at: undefined,
    last_latency_ms: 0,
  },
  MOCK_MIRRORS[1]!,
  {
    ...MOCK_MIRRORS[1]!,
    id: 4,
    domain: 'err-fi.example.com',
    url: 'https://err-fi.example.com:8443',
    tls_mode: 'acme_alpn01',
    listen_port: 443,
    auto_dns: false,
    dns_proxied: false,
    cert_not_after: '2026-12-12T00:00:00Z',
    status: 'error',
    consecutive_failures: 4,
    acme_last_error: 'ALPN-01 handshake failed on :443',
    last_error: 'TLS handshake EOF via reverse tunnel',
  },
  {
    ...MOCK_MIRRORS[0]!,
    id: 5,
    domain: 'off-fi.example.com',
    url: 'https://off-fi.example.com:8443',
    enabled: false,
    status: 'disabled',
  },
];

const meta = preview.meta({
  title: 'Mirrors/ManagedMirrors',
  component: MirrorsSettingsTab,
  parameters: { useMsw: true },
  args: {
    nodes: STORY_NODES,
  },
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
});

export const SettingsTabDefault = meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('settings-mirrors-tab')).toBeVisible();
    await expect((await canvas.findAllByText('https://sub-fi.example.com')).length).toBeGreaterThan(0);
  },
});

export const TableAllStatuses = meta.story({
  render: () => (
    <MirrorsTable
      mirrors={ALL_STATUS_MIRRORS}
      loading={false}
      error={null}
      onRetry={fn()}
      search=""
      onSearchChange={fn()}
      busyMirrorId={null}
      copiedId={null}
      onCopyUrl={fn()}
      onCheck={fn()}
      onToggleEnabled={fn()}
      onInspect={fn()}
      onEdit={fn()}
      onDelete={fn()}
      onAddMirror={fn()}
    />
  ),
  play: async ({ canvas }) => {
    await expect((await canvas.findAllByText('https://err-fi.example.com:8443')).length).toBeGreaterThan(0);
    await expect((await canvas.findAllByText('Error')).length).toBeGreaterThan(0);
  },
});

export const TableEmpty = meta.story({
  render: () => (
    <MirrorsTable
      mirrors={[]}
      loading={false}
      error={null}
      onRetry={fn()}
      search=""
      onSearchChange={fn()}
      busyMirrorId={null}
      copiedId={null}
      onCopyUrl={fn()}
      onCheck={fn()}
      onToggleEnabled={fn()}
      onInspect={fn()}
      onEdit={fn()}
      onDelete={fn()}
      onAddMirror={fn()}
    />
  ),
});

export const DrawerCreatePreflight = meta.story({
  render: () => (
    <MirrorFormDrawer
      open
      onOpenChange={fn()}
      editingMirror={null}
      defaultNodeId={4}
      nodes={STORY_NODES}
      onSaved={fn()}
    />
  ),
  play: async ({ userEvent }) => {
    const body = document.body;
    const subInput = await waitFor(
      () => {
        const el = body.querySelector<HTMLInputElement>('#mirror-subdomain');
        expect(el).toBeTruthy();
        return el!;
      },
      { timeout: 5_000 },
    );
    expect(subInput.value.length).toBeGreaterThan(0);
    await userEvent.click(
      await waitFor(
        () => {
          const el = body.querySelector<HTMLButtonElement>('[data-testid="mirror-regenerate-subdomain"]');
          expect(el).toBeTruthy();
          return el!;
        },
        { timeout: 5_000 },
      ),
    );
    await waitFor(
      () => {
        expect(body.querySelector('[data-testid="mirror-url-preview"]')?.textContent).toContain(
          '.example.com',
        );
      },
      { timeout: 5_000 },
    );
  },
});

export const SettingsDefaultsTab = meta.story({
  render: () => <MirrorsSettingsTab nodes={STORY_NODES} section="defaults" />,
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('settings-mirror-defaults-tab')).toBeVisible();
    await expect(await canvas.findByTestId('bound-zone-row-example.com')).toBeVisible();
  },
});

export const DrawerEditACMEWithError = meta.story({
  render: () => (
    <MirrorFormDrawer
      open
      onOpenChange={fn()}
      editingMirror={{
        ...MOCK_MIRRORS[1]!,
        acme_last_error: 'Cloudflare TXT propagation timed out',
      }}
      defaultNodeId={4}
      nodes={STORY_NODES}
      onSaved={fn()}
    />
  ),
  play: async () => {
    await waitFor(
      () => {
        expect(document.body.textContent).toContain('Cloudflare TXT propagation timed out');
      },
      { timeout: 5_000 },
    );
  },
});

export const DeleteDialogWithAutoDnsCleanup = meta.story({
  render: () => (
    <MirrorDeleteDialog
      mirror={MOCK_MIRRORS[1]!}
      onOpenChange={fn()}
      loading={false}
      onConfirm={async () => {}}
    />
  ),
  play: async () => {
    await waitFor(
      () => {
        expect(document.body.querySelector('[data-testid="mirror-delete-cleanup-dns"]')).toBeTruthy();
      },
      { timeout: 5_000 },
    );
  },
});

export const NodeDetailMirrorsCard = meta.story({
  render: () => <NodeMirrorsCard node={REVERSE_NODE} onAddMirror={fn()} onEditMirror={fn()} />,
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('node-mirrors-card')).toBeVisible();
  },
});

export const SettingsTabRussian = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect((await canvas.findAllByText('Зеркала подписок')).length).toBeGreaterThan(0);
  },
});

const XRAY_NO_MUX_REVERSE_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[2]!,
  connection_mode: 'reverse',
  core_type: 'xray',
  exit_sni_mux: false,
  behind_sni_mux: false,
  tunnel: {
    connected: true,
    transport: 'mtls',
    remote_addr: '203.0.113.77:51234',
    uptime_sec: 7200,
  },
};

const HAPROXY_REVERSE_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[1]!,
  connection_mode: 'reverse',
  core_type: 'haproxy',
  tunnel: {
    connected: true,
    transport: 'mtls',
    remote_addr: '198.51.100.42:51234',
    uptime_sec: 7200,
  },
};

export const DrawerStage3PreflightHints = meta.story({
  render: () => (
    <MirrorFormDrawer
      open
      onOpenChange={fn()}
      editingMirror={null}
      defaultNodeId={3}
      nodes={[REVERSE_NODE, HAPROXY_REVERSE_NODE, XRAY_NO_MUX_REVERSE_NODE]}
      onSaved={fn()}
    />
  ),
  play: async ({ userEvent }) => {
    const body = document.body;
    const toggle = await waitFor(
      () => {
        const el = body.querySelector<HTMLButtonElement>('[data-testid="mirror-advanced-toggle"]');
        expect(el).toBeTruthy();
        return el!;
      },
      { timeout: 5_000 },
    );
    await userEvent.click(toggle);
    const portInput = await waitFor(
      () => {
        const el = body.querySelector<HTMLInputElement>('#mirror-listen-port');
        expect(el).toBeTruthy();
        return el!;
      },
      { timeout: 5_000 },
    );
    await userEvent.clear(portInput);
    await userEvent.type(portInput, '443');
    await waitFor(
      () => {
        const panel = body.querySelector('[data-testid="mirror-preflight-result"]');
        expect(panel).toBeTruthy();
        expect(panel?.textContent).toMatch(/occupied by Xray/i);
      },
      { timeout: 5_000 },
    );
  },
});
