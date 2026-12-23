import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useI18n } from '@/i18n';
import { webhooksQueries } from '../api/webhooks.queries';

const PAGE_SIZE = 20;

export function useWebhookDeliveries(webhook: Schemas['EventWebhookDTO'] | null) {
  const { t } = useI18n();
  const [statusFilter, setStatusFilter] = useState<'all' | Schemas['EventWebhookDeliveryStatus']>('all');
  const [offset, setOffset] = useState(0);

  const query = useQuery({
    ...webhooksQueries.deliveries(webhook?.id ?? 0, {
      status: statusFilter === 'all' ? undefined : statusFilter,
      limit: PAGE_SIZE,
      offset,
    }),
    enabled: Boolean(webhook),
  });

  const errorMessage = query.error
    ? query.error instanceof ApiError
      ? query.error.error
      : t('webhooks.deliveriesDrawer.loadError')
    : null;

  const total = query.data?.total ?? 0;

  return {
    items: query.data?.items ?? [],
    total,
    isLoading: query.isLoading,
    isFetching: query.isFetching,
    errorMessage,
    statusFilter,
    setStatusFilter: (next: 'all' | Schemas['EventWebhookDeliveryStatus']) => {
      setStatusFilter(next);
      setOffset(0);
    },
    offset,
    pageSize: PAGE_SIZE,
    hasPrev: offset > 0,
    hasNext: offset + PAGE_SIZE < total,
    prevPage: () => setOffset((curr) => Math.max(0, curr - PAGE_SIZE)),
    nextPage: () => setOffset((curr) => (curr + PAGE_SIZE < total ? curr + PAGE_SIZE : curr)),
    refresh: () => void query.refetch(),
  };
}
