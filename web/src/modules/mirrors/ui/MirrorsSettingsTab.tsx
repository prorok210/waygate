import { useMemo, useState, type ReactNode } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { Button, Globe, Pill, Plus, SegmentedControl, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { type MirrorRecordDTO, mirrorsQueries } from '../api/mirrors.queries';
import { useMirrorActions } from '../hooks/useMirrorActions';
import { DEFAULT_MIRROR_SETTINGS, getDefaultBoundZone } from '../model/mirrorSettings';
import { MirrorDefaultsSettingsTab } from './MirrorDefaultsSettingsTab';
import { MirrorDeleteDialog } from './MirrorDeleteDialog';
import { MirrorDetailDrawer } from './MirrorDetailDrawer';
import { MirrorFormDrawer } from './MirrorFormDrawer';
import { MirrorsTable } from './MirrorsTable';

export type MirrorsSectionView = 'managed' | 'manual' | 'defaults';

export interface MirrorsSettingsTabProps {
  nodes: readonly Schemas['NodeDTO'][];
  externalSection?: ReactNode;
  manualUrlsCount?: number;
  section?: MirrorsSectionView;
  onSectionChange?: (next: MirrorsSectionView) => void;
  onDefaultsDirtyChange?: (dirty: boolean) => void;
  createOpen?: boolean;
  onCreateOpenChange?: (open: boolean) => void;
  canMutate?: boolean;
}

export function MirrorsSettingsTab({
  nodes,
  externalSection,
  manualUrlsCount = 0,
  section,
  onSectionChange,
  onDefaultsDirtyChange,
  createOpen,
  onCreateOpenChange,
  canMutate = true,
}: MirrorsSettingsTabProps) {
  const { t } = useI18n();
  const mirrorsQuery = useQuery(mirrorsQueries.list());
  const settingsQuery = useQuery({ ...mirrorsQueries.settings(), retry: false });
  const actions = useMirrorActions();

  const [localSection, setLocalSection] = useState<MirrorsSectionView>('managed');
  const [search, setSearch] = useState('');
  const [localDrawerOpen, setLocalDrawerOpen] = useState(false);
  const [inspectedMirrorId, setInspectedMirrorId] = useState<number | null>(null);
  const [editingMirror, setEditingMirror] = useState<MirrorRecordDTO | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<MirrorRecordDTO | null>(null);

  const activeSection: MirrorsSectionView = section ?? localSection;
  const setActiveSection = (next: MirrorsSectionView) => {
    if (next === activeSection) return;
    if (onSectionChange) {
      onSectionChange(next);
    } else {
      setLocalSection(next);
    }
  };

  const isCreateControlled = onCreateOpenChange !== undefined;
  const drawerOpen = Boolean(editingMirror) || (isCreateControlled ? Boolean(createOpen) : localDrawerOpen);

  const allMirrors = useMemo(() => mirrorsQuery.data?.items ?? [], [mirrorsQuery.data?.items]);
  const inspectedMirror = useMemo(
    () => (inspectedMirrorId !== null ? (allMirrors.find((m) => m.id === inspectedMirrorId) ?? null) : null),
    [allMirrors, inspectedMirrorId],
  );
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
    setInspectedMirrorId(null);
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

  const showManualView = Boolean(externalSection) && activeSection === 'manual';
  const showDefaultsView = activeSection === 'defaults';
  const showManagedView = !showManualView && !showDefaultsView;

  const sectionOptions: Array<{ value: MirrorsSectionView; label: string }> = [
    {
      value: 'managed',
      label: t('mirrors.sectionSwitch.managed', { count: allMirrors.length }),
    },
    ...(externalSection
      ? [
          {
            value: 'manual' as const,
            label: t('mirrors.sectionSwitch.manual', { count: manualUrlsCount }),
          },
        ]
      : []),
    {
      value: 'defaults',
      label: t('mirrors.sectionSwitch.defaults'),
    },
  ];

  return (
    <div className="flex flex-col gap-4" data-testid="settings-mirrors-tab">
      <div
        data-testid="mirrors-defaults-bar"
        className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-line-hairline bg-surface px-4 py-3"
      >
        <div className="flex min-w-0 flex-wrap items-center gap-3">
          <SegmentedControl<MirrorsSectionView>
            value={showManualView ? 'manual' : showDefaultsView ? 'defaults' : 'managed'}
            onValueChange={setActiveSection}
            aria-label={t('mirrors.sectionSwitch.aria')}
            size="sm"
            className="max-w-full flex-wrap"
            options={sectionOptions}
          />

          {showManagedView ? (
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
                    <Pill size="sm" className="border-line-hairline bg-muted-tint text-fg-secondary">
                      {t('mirrors.defaultsBar.moreZonesCount', { count: boundZonesCount - 1 })}
                    </Pill>
                  ) : null}
                  {defaultZone.provider_name ? (
                    <Pill size="sm" className="border-line-hairline bg-muted-tint text-fg-secondary">
                      {defaultZone.provider_name}
                    </Pill>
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
          {showManagedView ? (
            <button
              type="button"
              onClick={() => setActiveSection('defaults')}
              className="waygate-touch-target type-meta inline-flex min-h-6 items-center font-medium text-accent-signal hover:underline"
              data-testid="mirrors-open-settings-link"
            >
              {defaultZone ? t('mirrors.defaultsBar.configureLink') : t('mirrors.defaultsBar.bindZoneLink')} →
            </button>
          ) : null}
          {canMutate && !isCreateControlled ? (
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
      ) : showDefaultsView ? (
        <MirrorDefaultsSettingsTab onDirtyChange={onDefaultsDirtyChange} canMutate={canMutate} />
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
          onInspect={(m) => setInspectedMirrorId(m.id)}
          selectedMirrorId={inspectedMirror?.id ?? null}
          onEdit={openEdit}
          onDelete={setDeleteTarget}
          onAddMirror={canMutate ? openCreate : undefined}
          canMutate={canMutate}
        />
      )}

      <MirrorDetailDrawer
        mirror={inspectedMirror}
        busy={Boolean(inspectedMirror && actions.busyMirrorId === inspectedMirror.id)}
        canMutate={canMutate}
        onClose={() => setInspectedMirrorId(null)}
        onCheck={actions.checkMirror}
        onRenew={actions.renewMirror}
        onToggleEnabled={actions.toggleMirror}
        onEdit={openEdit}
      />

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
          if (inspectedMirrorId === mirror.id) setInspectedMirrorId(null);
          setDeleteTarget(null);
        }}
      />
    </div>
  );
}
