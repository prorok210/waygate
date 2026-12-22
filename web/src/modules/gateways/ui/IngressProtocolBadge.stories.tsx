import { expect } from 'storybook/test';
import type { Schemas } from '@/api/types';
import {
  ProtocolHttpIcon,
  ProtocolShadowsocksIcon,
  ProtocolSocksIcon,
  ProtocolTrojanIcon,
  ProtocolVlessIcon,
  ProtocolVmessIcon,
  ProtocolWireguardIcon,
} from '@/common/ui';
import preview from '../../../../.storybook/preview';
import { IngressProtocolBadge } from './IngressProtocolBadge';

const ALL_PROTOCOLS: readonly Schemas['UpstreamProtocol'][] = [
  'vless',
  'shadowsocks',
  'vmess',
  'trojan',
  'wireguard',
  'socks',
  'http',
];

const meta = preview.meta({
  title: 'Gateways/IngressProtocolBadge',
  component: IngressProtocolBadge,
  args: {
    protocol: 'vless',
  },
});

export const AllProtocols = meta.story({
  render: () => (
    <div className="flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5">
      <div className="flex flex-wrap items-center gap-2">
        {ALL_PROTOCOLS.map((protocol) => (
          <IngressProtocolBadge key={protocol} protocol={protocol} />
        ))}
      </div>

      <div className="flex flex-col gap-2 border-t border-line-divider pt-4">
        <span className="type-header text-fg-muted">14px &amp; 16px Monochrome SVG Scaling</span>
        <div className="flex flex-wrap items-center gap-4 text-fg">
          <span className="inline-flex items-center gap-1.5 type-mono-sm">
            <ProtocolVlessIcon size={14} />
            <ProtocolVlessIcon size={16} />
            <span>VLESS</span>
          </span>
          <span className="inline-flex items-center gap-1.5 type-mono-sm">
            <ProtocolShadowsocksIcon size={14} />
            <ProtocolShadowsocksIcon size={16} />
            <span>SS</span>
          </span>
          <span className="inline-flex items-center gap-1.5 type-mono-sm">
            <ProtocolVmessIcon size={14} />
            <ProtocolVmessIcon size={16} />
            <span>VMess</span>
          </span>
          <span className="inline-flex items-center gap-1.5 type-mono-sm">
            <ProtocolTrojanIcon size={14} />
            <ProtocolTrojanIcon size={16} />
            <span>Trojan</span>
          </span>
          <span className="inline-flex items-center gap-1.5 type-mono-sm">
            <ProtocolWireguardIcon size={14} />
            <ProtocolWireguardIcon size={16} />
            <span>WireGuard</span>
          </span>
          <span className="inline-flex items-center gap-1.5 type-mono-sm">
            <ProtocolSocksIcon size={14} />
            <ProtocolSocksIcon size={16} />
            <span>SOCKS5</span>
          </span>
          <span className="inline-flex items-center gap-1.5 type-mono-sm">
            <ProtocolHttpIcon size={14} />
            <ProtocolHttpIcon size={16} />
            <span>HTTP</span>
          </span>
        </div>
      </div>
    </div>
  ),
  play: async ({ canvasElement }) => {
    const badges = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(badges.length).toBe(ALL_PROTOCOLS.length);
    for (const badge of badges) {
      await expect(getComputedStyle(badge).lineHeight).toBe('12px');
    }
  },
});

export const NarrowContainer = meta.story({
  render: () => (
    <div className="flex w-64 flex-wrap gap-1.5 rounded-md border border-line-hairline bg-surface p-3">
      {ALL_PROTOCOLS.map((protocol) => (
        <IngressProtocolBadge key={protocol} protocol={protocol} />
      ))}
    </div>
  ),
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  render: () => (
    <div className="flex flex-wrap items-center gap-2 rounded-lg border border-line-hairline bg-surface p-4">
      {ALL_PROTOCOLS.map((protocol) => (
        <IngressProtocolBadge key={protocol} protocol={protocol} />
      ))}
    </div>
  ),
});
