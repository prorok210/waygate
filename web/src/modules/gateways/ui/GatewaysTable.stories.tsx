import { expect, fn } from 'storybook/test';
import type { Schemas } from '@/api/types';
import preview from '../../../../.storybook/preview';
import { GatewaysTable } from './GatewaysTable';

function makeStoryGateway(
  id: number,
  protocol: Schemas['UpstreamProtocol'],
  probeState: 'healthy' | 'failed' | 'unprobed',
): Schemas['GatewayDTO'] {
  return {
    id,
    name: `gw-${protocol}-0${id}`,
    protocol,
    summary: {
      protocol,
      host: `198.51.100.${10 + id}`,
      port: protocol === 'wireguard' ? 51820 : protocol === 'shadowsocks' ? 8388 : 443,
      transport: protocol === 'wireguard' ? 'udp' : 'tcp',
      security:
        protocol === 'vless'
          ? 'reality'
          : protocol === 'wireguard'
            ? 'wireguard'
            : protocol === 'socks'
              ? 'none'
              : 'tls',
      ...(protocol === 'vless' || protocol === 'trojan' ? { sni: 'up.example.com' } : {}),
    },
    last_probe_ok: probeState === 'healthy' ? true : probeState === 'failed' ? false : null,
    last_probe_rtt_ms: probeState === 'healthy' ? 24 + id : probeState === 'failed' ? 1500 : 0,
    last_probe_egress_ip: probeState === 'healthy' ? `203.0.113.${10 + id}` : '',
    last_probe_error: probeState === 'failed' ? 'tls handshake timeout' : '',
    last_probe_at: probeState === 'unprobed' ? null : '2026-12-02T14:55:00Z',
    created_at: '2026-12-01T10:00:00Z',
    updated_at: '2026-12-02T14:55:00Z',
  };
}

const ALL_PROTOCOL_ROWS: Schemas['GatewayDTO'][] = [
  makeStoryGateway(1, 'vless', 'healthy'),
  makeStoryGateway(2, 'shadowsocks', 'healthy'),
  makeStoryGateway(3, 'vmess', 'unprobed'),
  makeStoryGateway(4, 'trojan', 'failed'),
  makeStoryGateway(5, 'wireguard', 'healthy'),
  makeStoryGateway(6, 'socks', 'unprobed'),
  makeStoryGateway(7, 'http', 'healthy'),
];

const meta = preview.meta({
  title: 'Gateways/GatewaysTable',
  component: GatewaysTable,
  args: {
    gateways: ALL_PROTOCOL_ROWS,
    totalCount: ALL_PROTOCOL_ROWS.length,
    loading: false,
    error: null,
    onRetry: fn(),
    protocolFilter: 'all',
    onProtocolFilterChange: fn(),
    search: '',
    onSearchChange: fn(),
    probeNodeLabel: 'core-de-02',
    onAdd: fn(),
    onProbe: fn(),
    onEdit: fn(),
    onDelete: fn(),
  },
});

export const AllSevenProtocols = meta.story({
  play: async ({ canvasElement }) => {
    const firstRow = canvasElement.querySelector('tbody tr');
    await expect(firstRow).not.toBeNull();
    await expect(firstRow?.querySelector('button[aria-label="Probe"]')).not.toBeNull();
    await expect(firstRow?.querySelector('button[aria-label="Delete"]')).not.toBeNull();
    const editButtons = Array.from(firstRow?.querySelectorAll('button') ?? []).filter(
      (btn) => btn.textContent?.trim() === 'Edit' || btn.getAttribute('aria-label') === 'Edit',
    );
    await expect(editButtons).toHaveLength(0);
  },
});

export const Loading = meta.story({
  args: {
    gateways: [],
    totalCount: 0,
    loading: true,
  },
});

export const Empty = meta.story({
  args: {
    gateways: [],
    totalCount: 0,
  },
});

export const FilteredEmpty = meta.story({
  args: {
    gateways: [],
    totalCount: ALL_PROTOCOL_ROWS.length,
    protocolFilter: 'wireguard',
  },
});

export const ErrorState = meta.story({
  args: {
    gateways: [],
    totalCount: 0,
    error: 'Failed to load external gateways.',
  },
});

export const LongGatewayAndHostOverflow = meta.story({
  args: {
    gateways: [
      {
        ...makeStoryGateway(8, 'vless', 'healthy'),
        name: 'eu-central-frankfurt-primary-upstream-ingress-redundancy-pair-01',
        summary: {
          protocol: 'vless',
          host: 'very-long-external-upstream-endpoint-gateway.eu-central.example.com',
          port: 443,
          transport: 'xhttp',
          security: 'reality',
          sni: 'cdn-assets-very-long-sni-hostname.eu-central.example.com',
        },
      },
    ],
    totalCount: 1,
  },
});

export const IPv6Endpoints = meta.story({
  args: {
    gateways: [
      {
        ...makeStoryGateway(11, 'vless', 'healthy'),
        name: 'gw-v6-primary-01',
        summary: {
          protocol: 'vless',
          host: '2001:db8::55',
          port: 443,
          transport: 'xhttp',
          security: 'reality',
          sni: 'up.example.com',
        },
        last_probe_egress_ip: '2001:db8::55',
      },
      {
        ...makeStoryGateway(12, 'socks', 'unprobed'),
        name: 'gw-v6-compressed-02',
        summary: {
          protocol: 'socks',
          host: '2001:db8::',
          port: 1080,
          transport: 'tcp',
          security: 'none',
        },
      },
    ],
    totalCount: 2,
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain('[2001:db8::55]:443');
    await expect(canvasElement.textContent).toContain('[2001:db8::]:1080');
  },
});

export const MobileViewport = meta.story({
  parameters: {
    viewport: {
      options: {
        mobile390: {
          name: 'Mobile 390×844',
          styles: { width: '390px', height: '844px' },
          type: 'mobile',
        },
      },
    },
  },
  globals: {
    viewport: { value: 'mobile390', isRotated: false },
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});
