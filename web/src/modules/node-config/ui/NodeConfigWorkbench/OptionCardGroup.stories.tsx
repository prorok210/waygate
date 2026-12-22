import { useState } from 'react';
import { expect, fn } from 'storybook/test';
import preview from '../../../../../.storybook/preview';
import { OptionCardGroup, type OptionCardGroupProps } from './OptionCardGroup';

const SECURITY_OPTIONS = [
  { value: 'reality', label: 'REALITY', description: 'Stealth X25519 TLS camouflage without a cert' },
  { value: 'tls', label: 'TLS 1.3', description: 'Native TLS with local PEM cert & key on Xray' },
  { value: 'none', label: 'None (Loopback)', description: 'Localhost plaintext behind nginx, Caddy, or CDN' },
] as const;

const SPLIT_OPTIONS = [
  {
    value: 'explicit',
    label: 'Explicit endpoint',
    description: 'External CDN hostname or public IP address',
  },
  {
    value: 'node',
    label: 'Managed cluster node',
    description: 'Cluster node that follows public IP updates automatically',
  },
] as const;

function OptionCardGroupDemo(args: OptionCardGroupProps<string>) {
  const [value, setValue] = useState<string>(args.value);
  return (
    <OptionCardGroup
      {...args}
      value={value}
      onValueChange={(next) => {
        setValue(next);
        args.onValueChange(next);
      }}
    />
  );
}

const meta = preview.meta({
  title: 'Nodes/OptionCardGroup',
  component: OptionCardGroup,
  args: {
    value: 'reality',
    onValueChange: fn(),
    options: SECURITY_OPTIONS,
    'aria-label': 'Client inbound security mode',
    columns: 3,
  },
});

export const ThreeColumnKeyboardNavigation = meta.story({
  render: (args) => <OptionCardGroupDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    const reality = canvas.getByRole('radio', { name: 'REALITY' });
    const tls = canvas.getByRole('radio', { name: 'TLS 1.3' });
    const none = canvas.getByRole('radio', { name: 'None (Loopback)' });

    reality.focus();
    await userEvent.keyboard('{ArrowRight}');
    await expect(tls).toHaveAttribute('aria-checked', 'true');
    await expect(tls).toHaveFocus();

    await userEvent.keyboard('{End}');
    await expect(none).toHaveAttribute('aria-checked', 'true');

    await userEvent.keyboard('{Home}');
    await expect(reality).toHaveAttribute('aria-checked', 'true');

    await userEvent.keyboard('{ArrowLeft}');
    await expect(none).toHaveAttribute('aria-checked', 'true');
  },
});

export const TwoColumnSplitTargets = meta.story({
  render: (args) => (
    <OptionCardGroupDemo
      {...args}
      value="explicit"
      columns={2}
      aria-label="Split download target source"
      options={SPLIT_OPTIONS}
    />
  ),
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  render: (args) => (
    <OptionCardGroupDemo
      {...args}
      value="tls"
      aria-label="Режим безопасности клиентского входа"
      options={[
        { value: 'reality', label: 'REALITY', description: 'Скрытный TLS-камуфляж X25519 без сертификата' },
        { value: 'tls', label: 'TLS 1.3', description: 'Нативный TLS с локальным PEM-сертификатом на Xray' },
        {
          value: 'none',
          label: 'None (Loopback)',
          description: 'Plaintext на loopback за nginx, Caddy или CDN',
        },
      ]}
    />
  ),
});
