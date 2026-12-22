import type { Schemas } from '@/api/types';
import { formatUtcTime } from '@/common/format';

/**
 * Returns true if the given mute is currently active (not expired).
 */
export function isMuteActive(mute: Schemas['AlertMuteDTO'], nowMs: number = Date.now()): boolean {
  if (mute.mode === 'until_resolved') {
    return true;
  }
  if (!mute.muted_until) {
    return false;
  }
  const expiresAt = Date.parse(mute.muted_until);
  return Number.isFinite(expiresAt) && expiresAt > nowMs;
}

/**
 * Finds the active mute suppressing a given alert event, if any.
 * A mute matches when its non-null target fields (rule_id / node_id) match the event.
 */
export function findMatchingMute(
  event: Pick<Schemas['AlertEventDTO'], 'rule_id' | 'node_id'>,
  mutes: readonly Schemas['AlertMuteDTO'][],
  nowMs: number = Date.now(),
): Schemas['AlertMuteDTO'] | null {
  for (const mute of mutes) {
    if (!isMuteActive(mute, nowMs)) continue;
    if (mute.rule_id === null && mute.node_id === null) continue;
    if (mute.rule_id !== null && mute.rule_id !== event.rule_id) continue;
    if (mute.node_id !== null && mute.node_id !== event.node_id) continue;
    return mute;
  }
  return null;
}

/**
 * Checks whether an alert event is currently muted via backend mutes or an optimistic local mute set.
 */
export function isAlertEventMuted(
  event: Pick<Schemas['AlertEventDTO'], 'id' | 'rule_id' | 'node_id'>,
  mutes: readonly Schemas['AlertMuteDTO'][],
  localMutedIds?: ReadonlySet<number>,
  nowMs: number = Date.now(),
): boolean {
  if (localMutedIds?.has(event.id)) {
    return true;
  }
  return findMatchingMute(event, mutes, nowMs) !== null;
}

/**
 * Counts firing alerts that are NOT currently muted (used for Bell badge & Firing KPIs).
 */
export function countUnmutedFiringAlerts(
  events: readonly Schemas['AlertEventDTO'][],
  mutes: readonly Schemas['AlertMuteDTO'][],
  localMutedIds?: ReadonlySet<number>,
  nowMs: number = Date.now(),
): number {
  let count = 0;
  for (const ev of events) {
    if (ev.state !== 'firing') continue;
    if (isAlertEventMuted(ev, mutes, localMutedIds, nowMs)) continue;
    count += 1;
  }
  return count;
}

/**
 * Formats a concise badge string for an active mute (`HH:mm UTC` or null for until_resolved).
 */
export function formatMuteUntilShort(mute: Schemas['AlertMuteDTO']): string | null {
  if (mute.mode === 'until_resolved' || !mute.muted_until) {
    return null;
  }
  return formatUtcTime(mute.muted_until, false);
}
