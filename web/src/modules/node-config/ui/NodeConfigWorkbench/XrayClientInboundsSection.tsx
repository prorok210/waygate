import { useMemo, useState } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, InlineAlertBanner, Plus } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  MAX_XRAY_CLIENT_INBOUNDS,
  type XrayClientInboundDraft,
  createEmptyInboundDraft,
  draftFromInboundConfig,
  inboundConfigFromDraft,
  isDomainHostname,
  parseXrayClientInbounds,
  resolvePrimaryListenPort,
  suggestNextInboundPort,
  writeXrayClientInbounds,
} from '../../model/clientInboundsModel';
import { countBoundChainsByInboundTag, isInboundStagedDiff } from '../../model/clientInboundsValidation';
import { stableJson } from '../../model/configSyntax';
import { resolveXrayFormValues } from '../../model/nodeCoreModel';
import {
  applyPrimaryInboundDraftToCoreConfig,
  draftFromPrimaryCoreConfig,
  isPrimaryInboundEnabled,
  isPrimaryInboundStagedDiff,
  setPrimaryInboundEnabledConfig,
} from '../../model/primaryInboundModel';
import { XrayClientInboundDrawer } from './XrayClientInboundDrawer';
import { EDITOR_INBOUNDS_GRID_COLS_CLASS, XrayClientInboundRow } from './XrayClientInboundRow';

export interface XrayClientInboundsSectionProps {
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
  mode: 'primary' | 'create' | 'edit';
  editingIndex?: number;
  tagLocked: boolean;
  initialDraft: XrayClientInboundDraft;
}

