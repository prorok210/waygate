import type { Schemas } from '@/api/types';
import { STORY_NOW } from './fixtures';

const INITIAL_WEBHOOKS: Schemas['EventWebhookDTO'][] = [
  {
    id: 1,
    name: 'ops-pager',
    url: 'https://hooks.example.com/waygate/ops',
    events: ['node.offline', 'node.online', 'alert.fired', 'alert.resolved'],
    enabled: true,
    timeout_seconds: 10,
    created_at: STORY_NOW,
    updated_at: STORY_NOW,
    last_delivery_at: STORY_NOW,
    last_status_code: 200,
    last_error: '',
  },
  {
    id: 2,
    name: 'audit-archive',
    url: 'https://siem.example.com/ingest/waygate-events',
    events: ['user.created', 'user.deleted', 'node.cert_rotated', 'node.cert_revoked'],
    enabled: false,
    timeout_seconds: 15,
    created_at: STORY_NOW,
    updated_at: STORY_NOW,
    last_delivery_at: STORY_NOW,
    last_status_code: 502,
    last_error: 'unexpected HTTP status 502',
  },
];

const INITIAL_DELIVERIES: Schemas['EventWebhookDeliveryDTO'][] = [
  {
    id: 101,
    webhook_id: 1,
    event_id: '11111111-1111-4111-8111-111111111101',
    event_type: 'alert.fired',
    payload_json:
      '{"id":"11111111-1111-4111-8111-111111111101","type":"alert.fired","timestamp":"2026-12-23T12:00:00Z","data":{"rule_name":"High CPU","node_name":"edge-eu-01","severity":"warning"}}',
    status: 'delivered',
    attempts: 1,
    next_attempt_at: STORY_NOW,
    http_status: 200,
    error_message: '',
    delivered_at: STORY_NOW,
    created_at: STORY_NOW,
  },
  {
    id: 102,
    webhook_id: 1,
    event_id: '11111111-1111-4111-8111-111111111102',
    event_type: 'node.offline',
    payload_json:
      '{"id":"11111111-1111-4111-8111-111111111102","type":"node.offline","timestamp":"2026-12-23T11:55:00Z","data":{"node_id":2,"node_name":"edge-eu-01"}}',
    status: 'failed',
    attempts: 2,
    next_attempt_at: STORY_NOW,
    http_status: 503,
    error_message: 'unexpected HTTP status 503',
    delivered_at: null,
    created_at: STORY_NOW,
  },
  {
    id: 103,
    webhook_id: 2,
    event_id: '11111111-1111-4111-8111-111111111103',
    event_type: 'node.cert_revoked',
    payload_json:
      '{"id":"11111111-1111-4111-8111-111111111103","type":"node.cert_revoked","timestamp":"2026-12-23T11:40:00Z","data":{"node_id":3,"serial_hex":"ab12cd"}}',
    status: 'dead',
    attempts: 5,
    next_attempt_at: STORY_NOW,
    http_status: 502,
    error_message: 'unexpected HTTP status 502',
    delivered_at: null,
    created_at: STORY_NOW,
  },
];

let webhooks: Schemas['EventWebhookDTO'][] = structuredClone(INITIAL_WEBHOOKS);
let deliveries: Schemas['EventWebhookDeliveryDTO'][] = structuredClone(INITIAL_DELIVERIES);
let nextWebhookId = 3;
let nextDeliveryId = 104;

export function resetMockWebhookStore(): void {
  webhooks = structuredClone(INITIAL_WEBHOOKS);
  deliveries = structuredClone(INITIAL_DELIVERIES);
  nextWebhookId = 3;
  nextDeliveryId = 104;
}

export function listMockWebhooks(): Schemas['EventWebhookDTO'][] {
  return structuredClone(webhooks);
}

export function getMockWebhook(id: number): Schemas['EventWebhookDTO'] | undefined {
  const found = webhooks.find((w) => w.id === id);
  return found ? structuredClone(found) : undefined;
}

