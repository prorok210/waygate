import type { Schemas } from '@/api/types';
import { extractSubscriptionOnlineIps } from '@/modules/subscriptions';

export interface UserIpActivityEntry {
  ip: string;
  subscriptionId: number | null;
  subscriptionName: string | null;
  subscriptionStatus: Schemas['SubscriptionStatus'] | null;
}

export function groupSubscriptionsByUserId(
  subscriptions: readonly Schemas['SubscriptionDTO'][],
): Map<number, Schemas['SubscriptionDTO'][]> {
  const map = new Map<number, Schemas['SubscriptionDTO'][]>();
  for (const sub of subscriptions) {
    const existing = map.get(sub.user_id);
    if (existing) {
      existing.push(sub);
    } else {
      map.set(sub.user_id, [sub]);
    }
  }
  return map;
}

/**
 * Aggregates active/observed `IP — subscription` pairs across a user's subscriptions.
 * Falls back to `user.connected_ip` when subscription-level IP attribution is not yet loaded.
 */
export function buildUserIpActivity(
  user: Pick<Schemas['UserDTO'], 'id' | 'connected_ip' | 'online_ips'>,
  subscriptions?: readonly Schemas['SubscriptionDTO'][],
): UserIpActivityEntry[] {
  const entries: UserIpActivityEntry[] = [];
  const seen = new Set<string>();

  if (subscriptions && subscriptions.length > 0) {
    for (const sub of subscriptions) {
      if (sub.user_id !== user.id) continue;
      for (const ip of extractSubscriptionOnlineIps(sub)) {
        const dedupKey = `${ip.toLowerCase()}::${sub.id}`;
        if (seen.has(dedupKey)) continue;
        seen.add(dedupKey);
        entries.push({
          ip,
          subscriptionId: sub.id,
          subscriptionName: sub.name,
          subscriptionStatus: sub.status,
        });
      }
    }
  }

  if (entries.length === 0) {
    for (const ip of extractSubscriptionOnlineIps(user)) {
      const dedupKey = `${ip.toLowerCase()}::user`;
      if (seen.has(dedupKey)) continue;
      seen.add(dedupKey);
      entries.push({
        ip,
        subscriptionId: null,
        subscriptionName: null,
        subscriptionStatus: null,
      });
    }
  }

  return entries;
}
