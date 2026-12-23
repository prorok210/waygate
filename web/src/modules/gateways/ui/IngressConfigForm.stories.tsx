import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { IngressConfigForm } from './IngressConfigForm';

const meta = preview.meta({
  title: 'Gateways/IngressConfigForm',
  component: IngressConfigForm,
  args: {
    initialProtocol: 'vless',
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
    externalError: 'Trojan password is required.',
    onValidationError: () => {},
  },
  play: async ({ canvas }) => {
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
