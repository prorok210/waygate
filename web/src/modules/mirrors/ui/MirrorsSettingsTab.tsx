import { useMemo, useState, type ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import type { NodeDTO } from '@/api/types';
import { Button, Globe, Plus, SegmentedControl, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { type MirrorRecordDTO, mirrorsQueries } from '../api/mirrors.queries';
import { useMirrorActions } from '../hooks/useMirrorActions';
import { DEFAULT_MIRROR_SETTINGS, getDefaultBoundZone } from '../model/mirrorSettings';
import { MirrorDeleteDialog } from './MirrorDeleteDialog';
import { MirrorFormDrawer } from './MirrorFormDrawer';
import { MirrorsTable } from './MirrorsTable';

type MirrorsSectionView = 'managed' | 'manual';

export interface MirrorsSettingsTabProps {
  nodes: readonly NodeDTO[];
  externalSection?: ReactNode;
  manualUrlsCount?: number;
  createOpen?: boolean;
  onCreateOpenChange?: (open: boolean) => void;
}

export function MirrorsSettingsTab({
  nodes,
  externalSection,
  manualUrlsCount = 0,
  createOpen,
  onCreateOpenChange,
}: MirrorsSettingsTabProps) {
  const { t } = useI18n();
  const mirrorsQuery = useQuery(mirrorsQueries.list());
  const settingsQuery = useQuery({ ...mirrorsQueries.settings(), retry: false });
  const actions = useMirrorActions();

  const [sectionView, setSectionView] = useState<MirrorsSectionView>('managed');
  const [search, setSearch] = useState('');
  const [localDrawerOpen, setLocalDrawerOpen] = useState(false);
  const [editingMirror, setEditingMirror] = useState<MirrorRecordDTO | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<MirrorRecordDTO | null>(null);

  const isCreateControlled = onCreateOpenChange !== undefined;
  const drawerOpen = Boolean(editingMirror) || (isCreateControlled ? Boolean(createOpen) : localDrawerOpen);

  const allMirrors = useMemo(() => mirrorsQuery.data?.items ?? [], [mirrorsQuery.data?.items]);
  const filteredMirrors = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return allMirrors;
    return allMirrors.filter(
      (m) => m.domain.toLowerCase().includes(q) || m.node_name.toLowerCase().includes(q),
    );
  }, [allMirrors, search]);

  const mirrorSettings = settingsQuery.data ?? DEFAULT_MIRROR_SETTINGS;
  const defaultZone = getDefaultBoundZone(mirrorSettings.zones);
  const boundZonesCount = mirrorSettings.zones.filter((z) => !z.provider_missing).length;
  const isDefaultCloudflare = defaultZone?.provider_kind === 'cloudflare';

  const openCreate = () => {
    setEditingMirror(null);
    if (isCreateControlled) {
      onCreateOpenChange(true);
    } else {
      setLocalDrawerOpen(true);
    }
  };

  const openEdit = (m: MirrorRecordDTO) => {
    setEditingMirror(m);
    if (isCreateControlled) {
      onCreateOpenChange(false);
    } else {
      setLocalDrawerOpen(true);
    }
  };

  const handleDrawerOpenChange = (next: boolean) => {
    if (!next) {
      setEditingMirror(null);
      if (isCreateControlled) {
        onCreateOpenChange(false);
      } else {
        setLocalDrawerOpen(false);
      }
      return;
    }
    if (isCreateControlled) {
      onCreateOpenChange(true);
    } else {
      setLocalDrawerOpen(true);
    }
  };

  const showManualView = Boolean(externalSection) && sectionView === 'manual';

  return (
    <div className="flex flex-col gap-4" data-testid="settings-mirrors-tab">
      <div
        data-testid="mirrors-defaults-bar"
        className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-line-hairline bg-surface px-4 py-3"
      >
        <div className="flex min-w-0 flex-wrap items-center gap-3">
          {externalSection ? (
            <SegmentedControl<MirrorsSectionView>
              value={sectionView}
              onValueChange={setSectionView}
              aria-label={t('mirrors.sectionSwitch.aria')}
              size="sm"
              options={[
                {
                  value: 'managed',
                  label: t('mirrors.sectionSwitch.managed', { count: allMirrors.length }),
                },
                {
                  value: 'manual',
                  label: t('mirrors.sectionSwitch.manual', { count: manualUrlsCount }),
                },
              ]}
            />
          ) : null}

          {!showManualView ? (
            <div className="flex min-w-0 flex-wrap items-center gap-2">
              <Globe size={15} className="shrink-0 text-fg-secondary" />
              {defaultZone ? (
                <>
                  <span className="type-meta text-fg-secondary">
                    {t('mirrors.defaultsBar.defaultZonePrefix')}
                  </span>
                  <span translate="no" className="type-mono-sm font-medium text-fg">
                    *.{defaultZone.zone_name}
                  </span>
                  {boundZonesCount > 1 ? (
                    <StatusBadge
                      tone="muted"
                      size="sm"
                      label={t('mirrors.defaultsBar.moreZonesCount', { count: boundZonesCount - 1 })}
                    />
                  ) : null}
                  {defaultZone.provider_name ? (
                    <StatusBadge tone="muted" size="sm" label={defaultZone.provider_name} />
                  ) : null}
                  {mirrorSettings.default_auto_dns ? (
                    <StatusBadge
                      tone={isDefaultCloudflare && mirrorSettings.default_dns_proxied ? 'info' : 'ok'}
                      size="sm"
                      label={
                        isDefaultCloudflare && mirrorSettings.default_dns_proxied
                          ? t('mirrors.cert.autoDnsProxied')
                          : t('mirrors.cert.autoDnsDirect')
                      }
                    />
                  ) : null}
                </>
              ) : (
                <span className="type-meta text-fg-secondary">{t('mirrors.defaultsBar.noZoneBound')}</span>
              )}
            </div>
          ) : null}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Link
            to="/settings"
            search={{ tab: 'mirrors' }}
            className="type-meta font-medium text-accent-signal hover:underline"
            data-testid="mirrors-open-settings-link"
          >
            {defaultZone ? t('mirrors.defaultsBar.configureLink') : t('mirrors.defaultsBar.bindZoneLink')} →
          </Link>
          {!isCreateControlled ? (
            <Button
              type="button"
              variant="primary"
              size="sm"
              leftIcon={<Plus size={14} />}
              onClick={openCreate}
              data-testid="add-mirror-button"
            >
              {t('mirrors.addMirror')}
            </Button>
          ) : null}
        </div>
      </div>

      {showManualView ? (
        externalSection
      ) : (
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
        />
      )}

      <MirrorFormDrawer
        open={drawerOpen}
        onOpenChange={handleDrawerOpenChange}
        editingMirror={editingMirror}
        nodes={nodes}
        existingMirrors={allMirrors}
        onRenew={actions.renewMirror}
        renewBusy={Boolean(editingMirror && actions.busyMirrorId === editingMirror.id)}
      />

      <MirrorDeleteDialog
        mirror={deleteTarget}
        onOpenChange={(next) => {
          if (!next) setDeleteTarget(null);
        }}
        loading={actions.deletePending}
        onConfirm={async (mirror, cleanupDns) => {
          await actions.deleteMirror(mirror, cleanupDns);
          setDeleteTarget(null);
        }}
      />
    </div>
  );
}
