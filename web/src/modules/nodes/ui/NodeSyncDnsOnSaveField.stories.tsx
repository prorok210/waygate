import { expect, fn, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { NodeSyncDnsOnSaveField } from './NodeSyncDnsOnSaveField';

const meta = preview.meta({
  title: 'Nodes/NodeSyncDnsOnSaveField',
  component: NodeSyncDnsOnSaveField,
  parameters: { layout: 'padded' },
  args: {
    idPrefix: 'story-node',
    checked: true,
    disabled: false,
    onChange: fn(),
  },
});

export const Checked = meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const checkbox = canvas.getByTestId('story-node-sync-dns-on-save');
    await expect(checkbox).toBeChecked();
    await expect(checkbox).toBeEnabled();
  },
});

export const Unchecked = meta.story({
  args: {
    checked: false,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const checkbox = canvas.getByTestId('story-node-sync-dns-on-save');
    await expect(checkbox).not.toBeChecked();
    await expect(checkbox).toBeEnabled();
  },
});

export const DisabledWithHint = meta.story({
  args: {
    checked: true,
    disabledReason: 'IPv6 is configured, but Publish IPv6 is disabled. Enable it or set a public IPv4.',
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const checkbox = canvas.getByTestId('story-node-sync-dns-on-save');
    await expect(checkbox).toBeDisabled();
    await expect(checkbox).not.toBeChecked();
    await expect(canvasElement).toHaveTextContent(/Publish IPv6 is disabled/i);
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvasElement).toHaveTextContent('Синхронизировать DNS при сохранении');
    await expect(canvas.getByTestId('story-node-sync-dns-on-save')).toBeChecked();
  },
});
