import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { formatHostPort } from '@/common/format';
import type { ToastInput } from '@/common/ui';
import { loadLocaleNamespaces, useI18n, usePlural, useStatusLabel } from '@/i18n';
import { alertsApi, alertsKeys, alertsQueries } from '@/modules/alerts';
import { chainsQueries, formatChainEntryPortSummary, resolveChainEntryPort } from '@/modules/chains';
import { gatewaysQueries } from '@/modules/gateways';
import { nodesQueries } from '@/modules/nodes';
import { metricsKeys, metricsQueries } from '@/modules/overview';
import { subscriptionsQueries } from '@/modules/subscriptions';
import { usersQueries } from '@/modules/users';
import type { CommandPaletteEntity } from '../model/shellTypes';

export interface UseShellLiveDataOptions {
  commandOpen: boolean;
  hasFiringAlertsOverride: boolean;
  hasActiveMutesOverride?: boolean;
  hasCommandEntitiesOverride: boolean;
  firingAlertsOverride?: Schemas['AlertEventDTO'][];
  activeMutesOverride?: Schemas['AlertMuteDTO'][];
  onToast?: (input: ToastInput) => void;
}

export interface ShellLiveDataResult {
  firingAlerts: Schemas['AlertEventDTO'][];
  activeMutes: Schemas['AlertMuteDTO'][];
  commandEntities: CommandPaletteEntity[];
  commandPaletteLoading: boolean;
  mutingAlertIds: ReadonlySet<number>;
  mutedAlertIds: ReadonlySet<number>;
  muteError: string | null;
  dismissMuteError: () => void;
  muteAlert1h: (alertEvent: Schemas['AlertEventDTO']) => void;
}

