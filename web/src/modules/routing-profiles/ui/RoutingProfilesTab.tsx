import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/errors';
import { cn } from '@/common/cn';
import {
  Button,
  ConfirmDialog,
  CoreBadge,
  EditIcon,
  EmptyState,
  InlineAlertBanner,
  RowActionButton,
  RowActionsGroup,
  Skeleton,
  StatusBadge,
  Trash,
  isInteractiveDescendant,
  useToast,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { gatewaysQueries } from '@/modules/gateways';
import { nodesQueries } from '@/modules/nodes';
import {
  useCreateRoutingProfileMutation,
  useDeleteRoutingProfileMutation,
  useRoutingProfilesQuery,
  useUpdateRoutingProfileMutation,
} from '../hooks/useRoutingProfiles';
import type { RoutingCoreType, RoutingProfileDTO } from '../model/routingProfileModel';
import { RoutingProfileDetailDrawer } from './RoutingProfileDetailDrawer';
import { RoutingProfileDrawer } from './RoutingProfileDrawer';

export function RoutingProfilesTab() {
  const { t } = useI18n();
  const { toast } = useToast();
  const { canMutate } = useOptionalAuth();
  const query = useRoutingProfilesQuery();
  const createMut = useCreateRoutingProfileMutation();
  const updateMut = useUpdateRoutingProfileMutation();
  const deleteMut = useDeleteRoutingProfileMutation();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [inspectedId, setInspectedId] = useState<number | null>(null);
  const [editing, setEditing] = useState<RoutingProfileDTO | null>(null);
  const [deleting, setDeleting] = useState<RoutingProfileDTO | null>(null);
  const [drawerError, setDrawerError] = useState<string | null>(null);
  const [drawerKey, setDrawerKey] = useState(0);

  const needsRelations = drawerOpen || inspectedId !== null;
  const gatewaysQuery = useQuery({ ...gatewaysQueries.list(), enabled: needsRelations });
  const nodesQuery = useQuery({ ...nodesQueries.list(), enabled: needsRelations });
  const items = query.data?.items ?? [];
  const inspectedProfile = inspectedId !== null ? (items.find((p) => p.id === inspectedId) ?? null) : null;

  const openCreate = () => {
    setInspectedId(null);
    setEditing(null);
    setDrawerError(null);
    setDrawerKey((k) => k + 1);
    setDrawerOpen(true);
  };

  const openEdit = (profile: RoutingProfileDTO) => {
    setInspectedId(null);
    setEditing(profile);
    setDrawerError(null);
    setDrawerKey((k) => k + 1);
    setDrawerOpen(true);
  };

  const handleSubmit = async (payload: {
    name: string;
    core_type: RoutingCoreType;
    description: string;
    enabled: boolean;
    rules: RoutingProfileDTO['rules'];
  }) => {
    try {
      setDrawerError(null);
      if (editing) {
        await updateMut.mutateAsync({ id: editing.id, body: payload });
        toast({ title: t('routingProfiles.toastUpdated'), severity: 'success' });
      } else {
        await createMut.mutateAsync(payload);
        toast({ title: t('routingProfiles.toastCreated'), severity: 'success' });
      }
      setDrawerOpen(false);
    } catch (err) {
      setDrawerError(err instanceof Error ? err.message : t('routingProfiles.errorSaveFailed'));
    }
  };

  const handleDelete = async () => {
    if (!deleting) return;
    try {
      await deleteMut.mutateAsync(deleting.id);
      if (inspectedId === deleting.id) setInspectedId(null);
      toast({ title: t('routingProfiles.toastDeleted'), severity: 'success' });
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        toast({ title: t('routingProfiles.errorDeleteConflict'), severity: 'error' });
      } else {
        toast({
          title: err instanceof Error && err.message ? err.message : t('routingProfiles.errorDeleteFailed'),
          severity: 'error',
        });
      }
    } finally {
      setDeleting(null);
    }
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="type-heading text-fg">{t('routingProfiles.title')}</h2>
          <p className="type-meta mt-0.5 text-fg-secondary">{t('routingProfiles.subtitle')}</p>
        </div>
        {canMutate ? (
          <Button variant="primary" className="min-h-10" onClick={openCreate}>
            {t('routingProfiles.addButton')}
          </Button>
        ) : null}
      </div>

      {query.isLoading ? <Skeleton className="h-32 w-full" /> : null}
      {query.isError ? <InlineAlertBanner severity="error" message={t('routingProfiles.loadError')} /> : null}

      {!query.isLoading && !query.isError && items.length === 0 ? (
        <EmptyState
          title={t('routingProfiles.emptyTitle')}
          description={t('routingProfiles.emptyDescription')}
        />
      ) : null}

      {items.length > 0 ? (
        <div className="flex flex-col gap-2">
          {items.map((p) => {
            const isSelected = inspectedProfile?.id === p.id;
            return (
              <div
                key={p.id}
                tabIndex={0}
                data-testid={`routing-profile-row-${p.name}`}
                onClick={(event) => {
                  if (isInteractiveDescendant(event.target, event.currentTarget)) return;
                  setInspectedId(p.id);
                }}
                onKeyDown={(event) => {
                  if (event.key !== 'Enter' && event.key !== ' ') return;
                  if (isInteractiveDescendant(event.target, event.currentTarget)) return;
                  event.preventDefault();
                  setInspectedId(p.id);
                }}
                className={cn(
                  'flex cursor-pointer flex-wrap items-center justify-between gap-3 rounded-md border bg-surface px-4 py-3 transition-colors hover:border-line-control-hover hover:bg-elevated/60 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring',
                  isSelected ? 'border-accent-signal/50 bg-elevated/70' : 'border-line-divider',
                )}
              >
                <div className="flex min-w-0 flex-col gap-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span translate="no" className="type-mono-sm font-semibold text-fg">
                      {p.name}
                    </span>
                    <CoreBadge
                      coreType={p.core_type}
                      size="sm"
                      label={
                        p.core_type === 'xray'
                          ? t('routingProfiles.coreXray')
                          : p.core_type === 'singbox'
                            ? t('routingProfiles.coreSingbox')
                            : t('routingProfiles.coreHaproxy')
                      }
                    />
                    <StatusBadge
                      size="sm"
                      variant={p.enabled ? 'active' : 'disabled'}
                      label={
                        p.enabled ? t('routingProfiles.statusEnabled') : t('routingProfiles.statusDisabled')
                      }
                    />
                  </div>
                  {p.description ? (
                    <p className="type-meta truncate text-fg-secondary">{p.description}</p>
                  ) : null}
                  <div className="type-meta flex flex-wrap gap-3 text-fg-muted">
                    <span>{t('routingProfiles.rulesCountLabel', { count: p.rules.length })}</span>
                    <span>
                      {t('routingProfiles.boundNodesLabel')}: {p.bound_nodes}
                    </span>
                  </div>
                </div>

                {canMutate ? (
                  <RowActionsGroup>
                    <RowActionButton
                      icon={<EditIcon size={14} />}
                      label={t('common.edit')}
                      onClick={() => openEdit(p)}
                    />
                    <RowActionButton
                      tone="danger"
                      icon={<Trash size={14} />}
                      label={t('routingProfiles.deleteConfirm')}
                      onClick={() => setDeleting(p)}
                    />
                  </RowActionsGroup>
                ) : null}
              </div>
            );
          })}
        </div>
      ) : null}

      <RoutingProfileDetailDrawer
        profile={inspectedProfile}
        gateways={gatewaysQuery.data?.items ?? []}
        nodes={nodesQuery.data?.items ?? []}
        canMutate={canMutate}
        onClose={() => setInspectedId(null)}
        onEdit={openEdit}
      />

      <RoutingProfileDrawer
        key={drawerKey}
        open={drawerOpen}
        editing={editing}
        saving={createMut.isPending || updateMut.isPending}
        errorMessage={drawerError}
        gateways={gatewaysQuery.data?.items ?? []}
        nodes={nodesQuery.data?.items ?? []}
        gatewaysLoading={gatewaysQuery.isLoading}
        gatewaysError={gatewaysQuery.isError}
        nodesLoading={nodesQuery.isLoading}
        nodesError={nodesQuery.isError}
        onOpenChange={(nextOpen) => {
          setDrawerOpen(nextOpen);
          if (!nextOpen) setDrawerError(null);
        }}
        onSubmit={(payload) => void handleSubmit(payload)}
      />

      <ConfirmDialog
        open={Boolean(deleting)}
        onOpenChange={(open) => {
          if (!open) setDeleting(null);
        }}
        variant="destructive"
        title={t('routingProfiles.deleteTitle')}
        description={t('routingProfiles.deleteDescription', { name: deleting?.name ?? '' })}
        confirmLabel={t('routingProfiles.deleteConfirm')}
        cancelLabel={t('routingProfiles.cancelButton')}
        onConfirm={() => void handleDelete()}
      />
    </div>
  );
}
