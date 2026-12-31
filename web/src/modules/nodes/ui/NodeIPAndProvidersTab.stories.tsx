import { HttpResponse, http } from 'msw';
import { expect, fn, userEvent, waitFor, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { buildMockNodeDetail } from '@/app/mocks/fixturesNodeDetail';
import { handlers } from '@/app/mocks/handlers';
import { NodeIPAndProvidersTab } from './NodeIPAndProvidersTab';

const detail1 = buildMockNodeDetail(1)!;
const detail3 = buildMockNodeDetail(3)!;
const unboundDetail = buildMockNodeDetail(4)!;

const HEALTHY_CHECKS: Schemas['IPCheckDTO'][] = [
  {
    id: 9101,
    node_id: detail1.node.id,
    node_name: detail1.node.name,
    family: 'ipv4',
    ip: '192.0.2.10',
    port: 443,
    ok: true,
    rtt_ms: 14,
    detail: 'tls 1.3 ok (sni=edge.example.com)',
    checked_at: '2026-12-02T14:58:00Z',
  },
  {
    id: 9102,
    node_id: detail1.node.id,
    node_name: detail1.node.name,
    family: 'ipv6',
    ip: '2001:db8:a:1ffd::',
    port: 443,
    ok: true,
    rtt_ms: 19,
    detail: 'tls 1.3 ok (sni=edge.example.com)',
    checked_at: '2026-12-02T14:58:01Z',
  },
];

const MIXED_LONG_ERROR_CHECKS: Schemas['IPCheckDTO'][] = [
  HEALTHY_CHECKS[0]!,
  {
    id: 9103,
    node_id: detail1.node.id,
    node_name: detail1.node.name,
    family: 'ipv6',
    ip: '2001:db8:a:1ffd::1',
    port: 443,
    ok: false,
    rtt_ms: 0,
    detail: 'tcp connect failed: dial tcp6 [2001:db8:a:1ffd::1]:443: connect: no route to host',
    checked_at: '2026-12-02T14:58:05Z',
  },
];

async function waitForButtonsSettled(canvasElement: HTMLElement) {
  await waitFor(
    () => {
      const busyButtons = canvasElement.querySelectorAll('button[disabled][aria-busy="true"]');
      expect(busyButtons.length).toBe(0);
    },
    { timeout: 5_000 },
  );
}

const meta = preview.meta({
  title: 'Nodes/NodeIPAndProvidersTab',
  component: NodeIPAndProvidersTab,
  parameters: { layout: 'padded', useMsw: true },
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
  args: {
    detail: detail1,
    onEditNode: fn(),
  },
});

export const DefaultBoundNode = meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByRole('button', { name: 'Run IP Check' })).toBeEnabled();
    await expect(canvas.queryByRole('button', { name: 'Edit IP' })).toBeNull();
    await expect(canvas.queryByText('Host IP in sync')).toBeNull();
    await expect(canvas.getByTestId('node-ip-card-ipv4')).toBeVisible();
    await expect(canvas.getByTestId('bound-provider-meta-2')).toHaveTextContent('Zone ID:');
    await expect(canvas.getAllByText('[2001:db8::10]:443').length).toBeGreaterThan(0);
    await waitForButtonsSettled(canvasElement);
  },
});

export const HostIpDriftedBanner = meta.story({
  args: {
    detail: detail3,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const driftBanner = await canvas.findByTestId('host-ip-drift-banner');
    await expect(driftBanner).toBeVisible();
    await expect(driftBanner).toHaveTextContent('203.0.113.77 → 203.0.113.88');
    await expect(canvas.getByTestId('apply-detected-ip-btn')).toBeEnabled();
    await waitForButtonsSettled(canvasElement);
  },
});

