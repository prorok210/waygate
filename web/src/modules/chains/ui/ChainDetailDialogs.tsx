import type { Schemas } from '@/api/types';
import { ConfirmDialog, EmptyState, NavChains, Skeleton, SubHeaderStrip } from '@/common/ui';
import { useI18n, usePlural } from '@/i18n';
import { ApplyChangesModal, useClusterPending } from '@/modules/cluster';

export interface ChainDetailGuardViewProps {
  kind: 'invalid-id' | 'loading' | 'not-found' | 'error' | 'viewer-forbidden';
  chainId?: number | null;
  errorMessage?: string;
  onBack: () => void;
  onRetry?: () => void;
}

export function ChainDetailGuardView({
  kind,
  chainId,
  errorMessage,
  onBack,
  onRetry,
}: ChainDetailGuardViewProps) {
  const { t } = useI18n();

  if (kind === 'loading') {
    return (
      <div className="flex flex-col gap-4" aria-busy="true">
        <Skeleton variant="card" />
        <Skeleton variant="chart" />
      </div>
    );
  }
  if (kind === 'viewer-forbidden') {
    return (
      <EmptyState
        icon={<NavChains size={20} />}
        title={t('nav.viewerBannerTitle')}
        description={t('nav.viewerBannerDescription')}
        primaryAction={{ label: t('chains.backToChains'), onClick: onBack }}
      />
    );
  }
  if (kind === 'invalid-id') {
    return (
      <EmptyState
        icon={<NavChains size={20} />}
        title={t('chains.invalidIdTitle')}
        description={t('chains.invalidIdDescription')}
        primaryAction={{ label: t('chains.backToChains'), onClick: onBack }}
      />
    );
  }
  if (kind === 'not-found') {
    return (
      <div className="flex flex-col gap-4">
        <SubHeaderStrip
          breadcrumbs={[
            { label: t('chains.title'), to: '/chains' },
            { label: t('chains.notFoundBreadcrumb') },
          ]}
          title={t('chains.notFoundTitle')}
        />
        <EmptyState
          icon={<NavChains size={20} />}
          title={t('chains.notFoundHeading')}
          description={t('chains.notFoundDescription', { id: chainId ?? '' })}
          primaryAction={{ label: t('chains.backToChains'), onClick: onBack }}
        />
      </div>
    );
  }
  return (
    <EmptyState
      icon={<NavChains size={20} />}
      title={t('chains.loadFailedTitle')}
      description={errorMessage || t('chains.loadErrorFallback')}
      primaryAction={{ label: t('common.retry'), onClick: onRetry ?? onBack }}
      secondaryAction={{ label: t('chains.backToChains'), onClick: onBack }}
    />
  );
}

export interface ChainDetailDialogsProps {
  chain: Schemas['ChainDTO'] | null;
  boundSubCount: number;
  leaveConfirmOpen: boolean;
  onLeaveConfirmOpenChange: (open: boolean) => void;
  onConfirmLeave: () => void;
  deleteOpen: boolean;
  deletePending: boolean;
  onDeleteOpenChange: (open: boolean) => void;
  onConfirmDelete: (chainId: number) => void;
  localApplyModalOpen: boolean;
  onLocalApplyModalOpenChange: (open: boolean) => void;
}

export function ChainDetailDialogs({
  chain,
  boundSubCount,
  leaveConfirmOpen,
  onLeaveConfirmOpenChange,
  onConfirmLeave,
  deleteOpen,
  deletePending,
  onDeleteOpenChange,
  onConfirmDelete,
  localApplyModalOpen,
  onLocalApplyModalOpenChange,
}: ChainDetailDialogsProps) {
  const { t } = useI18n();
  const plural = usePlural();
  const localPending = useClusterPending({
    enabled: localApplyModalOpen,
    onApplySuccess: () => onLocalApplyModalOpenChange(false),
  });

  const deleteDescription = chain
    ? plural(
        boundSubCount,
        {
          one: t('chains.deleteDescriptionOne'),
          few: t('chains.deleteDescriptionFew'),
          many: t('chains.deleteDescription'),
          other: t('chains.deleteDescription'),
        },
        { name: chain.name },
      )
    : '';

  return (
    <>
      <ConfirmDialog
        open={leaveConfirmOpen}
        onOpenChange={onLeaveConfirmOpenChange}
        variant="destructive"
        title={t('chains.dialogDirtyTitle')}
        description={t('chains.dialogDirtyMessage')}
        confirmLabel={t('common.discardChanges')}
        cancelLabel={t('common.keepEditing')}
        onConfirm={onConfirmLeave}
      />

      {chain ? (
        <ConfirmDialog
          open={deleteOpen}
          onOpenChange={(open) => {
            if (!open && !deletePending) onDeleteOpenChange(false);
          }}
          variant="destructive"
          title={t('chains.deleteTitle', { name: chain.name })}
          description={deleteDescription}
          confirmLabel={t('chains.deleteConfirm')}
          loading={deletePending}
          onConfirm={() => onConfirmDelete(chain.id)}
        />
      ) : null}

      <ApplyChangesModal
        open={localApplyModalOpen}
        onOpenChange={(nextOpen) => {
          if (!nextOpen) localPending.clearError();
          onLocalApplyModalOpenChange(nextOpen);
        }}
        pending={localPending.pending}
        loading={localPending.isFetching}
        applying={localPending.isApplying}
        applyError={localPending.applyError}
        onConfirmApply={localPending.applyChanges}
      />
    </>
  );
}
