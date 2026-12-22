import { expect, screen, waitFor, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { handlers } from '@/app/mocks/handlers';
import { DnsSettingsTab } from './DnsSettingsTab';

const meta = preview.meta({
  title: 'Settings/DnsSettingsTab',
  component: DnsSettingsTab,
  parameters: { useMsw: true },
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
});

export const Populated = meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'DNS Providers' })).toBeVisible();
    const addBtn = await canvas.findByRole('button', { name: /Add Provider/i });
    await waitFor(() => expect(addBtn).toBeEnabled());
  },
});

export const OpenCreateDialog = meta.story({
  play: async ({ canvas, userEvent }) => {
    const addBtn = await canvas.findByRole('button', { name: /Add Provider/i });
    await waitFor(() => expect(addBtn).toBeEnabled());
    await userEvent.click(addBtn);
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('cloudflare-token-scopes-note')).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'DNS-провайдеры' })).toBeVisible();
    const addBtn = await canvas.findByRole('button', { name: /Добавить провайдера/i });
    await waitFor(() => expect(addBtn).toBeEnabled());
  },
});

export const MobileViewport = meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'DNS Providers' })).toBeVisible();
    const addBtn = await canvas.findByRole('button', { name: /Add Provider/i });
    await waitFor(() => expect(addBtn).toBeEnabled());
  },
});
