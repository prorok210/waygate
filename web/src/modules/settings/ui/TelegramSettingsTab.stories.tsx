import { http, HttpResponse } from 'msw';
import { expect, fn, screen } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { handlers } from '@/app/mocks/handlers';
import { TelegramSettingsTab } from './TelegramSettingsTab';

const DEFAULT_TELEGRAM = {
  enabled: true,
  bot_token_configured: true,
  allowed_chat_ids: [-1001234567890],
  api_base_url: 'https://api.telegram.org',
  allowed_custom_api_origins: [] as string[],
};

const ALLOWLISTED_TELEGRAM = {
  ...DEFAULT_TELEGRAM,
  allowed_custom_api_origins: ['https://tg-proxy.example.com', 'https://tg-relay.example.com'],
};

const meta = preview.meta({
  title: 'Settings/TelegramSettingsTab',
  component: TelegramSettingsTab,
  parameters: { useMsw: true },
  args: {
    onDirtyChange: fn(),
  },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/settings/telegram', () => HttpResponse.json(DEFAULT_TELEGRAM)),
      ...handlers,
    );
  },
});

export const DefaultOfficialOrigin = meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByLabelText(/Bot Token/i)).toBeVisible();
    await expect(canvas.queryByLabelText(/API Base URL/i)).toBeNull();
  },
});

export const WithAllowedCustomOrigins = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/settings/telegram', () => HttpResponse.json(ALLOWLISTED_TELEGRAM)),
      ...handlers,
    );
  },
  play: async ({ canvas, userEvent }) => {
    const select = await canvas.findByLabelText(/API Base URL/i);
    await expect(select).toBeVisible();
    await userEvent.click(select);
    await userEvent.click(await screen.findByRole('option', { name: /https:\/\/tg-proxy\.example\.com/i }));
    await expect(
      await canvas.findByText(/Changing the API endpoint requires re-entering the bot token/i),
    ).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/settings/telegram', () => HttpResponse.json(ALLOWLISTED_TELEGRAM)),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByLabelText(/Базовый URL API/i)).toBeVisible();
  },
});
