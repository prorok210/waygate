import { useMemo, useRef, useState } from 'react';
import { DndContext } from '@dnd-kit/core';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useBlocker, useNavigate, useParams } from '@tanstack/react-router';
import { formatUtcTimestamp } from '@/common/format';
import { readProbePreferences } from '@/common/probePreferences';
import { Button, InlineAlertBanner, Probe, StatusBadge, SubHeaderStrip, useToast } from '@/common/ui';
import { useI18n, usePlural } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import {
  ChainCanvas,
  type ChainDeleteError,
  ChainDetailDialogs,
  ChainDetailGuardView,
  ChainDragOverlay,
  ChainMetadataForm,
  ChainProbeSection,
  ResourceCatalogPanel,
  chainsQueries,
  formatChainEntryPortSummary,
  resolveChainEntryPort,
  useChainBuilder,
  useChainDelete,
  useChainDetail,
  useChainProbes,
} from '@/modules/chains';
import { clusterKeys, requestOpenApplyChangesModal } from '@/modules/cluster';
import { gatewaysQueries } from '@/modules/gateways';
import { useQuickCreateTransitInbound } from '@/modules/node-config';
import { nodesKeys, nodesQueries } from '@/modules/nodes';
import { subscriptionsKeys, subscriptionsQueries } from '@/modules/subscriptions';

export interface ChainDetailPageProps {
  mode: 'create' | 'edit';
}

