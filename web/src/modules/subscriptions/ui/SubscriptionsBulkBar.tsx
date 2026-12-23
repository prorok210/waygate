import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { Button } from '@/common/ui';
import { useI18n } from '@/i18n';
import { SubscriptionsBulkDialogs } from './SubscriptionsBulkDialogs';
import type { BulkDialogKind } from './SubscriptionsBulkDialogs';

export interface SubscriptionsBulkBarProps {
  selectedCount: number;
  accessGroups: readonly Schemas['AccessGroupDTO'][];
  chains: readonly Schemas['ChainDTO'][];
  isPending: boolean;
  onClear: () => void;
  onApply: (payload: Omit<Schemas['BulkSubscriptionsRequest'], 'subscription_ids'>) => Promise<unknown>;
}

export function SubscriptionsBulkBar({
  selectedCount,
  accessGroups,
  chains,
  isPending,
  onClear,
  onApply,
}: SubscriptionsBulkBarProps) {
  const { t } = useI18n();
  const [dialogKind, setDialogKind] = useState<BulkDialogKind>(null);

  if (selectedCount === 0) return null;

  return (
    <>
      <div
        role="region"
        aria-label={t('subscriptions.bulk.selectedCount', { count: selectedCount })}
        className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-accent/40 bg-surface px-3 py-2.5"
      >
        <div className="flex flex-wrap items-center gap-2">
          <span className="type-table text-fg">
            {t('subscriptions.bulk.selectedCount', { count: selectedCount })}
          </span>
          <span className="type-meta text-fg-secondary">{t('subscriptions.bulk.maxHint')}</span>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <Button
            variant="secondary"
            size="sm"
            className="min-h-10"
            disabled={isPending}
            onClick={() => setDialogKind('group')}
          >
            {t('subscriptions.bulk.assignGroup')}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            className="min-h-10"
            disabled={isPending}
            onClick={() => setDialogKind('chains')}
          >
            {t('subscriptions.bulk.setChains')}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            className="min-h-10"
            disabled={isPending}
            onClick={() => setDialogKind('expiry')}
          >
            {t('subscriptions.bulk.extendExpiry')}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            className="min-h-10"
            disabled={isPending}
            onClick={() => setDialogKind('reset')}
          >
            {t('subscriptions.bulk.resetTraffic')}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            className="min-h-10"
            disabled={isPending}
            onClick={() => setDialogKind('enable')}
          >
            {t('subscriptions.bulk.enable')}
          </Button>
          <Button
            variant="danger-ghost"
            size="sm"
            className="min-h-10"
            disabled={isPending}
            onClick={() => setDialogKind('disable')}
          >
            {t('subscriptions.bulk.disable')}
          </Button>
          <Button variant="ghost" size="sm" className="min-h-10" onClick={onClear}>
            {t('subscriptions.bulk.clearSelection')}
          </Button>
        </div>
      </div>

      <SubscriptionsBulkDialogs
        kind={dialogKind}
        selectedCount={selectedCount}
        accessGroups={accessGroups}
        chains={chains}
        isPending={isPending}
        onClose={() => setDialogKind(null)}
        onApply={onApply}
      />
    </>
  );
}
