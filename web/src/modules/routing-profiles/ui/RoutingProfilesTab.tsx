import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/errors';
import {
  Button,
  ConfirmDialog,
  EmptyState,
  InlineAlertBanner,
  Skeleton,
  StatusBadge,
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
  const [editing, setEditing] = useState<RoutingProfileDTO | null>(null);
  const [deleting, setDeleting] = useState<RoutingProfileDTO | null>(null);
  const [drawerError, setDrawerError] = useState<string | null>(null);
  const [drawerKey, setDrawerKey] = useState(0);

  const gatewaysQuery = useQuery({ ...gatewaysQueries.list(), enabled: canMutate && drawerOpen });
  const nodesQuery = useQuery({ ...nodesQueries.list(), enabled: canMutate && drawerOpen });
  const items = query.data?.items ?? [];

  const openCreate = () => {
    setEditing(null);
    setDrawerError(null);
    setDrawerKey((k) => k + 1);
    setDrawerOpen(true);
  };

  const openEdit = (profile: RoutingProfileDTO) => {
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
          {items.map((p) => (
            <div
              key={p.id}
              data-testid={`routing-profile-row-${p.name}`}
              className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-line-divider bg-surface px-4 py-3"
            >
              <div className="flex min-w-0 flex-col gap-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="type-mono-sm font-semibold text-fg">{p.name}</span>
                  <StatusBadge
                    size="sm"
                    variant={p.core_type}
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
                <div className="flex items-center gap-2">
                  <Button variant="secondary" size="sm" className="min-h-9" onClick={() => openEdit(p)}>
                    {t('common.edit')}
                  </Button>
                  <Button variant="danger" size="sm" className="min-h-9" onClick={() => setDeleting(p)}>
                    {t('routingProfiles.deleteConfirm')}
                  </Button>
                </div>
              ) : null}
            </div>
          ))}
        </div>
      ) : null}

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
