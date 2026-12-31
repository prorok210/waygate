import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { getProtocolToneClass } from '../../protocolTone';
import { ProtocolBadge } from '../ProtocolBadge';

describe('getProtocolToneClass', () => {
  it('assigns distinct semantic tone classes to primary chain protocols and transports', () => {
    const tones = new Set([
      getProtocolToneClass('xhttp'),
      getProtocolToneClass('vision'),
      getProtocolToneClass('hysteria2'),
      getProtocolToneClass('anytls'),
      getProtocolToneClass('socks'),
      getProtocolToneClass('shadowsocks'),
      getProtocolToneClass('trojan'),
      getProtocolToneClass('vmess'),
    ]);
    expect(tones.size).toBe(8);
  });

  it('normalizes case/whitespace and falls back to neutral slate for unknown protocols', () => {
    expect(getProtocolToneClass('  HYSTERIA2 ')).toBe(getProtocolToneClass('hysteria2'));
    expect(getProtocolToneClass('ss')).toBe(getProtocolToneClass('shadowsocks'));
    expect(getProtocolToneClass('socks5')).toBe(getProtocolToneClass('socks'));
    expect(getProtocolToneClass('unknown-proto')).toBe(getProtocolToneClass(''));
  });
});

describe('ProtocolBadge', () => {
  it('renders protocol label, optional suffix, and optional icon cleanly', () => {
    const { rerender } = render(<ProtocolBadge protocol="xhttp" size="xs" />);
    expect(screen.getByText('xhttp')).toBeInTheDocument();

    rerender(<ProtocolBadge protocol="vless" suffix="reality" showIcon size="sm" />);
    expect(screen.getByText('vless · reality')).toBeInTheDocument();

    rerender(<ProtocolBadge protocol="hysteria2" label="HY2" />);
    expect(screen.getByText('HY2')).toBeInTheDocument();
  });
});
