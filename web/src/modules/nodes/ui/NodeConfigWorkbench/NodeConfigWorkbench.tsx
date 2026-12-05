import type { ChainDTO, ClientTransport, NodeConfigMode, NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  ConfirmDialog,
  Copy,
  EyeOff,
  EyeOpen,
  InlineAlertBanner,
  Pill,
  Rollback,
  SegmentedControl,
  Skeleton,
  StatusBadge,
  StatusOk,
  Tabs,
} from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import { useNodeConfigWorkbench, type WorkbenchViewTab } from '../../hooks/useNodeConfigWorkbench';
import { formatByteBudget } from '../../model/configSyntax';
import { GenericCoreFieldsSection } from './GenericCoreFieldsSection';
import { NodeConfigBanners } from './NodeConfigBanners';
import { NodeConfigDiffView } from './NodeConfigDiffView';
import { NodeCoreForm } from './NodeCoreForm';
import { NodeCoreJsonEditor } from './NodeCoreJsonEditor';

export interface NodeConfigWorkbenchProps {
  nodeId: number;
  agentAddr: string;
  node?: NodeDTO;
  chains?: readonly ChainDTO[];
  nodes?: readonly NodeDTO[];
  hideCoreSwitcher?: boolean;
  onDirtyChange?: (dirty: boolean) => void;
}

const CLIENT_TRANSPORTS: ReadonlyArray<ClientTransport> = ['xhttp', 'vision', 'ws', 'grpc', 'httpupgrade'];

