import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { getRadixSelectOptions } from '@/test/testUtils';
import { createDefaultIngressState, serializeIngressConfig } from '../model/ingressSerializer';
import { IngressConfigForm } from '../ui/IngressConfigForm';

describe('IngressConfigForm', () => {
  it('starts with empty form values, shows RFC 5737 / example.com strictly as placeholders, and never injects sample values on protocol switch (C3 fix)', async () => {
    const user = userEvent.setup({ delay: null });
    render(<IngressConfigForm initialProtocol="vless" />);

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

  it('omits legacy node-inbound badges and Apply to Raw Config button while keeping protocol outbound headers clean', async () => {
    const user = userEvent.setup({ delay: null });

    render(<IngressConfigForm initialProtocol="vless" />);

    expect(screen.getByText('VLESS Outbound')).toBeInTheDocument();
    expect(screen.queryByText('Confirmed Node Ingress')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Apply to Raw Config' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('radio', { name: /Shadowsocks/i }));
    expect(screen.getByText('Shadowsocks Outbound')).toBeInTheDocument();
    expect(screen.queryByText('Gateway / Raw Ingress')).not.toBeInTheDocument();

    await user.click(screen.getByRole('radio', { name: /VMess/i }));
    expect(screen.getByText('VMess Outbound')).toBeInTheDocument();
    expect(screen.queryByText('Gateway / Raw Ingress')).not.toBeInTheDocument();

    await user.click(screen.getByRole('radio', { name: /WireGuard/i }));
    expect(screen.getByText('WireGuard Peer')).toBeInTheDocument();
  });

  it('omits httpupgrade from VLESS transport options and rejects it plus mismatched socks/http auth in serializer', async () => {
    const user = userEvent.setup({ delay: null });
    render(<IngressConfigForm initialProtocol="vless" />);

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

  it('keeps trojan default password empty and surfaces external validation errors as role=alert', () => {
    expect(createDefaultIngressState('trojan').password).toBe('');

    const serialized = serializeIngressConfig({
      ...createDefaultIngressState('trojan'),
      host: '198.51.100.40',
      port: '443',
      password: '',
    });
    expect(serialized.error).toBe('Trojan password is required.');

    render(
      <IngressConfigForm
        initialProtocol="trojan"
        externalError={serialized.error}
        onValidationError={vi.fn()}
      />,
    );

    expect(screen.getByRole('alert')).toHaveTextContent('Trojan password is required.');
  });
});
