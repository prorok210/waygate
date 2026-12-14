import { queryOptions } from '@tanstack/react-query';
import { MAX_TEMPLATE_BYTES, apiClient, assertByteBudget } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import type {
  CoreSettingsDTO,
  GeneralSettingsDTO,
  NotifyTestResponse,
  SubscriptionPagePreviewResponse,
  SubscriptionPageSettingsDTO,
  SystemDatabaseResponse,
  TelegramSettingsDTO,
  UpdateCoreSettingsRequest,
  UpdateGeneralSettingsRequest,
  UpdateSubscriptionPageSettingsRequest,
  UpdateTelegramSettingsRequest,
} from '@/api/types';
import { createQueryKeys } from '@/common/queryKeys';

const keys = createQueryKeys('settings');

export const settingsKeys = {
  all: () => keys.all,
  core: () => keys.of('core'),
  general: () => keys.of('general'),
  telegram: () => keys.of('telegram'),
  subscriptionPage: () => keys.of('subscription-page'),
  database: () => keys.of('system-database'),
};

export const settingsApi = {
  getCore: (options?: RequestOptions) => apiClient.get<CoreSettingsDTO>('/api/v1/settings', options),
  updateCore: (body: UpdateCoreSettingsRequest) => {
    if (body.xray_json_template) {
      assertByteBudget(body.xray_json_template, MAX_TEMPLATE_BYTES, 'Xray JSON template');
    }
    if (body.singbox_template) {
      assertByteBudget(body.singbox_template, MAX_TEMPLATE_BYTES, 'sing-box template');
    }
    if (body.clash_template) {
      assertByteBudget(body.clash_template, MAX_TEMPLATE_BYTES, 'Clash template');
    }
    return apiClient.put<CoreSettingsDTO>('/api/v1/settings', body);
  },
  getGeneral: (options?: RequestOptions) =>
    apiClient.get<GeneralSettingsDTO>('/api/v1/settings/general', options),
  updateGeneral: (body: UpdateGeneralSettingsRequest) =>
    apiClient.put<GeneralSettingsDTO>('/api/v1/settings/general', body),
  getTelegram: (options?: RequestOptions) =>
    apiClient.get<TelegramSettingsDTO>('/api/v1/settings/telegram', options),
  updateTelegram: (body: UpdateTelegramSettingsRequest) =>
    apiClient.put<TelegramSettingsDTO>('/api/v1/settings/telegram', body),
  testNotify: () => apiClient.post<NotifyTestResponse>('/api/v1/notify/test'),
  getSubPage: (options?: RequestOptions) =>
    apiClient.get<SubscriptionPageSettingsDTO>('/api/v1/settings/subscription-page', options),
  updateSubPage: (body: UpdateSubscriptionPageSettingsRequest) => {
    if (body.custom_template_html) {
      assertByteBudget(body.custom_template_html, MAX_TEMPLATE_BYTES, 'Custom HTML template');
    }
    return apiClient.put<SubscriptionPageSettingsDTO>('/api/v1/settings/subscription-page', body);
  },
  previewSubPage: (body: UpdateSubscriptionPageSettingsRequest) => {
    if (body.custom_template_html) {
      assertByteBudget(body.custom_template_html, MAX_TEMPLATE_BYTES, 'Custom HTML template');
    }
    return apiClient.post<SubscriptionPagePreviewResponse>(
      '/api/v1/settings/subscription-page/preview',
      body,
    );
  },
  resetSubPage: () => apiClient.post<SubscriptionPageSettingsDTO>('/api/v1/settings/subscription-page/reset'),
};

export const systemApi = {
  getDatabase: (options?: RequestOptions) =>
    apiClient.get<SystemDatabaseResponse>('/api/v1/system/database', options),
};

export const settingsQueries = {
  all: keys.all,
  core: () =>
    queryOptions({
      queryKey: settingsKeys.core(),
      queryFn: ({ signal }) => settingsApi.getCore({ signal }),
    }),
  general: () =>
    queryOptions({
      queryKey: settingsKeys.general(),
      queryFn: ({ signal }) => settingsApi.getGeneral({ signal }),
    }),
  telegram: () =>
    queryOptions({
      queryKey: settingsKeys.telegram(),
      queryFn: ({ signal }) => settingsApi.getTelegram({ signal }),
    }),
  subscriptionPage: () =>
    queryOptions({
      queryKey: settingsKeys.subscriptionPage(),
      queryFn: ({ signal }) => settingsApi.getSubPage({ signal }),
    }),
  database: () =>
    queryOptions({
      queryKey: settingsKeys.database(),
      queryFn: ({ signal }) => systemApi.getDatabase({ signal }),
    }),
};
