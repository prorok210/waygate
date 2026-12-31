import { useParams } from '@tanstack/react-router';
import { EmptyState, NavNodes, Skeleton, SubHeaderStrip } from '@/common/ui';
import { useI18n } from '@/i18n';
import { isOwnerRole, useOptionalAuth } from '@/modules/auth';
import { useNodeDetail } from '@/modules/nodes';
import { NodeDetailLoadedView } from './NodeDetailLoadedView';

export function NodeDetailPage() {
  const { id } = useParams({ strict: false });
  const { t } = useI18n();
  const auth = useOptionalAuth();
  const isOwner = isOwnerRole(auth?.admin?.role);
  const canMutate = auth.canMutate;
  const state = useNodeDetail(id);

  if (state.validNodeId === null) {
    return (
      <EmptyState
        icon={<NavNodes size={20} />}
        title={t('nodes.detail.invalidIdTitle')}
        description={t('nodes.detail.invalidIdDescription')}
        primaryAction={{ label: t('nodes.detail.backToNodes'), onClick: state.navigateToNodes }}
      />
    );
  }

  if (state.detailQuery.isLoading) {
    return (
      <div className="flex flex-col gap-4">
        <Skeleton variant="card" className="h-24" />
        <Skeleton variant="card" className="h-52" />
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <Skeleton variant="chart" />
          <Skeleton variant="chart" />
        </div>
      </div>
    );
  }

  if (state.detailQuery.isError) {
    if (state.isNotFoundError) {
      return (
        <div className="flex flex-col gap-4">
          <SubHeaderStrip
            breadcrumbs={[
              { label: t('nodes.title'), to: '/nodes' },
              { label: t('nodes.breadcrumbNotFound') },
            ]}
            title={t('nodes.detail.notFoundTitle')}
          />
          <EmptyState
            icon={<NavNodes size={20} />}
            title={t('nodes.detail.notFoundHeading')}
            description={t('nodes.detail.notFoundDescription', { id: state.validNodeId })}
            primaryAction={{ label: t('nodes.detail.backToNodes'), onClick: state.navigateToNodes }}
          />
        </div>
      );
    }

    return (
      <EmptyState
        icon={<NavNodes size={20} />}
        title={t('nodes.detail.loadFailedTitle')}
        description={
          state.detailQuery.error instanceof Error
            ? state.detailQuery.error.message
            : t('nodes.detail.loadFailedFallback')
        }
        primaryAction={{ label: t('nodes.detail.retry'), onClick: () => void state.detailQuery.refetch() }}
        secondaryAction={{ label: t('nodes.detail.backToNodes'), onClick: state.navigateToNodes }}
      />
    );
  }

  const detail = state.detailQuery.data;
  if (!detail) return null;

  return (
    <NodeDetailLoadedView
      key={detail.node.id}
      detail={detail}
      state={state}
      isOwner={isOwner}
      canMutate={canMutate}
    />
  );
}