export function ChainDetailPage({ mode }: ChainDetailPageProps) {
  const { id } = useParams({ strict: false });
  const { t } = useI18n();
  const { canMutate } = useOptionalAuth();
  const plural = usePlural();
  const { toast } = useToast();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const allowLeaveRef = useRef(false);

  const isCreate = mode === 'create';
  const { validChainId, detailQuery, isNotFoundError } = useChainDetail(id, !isCreate);

  const [probeUrl, setProbeUrl] = useState(() => readProbePreferences().probeUrl);
  const [payloadProbe, setPayloadProbe] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [deleteError, setDeleteError] = useState<ChainDeleteError | null>(null);
  const [leaveConfirmOpen, setLeaveConfirmOpen] = useState(false);
  const [localApplyModalOpen, setLocalApplyModalOpen] = useState(false);

  const chainsQuery = useQuery(chainsQueries.list());
  const nodesQuery = useQuery(nodesQueries.list());
  const gatewaysQuery = useQuery(gatewaysQueries.list());
  const subsQuery = useQuery({ ...subscriptionsQueries.list(), enabled: !isCreate });

  const nodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data]);
  const gateways = useMemo(() => gatewaysQuery.data?.items ?? [], [gatewaysQuery.data]);
  const existingChains = useMemo(() => chainsQuery.data?.items ?? [], [chainsQuery.data]);
  const subscriptions = useMemo(() => subsQuery.data?.items ?? [], [subsQuery.data]);

  const chain = isCreate ? null : (detailQuery.data ?? null);
  const ready = isCreate
    ? !nodesQuery.isLoading && !gatewaysQuery.isLoading
    : Boolean(chain) && !nodesQuery.isLoading && !gatewaysQuery.isLoading;

  const probes = useChainProbes();

  const builder = useChainBuilder({
    ready,
    nodes,
    gateways,
    existingChains,
    initialChain: chain,
    onSuccess: (saved, { applyAfterSave }) => {
      probes.clearProbe(saved.id);
      allowLeaveRef.current = true;
      if (isCreate) void navigate({ to: '/chains/$id', params: { id: String(saved.id) }, replace: true });
      if (applyAfterSave) {
        void queryClient
          .refetchQueries({ queryKey: clusterKeys.pending(), type: 'active' })
          .catch(() => undefined)
          .finally(() => {
            if (!requestOpenApplyChangesModal()) {
              setLocalApplyModalOpen(true);
            }
          });
      }
    },
    onClusterMutated: () => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
    },
  });

  const deleteMutation = useChainDelete({
    onDeleted: () => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() });
      toast({
        severity: 'success',
        title: t('chains.toastDeleted'),
        description: t('chains.toastDeletedDesc'),
      });
      setDeleteOpen(false);
      setDeleteError(null);
      allowLeaveRef.current = true;
      void navigate({ to: '/chains', replace: true });
    },
    onError: (err) => {
      setDeleteError(err);
      setDeleteOpen(false);
    },
  });

  const boundSubCount = useMemo(() => {
    if (!chain) return 0;
    return subscriptions.filter((sub) => (sub.chain_ids ?? []).includes(chain.id)).length;
  }, [chain, subscriptions]);

  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const quickTransit = useQuickCreateTransitInbound({ nodesById });

  const blocker = useBlocker({
    shouldBlockFn: () => canMutate && builder.isDirty && !allowLeaveRef.current,
    withResolver: true,
    enableBeforeUnload: false,
  });

  const handleRequestBack = () => {
    if (canMutate && builder.isDirty) {
      setLeaveConfirmOpen(true);
      return;
    }
    allowLeaveRef.current = true;
    void navigate({ to: '/chains' });
  };

  const goBackToChains = () => void navigate({ to: '/chains' });

  if (!isCreate && validChainId === null) {
    return <ChainDetailGuardView kind="invalid-id" onBack={goBackToChains} />;
  }
  if ((!isCreate && detailQuery.isLoading) || nodesQuery.isLoading || gatewaysQuery.isLoading) {
    return <ChainDetailGuardView kind="loading" onBack={goBackToChains} />;
  }
  if (!isCreate && detailQuery.isError) {
    return isNotFoundError ? (
      <ChainDetailGuardView kind="not-found" chainId={validChainId} onBack={goBackToChains} />
    ) : (
      <ChainDetailGuardView
        kind="error"
        errorMessage={detailQuery.error instanceof Error ? detailQuery.error.message : undefined}
        onBack={goBackToChains}
        onRetry={() => void detailQuery.refetch()}
      />
    );
  }

  if (!isCreate && !chain) return null;

  const activeProbeResult = chain ? (probes.probeResultsByChainId[chain.id] ?? null) : null;
  const activeProbeError = chain ? (probes.probeErrorByChainId[chain.id] ?? null) : null;
  const visibleProbeResult = builder.isDirty ? null : activeProbeResult;
  const visibleProbeError = builder.isDirty ? null : activeProbeError;
  const isProbing = chain ? probes.probingChainIds.has(chain.id) : false;

  const hopCountLabel = plural(builder.draft.hops.length, {
    one: t('chains.hopCountSingle'),
    few: t('chains.hopCountFew'),
    many: t('chains.hopCountPlural'),
    other: t('chains.hopCountPlural'),
  });

  const entryPortSummary = formatChainEntryPortSummary(
    resolveChainEntryPort({
      entryPort: builder.draft.entryPort,
      hops: builder.draft.hops,
      nodesById,
      clientInboundTag: builder.draft.clientInboundTag,
    }),
    t('chains.entryPortDefaultTag'),
  );

  const freshness = chain
    ? t('chains.detailFreshness', {
        time: formatUtcTimestamp(chain.updated_at),
        hops: hopCountLabel,
        port: entryPortSummary,
      })
    : t('chains.createFreshness');

  const canSave = isCreate ? !builder.analysis.hasErrors : builder.isDirty && !builder.analysis.hasErrors;
  const pageTitle = isCreate ? t('chains.create') : (chain?.name ?? '');

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        breadcrumbs={[
          { label: t('chains.title'), to: '/chains' },
          { label: isCreate ? t('chains.newChainBreadcrumb') : (chain?.name ?? '') },
        ]}
        title={pageTitle}
        freshness={freshness}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <StatusBadge
              variant={builder.draft.enabled ? 'active' : 'disabled'}
              label={builder.draft.enabled ? t('common.enabled') : t('common.disabled')}
              size="sm"
            />
            {builder.isDirty ? (
              <StatusBadge variant="warning" label={t('chains.dialogModifiedBadge')} size="sm" />
            ) : null}

            {canMutate && (isCreate || builder.isDirty) ? (
              <Button variant="ghost" size="md" disabled={builder.isSaving} onClick={handleRequestBack}>
                {t('common.cancel')}
              </Button>
            ) : null}

            {canMutate && chain ? (
              <Button
                variant="secondary"
                size="md"
                loading={isProbing}
                leftIcon={<Probe size={15} />}
                onClick={() =>
                  void probes.runProbe({
                    chainId: chain.id,
                    probeUrl: probeUrl.trim() || undefined,
                    payloadProbe,
                  })
                }
              >
                {t('chains.probeChain')}
              </Button>
            ) : null}

            {canMutate ? (
              <>
                <Button
                  variant="secondary"
                  size="md"
                  data-testid="chain-save-apply-btn"
                  loading={builder.isSaving && builder.savingApplyMode === true}
                  disabled={!canSave || builder.isSaving}
                  onClick={builder.submitAndApply}
                >
                  {builder.isSaving && builder.savingApplyMode === true
                    ? t('chains.savingBtn')
                    : t('chains.saveAndApply')}
                </Button>

                <Button
                  variant="primary"
                  size="md"
                  data-testid="chain-save-plan-btn"
                  loading={builder.isSaving && builder.savingApplyMode === false}
                  disabled={!canSave || builder.isSaving}
                  onClick={builder.submit}
                >
                  {builder.isSaving && builder.savingApplyMode === false
                    ? t('chains.savingBtn')
                    : t('chains.saveToPlan')}
                </Button>
              </>
            ) : null}

            {canMutate && chain ? (
              <Button
                variant="danger-outline"
                size="md"
                disabled={builder.isSaving}
                onClick={() => {
                  setDeleteError(null);
                  setDeleteOpen(true);
                }}
              >
                {t('common.delete')}
              </Button>
            ) : null}
          </div>
        }
      />

      {deleteError ? (
        <InlineAlertBanner
          severity="error"
          code={deleteError.code}
          message={deleteError.message}
          action={{ label: t('common.close'), onClick: () => setDeleteError(null) }}
        />
      ) : null}

      {builder.submitError ? (
        <div className="flex flex-col gap-2" data-testid="chain-detail-submit-error">
          <InlineAlertBanner
            severity="error"
            code={builder.submitError.code}
            message={builder.submitError.message}
          />
          {builder.submitError.rollbackDetail ? (
            <InlineAlertBanner
              severity="warning"
              code="rollback"
              message={builder.submitError.rollbackDetail}
            />
          ) : null}
        </div>
      ) : null}

      <ChainMetadataForm
        draft={builder.draft}
        entryPortInput={builder.entryPortInput}
        defaultEntryPort={builder.defaultEntryPort}
        gateways={gateways}
        terminatingNode={builder.analysis.terminatingNode}
        terminatingHopIdx={builder.analysis.terminatingHopIdx}
        nameError={builder.nameError}
        labelError={builder.labelError}
        portError={builder.portError}
        inboundError={builder.inboundError}
        gatewayError={builder.gatewayError}
        onNameBlur={() => builder.setNameTouched(true)}
        onNameChange={(next) => {
          builder.setNameTouched(true);
          builder.setSubmitError(null);
          builder.setDraft((prev) => ({ ...prev, name: next }));
        }}
        onLabelChange={(next) => {
          builder.setSubmitError(null);
          builder.setDraft((prev) => ({ ...prev, label: next }));
        }}
        onEntryPortChange={builder.handleEntryPortChange}
        onClientInboundTagChange={builder.handleClientInboundTagChange}
        onEnabledChange={(enabled) => {
          builder.setSubmitError(null);
          builder.setDraft((prev) => ({ ...prev, enabled }));
        }}
        onEgressModeChange={builder.handleEgressModeChange}
        onGatewayChange={(gatewayId) => {
          builder.setSubmitError(null);
          builder.setDraft((prev) => ({ ...prev, gatewayId }));
        }}
      />

      <DndContext {...builder.dnd.dndContextProps}>
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-[248px_minmax(0,1fr)] xl:grid-cols-[272px_minmax(0,1fr)]">
          <div className="order-2 lg:order-1">
            <ResourceCatalogPanel
              draft={builder.draft}
              nodes={nodes}
              gateways={gateways}
              onInsertResource={(kind, resourceId) => builder.handleInsertCatalogResource(kind, resourceId)}
            />
          </div>

          <div className="order-1 min-w-0 lg:order-2">
            <ChainCanvas
              chain={chain}
              draft={builder.draft}
              analysis={builder.analysis}
              nodes={nodes}
              gateways={gateways}
              probeResult={visibleProbeResult}
              probing={isProbing}
              draggingHopIdx={builder.dnd.draggingHopIdx}
              isDragging={builder.dnd.isDragging}
              isPaletteDragging={builder.dnd.isPaletteDragging}
              disableSlotDroppables={builder.dnd.disableSlotDroppables}
              dropSlot={builder.dnd.dropSlot}
              dropCardIdx={builder.dnd.dropCardIdx}
              creatingTransitNodeId={quickTransit.creatingNodeId}
              suppressInitialErrors={isCreate && !builder.hasInteracted}
              onAddHop={builder.handleAddHop}
              onHopChange={builder.handleHopChange}
              onMoveLeft={builder.handleMoveLeft}
              onMoveRight={builder.handleMoveRight}
              onRemoveHop={builder.handleRemoveHop}
              onCreateCompatibleTransit={(nodeId) => quickTransit.createCompatibleTransit(nodeId)}
              onZoomScaleChange={builder.dnd.setCanvasScale}
              onClearProbe={probes.clearProbe}
            />
          </div>
        </div>

        <ChainDragOverlay
          activeDrag={builder.dnd.activeDrag}
          draft={builder.draft}
          analysis={builder.analysis}
          nodes={nodes}
          gateways={gateways}
          canvasScale={builder.dnd.canvasScale}
        />
      </DndContext>

      {chain ? (
        <ChainProbeSection
          chain={chain}
          nodes={nodes}
          gateways={gateways}
          probeResult={visibleProbeResult}
          probeError={visibleProbeError}
          probeUrl={probeUrl}
          onProbeUrlChange={setProbeUrl}
          payloadProbe={payloadProbe}
          onPayloadProbeChange={setPayloadProbe}
        />
      ) : null}

      <ChainDetailDialogs
        chain={chain}
        boundSubCount={boundSubCount}
        leaveConfirmOpen={leaveConfirmOpen || blocker.status === 'blocked'}
        onLeaveConfirmOpenChange={(open) => {
          if (!open) {
            setLeaveConfirmOpen(false);
            blocker.reset?.();
          }
        }}
        onConfirmLeave={() => {
          allowLeaveRef.current = true;
          setLeaveConfirmOpen(false);
          if (blocker.status === 'blocked') {
            blocker.proceed();
          } else {
            void navigate({ to: '/chains' });
          }
        }}
        deleteOpen={deleteOpen}
        deletePending={deleteMutation.isPending}
        onDeleteOpenChange={setDeleteOpen}
        onConfirmDelete={(chainId) => deleteMutation.mutate(chainId)}
        localApplyModalOpen={localApplyModalOpen}
        onLocalApplyModalOpenChange={setLocalApplyModalOpen}
      />
    </div>
  );
}
