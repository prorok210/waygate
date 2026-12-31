import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  DetailEntityLinkList,
  type DetailEntityLinkItem,
  DetailList,
  DetailMetricGrid,
  DetailRow,
  DetailSection,
  EntityDetailDrawer,
  InsetMiniTile,
  NavChains,
  StatusBadge,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatBytesCompact } from '../model/formatters';

export interface AccessGroupDetailDrawerProps {
  group: Schemas['AccessGroupDTO'] | null;
  chains: readonly Schemas['ChainDTO'][];
  canMutate?: boolean;
  onClose: () => void;
  onEdit?: (group: Schemas['AccessGroupDTO']) => void;
}

export function AccessGroupDetailDrawer({
  group,
  chains,
  canMutate = true,
  onClose,
  onEdit,
}: AccessGroupDetailDrawerProps) {
  const { t, lang } = useI18n();
  const chainById = new Map(chains.map((c) => [c.id, c]));

  const limitLabel = !group
    ? '—'
    : group.default_traffic_limit_bytes > 0
      ? formatBytesCompact(group.default_traffic_limit_bytes, lang)
      : t('subscriptions.unlimited');

  const resetLabel = group ? t(`subscriptions.resetStrategies.${group.default_reset_strategy}`) : '—';

  const chainItems: DetailEntityLinkItem[] = (group?.chain_ids ?? []).map((cid) => {
    const chain = chainById.get(cid);
    const title = chain?.name ?? `#${cid}`;
    return {
      key: cid,
      title,
      subtitle: chain?.label || undefined,
      icon: <NavChains size={14} />,
      badge: chain ? (
        <StatusBadge
          variant={chain.enabled ? 'active' : 'disabled'}
          label={chain.enabled ? t('common.enabled') : t('common.disabled')}
          size="sm"
        />
      ) : undefined,
      to: `/chains/${cid}`,
      ariaLabel: t('subscriptions.accessGroups.detail.inspectChainAria', { name: title }),
    };
  });

  return (
    <EntityDetailDrawer
      open={Boolean(group)}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={520}
      title={group?.name ?? ''}
      subtitle={group?.description || undefined}
      testId="access-group-detail-drawer"
      editTestId="access-group-detail-edit-button"
      onEdit={group && canMutate && onEdit ? () => onEdit(group) : undefined}
      editLabel={t('common.edit')}
    >
      {group ? (
        <>
          <DetailMetricGrid>
            <InsetMiniTile
              label={t('subscriptions.accessGroups.detail.tileSubscriptions')}
              value={String(group.subscription_count)}
            />
            <InsetMiniTile
              label={t('subscriptions.accessGroups.detail.tileDefaultLimit')}
              value={limitLabel}
              secondary={resetLabel}
            />
          </DetailMetricGrid>

          <DetailSection
            title={t('subscriptions.accessGroups.detail.sectionChains')}
            count={group.chain_ids.length}
            isEmpty={group.chain_ids.length === 0}
            emptyMessage={t('subscriptions.deliveryDrawer.noAssignedChains')}
          >
            <DetailEntityLinkList items={chainItems} onNavigate={onClose} />
          </DetailSection>

          <DetailSection title={t('subscriptions.accessGroups.detail.sectionMeta')}>
            <DetailList>
              <DetailRow
                label={t('subscriptions.accessGroups.detail.fieldCreated')}
                value={formatUtcTimestamp(group.created_at)}
                mono
              />
              <DetailRow
                label={t('subscriptions.accessGroups.detail.fieldUpdated')}
                value={formatUtcTimestamp(group.updated_at)}
                mono
              />
            </DetailList>
          </DetailSection>
        </>
      ) : null}
    </EntityDetailDrawer>
  );
}
