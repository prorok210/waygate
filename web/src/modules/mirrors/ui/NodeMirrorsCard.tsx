import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import type { MirrorDTO, NodeDTO } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import { Button, Check, ConfirmDialog, Copy, InlineAlertBanner, Plus, Probe } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useMirrorActions } from '../hooks/useMirrorActions';
import { MirrorFormDrawer } from './MirrorFormDrawer';
import { MirrorStatusBadge } from './MirrorStatusBadge';

export interface NodeMirrorsCardProps {
  node: NodeDTO;
  mirrors: readonly MirrorDTO[];
  loading: boolean;
  error: string | null;
  onRetry: () => void;
}

export function NodeMirrorsCard({ node, mirrors, loading, error, onRetry }: NodeMirrorsCardProps) {
  const { t } = useI18n();
  const isReverse = (node.connection_mode ?? 'direct').trim().toLowerCase() === 'reverse';
  const actions = useMirrorActions();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editingMirror, setEditingMirror] = useState<MirrorDTO | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<MirrorDTO | null>(null);

  const openCreate = () => {
    setEditingMirror(null);
    setDrawerOpen(true);
  };

  const openEdit = (m: MirrorDTO) => {
    setEditingMirror(m);
    setDrawerOpen(true);
  };

  return (
    <section
      data-testid="node-mirrors-card"
      className="waygate-card flex flex-col gap-4 rounded-xl border border-line-hairline bg-surface p-4 sm:p-5"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1">
          <h3 className="type-heading-section text-fg">{t('mirrors.nodeCard.heading')}</h3>
          <p className="type-meta text-fg-secondary">
            {isReverse ? t('mirrors.nodeCard.descriptionReverse') : t('mirrors.nodeCard.descriptionDirect')}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Link
            to="/settings"
            search={{ tab: 'mirrors' }}
            className="type-label text-accent-signal hover:underline"
          >
            {t('mirrors.nodeCard.manageInSettings')}
          </Link>
          {isReverse ? (
            <Button
              type="button"
              variant="primary"
              size="sm"
              leftIcon={<Plus size={14} />}
              onClick={openCreate}
              data-testid="deploy-mirror-on-node-button"
            >
              {t('mirrors.nodeCard.deployButton')}
            </Button>
          ) : null}
        </div>
      </div>

      {!isReverse ? (
        <InlineAlertBanner severity="info" message={t('mirrors.nodeCard.directNotice')} />
      ) : loading ? (
        <span className="type-meta text-fg-muted">{t('common.loading')}</span>
      ) : error ? (
        <InlineAlertBanner
          severity="error"
          message={error}
          action={{ label: t('mirrors.retry'), onClick: onRetry }}
        />
      ) : mirrors.length === 0 ? (
        <p className="type-meta rounded-md border border-line-hairline bg-input px-3 py-2.5 text-fg-secondary">
          {t('mirrors.nodeCard.emptyReverse')}
        </p>
      ) : (
        <div className="flex flex-col gap-2.5">
          {mirrors.map((mirror) => {
            const isBusy = actions.busyMirrorId === mirror.id;
            const isCopied = actions.copiedId === mirror.id;
            return (
              <div
                key={mirror.id}
                data-testid={`node-mirror-row-${mirror.id}`}
                className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-line-hairline bg-input px-3 py-2.5"
              >
                <div className="flex min-w-0 flex-col gap-1">
                  <div className="flex min-w-0 flex-wrap items-center gap-2">
                    <span translate="no" className="type-mono-sm truncate text-fg">
                      {mirror.url}
                    </span>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      aria-label={isCopied ? t('mirrors.actions.copied') : t('mirrors.actions.copyUrl')}
                      onClick={() => void actions.copyMirrorUrl(mirror)}
                    >
                      {isCopied ? <Check size={12} /> : <Copy size={12} />}
                    </Button>
                    <MirrorStatusBadge status={mirror.status} />
                  </div>
                  <div className="flex flex-wrap items-center gap-3 text-fg-muted">
                    <span className="type-mono-sm">:{mirror.listen_port}</span>
                    {mirror.last_latency_ms > 0 ? (
                      <span className="type-mono-sm">
                        {t('mirrors.check.latencyMs', { ms: mirror.last_latency_ms })}
                      </span>
                    ) : null}
                    {mirror.last_check_at ? (
                      <span className="type-mono-sm">{formatUtcTimestamp(mirror.last_check_at)}</span>
                    ) : null}
                  </div>
                  {mirror.last_error ? (
                    <span translate="no" className="type-mono-sm text-crit">
                      {mirror.last_error}
                    </span>
                  ) : null}
                </div>
                <div className="flex flex-wrap items-center gap-1.5">
                  <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    leftIcon={<Probe size={12} />}
                    disabled={!mirror.enabled || isBusy}
                    onClick={() => actions.checkMirror(mirror)}
                  >
                    {t('mirrors.actions.checkNow')}
                  </Button>
                  <Button type="button" variant="ghost" size="sm" onClick={() => openEdit(mirror)}>
                    {t('mirrors.actions.edit')}
                  </Button>
                  <Button type="button" variant="ghost" size="sm" onClick={() => setDeleteTarget(mirror)}>
                    {t('mirrors.actions.delete')}
                  </Button>
                </div>
              </div>
            );
          })}
        </div>
      )}

      <MirrorFormDrawer
        open={drawerOpen}
        onOpenChange={setDrawerOpen}
        editingMirror={editingMirror}
        defaultNodeId={node.id}
        nodes={[node]}
      />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(next) => {
          if (!next) setDeleteTarget(null);
        }}
        variant="destructive"
        title={deleteTarget ? t('mirrors.dialogs.deleteTitle', { domain: deleteTarget.domain }) : ''}
        description={t('mirrors.dialogs.deleteDescription')}
        confirmLabel={t('mirrors.dialogs.deleteConfirm')}
        cancelLabel={t('mirrors.dialogs.cancel')}
        closeLabel={t('common.dialog.closeAria')}
        loading={actions.deletePending}
        onConfirm={async () => {
          if (!deleteTarget) return;
          await actions.deleteMirror(deleteTarget);
          setDeleteTarget(null);
        }}
      />
    </section>
  );
}
