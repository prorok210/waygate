import { useMemo, useState } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, InlineAlertBanner, Plus } from '@/common/ui';
import { useI18n } from '@/i18n';
import { stableJson } from '../../model/configSyntax';
import {
  MAX_TRANSIT_INBOUNDS,
  type TransitInboundCoreKind,
  type TransitInboundDraft,
  createEmptyTransitInboundDraft,
  draftFromTransitInboundConfig,
  parseTransitInbounds,
  suggestNextTransitPort,
  transitInboundConfigFromDraft,
  writeTransitInbounds,
} from '../../model/transitInboundsModel';
import {
  countBoundChainsByTransitInboundTag,
  isTransitInboundStagedDiff,
} from '../../model/transitInboundsValidation';
import { TransitInboundDrawer } from './TransitInboundDrawer';
import { TRANSIT_INBOUNDS_GRID_COLS_CLASS, TransitInboundRow } from './TransitInboundRow';

export interface TransitInboundsSectionProps {
  coreKind: TransitInboundCoreKind;
  node?: Schemas['NodeDTO'];
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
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
  initialDraft: TransitInboundDraft;
}

export function TransitInboundsSection({
  coreKind,
  node,
  dnsZones,
  chains = [],
  coreConfig,
  savedCoreConfig,
  onChangeConfig,
}: TransitInboundsSectionProps) {
  const { t } = useI18n();
  const inbounds = useMemo(() => parseTransitInbounds(coreConfig, coreKind), [coreConfig, coreKind]);
  const savedInbounds = useMemo(
    () => (savedCoreConfig ? parseTransitInbounds(savedCoreConfig, coreKind) : []),
    [savedCoreConfig, coreKind],
  );
  const savedTags = useMemo(() => new Set(savedInbounds.map((item) => item.tag)), [savedInbounds]);
  const hasStagedChanges = Boolean(savedCoreConfig) && stableJson(inbounds) !== stableJson(savedInbounds);
  const boundChainsByTag = useMemo(
    () => countBoundChainsByTransitInboundTag(node?.id, chains),
    [node?.id, chains],
  );

  const [drawer, setDrawer] = useState<DrawerState | null>(null);
  const atLimit = inbounds.length >= MAX_TRANSIT_INBOUNDS;

  const openCreateDrawer = () => {
    const port = suggestNextTransitPort(coreConfig, coreKind, node);
    setDrawer((prev) => ({
      open: true,
      seq: (prev?.seq ?? 0) + 1,
      mode: 'create',
      tagLocked: false,
      initialDraft: createEmptyTransitInboundDraft(port),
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
      initialDraft: draftFromTransitInboundConfig(target, coreKind),
    }));
  };

  const handleApplyDraft = (nextDraft: TransitInboundDraft) => {
    const existing =
      drawer?.mode === 'edit' && drawer.editingIndex !== undefined
        ? inbounds[drawer.editingIndex]
        : undefined;
    const nextItem = transitInboundConfigFromDraft(nextDraft, coreKind, existing, coreConfig);
    const nextList = [...inbounds];
    if (drawer?.mode === 'edit' && drawer.editingIndex !== undefined) {
      nextList[drawer.editingIndex] = nextItem;
    } else {
      nextList.push(nextItem);
    }
    onChangeConfig(writeTransitInbounds(coreConfig, nextList));
    setDrawer((prev) => (prev ? { ...prev, open: false } : null));
  };

  const handleDelete = (idx: number) => {
    const target = inbounds[idx];
    if (!target || (boundChainsByTag.get(target.tag)?.length ?? 0) > 0) return;
    onChangeConfig(
      writeTransitInbounds(
        coreConfig,
        inbounds.filter((_, i) => i !== idx),
      ),
    );
  };

  return (
    <section
      id={`sec-${coreKind}-transit-inbounds`}
      data-testid={`${coreKind}-transit-inbounds-section`}
      className="flex flex-col gap-4 px-6 py-5"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <h3 className="type-heading text-fg">{t('transitInbounds.sectionTitle')}</h3>
          <p className="type-meta text-fg-secondary">
            {coreKind === 'xray' ? t('transitInbounds.xraySubtitle') : t('transitInbounds.singboxSubtitle')}
          </p>
        </div>

        <Button
          variant="secondary"
          size="sm"
          leftIcon={<Plus size={14} />}
          data-testid={`${coreKind}-add-transit-inbound-btn`}
          disabled={atLimit}
          title={atLimit ? t('transitInbounds.limitReached') : undefined}
          onClick={openCreateDrawer}
        >
          {t('transitInbounds.addBtn')}
        </Button>
      </div>

      {hasStagedChanges ? (
        <InlineAlertBanner severity="info" message={t('transitInbounds.stagedBanner')} />
      ) : null}

      {inbounds.length === 0 ? (
        <p className="type-meta text-fg-muted">{t('transitInbounds.emptyHint')}</p>
      ) : (
        <div
          data-testid={`${coreKind}-transit-inbounds-list`}
          className="overflow-hidden rounded-md border border-line-hairline bg-surface"
        >
          <div
            aria-hidden="true"
            className={cn(
              'hidden items-center gap-x-4 border-b border-line-divider bg-elevated/35 px-4 py-2 text-[0.6875rem] font-semibold tracking-[0.05em] text-fg-muted uppercase lg:grid',
              TRANSIT_INBOUNDS_GRID_COLS_CLASS,
            )}
          >
            <span>{t('transitInbounds.colInbound')}</span>
            <span>{t('transitInbounds.colPort')}</span>
            <span>{t('transitInbounds.colTransport')}</span>
            <span>{t('transitInbounds.colSecurity')}</span>
            <span>{t('transitInbounds.colSni')}</span>
            <span className="text-right">{t('transitInbounds.colChains')}</span>
            <span />
          </div>

          <div className="divide-y divide-line-divider">
            {inbounds.map((item, idx) => {
              const sec = item.security_mode || 'reality';
              const sni =
                sec === 'reality'
                  ? item.reality_sni || node?.reality_sni || ''
                  : item.tls_sni || node?.public_domain || item.cdn_host || '';
              return (
                <TransitInboundRow
                  key={item.tag}
                  rowTestId={`${coreKind}-transit-inbound-row-${item.tag}`}
                  editTestId={`${coreKind}-transit-inbound-edit-${item.tag}`}
                  deleteTestId={`${coreKind}-transit-inbound-delete-${item.tag}`}
                  tag={item.tag}
                  label={item.label}
                  isStaged={Boolean(savedCoreConfig) && isTransitInboundStagedDiff(item, savedInbounds)}
                  disabled={item.enabled === false}
                  port={item.port}
                  transport={
                    coreKind === 'singbox' && 'protocol' in item && item.protocol === 'anytls'
                      ? 'anytls'
                      : item.transport || 'vision'
                  }
                  securityMode={sec}
                  sni={sni}
                  cdnHost={item.cdn_host}
                  boundChains={boundChainsByTag.get(item.tag) ?? []}
                  onEdit={() => openEditDrawer(idx)}
                  onDelete={() => handleDelete(idx)}
                />
              );
            })}
          </div>
        </div>
      )}

      {drawer ? (
        <TransitInboundDrawer
          key={drawer.seq}
          open={drawer.open}
          mode={drawer.mode}
          coreKind={coreKind}
          tagLocked={drawer.tagLocked}
          initialDraft={drawer.initialDraft}
          editingIndex={drawer.editingIndex}
          boundChains={
            drawer.editingIndex !== undefined
              ? (boundChainsByTag.get(inbounds[drawer.editingIndex]?.tag ?? '') ?? [])
              : []
          }
          coreConfig={coreConfig}
          node={node}
          dnsZones={dnsZones}
          onOpenChange={(nextOpen) => setDrawer((prev) => (prev ? { ...prev, open: nextOpen } : null))}
          onApplyDraft={handleApplyDraft}
        />
      ) : null}
    </section>
  );
}
