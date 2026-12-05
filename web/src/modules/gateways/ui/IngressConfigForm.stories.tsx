import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { IngressConfigForm } from './IngressConfigForm';

const meta = preview.meta({
  title: 'Gateways/IngressConfigForm',
  component: IngressConfigForm,
  args: {
    initialProtocol: 'vless',
    onGenerateRawConfig: fn(),
  },
});

export const VlessDefault = meta.story({
  args: {
    initialProtocol: 'vless',
  },
});

export const WireGuardPeer = meta.story({
  args: {
    initialProtocol: 'wireguard',
  },
});

export const ValidationError = meta.story({
  args: {
    initialProtocol: 'trojan',
  },
  play: async ({ canvas, userEvent }) => {
    await userEvent.type(canvas.getByLabelText(/Host \/ IP/i), '198.51.100.40');
    await userEvent.type(canvas.getByLabelText(/^Port/i), '443');
    await userEvent.click(canvas.getByRole('button', { name: 'Apply to Raw Config' }));
    await expect(await canvas.findByRole('alert')).toHaveTextContent(/Trojan password is required/i);
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    initialProtocol: 'shadowsocks',
  },
});
