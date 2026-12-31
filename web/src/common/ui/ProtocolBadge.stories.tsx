import { expect } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { ProtocolBadge } from './ProtocolBadge';

const meta = preview.meta({
  title: 'UI/ProtocolBadge',
  component: ProtocolBadge,
  args: {
    protocol: 'xhttp',
  },
});

const SHOWCASE_PROTOCOLS = [
  'vless',
  'xhttp',
  'vision',
  'hysteria2',
  'anytls',
  'tuic',
  'vmess',
  'trojan',
  'shadowsocks',
  'socks',
  'ws',
  'grpc',
  'httpupgrade',
  'tcp',
  'udp',
] as const;

export const AllProtocols = meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      {SHOWCASE_PROTOCOLS.map((protocol) => (
        <ProtocolBadge key={protocol} protocol={protocol} size="xs" />
      ))}
    </div>
  ),
  play: async ({ canvasElement }) => {
    const badges = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(badges.length).toBe(SHOWCASE_PROTOCOLS.length);
  },
});

export const WithIconsAndSuffixes = meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      <ProtocolBadge protocol="vless" suffix="reality" showIcon size="sm" />
      <ProtocolBadge protocol="hysteria2" suffix="udp" showIcon size="sm" />
      <ProtocolBadge protocol="anytls" showIcon size="sm" />
      <ProtocolBadge protocol="socks" suffix="5" showIcon size="sm" />
      <ProtocolBadge protocol="trojan" showIcon size="sm" />
      <ProtocolBadge protocol="shadowsocks" showIcon size="sm" />
      <ProtocolBadge protocol="custom-proto" size="xs" />
    </div>
  ),
});

export const TruncatedInNarrowCell = meta.story({
  render: () => (
    <div className="flex max-w-[140px] items-center gap-1">
      <ProtocolBadge protocol="hysteria2" size="xs" truncate />
      <ProtocolBadge protocol="httpupgrade" size="xs" truncate />
    </div>
  ),
});
