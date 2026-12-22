import { useState } from 'react';
import { expect, fn, screen } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { Combobox, type ComboboxOption, type ComboboxProps } from './Combobox';

const SAMPLE_OPTIONS: ComboboxOption[] = [
  {
    value: '100201',
    label: 'core-de-02-vm — 192.0.2.10',
    description: 'Bound to core-de-02 · fsn1 · cpx21 · running',
    disabled: true,
  },
  {
    value: '100401',
    label: 'edge-fi-05-vm — 198.51.100.105',
    description: 'hel1 · cpx11 · running',
    keywords: 'hel1-dc2 100401',
  },
  {
    value: '100501',
    label: 'edge-nl-06-vm — 203.0.113.106',
    description: 'nbg1 · cx22 · running',
    keywords: 'nbg1-dc3 100501',
  },
];

function InteractiveCombobox(props: ComboboxProps) {
  const [value, setValue] = useState(props.value ?? '');
  return (
    <Combobox
      {...props}
      value={value}
      onValueChange={(next) => {
        setValue(next);
        props.onValueChange?.(next);
      }}
    />
  );
}

const meta = preview.meta({
  title: 'UI/Combobox',
  component: Combobox,
  args: {
    id: 'story-combobox',
    ariaLabel: 'Select server from provider',
    placeholder: 'Search or choose cloud VM...',
    options: SAMPLE_OPTIONS,
    value: '',
    onValueChange: fn(),
  },
});

export const Default = meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  play: async ({ canvas, userEvent }) => {
    const input = canvas.getByRole('combobox', { name: 'Select server from provider' });
    await userEvent.click(input);
    await userEvent.type(input, 'hel1');
    const opt = await screen.findByRole('option', { name: /edge-fi-05-vm/i });
    await userEvent.click(opt);
    await expect(input).toHaveValue('edge-fi-05-vm — 198.51.100.105');
  },
});

export const WithSelectedValue = meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  args: {
    value: '100401',
  },
});

export const EmptyNoMatches = meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  args: {
    options: [],
    emptyText: 'No matching servers found.',
  },
  play: async ({ canvas, userEvent }) => {
    const input = canvas.getByRole('combobox', { name: 'Select server from provider' });
    await userEvent.click(input);
    await expect(await screen.findByText('No matching servers found.')).toBeInTheDocument();
  },
});

export const ErrorState = meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  args: {
    hasError: true,
    value: '',
  },
});

export const Disabled = meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  args: {
    disabled: true,
    value: '100401',
  },
});

export const MobileViewport = meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  args: {
    value: '100401',
  },
  globals: { viewport: { value: 'mobile' } },
});

export const RussianLocale = meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  args: {
    ariaLabel: 'Выбрать сервер у провайдера',
    placeholder: 'Начните вводить или выберите сервер...',
    emptyText: 'Подходящих серверов не найдено.',
    clearLabel: 'Сбросить',
    toggleLabel: 'Показать список серверов',
    value: '100401',
  },
  globals: { locale: 'ru' },
});
