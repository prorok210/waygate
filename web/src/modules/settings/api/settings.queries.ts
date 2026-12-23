import { queryOptions } from '@tanstack/react-query';
import { MAX_TEMPLATE_BYTES, assertByteBudget, openapiClient, unwrapOpenApi } from '@/api/client';
import type { RequestOptions } from '@/api/client';
import { settingsKeys } from '@/api/queryKeys';
import type { Schemas } from '@/api/types';

export { settingsKeys };

export const settingsApi = {
  getCore: (options?: RequestOptions) => unwrapOpenApi(openapiClient.GET('/api/v1/settings', options)),
  updateCore: (body: Schemas['UpdateCoreSettingsRequest']) => {
    if (body.xray_json_template) {
      assertByteBudget(body.xray_json_template, MAX_TEMPLATE_BYTES, 'Xray JSON template');
    }
    if (body.singbox_template) {
      assertByteBudget(body.singbox_template, MAX_TEMPLATE_BYTES, 'sing-box template');
    }
    if (body.clash_template) {
      assertByteBudget(body.clash_template, MAX_TEMPLATE_BYTES, 'Clash template');
    }
    return unwrapOpenApi(openapiClient.PUT('/api/v1/settings', { body }));
  },
  getGeneral: (options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/settings/general', options)),
  updateGeneral: (body: Schemas['UpdateGeneralSettingsRequest']) =>
    unwrapOpenApi(openapiClient.PUT('/api/v1/settings/general', { body })),
  getTelegram: (options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/settings/telegram', options)),
  updateTelegram: (body: Schemas['UpdateTelegramSettingsRequest']) =>
    unwrapOpenApi(openapiClient.PUT('/api/v1/settings/telegram', { body })),
  testNotify: () => unwrapOpenApi(openapiClient.POST('/api/v1/notify/test')),
  getSubPage: (options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/settings/subscription-page', options)),
  updateSubPage: (body: Schemas['UpdateSubscriptionPageSettingsRequest']) => {
    if (body.custom_template_html) {
      assertByteBudget(body.custom_template_html, MAX_TEMPLATE_BYTES, 'Custom HTML template');
    }
    return unwrapOpenApi(openapiClient.PUT('/api/v1/settings/subscription-page', { body }));
  },
  previewSubPage: (body: Schemas['UpdateSubscriptionPageSettingsRequest']) => {
    if (body.custom_template_html) {
      assertByteBudget(body.custom_template_html, MAX_TEMPLATE_BYTES, 'Custom HTML template');
    }
    return unwrapOpenApi(openapiClient.POST('/api/v1/settings/subscription-page/preview', { body }));
  },
  resetSubPage: () => unwrapOpenApi(openapiClient.POST('/api/v1/settings/subscription-page/reset')),
};

export const systemApi = {
  getDatabase: (options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/system/database', options)),
  getProxyCheck: (options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/system/proxy-check', options)),
  getEncryptionHealth: (options?: RequestOptions) =>
    unwrapOpenApi(openapiClient.GET('/api/v1/system/encryption-health', options)),
};

export const settingsQueries = {
  all: settingsKeys.all(),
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
  proxyCheck: () =>
    queryOptions({
      queryKey: settingsKeys.proxyCheck(),
      queryFn: ({ signal }) => systemApi.getProxyCheck({ signal }),
    }),
  encryptionHealth: () =>
    queryOptions({
      queryKey: settingsKeys.encryptionHealth(),
      queryFn: ({ signal }) => systemApi.getEncryptionHealth({ signal }),
    }),
};
