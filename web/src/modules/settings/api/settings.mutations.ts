import { mutationOptions } from '@tanstack/react-query';
import type {
  UpdateCoreSettingsRequest,
  UpdateGeneralSettingsRequest,
  UpdateSubscriptionPageSettingsRequest,
  UpdateTelegramSettingsRequest,
} from '@/api/types';
import { settingsApi, systemApi } from './settings.queries';

export const settingsMutations = {
  updateCore: () =>
    mutationOptions({
      mutationFn: (body: UpdateCoreSettingsRequest) => settingsApi.updateCore(body),
    }),
  updateGeneral: () =>
    mutationOptions({
      mutationFn: (body: UpdateGeneralSettingsRequest) => settingsApi.updateGeneral(body),
    }),
  updateTelegram: () =>
    mutationOptions({
      mutationFn: (body: UpdateTelegramSettingsRequest) => settingsApi.updateTelegram(body),
    }),
  testNotify: () =>
    mutationOptions({
      mutationFn: () => settingsApi.testNotify(),
    }),
  updateSubPage: () =>
    mutationOptions({
      mutationFn: (body: UpdateSubscriptionPageSettingsRequest) => settingsApi.updateSubPage(body),
    }),
  previewSubPage: () =>
    mutationOptions({
      mutationFn: (body: UpdateSubscriptionPageSettingsRequest) => settingsApi.previewSubPage(body),
    }),
  resetSubPage: () =>
    mutationOptions({
      mutationFn: () => settingsApi.resetSubPage(),
    }),
  backup: () =>
    mutationOptions({
      mutationFn: () => systemApi.backup(),
    }),
};