export function NodeConfigWorkbench({
  nodeId,
  agentAddr,
  node,
  chains = [],
  nodes,
  hideCoreSwitcher = false,
  onDirtyChange,
}: NodeConfigWorkbenchProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const wb = useNodeConfigWorkbench({ nodeId, node, onDirtyChange });

  if (wb.configQuery.isLoading) {
    return (
      <div className="flex flex-col gap-4">
        <Skeleton variant="card" />
        <Skeleton variant="card" />
      </div>
    );
  }

  if (wb.configQuery.isError) {
    return (
      <InlineAlertBanner
        severity="error"
        message={
          wb.configQuery.error instanceof Error
            ? wb.configQuery.error.message
            : t('nodes.workbench.loadConfigFailed')
        }
        action={{ label: t('nodes.detail.retry'), onClick: () => void wb.configQuery.refetch() }}
      />
    );
  }

  const syncVariant = wb.actionAlert?.canRetrySync
    ? 'apply_error'
    : wb.snapshot?.in_sync && !wb.isDirty
      ? 'in_sync'
      : 'drifted';

  const currentTransport = (wb.draftCoreConfig.client_transport as ClientTransport | undefined) ?? 'xhttp';
  const coreDriverOptions =
    wb.cores.length > 0
      ? wb.cores.map((c) => ({
          value: c.type,
          label:
            c.type === 'xray'
              ? t('nodes.configCore.xray')
              : c.type === 'haproxy'
                ? t('nodes.configCore.haproxy')
                : c.display_name,
        }))
      : [
          { value: 'xray', label: t('nodes.configCore.xray') },
          { value: 'haproxy', label: t('nodes.configCore.haproxy') },
        ];

  const diffTabLabel =
    wb.diffCounts.total > 0
      ? t('nodes.configViews.diffWithCount', { count: wb.diffCounts.total })
      : t('nodes.configViews.diff');

  const showLegacyTemplate = wb.snapshot?.config_mode === 'template' || wb.draftMode === 'template';
  const modeOptions: Array<{ value: NodeConfigMode; label: string }> = [
    { value: 'managed', label: t('nodes.configModes.managed') },
    ...(showLegacyTemplate ? [{ value: 'template' as const, label: t('nodes.configModes.template') }] : []),
    { value: 'raw', label: t('nodes.configModes.raw') },
  ];

  const viewTabs =
    wb.draftMode === 'managed'
      ? [
          { value: 'form' as const, label: t('nodes.configViews.form') },
          { value: 'json' as const, label: t('nodes.configViews.json') },
          { value: 'diff' as const, label: diffTabLabel },
        ]
      : [
          { value: 'json' as const, label: t('nodes.configViews.rawEditor') },
          { value: 'diff' as const, label: diffTabLabel },
        ];

  return (
    <div className="flex flex-col gap-4">
      {/* Single-Level Top Control Bar: Mode + Core + Transport on left, View Tabs on right */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-3">
          <div className="flex items-center gap-2">
            <span className="type-meta text-fg-muted">{t('nodes.configModes.label')}</span>
            <SegmentedControl<NodeConfigMode>
              aria-label={t('nodes.configModes.ariaLabel')}
              value={wb.draftMode}
              onValueChange={wb.setDraftMode}
              options={modeOptions}
            />
          </div>

          {!hideCoreSwitcher ? (
            <div className="flex items-center gap-2">
              <span className="type-meta text-fg-muted">{t('nodes.configCore.label')}</span>
              <SegmentedControl<string>
                aria-label={t('nodes.configCore.ariaLabel')}
                value={wb.draftCoreType}
                onValueChange={wb.setDraftCoreType}
                options={coreDriverOptions}
              />
            </div>
          ) : null}

          {wb.draftMode === 'managed' && wb.draftCoreType === 'xray' ? (
            <div className="flex flex-wrap items-center gap-2">
              <span className="type-meta text-fg-muted">{t('nodes.configTransport.label')}</span>
              <SegmentedControl<ClientTransport>
                aria-label={t('nodes.configTransport.ariaLabel')}
                value={currentTransport}
                onValueChange={(tr) => wb.setDraftCoreConfig((prev) => ({ ...prev, client_transport: tr }))}
                options={CLIENT_TRANSPORTS.map((tr) => ({ value: tr, label: tr }))}
              />
            </div>
          ) : null}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {wb.draftMode === 'managed' && (wb.activeCoreSpec?.fields.length ?? 0) > 0 ? (
            <Button
              variant="ghost"
              size="sm"
              aria-expanded={wb.showDriverFields}
              onClick={() => wb.setShowDriverFields((prev) => !prev)}
            >
              {wb.showDriverFields
                ? t('nodes.workbench.coreFieldsHide')
                : t('nodes.workbench.coreFieldsShow', { count: wb.activeCoreSpec?.fields.length ?? 0 })}
            </Button>
          ) : null}

          <Tabs<WorkbenchViewTab>
            aria-label={t('nodes.configViews.ariaLabel')}
            value={wb.activeView}
            onValueChange={wb.setActiveView}
            items={viewTabs}
          />
        </div>
      </div>

      {/* Warning & Validation Banners */}
      <NodeConfigBanners
        hasRemoteUpdate={wb.dirtyGuard.hasRemoteUpdate}
        onReloadLatest={wb.handleReloadLatest}
        revealSecrets={wb.revealSecrets}
        actionAlert={wb.actionAlert}
        retrySyncPending={wb.retrySyncPending}
        onRetrySync={wb.runRetrySync}
        templateOverBudget={wb.templateOverBudget}
        bodyOverBudget={wb.bodyOverBudget}
        templateBytes={wb.templateBytes}
        maxTemplateBytes={wb.maxTemplateBytes}
        totalBodyBytes={wb.totalBodyBytes}
        maxBodyBytes={wb.maxBodyBytes}
        objectFieldErrors={wb.objectFieldErrors}
        integerFieldErrors={wb.integerFieldErrors}
        hasRedactedTemplateLock={wb.hasRedactedTemplateLock}
        snapshotHasMaskedCustomTemplate={wb.snapshotHasMaskedCustomTemplate}
        isTemplateEmpty={wb.isTemplateEmpty}
        draftMode={wb.draftMode}
      />

      {/* Collapsible Dynamic Core Driver Fields (strict CoreSpec.fields validation) */}
      {wb.showDriverFields && wb.activeCoreSpec ? (
        <GenericCoreFieldsSection
          coreSpec={wb.activeCoreSpec}
          coreConfig={wb.draftCoreConfig}
          activeRawObjects={wb.activeRawObjects}
          activeRawArrays={wb.activeRawArrays}
          activeRawIntegers={wb.activeRawIntegers}
          objectFieldErrors={wb.objectFieldErrors}
          integerFieldErrors={wb.integerFieldErrors}
          onDriverFieldChange={wb.handleDriverFieldChange}
          onObjectFieldChange={wb.handleObjectFieldChange}
          onStringArrayFieldChange={wb.handleStringArrayFieldChange}
          onIntegerFieldChange={wb.handleIntegerFieldChange}
        />
      ) : null}

      {/* Main Workbench Card */}
      <div className="waygate-card overflow-hidden rounded-lg border border-line-hairline bg-surface">
        {/* Hash Parity & Secrets Header Strip */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line-hairline bg-elevated px-4 py-3">
          <div className="flex flex-wrap items-center gap-3">
            <span className="type-meta text-fg-secondary">{t('nodes.workbench.hashParity')}</span>
            <span translate="no" className="type-mono-sm text-warn">
              {wb.candidateHash ? wb.candidateHash.slice(0, 8) : '—'}{' '}
              {wb.candidateHash && wb.deployedHash && wb.candidateHash === wb.deployedHash ? '=' : '≠'}{' '}
              {wb.deployedHash ? wb.deployedHash.slice(0, 8) : '—'}
            </span>
            <StatusBadge variant={syncVariant} label={statusLabel(syncVariant)} size="sm" />
            {wb.validationResult
              ? (() => {
                  const validationOk = wb.validationResult.valid && wb.validationResult.agent_valid !== false;
                  const validationLabel = wb.validationResult.agent_checked
                    ? validationOk
                      ? t('nodes.workbench.agentDryRunChecked')
                      : t('nodes.workbench.agentDryRunFailed')
                    : validationOk
                      ? t('nodes.workbench.controlPlaneChecked')
                      : t('nodes.workbench.controlPlaneFailed');
                  return (
                    <StatusBadge tone={validationOk ? 'ok' : 'crit'} label={validationLabel} size="sm" />
                  );
                })()
              : null}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="secondary"
              size="sm"
              leftIcon={wb.revealSecrets ? <EyeOff size={14} /> : <EyeOpen size={14} />}
              aria-pressed={wb.revealSecrets}
              onClick={wb.handleToggleRevealSecrets}
            >
              {wb.revealSecrets ? t('nodes.workbench.maskSecrets') : t('nodes.workbench.revealSecrets')}
            </Button>
            <Button
              variant="ghost"
              size="sm"
              leftIcon={<Copy size={14} />}
              onClick={() => void wb.handleCopyCandidate()}
            >
              {t('nodes.workbench.copy')}
            </Button>
          </div>
        </div>

        {/* Single-Level View Panel: Form | JSON | Diff */}
        {wb.activeView === 'form' ? (
          <NodeCoreForm
            nodeId={nodeId}
            node={node}
            coreType={wb.draftCoreType}
            coreConfig={wb.draftCoreConfig}
            coreSpec={wb.activeCoreSpec}
            chains={chains}
            nodes={nodes}
            candidateText={wb.candidateText}
            configFormat={wb.configFormat}
            renderedFilename={wb.renderedFilename}
            secretsMasked={wb.secretsMasked}
            hasJsonError={Boolean(wb.editorJsonError)}
            generatedKeypair={wb.generatedKeypair}
            keygenPending={wb.keygenPending}
            applyKeysPending={wb.applyKeysPending}
            onGenerateKeypair={wb.generateRealityKeypair}
            onApplyKeys={wb.applyRealityKeys}
            onChangeConfig={wb.replaceDraftCoreConfig}
            onCopyPreview={() => void wb.handleCopyCandidate()}
            activeRawObjects={wb.activeRawObjects}
            activeRawArrays={wb.activeRawArrays}
            activeRawIntegers={wb.activeRawIntegers}
            objectFieldErrors={wb.objectFieldErrors}
            integerFieldErrors={wb.integerFieldErrors}
            onDriverFieldChange={wb.handleDriverFieldChange}
            onObjectFieldChange={wb.handleObjectFieldChange}
            onStringArrayFieldChange={wb.handleStringArrayFieldChange}
            onIntegerFieldChange={wb.handleIntegerFieldChange}
          />
        ) : wb.activeView === 'json' ? (
          <NodeCoreJsonEditor
            configMode={wb.draftMode}
            isJson={wb.isJsonEditor}
            configFormat={wb.configFormat}
            renderedFilename={wb.renderedFilename}
            editorText={wb.draftMode === 'managed' ? wb.effectiveManagedJsonText : wb.draftTemplate}
            jsonError={wb.editorJsonError}
            candidateText={wb.candidateText}
            secretsMasked={wb.secretsMasked}
            revealSecrets={wb.revealSecrets}
            templateBytes={wb.templateBytes}
            maxTemplateBytes={wb.maxTemplateBytes}
            templateOverBudget={wb.templateOverBudget}
            isTemplateEmpty={wb.isTemplateEmpty}
            onEditorTextChange={wb.handleEditorTextChange}
            onFormatJson={wb.handleFormatJson}
            onLoadFromRendered={wb.handleLoadFromRendered}
            onCopy={() => void wb.handleCopyCandidate()}
            onToggleRevealSecrets={wb.handleToggleRevealSecrets}
          />
        ) : (
          <NodeConfigDiffView
            agentAddr={agentAddr}
            configFormat={wb.configFormat}
            candidateText={wb.candidateText}
            deployedText={wb.deployedText}
            candidateHash={wb.candidateHash}
            deployedHash={wb.deployedHash}
            secretsMasked={wb.secretsMasked}
            deployedFetchError={wb.snapshot?.deployed_fetch_error}
            diffLines={wb.diffLines}
            sideBySideRows={wb.sideBySideRows}
          />
        )}

        {/* Action Footer */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-line-hairline bg-elevated px-4 py-3">
          <div className="flex flex-wrap items-center gap-3">
            <span className={cn('type-mono-sm', wb.anyOverBudget ? 'text-crit' : 'text-ok')}>
              {t('nodes.workbench.payloadLabel', {
                budget:
                  wb.draftMode === 'managed'
                    ? formatByteBudget(wb.totalBodyBytes, wb.maxBodyBytes)
                    : formatByteBudget(wb.templateBytes, wb.maxTemplateBytes),
              })}
            </span>
            {wb.isDirty ? (
              <Pill size="sm" className="mono border-transparent bg-warn-tint text-warn">
                {t('nodes.workbench.unsavedDraft')}
              </Pill>
            ) : null}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="ghost"
              size="sm"
              leftIcon={<Rollback size={14} />}
              title={t('nodes.workbench.resetToManagedTooltip')}
              disabled={wb.draftMode === 'managed' && !wb.snapshot?.config_template}
              onClick={() => wb.setResetConfirmOpen(true)}
            >
              {t('nodes.workbench.resetToManaged')}
            </Button>
            <Button
              variant="secondary"
              size="sm"
              title={t('nodes.workbench.previewTooltip')}
              disabled={wb.actionsDisabled}
              loading={wb.previewPending}
              onClick={wb.runPreview}
            >
              {t('nodes.workbench.preview')}
            </Button>
            <Button
              variant="secondary"
              size="sm"
              title={t('nodes.workbench.validateDryRunTooltip')}
              disabled={wb.actionsDisabled}
              loading={wb.validatePending}
              onClick={wb.runValidate}
            >
              {t('nodes.workbench.validateDryRun')}
            </Button>
            <Button
              variant="secondary"
              size="sm"
              title={t('nodes.workbench.saveOnlyTooltip')}
              disabled={wb.actionsDisabled}
              loading={wb.savePending}
              onClick={() => wb.runSave(false)}
            >
              {t('nodes.workbench.saveOnly')}
            </Button>
            <Button
              variant="primary"
              size="sm"
              leftIcon={<StatusOk size={14} />}
              title={t('nodes.workbench.saveAndApplyTooltip')}
              disabled={wb.actionsDisabled}
              loading={wb.savePending}
              onClick={() => wb.runSave(true)}
            >
              {t('nodes.workbench.saveAndApply')}
            </Button>
          </div>
        </div>
      </div>

      <ConfirmDialog
        open={wb.resetConfirmOpen}
        onOpenChange={wb.setResetConfirmOpen}
        variant="destructive"
        title={t('nodes.workbench.resetDialogTitle')}
        description={t('nodes.workbench.resetDialogDescription')}
        confirmLabel={t('nodes.workbench.resetConfirm')}
        loading={wb.resetPending}
        onConfirm={wb.runReset}
      />
    </div>
  );
}
