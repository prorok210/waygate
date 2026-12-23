import type { Schemas } from '@/api/types';
import { Button, ConfirmDialog, EmptyState, InlineAlertBanner, NavSubs, Plus, Skeleton } from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatBytesCompact } from '../model/formatters';
import { AccessGroupFormDrawer } from './AccessGroupFormDrawer';

export interface AccessGroupsTabProps {
  groups: readonly Schemas['AccessGroupDTO'][];
  chains: readonly Schemas['ChainDTO'][];
  isLoading: boolean;
  errorMessage: string | null;
  canMutate: boolean;
  formState: { open: boolean; mode: 'create' | 'edit'; group: Schemas['AccessGroupDTO'] | null };
  deleteTarget: Schemas['AccessGroupDTO'] | null;
  saving: boolean;
  deleting: boolean;
  onRetry: () => void;
  onOpenCreate: () => void;
  onOpenEdit: (group: Schemas['AccessGroupDTO']) => void;
  onCloseForm: () => void;
  onCreate: (body: Schemas['CreateAccessGroupRequest']) => Promise<unknown>;
  onUpdate: (id: number, body: Schemas['PatchAccessGroupRequest']) => Promise<unknown>;
  onRequestDelete: (group: Schemas['AccessGroupDTO']) => void;
  onCancelDelete: () => void;
  onConfirmDelete: () => Promise<void>;
}

export function AccessGroupsTab({
  groups,
  chains,
  isLoading,
  errorMessage,
  canMutate,
  formState,
  deleteTarget,
  saving,
  deleting,
  onRetry,
  onOpenCreate,
  onOpenEdit,
  onCloseForm,
  onCreate,
  onUpdate,
  onRequestDelete,
  onCancelDelete,
  onConfirmDelete,
}: AccessGroupsTabProps) {
  const { t, lang } = useI18n();
  const chainNames = new Map(chains.map((c) => [c.id, c.name]));

  return (
    <div className="flex flex-col gap-4">
      {errorMessage ? (
        <InlineAlertBanner
          severity="error"
          message={errorMessage}
          action={{ label: t('common.retry'), onClick: onRetry }}
        />
      ) : null}

      {isLoading ? (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          <Skeleton variant="card" height="128px" />
          <Skeleton variant="card" height="128px" />
        </div>
      ) : groups.length === 0 ? (
        <EmptyState
          icon={<NavSubs size={20} />}
          title={t('subscriptions.accessGroups.emptyTitle')}
          description={t('subscriptions.accessGroups.emptyDescription')}
          primaryAction={
            canMutate
              ? {
                  label: t('subscriptions.accessGroups.addGroup'),
                  leftIcon: <Plus size={16} />,
                  onClick: onOpenCreate,
                }
              : undefined
          }
        />
      ) : (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          {groups.map((group) => {
            const limitLabel =
              group.default_traffic_limit_bytes > 0
                ? formatBytesCompact(group.default_traffic_limit_bytes, lang)
                : t('subscriptions.unlimited');
            return (
              <article
                key={group.id}
                className="flex flex-col justify-between gap-3 rounded-lg border border-line-hairline bg-surface p-4"
              >
                <div className="flex flex-col gap-2">
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div className="min-w-0">
                      <h3 translate="no" className="type-heading truncate text-fg">
                        {group.name}
                      </h3>
                      {group.description ? (
                        <p className="type-meta mt-0.5 text-fg-secondary">{group.description}</p>
                      ) : null}
                    </div>
                    <span className="type-meta shrink-0 rounded-full border border-line-divider bg-elevated px-2.5 py-0.5 text-fg-secondary">
                      {t('subscriptions.accessGroups.subscriptionsCount', {
                        count: group.subscription_count,
                      })}
                    </span>
                  </div>

                  <div className="flex flex-wrap items-center gap-2 text-fg-secondary">
                    <span className="type-mono-sm">{limitLabel}</span>
                    <span className="type-meta text-fg-muted">
                      · {t(`subscriptions.resetStrategies.${group.default_reset_strategy}`)}
                    </span>
                  </div>

                  <div className="flex flex-wrap gap-1.5">
                    {group.chain_ids.length === 0 ? (
                      <span className="type-meta text-fg-muted">
                        {t('subscriptions.deliveryDrawer.noAssignedChains')}
                      </span>
                    ) : (
                      group.chain_ids.map((cid) => (
                        <span
                          key={cid}
                          translate="no"
                          className="type-mono-sm rounded-sm border border-line-divider bg-input px-2 py-0.5 text-fg"
                        >
                          {chainNames.get(cid) ?? `#${cid}`}
                        </span>
                      ))
                    )}
                  </div>
                </div>

                {canMutate ? (
                  <div className="flex items-center justify-end gap-2 border-t border-line-divider pt-3">
                    <Button
                      variant="secondary"
                      size="sm"
                      className="min-h-10"
                      onClick={() => onOpenEdit(group)}
                    >
                      {t('common.edit')}
                    </Button>
                    <Button
                      variant="danger-ghost"
                      size="sm"
                      className="min-h-10"
                      onClick={() => onRequestDelete(group)}
                    >
                      {t('common.delete')}
                    </Button>
                  </div>
                ) : null}
              </article>
            );
          })}
        </div>
      )}

      <AccessGroupFormDrawer
        open={formState.open}
        mode={formState.mode}
        group={formState.group}
        chains={chains}
        saving={saving}
        onClose={onCloseForm}
        onCreate={onCreate}
        onUpdate={onUpdate}
      />

      <ConfirmDialog
        open={deleteTarget !== null}
        onOpenChange={(next) => !next && onCancelDelete()}
        variant="destructive"
        title={
          deleteTarget
            ? t('subscriptions.accessGroups.deleteTitle', { name: deleteTarget.name })
            : t('subscriptions.accessGroups.addGroup')
        }
        description={t('subscriptions.accessGroups.deleteDesc')}
        confirmLabel={t('common.delete')}
        cancelLabel={t('common.cancel')}
        loading={deleting}
        onConfirm={onConfirmDelete}
      />
    </div>
  );
}
