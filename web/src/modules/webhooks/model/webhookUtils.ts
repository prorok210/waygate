import type { Schemas } from '@/api/types';

export type WebhookEventType = Schemas['EventWebhookEventType'];
export type WebhookDeliveryStatus = Schemas['EventWebhookDeliveryStatus'];

export interface WebhookEventGroup {
  id: 'nodes' | 'alerts' | 'accounts' | 'security';
  events: readonly WebhookEventType[];
}

export const WEBHOOK_EVENT_GROUPS: readonly WebhookEventGroup[] = [
  { id: 'nodes', events: ['node.online', 'node.offline'] },
  { id: 'alerts', events: ['alert.fired', 'alert.resolved'] },
  {
    id: 'accounts',
    events: ['user.created', 'user.deleted', 'subscription.created', 'subscription.deleted'],
  },
  { id: 'security', events: ['node.cert_rotated', 'node.cert_revoked', 'cluster.apply_failed'] },
];

export const ALL_WEBHOOK_EVENTS: readonly WebhookEventType[] = WEBHOOK_EVENT_GROUPS.flatMap(
  (group) => group.events,
);

export type WebhookFieldError =
  | 'nameRequired'
  | 'nameMaxLength'
  | 'urlRequired'
  | 'urlHttps'
  | 'urlCredentials'
  | 'urlInvalid'
  | 'timeoutRange'
  | 'eventsRequired';

export interface WebhookFormDraft {
  name: string;
  url: string;
  timeoutSeconds: string;
  enabled: boolean;
  events: WebhookEventType[];
}

export interface WebhookFormValidationResult {
  errors: Partial<Record<'name' | 'url' | 'timeout_seconds' | 'events', WebhookFieldError>>;
  payload: Schemas['CreateEventWebhookRequest'] | null;
}

export function validateWebhookUrl(raw: string): WebhookFieldError | null {
  const trimmed = raw.trim();
  if (!trimmed) return 'urlRequired';
  if (trimmed.length > 2048) return 'urlInvalid';
  let parsed: URL;
  try {
    parsed = new URL(trimmed);
  } catch {
    return 'urlInvalid';
  }
  if (parsed.protocol !== 'https:') return 'urlHttps';
  if (parsed.username !== '' || parsed.password !== '') return 'urlCredentials';
  if (!parsed.hostname || parsed.hash !== '') return 'urlInvalid';
  return null;
}

export function validateWebhookForm(draft: WebhookFormDraft): WebhookFormValidationResult {
  const errors: WebhookFormValidationResult['errors'] = {};
  const name = draft.name.trim();
  if (!name) {
    errors.name = 'nameRequired';
  } else if (Array.from(name).length > 100) {
    errors.name = 'nameMaxLength';
  }

  const urlErr = validateWebhookUrl(draft.url);
  if (urlErr) {
    errors.url = urlErr;
  }

  const timeoutRaw = draft.timeoutSeconds.trim();
  const timeoutVal = Number(timeoutRaw);
  if (!timeoutRaw || !Number.isInteger(timeoutVal) || timeoutVal < 1 || timeoutVal > 30) {
    errors.timeout_seconds = 'timeoutRange';
  }

  const uniqueEvents = Array.from(new Set(draft.events));
  if (uniqueEvents.length === 0) {
    errors.events = 'eventsRequired';
  }

  if (Object.keys(errors).length > 0) {
    return { errors, payload: null };
  }

  return {
    errors: {},
    payload: {
      name,
      url: draft.url.trim(),
      events: uniqueEvents,
      enabled: draft.enabled,
      timeout_seconds: timeoutVal,
    },
  };
}

export function getDeliveryBadgeVariant(
  status: WebhookDeliveryStatus,
): 'active' | 'degraded' | 'failed' | 'muted' {
  switch (status) {
    case 'delivered':
      return 'active';
    case 'failed':
      return 'degraded';
    case 'dead':
      return 'failed';
    default:
      return 'muted';
  }
}

export function formatPayloadPreview(raw: string): string {
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}
