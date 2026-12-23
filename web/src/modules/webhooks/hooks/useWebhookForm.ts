import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { webhooksMutations } from '../api/webhooks.mutations';
import { webhooksKeys } from '../api/webhooks.queries';
import { validateWebhookForm } from '../model/webhookUtils';
import type { WebhookEventType, WebhookFieldError } from '../model/webhookUtils';

export interface WebhookFormApiError {
  code?: string;
  message: string;
  retryAfterSec?: number;
}

export function useWebhookForm(
  editing: Schemas['EventWebhookDTO'] | null,
  onOpenChange: (open: boolean) => void,
  onCreated: (res: Schemas['CreateEventWebhookResponse']) => void,
) {
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [name, setName] = useState(editing?.name ?? '');
  const [url, setUrl] = useState(editing?.url ?? '');
  const [timeoutSeconds, setTimeoutSeconds] = useState(String(editing?.timeout_seconds ?? 10));
  const [enabled, setEnabled] = useState(editing?.enabled ?? true);
  const [events, setEvents] = useState<WebhookEventType[]>(
    editing?.events ?? ['node.offline', 'alert.fired'],
  );
  const [fieldErrors, setFieldErrors] = useState<
    Partial<Record<'name' | 'url' | 'timeout_seconds' | 'events', WebhookFieldError>>
  >({});
  const [apiError, setApiError] = useState<WebhookFormApiError | null>(null);

  const isDirty = editing
    ? name !== editing.name ||
      url !== editing.url ||
      timeoutSeconds !== String(editing.timeout_seconds) ||
      enabled !== editing.enabled ||
      [...events].sort().join(',') !== [...editing.events].sort().join(',')
    : name.trim().length > 0 || url.trim().length > 0;

  const handleApiError = (err: unknown) => {
    if (err instanceof ApiError) {
      setApiError({
        code: err.code,
        message: err.error,
        retryAfterSec: err.retryAfterSec ?? undefined,
      });
      return;
    }
    setApiError({
      message: err instanceof Error ? err.message : t('webhooks.formDialog.fallbackError'),
    });
  };

  const createMutation = useMutation({
    ...webhooksMutations.create(),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: webhooksKeys.all() });
      toast({
        severity: 'success',
        title: t('webhooks.toasts.createdTitle'),
        description: t('webhooks.toasts.createdDescription', { name: res.webhook.name }),
      });
      onCreated(res);
    },
    onError: handleApiError,
  });

  const updateMutation = useMutation({
    ...webhooksMutations.update(),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: webhooksKeys.all() });
      toast({
        severity: 'success',
        title: t('webhooks.toasts.updatedTitle'),
        description: t('webhooks.toasts.updatedDescription', { name: res.name }),
      });
      onOpenChange(false);
    },
    onError: handleApiError,
  });

  const toggleEvent = (eventType: WebhookEventType) => {
    setEvents((prev) =>
      prev.includes(eventType) ? prev.filter((item) => item !== eventType) : [...prev, eventType],
    );
    setFieldErrors((prev) => ({ ...prev, events: undefined }));
  };

  const submit = () => {
    const result = validateWebhookForm({ name, url, timeoutSeconds, enabled, events });
    setFieldErrors(result.errors);
    if (!result.payload) return;
    setApiError(null);
    if (editing) {
      updateMutation.mutate({ id: editing.id, body: result.payload });
    } else {
      createMutation.mutate(result.payload);
    }
  };

  return {
    name,
    setName: (val: string) => {
      setName(val);
      setFieldErrors((prev) => ({ ...prev, name: undefined }));
    },
    url,
    setUrl: (val: string) => {
      setUrl(val);
      setFieldErrors((prev) => ({ ...prev, url: undefined }));
    },
    timeoutSeconds,
    setTimeoutSeconds: (val: string) => {
      setTimeoutSeconds(val);
      setFieldErrors((prev) => ({ ...prev, timeout_seconds: undefined }));
    },
    enabled,
    setEnabled,
    events,
    setEvents: (next: WebhookEventType[]) => {
      setEvents(next);
      setFieldErrors((prev) => ({ ...prev, events: undefined }));
    },
    toggleEvent,
    fieldErrors,
    apiError,
    isDirty,
    isPending: createMutation.isPending || updateMutation.isPending,
    submit,
  };
}