export function useShellLiveData({
  commandOpen,
  hasFiringAlertsOverride,
  hasActiveMutesOverride = false,
  hasCommandEntitiesOverride,
  firingAlertsOverride,
  activeMutesOverride,
  onToast,
}: UseShellLiveDataOptions): ShellLiveDataResult {
  const queryClient = useQueryClient();
  const { t, lang } = useI18n();
  const plural = usePlural();
  const statusLabel = useStatusLabel();
  const [mutingAlertIds, setMutingAlertIds] = useState<Set<number>>(() => new Set());
  const [mutedAlertIds, setMutedAlertIds] = useState<Set<number>>(() => new Set());
  const [muteError, setMuteError] = useState<string | null>(null);
  const lastSyncedSummaryAtRef = useRef<number>(0);

  const pruneMutedAlertIds = useCallback((items: ReadonlyArray<Schemas['AlertEventDTO']>) => {
    const activeIds = new Set(items.map((ev) => ev.id));
    setMutedAlertIds((prev) => {
      if (prev.size === 0) return prev;
      let changed = false;
      for (const id of prev) {
        if (!activeIds.has(id)) {
          changed = true;
          break;
        }
      }
      if (!changed) return prev;
      const next = new Set<number>();
      for (const id of prev) {
        if (activeIds.has(id)) {
          next.add(id);
        }
      }
      return next;
    });
  }, []);

  const firingAlertsQuery = useQuery({
    queryKey: alertsKeys.events({ state: 'firing', limit: 50 }),
    queryFn: async ({ signal }) => {
      const res = await alertsApi.listEvents({ state: 'firing', limit: 50 }, { signal });
      pruneMutedAlertIds(res.items);
      return res;
    },
    enabled: !hasFiringAlertsOverride,
    staleTime: 15_000,
  });

  const mutesQuery = useQuery({
    ...alertsQueries.mutes(),
    enabled: !hasActiveMutesOverride && !hasFiringAlertsOverride,
    staleTime: 15_000,
  });

  useEffect(() => {
    if (hasFiringAlertsOverride) return;
    return queryClient.getQueryCache().subscribe((event) => {
      if (event.type !== 'updated' || event.action.type !== 'success') return;
      const key = event.query.queryKey;
      if (key[0] !== 'alerts' || key[1] !== 'events') return;
      const params = key[2] as { state?: string; limit?: number } | undefined;
      if (params?.state !== 'firing' || params?.limit !== 50) return;
      const data = event.query.state.data as { items?: Schemas['AlertEventDTO'][] } | undefined;
      if (data?.items) {
        pruneMutedAlertIds(data.items);
      }
    });
  }, [hasFiringAlertsOverride, queryClient, pruneMutedAlertIds]);

  const summaryQuery = useQuery({
    ...metricsQueries.summary(),
    enabled: !hasFiringAlertsOverride,
    staleTime: 15_000,
  });

  useEffect(() => {
    if (hasFiringAlertsOverride || !summaryQuery.data || !firingAlertsQuery.data) return;
    if (summaryQuery.dataUpdatedAt === lastSyncedSummaryAtRef.current) return;
    const expectedCount = Math.min(summaryQuery.data.active_alerts_count, 50);
    if (expectedCount !== firingAlertsQuery.data.items.length) {
      lastSyncedSummaryAtRef.current = summaryQuery.dataUpdatedAt;
      void queryClient.invalidateQueries({
        queryKey: alertsKeys.events({ state: 'firing', limit: 50 }),
      });
      void queryClient.invalidateQueries({
        queryKey: alertsKeys.mutes(),
      });
    }
  }, [
    hasFiringAlertsOverride,
    summaryQuery.data,
    summaryQuery.dataUpdatedAt,
    firingAlertsQuery.data,
    queryClient,
  ]);

  const firingAlerts = useMemo(
    () => firingAlertsOverride ?? firingAlertsQuery.data?.items ?? [],
    [firingAlertsOverride, firingAlertsQuery.data],
  );
  const activeMutes = useMemo(
    () => activeMutesOverride ?? mutesQuery.data?.items ?? [],
    [activeMutesOverride, mutesQuery.data],
  );

  // Lazy CommandPalette entity queries: fetched only when palette opens and no override is passed
  const commandQueryEnabled = commandOpen && !hasCommandEntitiesOverride;

  useEffect(() => {
    if (!commandQueryEnabled) return;
    void loadLocaleNamespaces(lang, ['chains']).catch(() => undefined);
  }, [commandQueryEnabled, lang]);

  const nodesQuery = useQuery({
    ...nodesQueries.list(),
    enabled: commandQueryEnabled,
    staleTime: 30_000,
  });

  const gatewaysQuery = useQuery({
    ...gatewaysQueries.list(),
    enabled: commandQueryEnabled,
    staleTime: 30_000,
  });

  const chainsQuery = useQuery({
    ...chainsQueries.list(),
    enabled: commandQueryEnabled,
    staleTime: 30_000,
  });

  const usersQuery = useQuery({
    ...usersQueries.list(),
    enabled: commandQueryEnabled,
    staleTime: 30_000,
  });

  const subscriptionsQuery = useQuery({
    ...subscriptionsQueries.list(),
    enabled: commandQueryEnabled,
    staleTime: 30_000,
  });

  const commandPaletteLoading =
    commandQueryEnabled &&
    (nodesQuery.isLoading ||
      gatewaysQuery.isLoading ||
      chainsQuery.isLoading ||
      usersQuery.isLoading ||
      subscriptionsQuery.isLoading);

  const commandEntities = useMemo<CommandPaletteEntity[]>(() => {
    if (hasCommandEntitiesOverride) return [];
    const entities: CommandPaletteEntity[] = [];

    for (const node of nodesQuery.data?.items ?? []) {
      const endpoint = node.public_ipv4 || node.public_domain || node.agent_addr;
      entities.push({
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
      entities.push({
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
      entities.push({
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
      entities.push({
        id: `user-${user.id}`,
        group: 'Users',
        title: user.display_name ? `${user.username} (${user.display_name})` : user.username,
        subtitle: `${statusLabel(user.status)} · ${activeSubsSummary}`,
        to: `/users/${user.id}`,
      });
    }

    for (const sub of subscriptionsQuery.data?.items ?? []) {
      entities.push({
        id: `sub-${sub.id}`,
        group: 'Subscriptions',
        title: sub.name || t('nav.commandEntitySubFallback', { id: sub.id }),
        subtitle: `${sub.username} · ${statusLabel(sub.status)}`,
        to: `/subscriptions?user_id=${sub.user_id}&sub=${sub.id}`,
      });
    }

    for (const alert of firingAlerts) {
      entities.push({
        id: `alert-${alert.id}`,
        group: 'Alerts',
        title: alert.rule_name || t('nav.commandEntityAlertFallback', { id: alert.id }),
        subtitle: `${statusLabel(alert.severity)} · ${alert.node_name || alert.message}`,
        to: `/alerts?tab=events&event=${alert.id}`,
      });
    }

    return entities;
  }, [
    hasCommandEntitiesOverride,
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

  const muteMutation = useMutation({
    mutationFn: async (ev: Schemas['AlertEventDTO']) => {
      return alertsApi.createMute({
        ...(ev.rule_id !== null ? { rule_id: ev.rule_id } : {}),
        ...(ev.node_id !== null ? { node_id: ev.node_id } : {}),
        preset: '1h',
        reason: 'Muted 1h from Notifications Center',
      });
    },
    onMutate: (ev) => {
      setMuteError(null);
      setMutingAlertIds((prev) => {
        if (prev.has(ev.id)) return prev;
        const next = new Set(prev);
        next.add(ev.id);
        return next;
      });
    },
    onSuccess: (_res, ev) => {
      setMutingAlertIds((prev) => {
        if (!prev.has(ev.id)) return prev;
        const next = new Set(prev);
        next.delete(ev.id);
        return next;
      });
      setMutedAlertIds((prev) => {
        if (prev.has(ev.id)) return prev;
        const next = new Set(prev);
        next.add(ev.id);
        return next;
      });
      void queryClient.invalidateQueries({ queryKey: ['alerts', 'events'] });
      void queryClient.invalidateQueries({ queryKey: alertsKeys.mutes() });
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      void queryClient.invalidateQueries({ queryKey: metricsKeys.summary() });
      const target = `${ev.rule_name || t('nav.commandEntityAlertFallback', { id: ev.id })}${ev.node_name ? ` (${ev.node_name})` : ''}`;
      onToast?.({
        severity: 'info',
        title: t('nav.notificationsMuteToastTitle'),
        description: t('nav.notificationsMuteToastDesc', { target }),
      });
    },
    onError: (err, ev) => {
      setMutingAlertIds((prev) => {
        if (!prev.has(ev.id)) return prev;
        const next = new Set(prev);
        next.delete(ev.id);
        return next;
      });
      const message =
        err instanceof ApiError
          ? `${err.code}: ${err.error}`
          : err instanceof Error
            ? err.message
            : t('nav.notificationsMuteFailed');
      setMuteError(message);
    },
  });

  const muteAlert1h = useCallback(
    (ev: Schemas['AlertEventDTO']) => {
      if (ev.rule_id === null && ev.node_id === null) return;
      if (mutingAlertIds.has(ev.id) || mutedAlertIds.has(ev.id)) return;
      muteMutation.mutate(ev);
    },
    [mutingAlertIds, mutedAlertIds, muteMutation],
  );

  const dismissMuteError = useCallback(() => {
    setMuteError(null);
  }, []);

  return {
    firingAlerts,
    activeMutes,
    commandEntities,
    commandPaletteLoading,
    mutingAlertIds,
    mutedAlertIds,
    muteError,
    dismissMuteError,
    muteAlert1h,
  };
}
