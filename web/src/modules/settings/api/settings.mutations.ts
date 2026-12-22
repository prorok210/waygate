import { mutationOptions } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { settingsApi } from './settings.queries';

export const settingsMutations = {
  updateCore: () =>
    mutationOptions({
      mutationFn: (body: Schemas['UpdateCoreSettingsRequest']) => settingsApi.updateCore(body),
    }),
  updateGeneral: () =>
    mutationOptions({
      mutationFn: (body: Schemas['UpdateGeneralSettingsRequest']) => settingsApi.updateGeneral(body),
    }),
  updateTelegram: () =>
    mutationOptions({
      mutationFn: (body: Schemas['UpdateTelegramSettingsRequest']) => settingsApi.updateTelegram(body),
    }),
  testNotify: () =>
    mutationOptions({
      mutationFn: () => settingsApi.testNotify(),
    }),
  updateSubPage: () =>
    mutationOptions({
      mutationFn: (body: Schemas['UpdateSubscriptionPageSettingsRequest']) => settingsApi.updateSubPage(body),
    }),
  previewSubPage: () =>
    mutationOptions({
      mutationFn: (body: Schemas['UpdateSubscriptionPageSettingsRequest']) =>
        settingsApi.previewSubPage(body),
    }),
  resetSubPage: () =>
    mutationOptions({
      mutationFn: () => settingsApi.resetSubPage(),
    }),
};