export const DualStackDriftTunnelPeer = meta.story({
  args: {
    detail: {
      ...detail1,
      node: {
        ...detail1.node,
        public_ipv4: '192.0.2.10',
        public_ipv6: '2001:db8::10',
        detected_ipv4: '198.51.100.77',
        detected_ipv6: '2001:db8::99',
        detected_ip_source: 'tunnel_peer',
        detected_ip_at: '2026-12-02T14:58:00Z',
        ipv4_drift: true,
        ipv6_drift: true,
      },
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const driftBanner = await canvas.findByTestId('host-ip-drift-banner');
    await expect(driftBanner).toHaveTextContent('IPv4: 192.0.2.10 → 198.51.100.77');
    await expect(driftBanner).toHaveTextContent('IPv6: 2001:db8::10 → 2001:db8::99');
    await expect(canvas.getByText(/Tunnel peer/i)).toBeVisible();
    await expect(canvas.getByRole('switch', { name: 'Sync DNS after applying' })).toBeChecked();
    await waitForButtonsSettled(canvasElement);
  },
});

export const HealthChecksHealthyRows = meta.story({
  args: {
    detail: { ...detail1, latest_ip_checks: HEALTHY_CHECKS },
  },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/ip/checks', () => HttpResponse.json({ items: HEALTHY_CHECKS })),
      ...handlers,
    );
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const region = await canvas.findByRole('region', { name: 'Latest IP Health Checks' });
    const table = within(region).queryByRole('table');
    if (table) {
      await expect(within(table).getAllByText('tls 1.3 ok (sni=edge.example.com)')).toHaveLength(2);
      await expect(getComputedStyle(table).tableLayout).toBe('fixed');
    }
    await waitForButtonsSettled(canvasElement);
  },
});

export const HealthChecksLongErrorDetail = meta.story({
  args: {
    detail: { ...detail1, latest_ip_checks: MIXED_LONG_ERROR_CHECKS },
  },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/ip/checks', () => HttpResponse.json({ items: MIXED_LONG_ERROR_CHECKS })),
      ...handlers,
    );
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const region = await canvas.findByRole('region', { name: 'Latest IP Health Checks' });
    const errorMsg = 'tcp connect failed: dial tcp6 [2001:db8:a:1ffd::1]:443: connect: no route to host';
    const table = within(region).queryByRole('table');
    if (table) {
      await expect(await within(table).findByText(errorMsg)).toBeVisible();
      await expect(getComputedStyle(table).tableLayout).toBe('fixed');

      const headers = within(table).getAllByRole('columnheader');
      await expect(headers).toHaveLength(6);
      const checkedAtRect = headers[0]!.getBoundingClientRect();
      const familyRect = headers[1]!.getBoundingClientRect();
      const endpointRect = headers[2]!.getBoundingClientRect();
      const resultRect = headers[3]!.getBoundingClientRect();
      const rttRect = headers[4]!.getBoundingClientRect();
      const detailRect = headers[5]!.getBoundingClientRect();
      await expect(checkedAtRect.width).toBeGreaterThanOrEqual(195);
      await expect(familyRect.width).toBeGreaterThanOrEqual(90);
      await expect(endpointRect.width).toBeGreaterThanOrEqual(170);
      await expect(resultRect.width).toBeGreaterThanOrEqual(110);
      await expect(rttRect.width).toBeGreaterThanOrEqual(75);
      await expect(detailRect.width).toBeGreaterThanOrEqual(200);
      await expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(
        document.documentElement.clientWidth + 1,
      );
    } else {
      await expect(await within(region).findByText(errorMsg)).toBeVisible();
    }
    await waitForButtonsSettled(canvasElement);
  },
});

export const UnboundManualNode = meta.story({
  args: {
    detail: {
      ...unboundDetail,
      node: {
        ...unboundDetail.node,
        detected_ipv4: '',
        detected_ipv6: '',
        detected_ip_source: undefined,
        detected_ip_at: null,
        ipv4_drift: false,
        ipv6_drift: false,
      },
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByText('Not detected yet')).toBeVisible();
    await expect(canvas.getByText('No DNS provider bound to this node yet.')).toBeVisible();
    await waitForButtonsSettled(canvasElement);
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  args: {
    detail: { ...detail3, latest_ip_checks: MIXED_LONG_ERROR_CHECKS },
  },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/ip/checks', () => HttpResponse.json({ items: MIXED_LONG_ERROR_CHECKS })),
      ...handlers,
    );
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByText('Расхождение IP хоста')).toBeVisible();
    await waitForButtonsSettled(canvasElement);
  },
});

export const SyncDnsInteractiveFlow = meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const syncBtn = await canvas.findByTestId('node-sync-dns-btn');
    await expect(syncBtn).toBeEnabled();
    await userEvent.click(syncBtn);
    const confirmBtn = await within(document.body).findByTestId('node-sync-dns-confirm-btn');
    await userEvent.click(confirmBtn);
    const banner = await canvas.findByTestId('node-dns-sync-result');
    await expect(banner).toHaveTextContent('Updated');
    await waitForButtonsSettled(canvasElement);
  },
});
