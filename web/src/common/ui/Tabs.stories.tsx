import { useState } from 'react';
import { expect, fn } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { Tabs, type TabsProps } from './index';

const ITEMS = [
  {
    value: 'events',
    label: 'Events',
    badge: 1,
    content: <p className="type-body text-fg-secondary">Firing and resolved alert events.</p>,
  },
  {
    value: 'rules',
    label: 'Rules',
    badge: 8,
    content: <p className="type-body text-fg-secondary">Threshold evaluation rules.</p>,
  },
  {
    value: 'mutes',
    label: 'Mutes',
    badge: 1,
    content: <p className="type-body text-fg-secondary">Active alert silences.</p>,
  },
] as const;

function TabsDemo(args: TabsProps<string>) {
  const [tab, setTab] = useState<string>('events');
  return (
    <Tabs
      {...args}
      value={tab}
      onValueChange={(next) => {
        setTab(next);
        args.onValueChange?.(next);
      }}
    />
  );
}

const meta = preview.meta({
  title: 'UI/Tabs',
  component: Tabs,
  args: {
    items: ITEMS,
    'aria-label': 'Alerts sections',
    onValueChange: fn(),
  },
});

export const Pill = meta.story({
  render: (args) => <TabsDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    const rulesTab = canvas.getByRole('tab', { name: /Rules/ });
    await userEvent.click(rulesTab);
    await expect(rulesTab).toHaveAttribute('aria-selected', 'true');
  },
});

export const Underline = meta.story({
  args: {
    variant: 'underline',
    defaultValue: 'rules',
  },
});

export const PillWithLowercaseAndRussian = meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <TabsDemo
      aria-label="Режимы конфигурации"
      value="xhttp"
      onValueChange={fn()}
      items={[
        {
          value: 'xhttp',
          label: 'xhttp',
          badge: 2,
          content: <p className="type-body text-fg-secondary">Транспорт xhttp</p>,
        },
        {
          value: 'events',
          label: 'События',
          badge: 1,
          content: <p className="type-body text-fg-secondary">События тревог</p>,
        },
      ]}
    />
  ),
});
