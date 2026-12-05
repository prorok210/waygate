import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { UpstreamProtocol } from '@/api/types';
import { IngressProtocolBadge } from './IngressProtocolBadge';

const PROTOCOLS: readonly UpstreamProtocol[] = [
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
    <div className="flex flex-wrap items-center gap-2">
      {PROTOCOLS.map((protocol) => (
        <IngressProtocolBadge key={protocol} protocol={protocol} />
      ))}
    </div>
  ),
  play: async ({ canvasElement }) => {
    const badges = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(badges.length).toBe(PROTOCOLS.length);
  },
});
