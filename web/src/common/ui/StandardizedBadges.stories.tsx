import { expect, within } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { CopyableValue, CoreBadge, CoreIcon, ProtocolBadge, SecurityBadge } from './index';

const meta = preview.meta({
  title: 'UI/StandardizedBadges',
  component: ProtocolBadge,
  args: {
    protocol: 'vless',
  },
});

const PROXY_PROTOCOLS = [
  'vless',
  'hysteria2',
  'anytls',
  'tuic',
  'trojan',
  'vmess',
  'shadowsocks',
  'wireguard',
  'socks5',
  'http',
] as const;

const TRANSPORTS = ['xhttp', 'vision', 'ws', 'grpc', 'httpupgrade', 'tcp', 'udp'] as const;

export const AllProtocolsAndTransports = meta.story({
  render: () => (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        {PROXY_PROTOCOLS.map((proto) => (
          <ProtocolBadge key={proto} protocol={proto} />
        ))}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {PROXY_PROTOCOLS.map((proto) => (
          <ProtocolBadge key={`${proto}-icon`} protocol={proto} showIcon />
        ))}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {TRANSPORTS.map((tr) => (
          <ProtocolBadge key={tr} protocol={tr} />
        ))}
        <ProtocolBadge protocol="vless" suffix="vision" />
      </div>
    </div>
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText('vless · vision')).toBeVisible();
    await expect(canvas.getAllByText('anytls')).toHaveLength(2);
  },
});

export const CoresAndSecurityBadges = meta.story({
  render: () => (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <CoreBadge coreType="xray" />
        <CoreBadge coreType="singbox" />
        <CoreBadge coreType="haproxy" />
        <CoreBadge coreType="none" label="Not configured" />
      </div>
      <div className="flex items-center gap-4">
        <CoreIcon coreType="xray" size={20} title="Xray" />
        <CoreIcon coreType="singbox" size={20} title="sing-box" />
        <CoreIcon coreType="haproxy" size={20} title="HAProxy" />
        <CoreIcon coreType="none" size={20} title="None" />
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <SecurityBadge mode="reality" />
        <SecurityBadge mode="tls" />
        <SecurityBadge mode="none" label="None (Loopback)" />
      </div>
    </div>
  ),
});

export const CopyableAddresses = meta.story({
  render: () => (
    <div className="flex max-w-md flex-col gap-2 rounded-lg border border-line-hairline bg-surface p-4">
      <div className="flex items-center justify-between gap-4">
        <span className="type-meta text-fg-muted">IPv4</span>
        <CopyableValue value="198.51.100.42" label="IPv4" align="end" />
      </div>
      <div className="flex items-center justify-between gap-4">
        <span className="type-meta text-fg-muted">IPv6</span>
        <CopyableValue value="2001:db8:85a3::7334" label="IPv6" align="end" />
      </div>
      <div className="flex items-center justify-between gap-4">
        <span className="type-meta text-fg-muted">Long domain</span>
        <CopyableValue
          value="very-long-edge-gateway-subdomain.eu-central.example.com"
          label="Domain"
          align="end"
        />
      </div>
      <div className="flex items-center justify-between gap-4">
        <span className="type-meta text-fg-muted">Empty</span>
        <CopyableValue value="" align="end" />
      </div>
    </div>
  ),
});

export const LightThemeShowcase = meta.story({
  globals: { theme: 'light' },
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      {PROXY_PROTOCOLS.map((proto) => (
        <ProtocolBadge key={proto} protocol={proto} />
      ))}
      <CoreBadge coreType="xray" />
      <CoreBadge coreType="singbox" />
      <CoreBadge coreType="haproxy" />
      <SecurityBadge mode="none" />
    </div>
  ),
});
