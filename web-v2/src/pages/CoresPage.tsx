import { useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { Button, EmptyState, InlineAlertBanner, NavNodes, Skeleton } from '@/common/ui';
import { useI18n } from '@/i18n';
import { chainsQueries } from '@/modules/chains';
import {
  CoreDriverCard,
  CoreTemplatesSummary,
  NodeCoreMatrix,
  buildNodeCoreMatrixRows,
  coresQueries,
  summarizeDriver,
} from '@/modules/cores';
import { nodesQueries } from '@/modules/nodes';
import { settingsQueries } from '@/modules/settings';
import { InfraSubContext } from '@/modules/shell';

export function CoresPage() {
  const { t } = useI18n();
  const navigate = useNavigate();

  const coresQuery = useQuery(coresQueries.list());
  const nodesQuery = useQuery(nodesQueries.list(undefined));
  const settingsQuery = useQuery(settingsQueries.core());
  const chainsQuery = useQuery(chainsQueries.list());

  const cores = useMemo(() => coresQuery.data?.items ?? [], [coresQuery.data]);
  const nodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data]);
  const chains = useMemo(() => chainsQuery.data?.items ?? [], [chainsQuery.data]);

  const driverSummaries = useMemo(
    () => cores.map((spec) => summarizeDriver(spec, nodes, chains)),
    [cores, nodes, chains],
  );
  const matrixRows = useMemo(() => buildNodeCoreMatrixRows(nodes, cores), [nodes, cores]);

  return (
    <div className="flex flex-col gap-5">
      <InfraSubContext
        active="cores"
        breadcrumbs={[{ label: t('cores.breadcrumbInfra') }, { label: t('cores.title') }]}
        title={t('cores.title')}
        freshness={t('cores.subtitle')}
        actions={
          <Button variant="secondary" size="md" onClick={() => void navigate('/settings?tab=core')}>
            {t('cores.templateSettings')}
          </Button>
        }
      />

      {coresQuery.isError ? (
        <InlineAlertBanner
          severity="error"
          message={coresQuery.error instanceof Error ? coresQuery.error.message : t('cores.loadError')}
          action={{ label: t('cores.retry'), onClick: () => void coresQuery.refetch() }}
        />
      ) : coresQuery.isLoading ? (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <Skeleton variant="card" />
          <Skeleton variant="card" />
        </div>
      ) : driverSummaries.length === 0 ? (
        <EmptyState icon={<NavNodes size={20} />} title={t('cores.noDrivers')} />
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {driverSummaries.map((summary) => (
            <CoreDriverCard key={summary.spec.type} summary={summary} />
          ))}
        </div>
      )}

      <NodeCoreMatrix rows={matrixRows} loading={nodesQuery.isLoading} />

      <CoreTemplatesSummary coreSettings={settingsQuery.data} loading={settingsQuery.isLoading} />
    </div>
  );
}
