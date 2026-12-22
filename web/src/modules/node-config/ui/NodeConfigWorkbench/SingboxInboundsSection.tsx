import { useMemo, useState } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, InlineAlertBanner, Plus } from '@/common/ui';
import { useI18n } from '@/i18n';
import { countBoundChainsByInboundTag } from '../../model/clientInboundsValidation';
import { stableJson } from '../../model/configSyntax';
import {
  type SingboxInboundDraft,
  createSingboxInboundDraft,
  draftFromSingboxInbound,
  isSingboxInboundStagedDiff,
  singboxInboundFromDraft,
} from '../../model/singboxInboundDraft';
import {
  parseSingboxClientInbounds,
  resolveSingboxGlobalValues,
  updateSingboxClientInbounds,
} from '../../model/singboxModel';
import { SingboxClientInboundDrawer } from './SingboxClientInboundDrawer';
import { SINGBOX_INBOUNDS_GRID_COLS_CLASS, SingboxInboundRow } from './SingboxInboundRow';

export interface SingboxInboundsSectionProps {
  node?: Schemas['NodeDTO'];
  dnsProvider?: Pick<Schemas['ProviderDTO'], 'id' | 'name' | 'kind'>;
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
  dnsZonesError?: string | null;
  nodes?: readonly Schemas['NodeDTO'][];
  chains?: readonly Schemas['ChainDTO'][];
  coreConfig: Record<string, unknown>;
  savedCoreConfig?: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

interface DrawerState {
  open: boolean;
  seq: number;
  mode: 'create' | 'edit';
  editingIndex?: number;
  tagLocked: boolean;
  initialDraft: SingboxInboundDraft;
}

export function SingboxInboundsSection({
  node,
  dnsProvider,
  dnsZones,
  dnsZonesError,
  nodes = [],
  chains = [],
  coreConfig,
  savedCoreConfig,
  onChangeConfig,
}: SingboxInboundsSectionProps) {
  const { t } = useI18n();
  const inbounds = useMemo(() => parseSingboxClientInbounds(coreConfig), [coreConfig]);
  const savedInbounds = useMemo(
    () => (savedCoreConfig ? parseSingboxClientInbounds(savedCoreConfig) : []),
    [savedCoreConfig],
  );
  const savedTags = useMemo(() => new Set(savedInbounds.map((item) => item.tag)), [savedInbounds]);
  const globals = useMemo(() => resolveSingboxGlobalValues(coreConfig), [coreConfig]);
  const hasStagedInboundChanges =
    Boolean(savedCoreConfig) && stableJson(inbounds) !== stableJson(savedInbounds);

  const boundChainsByTag = useMemo(
    () => countBoundChainsByInboundTag(node?.id, chains, nodes.length > 0 ? nodes : node ? [node] : []),
    [node, chains, nodes],
  );
  const [drawer, setDrawer] = useState<DrawerState | null>(null);
  const atLimit = inbounds.length >= 16;

  const openCreateDrawer = () => {
    setDrawer((prev) => ({
      open: true,
      seq: (prev?.seq ?? 0) + 1,
      mode: 'create',
      tagLocked: false,
      initialDraft: createSingboxInboundDraft('hysteria2', inbounds),
    }));
  };

  const openEditDrawer = (idx: number) => {
    const target = inbounds[idx];
    if (!target) return;
    setDrawer((prev) => ({
      open: true,
      seq: (prev?.seq ?? 0) + 1,
      mode: 'edit',
      editingIndex: idx,
      tagLocked: savedTags.has(target.tag),
      initialDraft: draftFromSingboxInbound(target),
    }));
  };

  const handleApplyDraft = (nextDraft: SingboxInboundDraft) => {
    const nextItem = singboxInboundFromDraft(nextDraft);
    const nextList = [...inbounds];
    if (drawer?.mode === 'edit' && drawer.editingIndex !== undefined) {
      nextList[drawer.editingIndex] = nextItem;
    } else {
      nextList.push(nextItem);
    }
    onChangeConfig(updateSingboxClientInbounds(coreConfig, nextList));
    setDrawer((prev) => (prev ? { ...prev, open: false } : null));
  };

  const handleDeleteInbound = (idx: number) => {
    const target = inbounds[idx];
    if (!target) return;
    if ((boundChainsByTag.get(target.tag)?.length ?? 0) > 0) return;
    onChangeConfig(
      updateSingboxClientInbounds(
        coreConfig,
        inbounds.filter((_, i) => i !== idx),
      ),
    );
  };

  return (
    <section
      id="sec-singbox-inbounds"
      data-testid="singbox-inbounds-section"
      className="flex flex-col gap-4 px-6 py-5"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <h3 className="type-heading text-fg">{t('nodes.coreTab.clientInboundsTitle')}</h3>
          <p className="type-meta text-fg-secondary">{t('cores.singboxForm.inboundsSubtitle')}</p>
        </div>

        <Button
          type="button"
          variant="secondary"
          size="sm"
          leftIcon={<Plus size={14} />}
          disabled={atLimit}
          title={atLimit ? t('cores.xrayForm.inboundsLimitReached') : undefined}
          data-testid="singbox-add-inbound-btn"
          onClick={openCreateDrawer}
        >
          {t('cores.xrayForm.inboundsAddBtn')}
        </Button>
      </div>

      {hasStagedInboundChanges ? (
        <InlineAlertBanner severity="info" message={t('cores.xrayForm.inboundsStagedBanner')} />
      ) : null}

      {inbounds.length === 0 ? (
        <InlineAlertBanner severity="info" message={t('cores.singboxForm.noInboundsHint')} />
      ) : (
        <div
          data-testid="singbox-inbounds-list"
          className="overflow-hidden rounded-md border border-line-hairline bg-surface"
        >
          <div
            aria-hidden="true"
            className={cn(
              'hidden items-center gap-x-4 border-b border-line-divider bg-elevated/35 px-4 py-2 text-[0.6875rem] font-semibold tracking-[0.05em] text-fg-muted uppercase lg:grid',
              SINGBOX_INBOUNDS_GRID_COLS_CLASS,
            )}
          >
            <span>{t('nodes.coreTab.clientInboundsColInbound')}</span>
            <span>{t('nodes.coreTab.clientInboundsColPort')}</span>
            <span>{t('cores.singboxForm.protocolLabel')}</span>
            <span>{t('nodes.coreTab.clientInboundsColSecurity')}</span>
            <span>{t('nodes.coreTab.clientInboundsColSni')}</span>
            <span className="text-right">{t('nodes.coreTab.clientInboundsChainsLabel')}</span>
            <span />
          </div>

          <div className="divide-y divide-line-divider">
            {inbounds.map((ib, idx) => {
              const boundChains = boundChainsByTag.get(ib.tag) ?? [];
              const effectiveSni =
                ib.tls_sni?.trim() ||
                ib.reality_sni?.trim() ||
                ib.cdn_host?.trim() ||
                node?.public_domain?.trim() ||
                '';
              return (
                <SingboxInboundRow
                  key={`${ib.tag}-${idx}`}
                  inbound={ib}
                  isStaged={savedCoreConfig ? isSingboxInboundStagedDiff(ib, savedInbounds) : false}
                  effectiveSni={effectiveSni}
                  boundChains={boundChains}
                  onEdit={() => openEditDrawer(idx)}
                  onDelete={() => handleDeleteInbound(idx)}
                />
              );
            })}
          </div>
        </div>
      )}

      {drawer ? (
        <SingboxClientInboundDrawer
          key={`${drawer.mode}-${drawer.editingIndex ?? 'new'}-${drawer.seq}`}
          open={drawer.open}
          mode={drawer.mode}
          tagLocked={drawer.tagLocked}
          initialDraft={drawer.initialDraft}
          editingIndex={drawer.editingIndex}
          existingInbounds={inbounds}
          transitPort={globals.transit_port}
          boundChains={
            drawer.mode === 'edit' && drawer.editingIndex !== undefined
              ? (boundChainsByTag.get(inbounds[drawer.editingIndex]?.tag ?? '') ?? [])
              : []
          }
          node={node}
          dnsProvider={dnsProvider}
          dnsZones={dnsZones}
          dnsZonesError={dnsZonesError}
          onOpenChange={(open) => setDrawer((prev) => (prev ? { ...prev, open } : null))}
          onApplyDraft={handleApplyDraft}
        />
      ) : null}
    </section>
  );
}
