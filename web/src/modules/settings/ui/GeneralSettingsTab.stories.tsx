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
    const mirrorsField = await canvas.findByLabelText(/Subscription Mirror URLs/i);
    await expect(mirrorsField).toHaveValue('https://sub-ru.example.com\nhttps://sub-backup.example.com');
  },
});

export const DuplicateMirrorValidationError = meta.story({
  play: async ({ canvas, userEvent }) => {
    const mirrorsField = await canvas.findByLabelText(/Subscription Mirror URLs/i);
    await userEvent.clear(mirrorsField);
    await userEvent.type(mirrorsField, 'https://sub.example.com:443');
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
    const mirrorsField = await canvas.findByLabelText(/Зеркальные URL подписок/i);
    await expect(mirrorsField).toHaveValue('https://sub-ru.example.com\nhttps://sub-backup.example.com');
  },
});