export function createMockWebhook(
  body: Partial<Schemas['CreateEventWebhookRequest']>,
): Schemas['CreateEventWebhookResponse'] {
  const id = nextWebhookId++;
  const webhook: Schemas['EventWebhookDTO'] = {
    id,
    name: body.name?.trim() || `webhook-${id}`,
    url: body.url?.trim() || 'https://hooks.example.com/events',
    events: body.events ?? ['node.offline'],
    enabled: body.enabled ?? true,
    timeout_seconds: body.timeout_seconds ?? 10,
    created_at: STORY_NOW,
    updated_at: STORY_NOW,
    last_delivery_at: null,
    last_status_code: null,
    last_error: '',
  };
  webhooks = [...webhooks, webhook];
  return {
    webhook: structuredClone(webhook),
    secret: `whsec_example_mock_secret_${id}`,
  };
}

export function patchMockWebhook(
  id: number,
  body: Partial<Schemas['PatchEventWebhookRequest']>,
): Schemas['EventWebhookDTO'] | undefined {
  const idx = webhooks.findIndex((w) => w.id === id);
  if (idx === -1) return undefined;
  const current = webhooks[idx]!;
  const updated: Schemas['EventWebhookDTO'] = {
    ...current,
    ...(body.name !== undefined ? { name: body.name.trim() } : {}),
    ...(body.url !== undefined ? { url: body.url.trim() } : {}),
    ...(body.events !== undefined ? { events: body.events } : {}),
    ...(body.enabled !== undefined ? { enabled: body.enabled } : {}),
    ...(body.timeout_seconds !== undefined ? { timeout_seconds: body.timeout_seconds } : {}),
    updated_at: STORY_NOW,
  };
  webhooks = webhooks.map((w) => (w.id === id ? updated : w));
  return structuredClone(updated);
}

export function deleteMockWebhook(id: number): boolean {
  const exists = webhooks.some((w) => w.id === id);
  if (!exists) return false;
  webhooks = webhooks.filter((w) => w.id !== id);
  deliveries = deliveries.filter((d) => d.webhook_id !== id);
  return true;
}

export function rotateMockWebhookSecret(id: number): Schemas['RotateEventWebhookSecretResponse'] | undefined {
  const current = webhooks.find((w) => w.id === id);
  if (!current) return undefined;
  const updated: Schemas['EventWebhookDTO'] = { ...current, updated_at: STORY_NOW };
  webhooks = webhooks.map((w) => (w.id === id ? updated : w));
  return {
    webhook: structuredClone(updated),
    secret: `whsec_example_rotated_secret_${id}`,
  };
}

export function testMockWebhook(id: number): Schemas['EventWebhookDeliveryDTO'] | undefined {
  const current = webhooks.find((w) => w.id === id);
  if (!current) return undefined;
  const dlvId = nextDeliveryId++;
  const dlv: Schemas['EventWebhookDeliveryDTO'] = {
    id: dlvId,
    webhook_id: id,
    event_id: `11111111-1111-4111-8111-${String(dlvId).padStart(12, '0')}`,
    event_type: 'webhook.test',
    payload_json: JSON.stringify({
      id: `11111111-1111-4111-8111-${String(dlvId).padStart(12, '0')}`,
      type: 'webhook.test',
      timestamp: STORY_NOW,
      data: { webhook_id: id, webhook_name: current.name },
    }),
    status: 'delivered',
    attempts: 1,
    next_attempt_at: STORY_NOW,
    http_status: 200,
    error_message: '',
    delivered_at: STORY_NOW,
    created_at: STORY_NOW,
  };
  deliveries = [dlv, ...deliveries];
  webhooks = webhooks.map((w) =>
    w.id === id ? { ...w, last_delivery_at: STORY_NOW, last_status_code: 200, last_error: '' } : w,
  );
  return structuredClone(dlv);
}

export function listMockWebhookDeliveries(
  id: number,
  status: string | null,
  limit: number,
  offset: number,
): Schemas['EventWebhookDeliveryListResponse'] {
  let filtered = deliveries.filter((d) => d.webhook_id === id);
  if (status) {
    filtered = filtered.filter((d) => d.status === status);
  }
  const total = filtered.length;
  const items = filtered.slice(offset, offset + limit);
  return { items: structuredClone(items), total };
}
