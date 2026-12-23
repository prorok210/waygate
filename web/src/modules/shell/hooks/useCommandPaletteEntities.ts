import { useEffect, useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { formatHostPort } from '@/common/format';
import { loadLocaleNamespaces, useI18n, usePlural, useStatusLabel } from '@/i18n';
import { chainsQueries, formatChainEntryPortSummary, resolveChainEntryPort } from '@/modules/chains';
import { gatewaysQueries } from '@/modules/gateways';
import { nodesQueries } from '@/modules/nodes';
import { subscriptionsQueries } from '@/modules/subscriptions';
import { usersQueries } from '@/modules/users';
import type { CommandPaletteEntity } from '../model/shellTypes';

export interface UseCommandPaletteEntitiesOptions {
  enabled: boolean;
  firingAlerts?: readonly Schemas['AlertEventDTO'][];
}

export interface CommandPaletteEntitiesResult {
  entities: CommandPaletteEntity[];
  loading: boolean;
}

const EMPTY_FIRING_ALERTS: readonly Schemas['AlertEventDTO'][] = [];

export function useCommandPaletteEntities({
  enabled,
  firingAlerts = EMPTY_FIRING_ALERTS,
}: UseCommandPaletteEntitiesOptions): CommandPaletteEntitiesResult {
  const { t, lang } = useI18n();
  const plural = usePlural();
  const statusLabel = useStatusLabel();

  useEffect(() => {
    if (!enabled) return;
    void loadLocaleNamespaces(lang, ['chains']).catch(() => undefined);
  }, [enabled, lang]);

  const nodesQuery = useQuery({
    ...nodesQueries.list(),
    enabled,
    staleTime: 30_000,
  });

  const gatewaysQuery = useQuery({
    ...gatewaysQueries.list(),
    enabled,
    staleTime: 30_000,
  });

  const chainsQuery = useQuery({
    ...chainsQueries.list(),
    enabled,
    staleTime: 30_000,
  });

  const usersQuery = useQuery({
    ...usersQueries.list(),
    enabled,
    staleTime: 30_000,
  });

  const subscriptionsQuery = useQuery({
    ...subscriptionsQueries.list(),
    enabled,
    staleTime: 30_000,
  });

  const loading =
    enabled &&
    (nodesQuery.isLoading ||
      gatewaysQuery.isLoading ||
      chainsQuery.isLoading ||
      usersQuery.isLoading ||
      subscriptionsQuery.isLoading);

  const entities = useMemo<CommandPaletteEntity[]>(() => {
    if (!enabled) return [];
    const items: CommandPaletteEntity[] = [];

    for (const node of nodesQuery.data?.items ?? []) {
      const endpoint = node.public_ipv4 || node.public_domain || node.agent_addr;
      items.push({
        id: `node-${node.id}`,
        group: 'Nodes',
        title: node.name,
        subtitle: `${endpoint} · ${node.core_type}`,
        to: `/nodes/${node.id}`,
      });
    }

    for (const gw of gatewaysQuery.data?.items ?? []) {
      const hostPort =
        formatHostPort(gw.summary?.host, gw.summary?.port) ||
        gw.last_probe_egress_ip ||
        t('nav.commandEntityGatewayFallback');
      items.push({
        id: `gateway-${gw.id}`,
        group: 'Gateways',
        title: gw.name,
        subtitle: `${gw.protocol} · ${hostPort}`,
        to: '/gateways',
      });
    }

    const nodesById = new Map((nodesQuery.data?.items ?? []).map((n) => [n.id, n]));

    for (const chain of chainsQuery.data?.items ?? []) {
      const hopCount = chain.hops.length;
      const hopLabel = plural(hopCount, {
        one: t('chains.hopCountSingle'),
        few: t('chains.hopCountFew'),
        many: t('chains.hopCountPlural'),
        other: t('chains.hopCountPlural'),
      });
      const entryPortLabel = formatChainEntryPortSummary(
        resolveChainEntryPort({
          entryPort: chain.entry_port,
          hops: chain.hops,
          nodesById,
          clientInboundTag: chain.client_inbound_tag,
        }),
        t('chains.entryPortDefaultTag'),
      );
      items.push({
        id: `chain-${chain.id}`,
        group: 'Chains',
        title: chain.label ? `${chain.name} (${chain.label})` : chain.name,
        subtitle: `${entryPortLabel} · ${hopLabel}`,
        to: `/chains?chain=${chain.id}`,
      });
    }

    for (const user of usersQuery.data?.items ?? []) {
      const activeSubsSummary = plural(
        user.active_subscriptions_count,
        {
          one: t('nav.commandEntityActiveSubsOne'),
          few: t('nav.commandEntityActiveSubsFew'),
          many: t('nav.commandEntityActiveSubsMany'),
          other: t('nav.commandEntityActiveSubsMany'),
        },
        { total: user.subscriptions_count },
      );
      items.push({
        id: `user-${user.id}`,
        group: 'Users',
        title: user.display_name ? `${user.username} (${user.display_name})` : user.username,
        subtitle: `${statusLabel(user.status)} · ${activeSubsSummary}`,
        to: `/users/${user.id}`,
      });
    }

    for (const sub of subscriptionsQuery.data?.items ?? []) {
      items.push({
        id: `sub-${sub.id}`,
        group: 'Subscriptions',
        title: sub.name || t('nav.commandEntitySubFallback', { id: sub.id }),
        subtitle: `${sub.username} · ${statusLabel(sub.status)}`,
        to: `/subscriptions?user_id=${sub.user_id}&sub=${sub.id}`,
      });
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
  }, [
    enabled,
    nodesQuery.data,
    gatewaysQuery.data,
    chainsQuery.data,
    usersQuery.data,
    subscriptionsQuery.data,
    firingAlerts,
    plural,
    statusLabel,
    t,
  ]);

  return { entities, loading };
}
