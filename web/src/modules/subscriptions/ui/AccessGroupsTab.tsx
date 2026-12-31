import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  ConfirmDialog,
  EditIcon,
  EmptyState,
  InlineAlertBanner,
  NavSubs,
  Plus,
  Skeleton,
  Trash,
  isInteractiveDescendant,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatBytesCompact } from '../model/formatters';
import { AccessGroupDetailDrawer } from './AccessGroupDetailDrawer';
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
  const [inspectedGroupId, setInspectedGroupId] = useState<number | null>(null);
  const chainNames = new Map(chains.map((c) => [c.id, c.name]));
  const inspectedGroup =
    inspectedGroupId !== null ? (groups.find((g) => g.id === inspectedGroupId) ?? null) : null;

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
            const isSelected = inspectedGroup?.id === group.id;
            return (
              <article
                key={group.id}
                tabIndex={0}
                data-testid={`access-group-card-${group.id}`}
                onClick={(event) => {
                  if (isInteractiveDescendant(event.target, event.currentTarget)) return;
                  setInspectedGroupId(group.id);
                }}
                onKeyDown={(event) => {
                  if (event.key !== 'Enter' && event.key !== ' ') return;
                  if (isInteractiveDescendant(event.target, event.currentTarget)) return;
                  event.preventDefault();
                  setInspectedGroupId(group.id);
                }}
                className={cn(
                  'flex cursor-pointer flex-col justify-between gap-3 rounded-lg border bg-surface p-4 transition-colors hover:border-line-control-hover hover:bg-elevated/60 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring',
                  isSelected ? 'border-accent-signal/50 bg-elevated/70' : 'border-line-hairline',
                )}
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
                  <div
                    className="flex items-center justify-end gap-2 border-t border-line-divider pt-3"
                    onClick={(e) => e.stopPropagation()}
                  >
                    <Button
                      variant="secondary"
                      size="sm"
                      className="min-h-10"
                      leftIcon={<EditIcon size={13} />}
                      onClick={() => {
                        setInspectedGroupId(null);
                        onOpenEdit(group);
                      }}
                    >
                      {t('common.edit')}
                    </Button>
                    <Button
                      variant="danger-ghost"
                      size="sm"
                      className="min-h-10"
                      leftIcon={<Trash size={13} />}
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

      <AccessGroupDetailDrawer
        group={inspectedGroup}
        chains={chains}
        canMutate={canMutate}
        onClose={() => setInspectedGroupId(null)}
        onEdit={(group) => {
          setInspectedGroupId(null);
          onOpenEdit(group);
        }}
      />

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
