import { useMemo, useState, type ReactNode } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { MirrorDTO, NodeDTO } from '@/api/types';
import { Button, ConfirmDialog, Plus } from '@/common/ui';
import { useI18n } from '@/i18n';
import { mirrorsQueries } from '../api/mirrors.queries';
import { useMirrorActions } from '../hooks/useMirrorActions';
import { MAX_MANAGED_MIRRORS } from '../model/mirrorValidation';
import { MirrorFormDrawer } from './MirrorFormDrawer';
import { MirrorsTable } from './MirrorsTable';

export interface MirrorsSettingsTabProps {
  nodes: readonly NodeDTO[];
  externalSection?: ReactNode;
}

export function MirrorsSettingsTab({ nodes, externalSection }: MirrorsSettingsTabProps) {
  const { t } = useI18n();
  const mirrorsQuery = useQuery(mirrorsQueries.list());
  const actions = useMirrorActions();

  const [search, setSearch] = useState('');
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editingMirror, setEditingMirror] = useState<MirrorDTO | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<MirrorDTO | null>(null);

  const allMirrors = useMemo(() => mirrorsQuery.data?.items ?? [], [mirrorsQuery.data?.items]);
  const filteredMirrors = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return allMirrors;
    return allMirrors.filter(
      (m) => m.domain.toLowerCase().includes(q) || m.node_name.toLowerCase().includes(q),
    );
  }, [allMirrors, search]);

  const openCreate = () => {
    setEditingMirror(null);
    setDrawerOpen(true);
  };

  const openEdit = (m: MirrorDTO) => {
    setEditingMirror(m);
    setDrawerOpen(true);
  };

  return (
    <div className="flex flex-col gap-5" data-testid="settings-mirrors-tab">
      <div className="waygate-card flex flex-wrap items-start justify-between gap-4 rounded-xl border border-line-hairline bg-surface p-4 sm:p-5">
        <div className="flex max-w-2xl flex-col gap-1">
          <h2 className="type-heading-display text-fg">{t('mirrors.heading')}</h2>
          <p className="type-body text-fg-secondary">{t('mirrors.description')}</p>
          <span className="type-mono-sm text-fg-muted">
            {t('mirrors.limitBanner', { count: allMirrors.length, max: MAX_MANAGED_MIRRORS })}
          </span>
        </div>
        <Button
          type="button"
          variant="primary"
          leftIcon={<Plus size={16} />}
          disabled={allMirrors.length >= MAX_MANAGED_MIRRORS}
          onClick={openCreate}
          data-testid="add-mirror-button"
        >
          {t('mirrors.addMirror')}
        </Button>
      </div>

      <MirrorsTable
        mirrors={filteredMirrors}
        loading={mirrorsQuery.isLoading}
        error={mirrorsQuery.error instanceof Error ? mirrorsQuery.error.message : null}
        onRetry={() => void mirrorsQuery.refetch()}
        search={search}
        onSearchChange={setSearch}
        busyMirrorId={actions.busyMirrorId}
        copiedId={actions.copiedId}
        onCopyUrl={(m) => void actions.copyMirrorUrl(m)}
        onCheck={actions.checkMirror}
        onToggleEnabled={actions.toggleMirror}
        onEdit={openEdit}
        onDelete={setDeleteTarget}
        onAddMirror={openCreate}
      />

      {externalSection}

      <MirrorFormDrawer
        open={drawerOpen}
        onOpenChange={setDrawerOpen}
        editingMirror={editingMirror}
        nodes={nodes}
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
    </div>
  );
}
