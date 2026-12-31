import type { Schemas } from '@/api/types';
import { formatHostPort, formatUtcTimestamp } from '@/common/format';
import { Button, CopyableValue, DataTable, Drawer, Probe } from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { useProgressiveSlice } from '../hooks/useProgressiveSlice';
import { NodeIPStatusCard } from './NodeIPStatusCard';

const INITIAL_VISIBLE_CHECKS = 30;
const LOAD_MORE_STEP = 30;

function formatCompactUtcTime(iso: string): string {
  return formatUtcTimestamp(iso).replace(/\s+UTC$/, '');
}

export interface NodeIpChecksDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  node: Schemas['NodeDTO'];
  checks: Schemas['IPCheckDTO'][];
  checksLoading: boolean;
  latestIpv4Check: Schemas['IPCheckDTO'] | null;
  latestIpv6Check: Schemas['IPCheckDTO'] | null;
  runCheckPending: boolean;
  applyDetectedPending: boolean;
  canSyncDnsAfterApply: boolean;
  syncDnsReadyAfterApply: boolean;
  syncDnsDisabledReason?: string;
  onRunCheck: () => void;
  onApplyDetectedIp?: (syncDnsAfter: boolean) => void;
  canMutate?: boolean;
}

export function NodeIpChecksDrawer({
  open,
  onOpenChange,
  node,
  checks,
  checksLoading,
  latestIpv4Check,
  latestIpv6Check,
  runCheckPending,
  applyDetectedPending,
  canSyncDnsAfterApply,
  syncDnsReadyAfterApply,
  syncDnsDisabledReason,
  onRunCheck,
  onApplyDetectedIp,
  canMutate = true,
}: NodeIpChecksDrawerProps) {
  const { t, lang } = useI18n();
  const tableLabels = useDataTableLabels();
  const {
    visibleItems: visibleRows,
    remaining,
    sentinelRef,
    loadMore,
    reset,
  } = useProgressiveSlice(checks, open, INITIAL_VISIBLE_CHECKS, LOAD_MORE_STEP);

  const formatDetail = (detail?: string) => {
    if (!detail) return '';
    return lang === 'ru' ? detail.replace(/(\d+)\s*ms\b/g, `$1 ${t('common.unitMs')}`) : detail;
  };

  const checkColumns: DataTableColumn<Schemas['IPCheckDTO']>[] = [
    {
      key: 'checked_at',
      header: t('nodes.ipTab.colTimeUtc'),
      className: 'w-[162px]',
      renderCell: (c) => (
        <span className="type-mono-sm whitespace-nowrap text-fg-secondary tabular-nums">
          {formatCompactUtcTime(c.checked_at)}
        </span>
      ),
    },
    {
      key: 'endpoint',
      header: t('nodes.ipTab.colEndpoint'),
      renderCell: (c) => {
        const endpoint = formatHostPort(c.ip, c.port);
        const failureDetail = !c.ok ? formatDetail(c.detail) : '';
        return (
          <div className="flex min-w-0 flex-col items-start gap-0.5">
            <CopyableValue value={endpoint || ''} className="text-fg" />
            {failureDetail ? (
              <span className="type-meta break-words text-crit/90">{failureDetail}</span>
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'status',
      header: t('nodes.ipTab.colResult'),
      align: 'right',
      className: 'w-[96px]',
      renderCell: (c) => {
        const detail = formatDetail(c.detail);
        if (c.ok) {
          return (
            <span
              translate="no"
              title={detail || undefined}
              className="type-mono-sm whitespace-nowrap text-ok tabular-nums"
            >
              {c.rtt_ms} {t('common.unitMs')} ✓
            </span>
          );
        }
        return (
          <span title={detail || undefined} className="type-meta font-medium whitespace-nowrap text-crit">
            {t('ip.checks.statusFailed')}
          </span>
        );
      },
    },
  ];

  return (
    <Drawer
      open={open}
      onOpenChange={(next) => {
        if (!next) reset();
        onOpenChange(next);
      }}
      width={560}
      title={t('nodes.ipTab.checksDrawerTitle')}
      subtitle={t('nodes.ipTab.checksDrawerSubtitle', { name: node.name })}
      headerActions={
        canMutate ? (
          <Button
            variant="secondary"
            size="sm"
            leftIcon={<Probe size={13} />}
            loading={runCheckPending}
            data-testid="drawer-run-ip-check-btn"
            onClick={onRunCheck}
          >
            {t('nodes.ipTab.runIpCheck')}
          </Button>
        ) : null
      }
      closeLabel={t('common.dialog.closeAria')}
    >
      <div data-testid="node-ip-checks-drawer" className="flex flex-col gap-4">
        <NodeIPStatusCard
          node={node}
          embedded
          latestIpv4Check={latestIpv4Check}
          latestIpv6Check={latestIpv6Check}
          runCheckPending={runCheckPending}
          applyDetectedPending={applyDetectedPending}
          canSyncDnsAfterApply={canSyncDnsAfterApply}
          syncDnsReadyAfterApply={syncDnsReadyAfterApply}
          syncDnsDisabledReason={syncDnsDisabledReason}
          onRunCheck={onRunCheck}
          onApplyDetectedIp={canMutate ? onApplyDetectedIp : undefined}
          canMutate={canMutate}
        />

        <section
          aria-label={t('nodes.ipTab.latestChecksTitle')}
          data-testid="node-latest-ip-checks-card"
          className="flex flex-col gap-2"
        >
          <DataTable
            tableLayout="fixed"
            variant="dense"
            loading={checksLoading}
            columns={checkColumns}
            rows={visibleRows}
            getRowKey={(c) => c.id}
            labels={tableLabels}
            renderMobileCard={(c) => {
              const failureDetail = !c.ok ? formatDetail(c.detail) : '';
              return (
                <div className="flex flex-col gap-1">
                  <div className="flex items-center justify-between gap-2">
                    <CopyableValue value={formatHostPort(c.ip, c.port) || ''} className="text-fg" />
                    {c.ok ? (
                      <span
                        translate="no"
                        className="type-mono-sm shrink-0 whitespace-nowrap text-ok tabular-nums"
                      >
                        {c.rtt_ms} {t('common.unitMs')} ✓
                      </span>
                    ) : (
                      <span className="type-meta shrink-0 font-medium whitespace-nowrap text-crit">
                        {t('ip.checks.statusFailed')}
                      </span>
                    )}
                  </div>
                  <span className="type-mono-sm text-fg-muted tabular-nums">
                    {formatCompactUtcTime(c.checked_at)}
                  </span>
                  {failureDetail ? (
                    <p className="type-meta break-words text-crit/90">{failureDetail}</p>
                  ) : null}
                </div>
              );
            }}
            emptyState={<p className="type-body text-fg-muted">{t('nodes.ipTab.checksEmpty')}</p>}
          />

          {remaining > 0 ? (
            <div ref={sentinelRef} className="flex justify-center pt-1">
              <Button
                type="button"
                variant="ghost"
                size="sm"
                data-testid="ip-checks-load-more-btn"
                onClick={loadMore}
              >
                {t('nodes.ipTab.loadMoreChecks', { remaining })}
              </Button>
            </div>
          ) : null}
        </section>
      </div>
    </Drawer>
  );
}
