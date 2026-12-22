import type { IPRotationDTO } from '@/api/types';
import { formatRelativeTime } from '@/common/format';
import { Button, DataTable, StatusBadge } from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n, useStatusLabel } from '@/i18n';
import { RotationStepper } from '@/modules/ip';

export interface NodeIPRotationsSectionProps {
  rotations: readonly IPRotationDTO[];
  activeRotation: IPRotationDTO | null;
  selectedHistoryRotation: IPRotationDTO | null;
  embedded?: boolean;
  onSelectRotation: (id: number | null) => void;
  onMutated: () => void;
}

export function NodeIPRotationsSection({
  rotations,
  activeRotation,
  selectedHistoryRotation,
  embedded = false,
  onSelectRotation,
  onMutated,
}: NodeIPRotationsSectionProps) {
  const { t, lang } = useI18n();
  const statusLabel = useStatusLabel();
  const tableLabels = useDataTableLabels();

  const inspectedId = selectedHistoryRotation?.id ?? activeRotation?.id ?? null;

  const columns: DataTableColumn<IPRotationDTO>[] = [
    {
      key: 'id',
      header: t('nodes.ipTab.colRotationId'),
      renderCell: (r) => <span className="type-mono-sm num text-fg">#{r.id}</span>,
    },
    {
      key: 'state',
      header: t('nodes.ipTab.colRotationState'),
      renderCell: (r) => <StatusBadge variant={r.state} label={statusLabel(r.state)} size="sm" />,
    },
    {
      key: 'mode',
      header: t('nodes.ipTab.colRotationMode'),
      renderCell: (r) => (
        <span className="type-meta text-fg-secondary">
          {r.provider_id ? t('ip.rotations.providerSub', { id: r.provider_id }) : t('ip.rotations.manualSub')}
        </span>
      ),
    },
    {
      key: 'ipv4',
      header: t('nodes.ipTab.colIpv4Delta'),
      renderCell: (r) => (
        <span translate="no" className="type-mono-sm num text-fg-secondary">
          {r.old_ipv4 || '—'} → {r.new_ipv4 || '—'}
        </span>
      ),
    },
    {
      key: 'ipv6',
      header: t('nodes.ipTab.colIpv6Delta'),
      renderCell: (r) => (
        <span translate="no" className="type-mono-sm num text-fg-secondary">
          {r.old_ipv6 || '—'} → {r.new_ipv6 || '—'}
        </span>
      ),
    },
    {
      key: 'updated',
      header: t('nodes.ipTab.colUpdated'),
      renderCell: (r) => (
        <span className="type-mono-sm text-fg-muted">
          {formatRelativeTime(r.updated_at, undefined, lang)}
        </span>
      ),
    },
    {
      key: 'inspect',
      header: t('nodes.ipTab.colInspect'),
      align: 'right',
      renderCell: (r) => {
        const isSelected = inspectedId === r.id;
        return (
          <Button
            size="sm"
            variant={isSelected ? 'primary' : 'ghost'}
            onClick={(e) => {
              e.stopPropagation();
              onSelectRotation(isSelected ? null : r.id);
            }}
          >
            {isSelected ? t('nodes.ipTab.actionSelected') : t('nodes.ipTab.actionInspect')}
          </Button>
        );
      },
    },
  ];

  return (
    <section aria-label={t('nodes.ipTab.rotationsTableAria')} className="flex flex-col gap-4">
      <DataTable
        title={embedded ? undefined : t('nodes.ipTab.rotationsTitle', { count: rotations.length })}
        className={embedded ? 'rounded-none border-0 shadow-none' : undefined}
        variant="dense"
        columns={columns}
        rows={[...rotations]}
        getRowKey={(r) => r.id}
        onRowClick={(r) => onSelectRotation(inspectedId === r.id ? null : r.id)}
        labels={tableLabels}
        renderMobileCard={(r) => {
          const isSelected = inspectedId === r.id;
          return (
            <div className="flex flex-col gap-2">
              <div className="flex items-center justify-between gap-2">
                <span className="type-mono-sm num text-fg">#{r.id}</span>
                <StatusBadge variant={r.state} label={statusLabel(r.state)} size="sm" />
              </div>
              <span translate="no" className="type-mono-sm num text-fg-secondary">
                {r.old_ipv4 || r.old_ipv6 || '—'} → {r.new_ipv4 || r.new_ipv6 || '—'}
              </span>
              <div className="flex items-center justify-between gap-2">
                <span className="type-mono-sm text-fg-muted">
                  {formatRelativeTime(r.updated_at, undefined, lang)}
                </span>
                <Button
                  size="sm"
                  variant={isSelected ? 'primary' : 'ghost'}
                  onClick={() => onSelectRotation(isSelected ? null : r.id)}
                >
                  {isSelected ? t('nodes.ipTab.actionSelected') : t('nodes.ipTab.actionInspect')}
                </Button>
              </div>
            </div>
          );
        }}
        emptyState={<p className="type-body text-fg-muted">{t('nodes.ipTab.rotationsEmpty')}</p>}
      />

      {selectedHistoryRotation ? (
        <div
          className={
            embedded ? 'flex flex-col gap-2 border-t border-line-divider p-5' : 'flex flex-col gap-2'
          }
        >
          <div className="flex items-center justify-end">
            <Button size="sm" variant="ghost" onClick={() => onSelectRotation(null)}>
              {t('nodes.ipTab.closeHistoryDetail')}
            </Button>
          </div>
          <RotationStepper
            key={selectedHistoryRotation.id}
            rotation={selectedHistoryRotation}
            showNodeLink={false}
            onMutated={onMutated}
          />
        </div>
      ) : null}
    </section>
  );
}
