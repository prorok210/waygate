import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { getRadixSelectOptions } from '@/test/testUtils';
import { createDefaultIngressState, serializeIngressConfig } from '../model/ingressSerializer';
import { IngressConfigForm } from '../ui/IngressConfigForm';

describe('IngressConfigForm', () => {
  it('starts with empty form values, shows RFC 5737 / example.com strictly as placeholders, and never injects sample values on protocol switch (C3 fix)', async () => {
    const user = userEvent.setup({ delay: null });
    render(<IngressConfigForm initialProtocol="vless" onGenerateRawConfig={vi.fn()} />);

    const hostInput = screen.getByLabelText(/Host \/ IP/i);
    const portInput = screen.getByLabelText(/^Port/i);
    const uuidInput = screen.getByLabelText(/Client UUID/i);
    const sniInput = screen.getByLabelText(/^SNI$/i);

    expect(hostInput).toHaveValue('');
    expect(hostInput).toHaveAttribute('placeholder', '198.51.100.40');
    expect(portInput).toHaveValue('');
    expect(portInput).toHaveAttribute('placeholder', '443');
    expect(uuidInput).toHaveValue('');
    expect(sniInput).toHaveValue('');
    expect(sniInput).toHaveAttribute('placeholder', 'up.example.com');

    // Switching across protocols must NEVER inject 198.51.100.40, UUIDs, or example.com into values
    await user.click(screen.getByRole('radio', { name: /Shadowsocks/i }));
    expect(screen.getByLabelText(/Host \/ IP/i)).toHaveValue('');
    expect(screen.getByLabelText(/^Port/i)).toHaveValue('');
    expect(screen.getByLabelText(/^Port/i)).toHaveAttribute('placeholder', '8388');

    await user.click(screen.getByRole('radio', { name: /VMess/i }));
    expect(screen.getByLabelText(/Host \/ IP/i)).toHaveValue('');
    expect(screen.getByLabelText(/Client UUID/i)).toHaveValue('');
    expect(screen.getByLabelText(/^SNI$/i)).toHaveValue('');

    await user.click(screen.getByRole('radio', { name: /WireGuard/i }));
    expect(screen.getByLabelText(/Host \/ IP/i)).toHaveValue('');
    expect(screen.getByLabelText(/^Port/i)).toHaveValue('');
    expect(screen.getByLabelText(/^Port/i)).toHaveAttribute('placeholder', '51820');
    expect(screen.getByLabelText(/Interface Address/i)).toHaveValue('');
    expect(screen.getByLabelText(/Interface Address/i)).toHaveAttribute('placeholder', '10.250.0.2/32');
  });

  it('shows Confirmed Node Ingress for VLESS and Gateway / Raw Ingress for SS, VMess, and WireGuard, serializing valid URIs', async () => {
    const user = userEvent.setup({ delay: null });
    const onGenerate = vi.fn();

    render(<IngressConfigForm initialProtocol="vless" onGenerateRawConfig={onGenerate} />);

    expect(screen.getByText('Confirmed Node Ingress')).toBeInTheDocument();

    // Switch to Shadowsocks and enter values explicitly
    await user.click(screen.getByRole('radio', { name: /Shadowsocks/i }));
    expect(screen.getByText('Gateway / Raw Ingress')).toBeInTheDocument();

    await user.type(screen.getByLabelText(/Host \/ IP/i), '198.51.100.40');
    await user.type(screen.getByLabelText(/^Port/i), '8388');
    await user.type(screen.getByLabelText(/Password \/ PSK/i), 'example-ss-secret');
    await user.click(screen.getByRole('button', { name: 'Apply to Raw Config' }));

    expect(onGenerate).toHaveBeenCalledWith(
      expect.stringMatching(/^ss:\/\/.+@198\.51\.100\.40:8388$/),
      'shadowsocks',
    );

    // Switch to VMess (host stays preserved as user-typed; port & UUID must be filled by user)
    await user.click(screen.getByRole('radio', { name: /VMess/i }));
    expect(screen.getByText('Gateway / Raw Ingress')).toBeInTheDocument();
    await user.type(screen.getByLabelText(/^Port/i), '443');
    await user.type(screen.getByLabelText(/Client UUID/i), '11111111-2222-4333-8444-555555555555');
    await user.click(screen.getByRole('button', { name: 'Apply to Raw Config' }));

    expect(onGenerate).toHaveBeenLastCalledWith(expect.stringMatching(/^vmess:\/\/.+$/), 'vmess');

    // Switch to WireGuard
    await user.click(screen.getByRole('radio', { name: /WireGuard/i }));
    await user.type(screen.getByLabelText(/^Port/i), '51820');
    await user.type(screen.getByLabelText(/Interface PrivateKey/i), 'example-wg-privkey');
    await user.type(screen.getByLabelText(/Peer PublicKey/i), 'example-wg-pubkey');
    await user.type(screen.getByLabelText(/Interface Address/i), '10.250.0.2/32');
    await user.click(screen.getByRole('button', { name: 'Apply to Raw Config' }));

    expect(onGenerate).toHaveBeenLastCalledWith(expect.stringContaining('[Interface]'), 'wireguard');
  });

  it('omits httpupgrade from VLESS transport options and rejects it plus mismatched socks/http auth in serializer', async () => {
    const user = userEvent.setup({ delay: null });
    render(<IngressConfigForm initialProtocol="vless" onGenerateRawConfig={vi.fn()} />);

    const transportSelect = screen.getByLabelText('Transport');
    const optionValues = (await getRadixSelectOptions(user, transportSelect)).map((opt) => opt.value);
    expect(optionValues).toEqual(['xhttp', 'tcp', 'ws', 'grpc']);
    expect(optionValues).not.toContain('httpupgrade');

    const vlessHttpUpgrade = serializeIngressConfig({
      ...createDefaultIngressState('vless'),
      host: '198.51.100.40',
      port: '443',
      uuid: '11111111-2222-4333-8444-555555555555',
      transport: 'httpupgrade',
      security: 'none',
    });
    expect(vlessHttpUpgrade.error).toMatch(/httpupgrade/i);
    expect(vlessHttpUpgrade.raw).toBe('');

    const socksPassNoUser = serializeIngressConfig({
      ...createDefaultIngressState('socks'),
      host: '198.51.100.40',
      port: '443',
      username: '',
      password: 'example-password',
    });
    expect(socksPassNoUser.error).toMatch(/username/i);

    const httpPassNoUser = serializeIngressConfig({
      ...createDefaultIngressState('http'),
      host: '198.51.100.40',
      port: '443',
      username: '',
      password: 'example-password',
    });
    expect(httpPassNoUser.error).toMatch(/username/i);

    const socksUserNoPass = serializeIngressConfig({
      ...createDefaultIngressState('socks'),
      host: '198.51.100.40',
      port: '443',
      username: 'alice',
      password: '',
    });
    expect(socksUserNoPass.error).toMatch(/password/i);

    const socksAnon = serializeIngressConfig({
      ...createDefaultIngressState('socks'),
      host: '198.51.100.40',
      port: '443',
      username: '',
      password: '',
    });
    expect(socksAnon.error).toBeNull();
    expect(socksAnon.raw).toBe('socks5://198.51.100.40:443');
  });

  it('keeps trojan default password empty and renders role=alert buildError near Apply to Raw Config (S07.2)', async () => {
    const user = userEvent.setup({ delay: null });
    const onGenerate = vi.fn();

    expect(createDefaultIngressState('trojan').password).toBe('');

    render(<IngressConfigForm initialProtocol="vless" onGenerateRawConfig={onGenerate} />);

    await user.click(screen.getByRole('radio', { name: /Trojan/i }));
    await user.type(screen.getByLabelText(/Host \/ IP/i), '198.51.100.40');
    await user.type(screen.getByLabelText(/^Port/i), '443');
    const applyBtn = screen.getByRole('button', { name: 'Apply to Raw Config' });
    await user.click(applyBtn);

    expect(onGenerate).not.toHaveBeenCalled();

    const alert = screen.getByRole('alert');
    expect(alert).toHaveTextContent('Trojan password is required.');
    expect(alert.nextElementSibling).toContainElement(applyBtn);
  });
});
