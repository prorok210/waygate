import { http, HttpResponse } from 'msw';
import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_GENERAL_SETTINGS } from '@/app/mocks/fixturesOps';
import { handlers } from '@/app/mocks/handlers';
import { GeneralSettingsTab } from './GeneralSettingsTab';

const GENERAL_WITH_MIRRORS = {
  ...MOCK_GENERAL_SETTINGS,
  sub_mirror_urls: ['https://sub-ru.example.com', 'https://sub-backup.example.com'],
};

const meta = preview.meta({
  title: 'Settings/GeneralSettingsTab',
  component: GeneralSettingsTab,
  parameters: { useMsw: true },
  args: {
    onDirtyChange: fn(),
  },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/settings/general', () => HttpResponse.json(GENERAL_WITH_MIRRORS)),
      ...handlers,
    );
  },
});

export const WithMirrors = meta.story({
  play: async ({ canvas }) => {
    const manageLink = await canvas.findByRole('link', { name: /Manage mirrors/i });
    await expect(manageLink).toHaveAttribute('href', '/subscriptions?tab=mirrors');
    await expect(canvas.queryByLabelText(/Subscription Mirror URLs/i)).toBeNull();
  },
});

export const DuplicateMirrorValidationError = meta.story({
  play: async ({ canvas, userEvent }) => {
    const baseField = await canvas.findByLabelText(/Subscription Base URL/i);
    await userEvent.clear(baseField);
    await userEvent.type(baseField, 'https://sub-ru.example.com:443');
    await userEvent.click(canvas.getByRole('button', { name: 'Save General Settings' }));
    await expect(
      await canvas.findByText(/must be unique and must not duplicate the primary base URL/i),
    ).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    const manageLink = await canvas.findByRole('link', { name: /Управление зеркалами/i });
    await expect(manageLink).toHaveAttribute('href', '/subscriptions?tab=mirrors');
  },
});
