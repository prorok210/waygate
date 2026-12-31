import { describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { CopyableValue, CoreBadge, CoreIcon, ProtocolBadge, SecurityBadge, ToastProvider } from '@/common/ui';
import { getProtocolToneClass } from '@/common/protocolTone';

describe('Standardized Badges (ProtocolBadge, CoreBadge, SecurityBadge)', () => {
  it('assigns distinct color token pairs to all 10 proxy protocols and renders suffix / icons', () => {
    const protocols = [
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

    const classes = protocols.map((p) => getProtocolToneClass(p));
    expect(new Set(classes).size).toBe(protocols.length);

    render(
      <div>
        <ProtocolBadge protocol="vless" suffix="vision" data-testid="pb-vless" />
        <ProtocolBadge protocol="anytls" data-testid="pb-anytls" />
        <ProtocolBadge protocol="wireguard" showIcon label="WireGuard" data-testid="pb-wg" />
      </div>,
    );

    const vless = screen.getByTestId('pb-vless');
    expect(vless).toHaveTextContent('vless · vision');
    expect(vless.className).toContain('bg-teal-tint');
    expect(vless.className).toContain('mono');

    const anytls = screen.getByTestId('pb-anytls');
    expect(anytls).toHaveTextContent('anytls');
    expect(anytls.className).toContain('bg-cyan-tint');

    const wg = screen.getByTestId('pb-wg');
    expect(wg).toHaveTextContent('WireGuard');
    expect(wg.className).toContain('bg-ok-tint');
    expect(wg.querySelector('svg')).not.toBeNull();
  });

  it('renders CoreBadge and CoreIcon with canonical labels and brand tone classes', () => {
    render(
      <div>
        <CoreBadge coreType="xray" data-testid="core-xray" />
        <CoreBadge coreType="singbox" data-testid="core-singbox" />
        <CoreBadge coreType="haproxy" data-testid="core-haproxy" />
        <CoreIcon coreType="none" title="Unconfigured core" />
      </div>,
    );

    expect(screen.getByTestId('core-xray')).toHaveTextContent('Xray');
    expect(screen.getByTestId('core-xray').className).toContain('bg-teal-tint');
    expect(screen.getByTestId('core-singbox')).toHaveTextContent('sing-box');
    expect(screen.getByTestId('core-singbox').className).toContain('bg-violet-tint');
    expect(screen.getByTestId('core-haproxy')).toHaveTextContent('HAProxy');
    expect(screen.getByTestId('core-haproxy').className).toContain('bg-orchid-tint');
    expect(screen.getByTitle('Unconfigured core')).toBeInTheDocument();
  });

  it('renders SecurityBadge with warning highlight for none and calm styling for REALITY / TLS 1.3', () => {
    render(
      <div>
        <SecurityBadge mode="reality" data-testid="sec-reality" />
        <SecurityBadge mode="tls" data-testid="sec-tls" />
        <SecurityBadge mode="none" label="None (Loopback)" data-testid="sec-none" />
      </div>,
    );

    expect(screen.getByTestId('sec-reality')).toHaveTextContent('REALITY');
    expect(screen.getByTestId('sec-reality').className).toContain('bg-input');

    expect(screen.getByTestId('sec-tls')).toHaveTextContent('TLS 1.3');
    expect(screen.getByTestId('sec-tls').className).toContain('bg-input');

    expect(screen.getByTestId('sec-none')).toHaveTextContent('None (Loopback)');
    expect(screen.getByTestId('sec-none').className).toContain('bg-warn-tint');
  });
});

describe('CopyableValue', () => {
  it('renders em-dash for empty values and copies raw value with toast while stopping row propagation', async () => {
    const user = userEvent.setup({ delay: null });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    });
    const onParentClick = vi.fn();

    render(
      <ToastProvider>
        <div onClick={onParentClick}>
          <CopyableValue value="   " />
          <CopyableValue
            value="198.51.100.42"
            display="198.51…42"
            label="IPv4"
            align="end"
            testId="copy-ipv4"
            valueTestId="copy-ipv4-text"
          />
        </div>
      </ToastProvider>,
    );

    expect(screen.getByText('—')).toBeInTheDocument();
    expect(screen.getByTestId('copy-ipv4-text')).toHaveTextContent('198.51…42');

    await user.click(screen.getByTestId('copy-ipv4'));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith('198.51.100.42'));
    expect(onParentClick).not.toHaveBeenCalled();
    expect(await screen.findByText(/Copied IPv4/i)).toBeInTheDocument();
  });

  it('works cleanly without ToastProvider and supports stopPropagation=false', async () => {
    const user = userEvent.setup({ delay: null });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    });
    const onParentClick = vi.fn();

    render(
      <div onClick={onParentClick}>
        <CopyableValue value="2001:db8::42" stopPropagation={false} testId="copy-v6" />
      </div>,
    );

    await user.click(screen.getByTestId('copy-v6'));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith('2001:db8::42'));
    expect(onParentClick).toHaveBeenCalledTimes(1);
  });
});