export function XrayClientInboundsSection({
  node,
  dnsProvider,
  dnsZones,
  dnsZonesError,
  nodes = [],
  chains = [],
  coreConfig,
  savedCoreConfig,
  onChangeConfig,
}: XrayClientInboundsSectionProps) {
  const { t } = useI18n();

  const primaryValues = useMemo(() => resolveXrayFormValues(node, coreConfig), [node, coreConfig]);
  const primaryListenPort = useMemo(() => resolvePrimaryListenPort(coreConfig, node), [coreConfig, node]);
  const primaryStaged = useMemo(
    () => isPrimaryInboundStagedDiff(coreConfig, savedCoreConfig, node),
    [coreConfig, savedCoreConfig, node],
  );

  const inbounds = useMemo(() => parseXrayClientInbounds(coreConfig), [coreConfig]);
  const savedInbounds = useMemo(
    () => (savedCoreConfig ? parseXrayClientInbounds(savedCoreConfig) : []),
    [savedCoreConfig],
  );
  const savedTags = useMemo(() => new Set(savedInbounds.map((item) => item.tag)), [savedInbounds]);
  const hasStagedInboundChanges =
    primaryStaged || (Boolean(savedCoreConfig) && stableJson(inbounds) !== stableJson(savedInbounds));

  const boundChainsByTag = useMemo(
    () => countBoundChainsByInboundTag(node?.id, chains, nodes.length > 0 ? nodes : node ? [node] : []),
    [node, chains, nodes],
  );

  const [drawer, setDrawer] = useState<DrawerState | null>(null);
  const atLimit = inbounds.length >= MAX_XRAY_CLIENT_INBOUNDS;

  const openPrimaryDrawer = () => {
    setDrawer((prev) => ({
      open: true,
      seq: (prev?.seq ?? 0) + 1,
      mode: 'primary',
      tagLocked: true,
      initialDraft: draftFromPrimaryCoreConfig(coreConfig, node),
    }));
  };

  const openCreateDrawer = () => {
    const suggestedPort = suggestNextInboundPort(coreConfig, node);
    setDrawer((prev) => ({
      open: true,
      seq: (prev?.seq ?? 0) + 1,
      mode: 'create',
      tagLocked: false,
      initialDraft: createEmptyInboundDraft(suggestedPort),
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
      initialDraft: draftFromInboundConfig(target),
    }));
  };

  const handleApplyDraft = (nextDraft: XrayClientInboundDraft) => {
    if (drawer?.mode === 'primary') {
      onChangeConfig(applyPrimaryInboundDraftToCoreConfig(coreConfig, nextDraft));
      setDrawer((prev) => (prev ? { ...prev, open: false } : null));
      return;
    }
    const nextItem = inboundConfigFromDraft(nextDraft);
    const nextList = [...inbounds];
    if (drawer?.mode === 'edit' && drawer.editingIndex !== undefined) {
      nextList[drawer.editingIndex] = nextItem;
    } else {
      nextList.push(nextItem);
    }
    onChangeConfig(writeXrayClientInbounds(coreConfig, nextList));
    setDrawer((prev) => (prev ? { ...prev, open: false } : null));
  };

  const handleDeleteInbound = (idx: number) => {
    const target = inbounds[idx];
    if (!target) return;
    if ((boundChainsByTag.get(target.tag)?.length ?? 0) > 0) return;
    onChangeConfig(
      writeXrayClientInbounds(
        coreConfig,
        inbounds.filter((_, i) => i !== idx),
      ),
    );
  };

  const handleDeletePrimary = () => {
    if ((boundChainsByTag.get('')?.length ?? 0) > 0) return;
    onChangeConfig(setPrimaryInboundEnabledConfig(coreConfig, false));
  };

  const handleRestorePrimary = () => {
    onChangeConfig(setPrimaryInboundEnabledConfig(coreConfig, true));
  };

  const primaryEnabled = isPrimaryInboundEnabled(coreConfig);
  const primaryBoundChains = boundChainsByTag.get('') ?? [];
  const primaryBound = primaryBoundChains.length > 0;
  const primarySecMode = primaryValues.security_mode;
  const primaryCdnHost = primaryValues.cdn_host.trim();
  const primarySni =
    primarySecMode === 'reality'
      ? primaryValues.reality_sni.trim()
      : primarySecMode === 'tls'
        ? primaryValues.tls_sni.trim() ||
          node?.public_domain?.trim() ||
          (isDomainHostname(primaryCdnHost) ? primaryCdnHost : '')
        : primaryCdnHost || node?.public_domain?.trim() || '';

  return (
    <section
      id="sec-client-inbounds"
      data-testid="xray-client-inbounds-section"
      className="flex flex-col gap-4 px-6 py-5"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <h3 className="type-heading text-fg">{t('cores.xrayForm.inboundsTitle')}</h3>
          <p className="type-meta text-fg-secondary">{t('cores.xrayForm.inboundsSubtitle')}</p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {!primaryEnabled ? (
            <Button
              variant="secondary"
              size="sm"
              data-testid="xray-restore-primary-btn"
              onClick={handleRestorePrimary}
            >
              {t('cores.xrayForm.inboundsRestorePrimaryBtn')}
            </Button>
          ) : null}
          <Button
            variant="secondary"
            size="sm"
            leftIcon={<Plus size={14} />}
            data-testid="xray-add-inbound-btn"
            disabled={atLimit}
            title={atLimit ? t('cores.xrayForm.inboundsLimitReached') : undefined}
            onClick={openCreateDrawer}
          >
            {t('cores.xrayForm.inboundsAddBtn')}
          </Button>
        </div>
      </div>

      {hasStagedInboundChanges ? (
        <InlineAlertBanner severity="info" message={t('cores.xrayForm.inboundsStagedBanner')} />
      ) : null}

      {!primaryEnabled && inbounds.length === 0 ? (
        <InlineAlertBanner severity="info" message={t('cores.xrayForm.inboundsNoneEnabledHint')} />
      ) : (
        <div
          data-testid="xray-inbounds-list"
          className="overflow-hidden rounded-md border border-line-hairline bg-surface"
        >
          <div
            aria-hidden="true"
            className={cn(
              'hidden items-center gap-x-4 border-b border-line-divider bg-elevated/35 px-4 py-2 text-[0.6875rem] font-semibold tracking-[0.05em] text-fg-muted uppercase lg:grid',
              EDITOR_INBOUNDS_GRID_COLS_CLASS,
            )}
          >
            <span>{t('nodes.coreTab.clientInboundsColInbound')}</span>
            <span>{t('nodes.coreTab.clientInboundsColPort')}</span>
            <span>{t('nodes.coreTab.clientInboundsColTransport')}</span>
            <span>{t('nodes.coreTab.clientInboundsColSecurity')}</span>
            <span>{t('nodes.coreTab.clientInboundsColSni')}</span>
            <span className="text-right">{t('nodes.coreTab.clientInboundsChainsLabel')}</span>
            <span />
          </div>

          <div className="divide-y divide-line-divider">
            {primaryEnabled ? (
              <XrayClientInboundRow
                rowTestId="xray-inbound-row-primary"
                editTestId="xray-inbound-edit-primary"
                deleteTestId="xray-inbound-delete-primary"
                tag="default"
                isPrimary
                isStaged={primaryStaged}
                port={primaryListenPort}
                transport={primaryValues.client_transport}
                securityMode={primarySecMode}
                sni={primarySni}
                behindSniMux={primaryValues.exit_sni_mux}
                cdnHost={primaryCdnHost || undefined}
                splitEnabled={primaryValues.xhttp_download.enabled}
                acceptProxy={primaryValues.sockopt_accept_proxy_protocol}
                boundChains={primaryBoundChains}
                deleteDisabled={primaryBound}
                deleteReasonTitle={primaryBound ? t('cores.xrayForm.inboundsDeleteBlockedTitle') : undefined}
                deleteTooltip={
                  primaryBound
                    ? t('cores.xrayForm.inboundsDeleteBlockedTooltip', {
                        chains: primaryBoundChains.map((c) => c.name).join(', '),
                      })
                    : t('cores.xrayForm.inboundsDeleteAction')
                }
                deleteAriaLabel={`${t('cores.xrayForm.inboundsDeleteAction')} default`}
                onEdit={openPrimaryDrawer}
                onDelete={handleDeletePrimary}
              />
            ) : null}

            {inbounds.map((ib, idx) => {
              const boundChains = boundChainsByTag.get(ib.tag) ?? [];
              const isBound = boundChains.length > 0;
              const secMode = ib.security_mode || 'reality';
              const cdnHost = (ib.cdn_host ?? '').trim();
              const effectiveSni =
                secMode === 'reality'
                  ? (ib.reality_sni || primaryValues.reality_sni).trim()
                  : secMode === 'tls'
                    ? (ib.tls_sni ?? '').trim() ||
                      node?.public_domain?.trim() ||
                      (isDomainHostname(cdnHost) ? cdnHost : '')
                    : cdnHost || node?.public_domain?.trim() || '';

              return (
                <XrayClientInboundRow
                  key={`${ib.tag}-${idx}`}
                  rowTestId={`xray-inbound-row-${ib.tag}`}
                  editTestId={`xray-inbound-edit-${ib.tag}`}
                  deleteTestId={`xray-inbound-delete-${ib.tag}`}
                  tag={ib.tag}
                  label={ib.label}
                  isStaged={savedCoreConfig ? isInboundStagedDiff(ib, savedInbounds) : false}
                  disabled={!ib.enabled}
                  port={ib.port}
                  transport={ib.transport}
                  securityMode={secMode}
                  sni={effectiveSni}
                  behindSniMux={Boolean(ib.behind_sni_mux)}
                  cdnHost={cdnHost || undefined}
                  splitEnabled={Boolean(ib.xhttp_download?.enabled)}
                  acceptProxy={ib.accept_proxy_protocol === true}
                  boundChains={boundChains}
                  deleteDisabled={isBound}
                  deleteReasonTitle={isBound ? t('cores.xrayForm.inboundsDeleteBlockedTitle') : undefined}
                  deleteTooltip={
                    isBound
                      ? t('cores.xrayForm.inboundsDeleteBlockedTooltip', {
                          chains: boundChains.map((c) => c.name).join(', '),
                        })
                      : t('cores.xrayForm.inboundsDeleteAction')
                  }
                  deleteAriaLabel={`${t('cores.xrayForm.inboundsDeleteAction')} ${ib.tag}`}
                  onEdit={() => openEditDrawer(idx)}
                  onDelete={() => handleDeleteInbound(idx)}
                />
              );
            })}
          </div>
        </div>
      )}

      {drawer ? (
        <XrayClientInboundDrawer
          key={`${drawer.mode}-${drawer.editingIndex ?? 'new'}-${drawer.seq}`}
          open={drawer.open}
          mode={drawer.mode}
          tagLocked={drawer.tagLocked}
          initialDraft={drawer.initialDraft}
          editingIndex={drawer.editingIndex}
          boundChains={
            drawer.mode === 'primary'
              ? primaryBoundChains
              : drawer.mode === 'edit' && drawer.editingIndex !== undefined
                ? (boundChainsByTag.get(inbounds[drawer.editingIndex]?.tag ?? '') ?? [])
                : []
          }
          coreConfig={coreConfig}
          node={node}
          dnsProvider={dnsProvider}
          dnsZones={dnsZones}
          dnsZonesError={dnsZonesError}
          nodes={nodes}
          onOpenChange={(open) => setDrawer((prev) => (prev ? { ...prev, open } : null))}
          onApplyDraft={handleApplyDraft}
        />
      ) : null}
    </section>
  );
}
