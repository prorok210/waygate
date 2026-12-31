import { useEffect, useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { type LocalizableStatusKey, loadLocaleNamespaces, useI18n, usePlural, useStatusLabel } from '@/i18n';
import { searchQueries } from '../api/search.queries';
import type { CommandPaletteEntity } from '../model/shellTypes';

export interface UseCommandPaletteEntitiesOptions {
  enabled: boolean;
  query?: string;
  firingAlerts?: readonly Schemas['AlertEventDTO'][];
}

export interface CommandPaletteEntitiesResult {
  entities: CommandPaletteEntity[];
  loading: boolean;
}

const EMPTY_FIRING_ALERTS: readonly Schemas['AlertEventDTO'][] = [];
const SEARCH_DEBOUNCE_MS = 180;
const KNOWN_SEARCH_STATUSES = new Set<LocalizableStatusKey>([
  'active',
  'disabled',
  'limited',
  'expired',
  'unknown',
]);

function formatSearchStatus(raw: string, statusLabel: (k: LocalizableStatusKey) => string): string {
  return KNOWN_SEARCH_STATUSES.has(raw as LocalizableStatusKey)
    ? statusLabel(raw as LocalizableStatusKey)
    : raw;
}

export function useCommandPaletteEntities({
  enabled,
  query = '',
  firingAlerts = EMPTY_FIRING_ALERTS,
}: UseCommandPaletteEntitiesOptions): CommandPaletteEntitiesResult {
  const { t, lang } = useI18n();
  const plural = usePlural();
  const statusLabel = useStatusLabel();
  const trimmedQuery = query.trim();
  const [debouncedQuery, setDebouncedQuery] = useState(trimmedQuery);

  useEffect(() => {
    if (!enabled) return;
    void loadLocaleNamespaces(lang, ['chains']).catch(() => undefined);
  }, [enabled, lang]);

  useEffect(() => {
    if (!enabled) return;
    const delay = trimmedQuery.length > 0 ? SEARCH_DEBOUNCE_MS : 0;
    const timer = window.setTimeout(() => {
      setDebouncedQuery(trimmedQuery);
    }, delay);
    return () => window.clearTimeout(timer);
  }, [enabled, trimmedQuery]);

  const effectiveQuery = trimmedQuery.length === 0 ? '' : debouncedQuery;
  const shouldFetch = enabled && effectiveQuery.length > 0;
  const searchQuery = useQuery({
    ...searchQueries.entities(effectiveQuery, 8),
    enabled: shouldFetch,
  });

  const loading = shouldFetch && searchQuery.isFetching;

  const entities = useMemo<CommandPaletteEntity[]>(() => {
    if (!enabled) return [];
    const items: CommandPaletteEntity[] = [];
    const data = searchQuery.data;

    if (shouldFetch && data) {
      for (const node of data.nodes) {
        items.push({
          id: `node-${node.id}`,
          group: 'Nodes',
          title: node.name,
          subtitle: `${node.endpoint} · ${node.core_type}`,
          to: `/nodes/${node.id}`,
        });
      }

      for (const gw of data.gateways) {
        items.push({
          id: `gateway-${gw.id}`,
          group: 'Gateways',
          title: gw.name,
          subtitle: `${gw.protocol} · ${gw.endpoint || t('nav.commandEntityGatewayFallback')}`,
          to: `/gateways?gateway=${gw.id}`,
        });
      }

      for (const chain of data.chains) {
        const hopLabel = plural(chain.hop_count, {
          one: t('chains.hopCountSingle'),
          few: t('chains.hopCountFew'),
          many: t('chains.hopCountPlural'),
          other: t('chains.hopCountPlural'),
        });
        const portText = chain.entry_port > 0 ? `:${chain.entry_port}` : t('chains.entryPortDefaultTag');
        items.push({
          id: `chain-${chain.id}`,
          group: 'Chains',
          title: chain.label ? `${chain.name} (${chain.label})` : chain.name,
          subtitle: `${portText} · ${hopLabel}`,
          to: `/chains/${chain.id}`,
        });
      }

      for (const user of data.users) {
        items.push({
          id: `user-${user.id}`,
          group: 'Users',
          title: user.display_name ? `${user.username} (${user.display_name})` : user.username,
          subtitle: formatSearchStatus(user.status, statusLabel),
          to: `/users/${user.id}`,
        });
      }

      for (const sub of data.subscriptions) {
        items.push({
          id: `sub-${sub.id}`,
          group: 'Subscriptions',
          title: sub.name || t('nav.commandEntitySubFallback', { id: sub.id }),
          subtitle: `${sub.username} · ${formatSearchStatus(sub.status, statusLabel)}`,
          to: `/subscriptions?user_id=${sub.user_id}&sub=${sub.id}`,
        });
      }
    }

    for (const alert of firingAlerts) {
      items.push({
        id: `alert-${alert.id}`,
        group: 'Alerts',
        title: alert.rule_name || t('nav.commandEntityAlertFallback', { id: alert.id }),
        subtitle: `${statusLabel(alert.severity)} · ${alert.node_name || alert.message}`,
        to: `/alerts?tab=events&event=${alert.id}`,
      });
    }

    return items;
  }, [enabled, shouldFetch, searchQuery.data, firingAlerts, plural, statusLabel, t]);

  return { entities, loading };
}
