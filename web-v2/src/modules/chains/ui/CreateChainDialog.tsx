import type { ChainDTO, GatewayDTO, NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, Dialog, FormField, InlineAlertBanner, Select, StatusBadge, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useChainBuilder } from '../hooks/useChainBuilder';
import { formatLocalizedGraphSummary } from '../model/graphSummary';
import { ChainPuzzleBuilder } from './ChainPuzzleBuilder';
import { TransitPatchbay } from './TransitPatchbay';

export interface CreateChainDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  existingChains: ChainDTO[];
  initialChain?: ChainDTO | null;
  onSuccess?: (saved: ChainDTO) => void;
  onClusterMutated?: () => void;
}

export function CreateChainDialog({
  open,
  onOpenChange,
  nodes,
  gateways,
  existingChains,
  initialChain = null,
  onSuccess,
  onClusterMutated,
}: CreateChainDialogProps) {
  const { t } = useI18n();
  const builder = useChainBuilder({
    open,
    onOpenChange,
    nodes,
    gateways,
    existingChains,
    initialChain,
    onSuccess,
    onClusterMutated,
  });

  const { draft, analysis } = builder;
  const selectedEgressGw =
    draft.egressMode === 'gateway' && draft.gatewayId !== null
      ? gateways.find((g) => g.id === draft.gatewayId)
      : undefined;

  const hopNoun = draft.hops.length === 1 ? t('chains.hopWordSingle') : t('chains.hopWordPlural');
  const footerSummary = !draft.enabled
    ? t('chains.footerDisabledSummary', { count: draft.hops.length, noun: hopNoun })
    : draft.egressMode === 'blackhole'
      ? t('chains.footerBlackholeSummary', { count: draft.hops.length, noun: hopNoun })
      : t('chains.footerActiveSummary', {
          count: draft.hops.length,
          noun: hopNoun,
          gateway: selectedEgressGw ? ` + ${selectedEgressGw.name}` : '',
        });

  const onlyNameMissing =
    analysis.hasErrors &&
    analysis.issues.length === 1 &&
    analysis.issues[0]?.field === 'name' &&
    draft.name.trim() === '';

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next && builder.isSaving) return;
        onOpenChange(next);
      }}
      size="xl"
      className="md:max-w-[1040px]"
      bodyClassName="flex flex-col gap-5 pb-6"
      title={
        builder.isEditMode
          ? t('chains.dialogEditTitle', { name: initialChain?.name ?? '' })
          : t('chains.dialogCreateTitle')
      }
      description={builder.isEditMode ? t('chains.dialogEditDesc') : t('chains.dialogCreateDesc')}
      dirty={builder.isDirty}
      dirtyMessage={t('chains.dialogDirtyMessage')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      closeLabel={t('chains.dialogCloseAria')}
      footer={({ requestClose }) => (
        <div className="flex w-full flex-wrap items-center justify-between gap-3">
          <div className="flex flex-col gap-0.5">
            <span className="type-meta text-fg-secondary">{footerSummary}</span>
            {onlyNameMissing ? (
              <span className="type-meta text-accent-signal">{t('chains.footerNameHint')}</span>
            ) : null}
          </div>
          <div className="flex items-center gap-2">
            <Button variant="secondary" size="md" disabled={builder.isSaving} onClick={requestClose}>
              {t('common.cancel')}
            </Button>
            <Button
              variant="primary"
              size="md"
              loading={builder.isSaving}
              disabled={analysis.hasErrors}
              className="disabled:opacity-65"
              onClick={builder.submit}
            >
              {builder.isSaving
                ? t('chains.reconcilingBtn')
                : builder.isEditMode
                  ? t('chains.saveSubmit')
                  : t('chains.createSubmit')}
            </Button>
          </div>
        </div>
      )}
    >
      {builder.isDirty ? (
        <div className="flex items-center">
          <StatusBadge variant="warning" label={t('chains.dialogModifiedBadge')} size="sm" />
        </div>
      ) : null}

      {/* Metadata 2-Column Grid */}
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <FormField
          id="chain-name-input"
          label={t('chains.fieldChainName')}
          required
          error={builder.nameError}
        >
          <TextInput
            id="chain-name-input"
            monospace
            hasError={Boolean(builder.nameError)}
            value={draft.name}
            placeholder={t('chains.fieldChainNamePlaceholder')}
            onBlur={() => builder.setNameTouched(true)}
            onChange={(e) => {
              builder.setNameTouched(true);
              builder.setSubmitError(null);
              builder.setDraft((prev) => ({ ...prev, name: e.target.value }));
            }}
          />
        </FormField>

        <FormField
          id="chain-label-input"
          label={t('chains.fieldDisplayLabel')}
          optional
          optionalLabel={t('common.optional')}
          error={builder.labelError}
        >
          <TextInput
            id="chain-label-input"
            hasError={Boolean(builder.labelError)}
            value={draft.label}
            placeholder={t('chains.fieldDisplayLabelPlaceholder')}
            onChange={(e) => {
              builder.setSubmitError(null);
              builder.setDraft((prev) => ({ ...prev, label: e.target.value }));
            }}
          />
        </FormField>

        <FormField
          id="chain-entry-port-input"
          label={t('chains.fieldEntryPort')}
          helperText={t('chains.fieldEntryPortHelper')}
          error={builder.portError}
        >
          <TextInput
            id="chain-entry-port-input"
            type="text"
            inputMode="numeric"
            monospace
            hasError={Boolean(builder.portError)}
            value={builder.entryPortInput}
            onChange={(e) => builder.handleEntryPortChange(e.target.value)}
          />
        </FormField>

        <div className="flex flex-col gap-1.5">
          <div className="flex items-center justify-between gap-2">
            <span className="type-table text-fg">
              {t('chains.fieldEgressMode')}
              <span className="ml-1 text-crit" aria-hidden="true">
                *
              </span>
            </span>
            <label className="inline-flex cursor-pointer items-center gap-2 text-[0.75rem] text-fg-secondary">
              <input
                type="checkbox"
                checked={draft.enabled}
                onChange={(e) => {
                  builder.setSubmitError(null);
                  builder.setDraft((prev) => ({ ...prev, enabled: e.target.checked }));
                }}
                className="size-4 accent-accent"
              />
              <span>{t('common.enabled')}</span>
            </label>
          </div>

          <div
            role="group"
            aria-label={t('chains.fieldEgressMode')}
            className="grid grid-cols-3 gap-1 rounded-md border border-line-control bg-input p-1"
          >
            {(['direct', 'gateway', 'blackhole'] as const).map((mode) => {
              const active = draft.egressMode === mode;
              const label =
                mode === 'direct'
                  ? t('chains.egressDirect')
                  : mode === 'gateway'
                    ? t('chains.egressGateway')
                    : t('chains.egressBlackhole');
              return (
                <button
                  key={mode}
                  type="button"
                  aria-pressed={active}
                  onClick={() => builder.handleEgressModeChange(mode)}
                  className={cn(
                    'waygate-touch-target h-8 rounded-sm border px-2.5 text-[0.8125rem] font-medium transition-[background-color,color,border-color] duration-150 ease-out',
                    active
                      ? 'waygate-pill-active border-accent-signal/45 text-fg'
                      : 'border-transparent text-fg-secondary hover:text-fg',
                  )}
                >
                  {label}
                </button>
              );
            })}
          </div>
        </div>
      </div>

      {draft.egressMode === 'gateway' ? (
        <FormField
          id="chain-egress-gateway-select"
          label={t('chains.fieldEgressGateway')}
          required
          error={builder.gatewayError}
        >
          <Select
            id="chain-egress-gateway-select"
            hasError={Boolean(builder.gatewayError)}
            value={draft.gatewayId !== null ? String(draft.gatewayId) : ''}
            onChange={(e) => {
              builder.setSubmitError(null);
              const rawVal = e.target.value.trim();
              builder.setDraft((prev) => ({
                ...prev,
                gatewayId: /^\d+$/.test(rawVal) ? Number(rawVal) : null,
              }));
            }}
          >
            <option value="">{t('chains.selectEgressGatewayPlaceholder')}</option>
            {gateways.map((gw) => (
              <option key={gw.id} value={String(gw.id)}>
                {gw.name} ({gw.protocol} · {gw.summary?.host ?? '—'}:{gw.summary?.port ?? 443})
              </option>
            ))}
          </Select>
        </FormField>
      ) : null}

      {/* Drag-and-Drop Chain Puzzle Builder + Resource Catalog */}
      <ChainPuzzleBuilder
        draft={draft}
        analysis={analysis}
        nodes={nodes}
        gateways={gateways}
        draggingHopIdx={builder.draggingHopIdx}
        dropIndicator={builder.dropIndicator}
        endDropActive={builder.endDropActive}
        onAddHop={builder.handleAddHop}
        onInsertCatalogResource={(kind, id) => builder.handleInsertCatalogResource(kind, id)}
        onHopChange={builder.handleHopChange}
        onMoveUp={builder.handleMoveUp}
        onMoveDown={builder.handleMoveDown}
        onRemoveHop={builder.handleRemoveHop}
        onStartDrag={builder.startDrag}
        onDragOverRow={builder.handleDragOverRow}
        onDropOnRow={builder.handleDropOnRow}
        onDragOverEnd={builder.handleDragOverEnd}
        onDragLeaveEnd={() => builder.setEndDropActive(false)}
        onDropOnEnd={builder.handleDropOnEnd}
        onDragEnd={builder.clearDrag}
      />

      {/* Live Topology Preview */}
      <TransitPatchbay
        draft={draft}
        nodes={nodes}
        gateways={gateways}
        analysis={analysis}
        title={t('chains.previewTitle')}
        maxPerRowOverride={4}
        draggingHopIndex={builder.draggingHopIdx}
        dropTargetHopIndex={
          builder.dropIndicator && builder.dropIndicator.idx !== builder.draggingHopIdx
            ? builder.dropIndicator.idx
            : null
        }
      />

      {/* Plain-Language Graph Validation Banner */}
      <InlineAlertBanner
        severity={analysis.hasErrors ? 'error' : draft.enabled ? 'success' : 'info'}
        message={formatLocalizedGraphSummary(analysis, t)}
      />

      {/* Server / Reconcile Failure Banner (preserves draft) */}
      {builder.submitError ? (
        <div className="flex flex-col gap-2" data-testid="create-chain-submit-error">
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
    </Dialog>
  );
}
