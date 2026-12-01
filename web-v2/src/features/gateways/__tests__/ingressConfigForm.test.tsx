import { describe, expect, it, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { IngressConfigForm } from '../IngressConfigForm';
import { createDefaultIngressState, serializeIngressConfig } from '../ingressSerializer';

describe('IngressConfigForm', () => {
  it('shows Confirmed Node Ingress for VLESS and Gateway / Raw Ingress for SS, VMess, and Trojan, serializing valid URIs', async () => {
    const user = userEvent.setup();
    const onGenerate = vi.fn();

    render(<IngressConfigForm initialProtocol="vless" onGenerateRawConfig={onGenerate} />);

    expect(screen.getByText('Confirmed Node Ingress')).toBeInTheDocument();

    // Switch to Shadowsocks
    await user.click(screen.getByRole('radio', { name: /Shadowsocks/i }));
    expect(screen.getByText('Gateway / Raw Ingress')).toBeInTheDocument();

    await user.type(screen.getByLabelText(/Password \/ PSK/i), 'example-ss-secret');
    await user.click(screen.getByRole('button', { name: 'Apply to Raw Config' }));

    expect(onGenerate).toHaveBeenCalledWith(
      expect.stringMatching(/^ss:\/\/.+@198\.51\.100\.40:8388$/),
      'shadowsocks',
    );

    // Switch to VMess
    await user.click(screen.getByRole('radio', { name: /VMess/i }));
    expect(screen.getByText('Gateway / Raw Ingress')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Apply to Raw Config' }));

    expect(onGenerate).toHaveBeenLastCalledWith(expect.stringMatching(/^vmess:\/\/.+$/), 'vmess');

    // Switch to WireGuard
    await user.click(screen.getByRole('radio', { name: /WireGuard/i }));
    await user.type(screen.getByLabelText(/Interface PrivateKey/i), 'example-wg-privkey');
    await user.type(screen.getByLabelText(/Peer PublicKey/i), 'example-wg-pubkey');
    await user.click(screen.getByRole('button', { name: 'Apply to Raw Config' }));

    expect(onGenerate).toHaveBeenLastCalledWith(expect.stringContaining('[Interface]'), 'wireguard');
  });

  it('omits httpupgrade from VLESS transport options and rejects it plus mismatched socks/http auth in serializer', () => {
    render(<IngressConfigForm initialProtocol="vless" onGenerateRawConfig={vi.fn()} />);

    const transportSelect = screen.getByLabelText('Transport');
    const optionValues = within(transportSelect)
      .getAllByRole('option')
      .map((opt) => (opt as HTMLOptionElement).value);
    expect(optionValues).toEqual(['xhttp', 'tcp', 'ws', 'grpc']);
    expect(optionValues).not.toContain('httpupgrade');

    const vlessHttpUpgrade = serializeIngressConfig({
      ...createDefaultIngressState('vless'),
      transport: 'httpupgrade',
      security: 'none',
    });
    expect(vlessHttpUpgrade.error).toMatch(/httpupgrade/i);
    expect(vlessHttpUpgrade.raw).toBe('');

    const socksPassNoUser = serializeIngressConfig({
      ...createDefaultIngressState('socks'),
      username: '',
      password: 'example-password',
    });
    expect(socksPassNoUser.error).toMatch(/username/i);

    const httpPassNoUser = serializeIngressConfig({
      ...createDefaultIngressState('http'),
      username: '',
      password: 'example-password',
    });
    expect(httpPassNoUser.error).toMatch(/username/i);

    const socksUserNoPass = serializeIngressConfig({
      ...createDefaultIngressState('socks'),
      username: 'alice',
      password: '',
    });
    expect(socksUserNoPass.error).toMatch(/password/i);

    const socksAnon = serializeIngressConfig({
      ...createDefaultIngressState('socks'),
      username: '',
      password: '',
    });
    expect(socksAnon.error).toBeNull();
    expect(socksAnon.raw).toBe('socks5://198.51.100.40:443');
  });

  it('keeps trojan default password empty and renders role=alert buildError near Apply to Raw Config (S07.2)', async () => {
    const user = userEvent.setup();
    const onGenerate = vi.fn();

    expect(createDefaultIngressState('trojan').password).toBe('');

    render(<IngressConfigForm initialProtocol="vless" onGenerateRawConfig={onGenerate} />);

    await user.click(screen.getByRole('radio', { name: /Trojan/i }));
    const applyBtn = screen.getByRole('button', { name: 'Apply to Raw Config' });
    await user.click(applyBtn);

    expect(onGenerate).not.toHaveBeenCalled();

    const alert = screen.getByRole('alert');
    expect(alert).toHaveTextContent('Trojan password is required.');
    // Ensure the alert sits near the Apply to Raw Config footer action (immediately preceding sibling)
    expect(alert.nextElementSibling).toContainElement(applyBtn);
  });
});
