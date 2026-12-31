import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  CodeIcon,
  Copy,
  EyeOff,
  EyeOpen,
  InlineAlertBanner,
  Pill,
  Rollback,
  SegmentedControl,
  Skeleton,
  StatusCrit,
  StatusOk,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useNodeConfigWorkbench } from '../../hooks/useNodeConfigWorkbench';
import { formatByteBudget } from '../../model/configSyntax';
import type { CoreQuickPresetId } from '../../model/coreQuickPresets';
import { NodeConfigBanners } from './NodeConfigBanners';
import { NodeConfigWorkbenchDialogs } from './NodeConfigWorkbenchDialogs';
import { NodeCoreForm } from './NodeCoreForm';
import { NodeCoreJsonEditor } from './NodeCoreJsonEditor';

export interface NodeConfigWorkbenchProps {
  nodeId: number;
  agentAddr: string;
  node?: Schemas['NodeDTO'];
  dnsProvider?: Pick<Schemas['ProviderDTO'], 'id' | 'name' | 'kind'>;
  chains?: readonly Schemas['ChainDTO'][];
  nodes?: readonly Schemas['NodeDTO'][];
  initialDriver?: 'xray' | 'haproxy' | 'singbox';
  initialMode?: 'managed' | 'raw';
  initialPreset?: CoreQuickPresetId;
  onDirtyChange?: (dirty: boolean) => void;
  onSaveSuccess?: (applied: boolean) => void;
}

export function NodeConfigWorkbench({
  nodeId,
  agentAddr,
  node,
  dnsProvider,
  chains,
  nodes,
  initialDriver,
  initialMode,
  initialPreset,
  onDirtyChange,
  onSaveSuccess,
}: NodeConfigWorkbenchProps) {
  const { t, lang } = useI18n();

  const wb = useNodeConfigWorkbench({
    nodeId,
    node,
    dnsProvider,
    initialDriver,
    initialMode,
    initialPreset,
    onDirtyChange,
    onSaveSuccess,
  });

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

  const showLegacyTemplate = wb.snapshot?.config_mode === 'template' || wb.draftMode === 'template';
  const modeOptions: Array<{ value: Schemas['NodeConfigMode']; label: string }> = [
    { value: 'managed', label: t('nodes.configModes.managed') },
    ...(showLegacyTemplate ? [{ value: 'template' as const, label: t('nodes.configModes.template') }] : []),
    { value: 'raw', label: t('nodes.configModes.raw') },
  ];

  const activeBytes = wb.draftMode === 'managed' ? wb.totalBodyBytes : wb.templateBytes;
  const maxBytes = wb.draftMode === 'managed' ? wb.maxBodyBytes : wb.maxTemplateBytes;
  const showBudgetIndicator = wb.anyOverBudget || activeBytes > maxBytes * 0.75;
  const canResetToBuilder =
    !wb.isInitialSetup && (wb.draftMode !== 'managed' || Boolean(wb.snapshot?.config_template));
  const isRawLikeMode = wb.draftMode !== 'managed';
  const hasInvalidJson = wb.isJsonEditor && (Boolean(wb.editorJsonError) || wb.isTemplateEmpty);
  const diffLabel =
    wb.diffCounts.total > 0
      ? t('nodes.configViews.diffWithCount', { count: wb.diffCounts.total })
      : t('nodes.configViews.diff');

  return (
    <div className="flex flex-col gap-4">
      <NodeConfigBanners
        hasRemoteUpdate={wb.dirtyGuard.hasRemoteUpdate}
        onReloadLatest={wb.handleReloadLatest}
      />

      <div className="waygate-card overflow-x-clip rounded-lg border border-line-hairline bg-surface">
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-t-lg border-b border-line-divider bg-elevated/45 px-5">
          <SegmentedControl<Schemas['NodeConfigMode']>
            variant="underline"
            aria-label={t('nodes.configModes.ariaLabel')}
            value={wb.draftMode}
            onValueChange={wb.setDraftMode}
            options={modeOptions}
          />

          <div className="flex flex-wrap items-center gap-2 py-1.5">
            {isRawLikeMode ? (
              <>
                {wb.isJsonEditor ? (
                  <span
                    data-testid="node-core-json-status"
                    role="img"
                    aria-label={
                      hasInvalidJson
                        ? (wb.editorJsonError ?? t('nodes.workbench.invalidJson'))
                        : t('nodes.workbench.validJson')
                    }
                    title={
                      hasInvalidJson
                        ? (wb.editorJsonError ?? t('nodes.workbench.invalidJson'))
                        : t('nodes.workbench.validJson')
                    }
                    className={cn('inline-flex items-center', hasInvalidJson ? 'text-crit' : 'text-ok')}
                  >
                    {hasInvalidJson ? <StatusCrit size={16} /> : <StatusOk size={16} />}
                  </span>
                ) : null}

                {showBudgetIndicator ? (
                  <span className={cn('type-mono-sm', wb.templateOverBudget ? 'text-crit' : 'text-warn')}>
                    {formatByteBudget(wb.templateBytes, wb.maxTemplateBytes, lang)}
                  </span>
                ) : null}

                {wb.isJsonEditor ? (
                  <Button variant="secondary" size="sm" onClick={wb.handleFormatJson}>
                    {t('nodes.workbench.formatShort')}
                  </Button>
                ) : null}

                {wb.hasRedactedTemplateLock || wb.revealSecrets ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    leftIcon={wb.revealSecrets ? <EyeOff size={13} /> : <EyeOpen size={13} />}
                    aria-pressed={wb.revealSecrets}
                    onClick={wb.handleToggleRevealSecrets}
                  >
                    {wb.revealSecrets ? t('nodes.workbench.maskSecrets') : t('nodes.workbench.revealSecrets')}
                  </Button>
                ) : null}

                <Button
                  variant="ghost"
                  size="sm"
                  leftIcon={<Copy size={13} />}
                  onClick={() => void wb.handleCopyEditor()}
                >
                  {t('nodes.workbench.copy')}
                </Button>
              </>
            ) : wb.isDirty && !wb.isInitialSetup ? (
              <Pill size="sm" className="mono border-transparent bg-warn-tint text-warn">
                {t('nodes.workbench.unsavedDraft')}
              </Pill>
            ) : null}
          </div>
        </div>

        {wb.draftMode === 'managed' ? (
          <NodeCoreForm
            node={node}
            dnsProvider={wb.dnsProvider}
            dnsZones={wb.dnsZones}
            dnsZonesError={wb.dnsZonesError}
            nodes={nodes}
            chains={chains}
            coreType={wb.draftCoreType}
            coreConfig={wb.draftCoreConfig}
            savedCoreConfig={wb.snapshot?.core_config}
            coreSpec={wb.activeCoreSpec}
            hasJsonError={Boolean(wb.editorJsonError)}
            realityPublicKey={wb.generatedPublicKey ?? node?.reality_public_key}
            keygenPending={wb.keygenPending}
            onGenerateKeypair={wb.generateRealityKeypair}
            onChangeConfig={wb.replaceDraftCoreConfig}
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
        ) : (
          <NodeCoreJsonEditor
            configMode={wb.draftMode}
            configFormat={wb.configFormat}
            isJson={wb.isJsonEditor}
            editorText={wb.draftTemplate}
            jsonError={wb.editorJsonError}
            templateOverBudget={wb.templateOverBudget}
            isTemplateEmpty={wb.isTemplateEmpty}
            onEditorTextChange={wb.handleEditorTextChange}
          />
        )}

        <div
          data-testid={wb.isDirty && !wb.isInitialSetup ? 'sticky-save-bar' : undefined}
          className={cn(
            'flex flex-wrap items-center justify-between gap-3 rounded-b-lg border-t border-line-divider px-5 py-3',
            wb.isDirty && !wb.isInitialSetup
              ? 'sticky bottom-[calc(3.9375rem+max(6px,env(safe-area-inset-bottom)))] z-20 border-warn/40 bg-elevated/95 shadow-overlay backdrop-blur-md lg:bottom-0'
              : 'bg-elevated/45',
          )}
        >
          <div className="flex flex-wrap items-center gap-2.5">
            {wb.isInitialSetup ? (
              <Pill size="sm" className="mono border-transparent bg-info-tint text-info">
                {t('nodes.coreTab.newCoreSetupBadge')}
              </Pill>
            ) : null}
            {!isRawLikeMode && showBudgetIndicator ? (
              <span className={cn('type-mono-sm', wb.anyOverBudget ? 'text-crit' : 'text-warn')}>
                {formatByteBudget(activeBytes, maxBytes, lang)}
              </span>
            ) : null}
            {canResetToBuilder ? (
              <Button
                variant="ghost"
                size="sm"
                leftIcon={<Rollback size={14} />}
                title={t('nodes.workbench.resetToManagedTooltip')}
                onClick={() => wb.setResetConfirmOpen(true)}
              >
                {t('nodes.coreTab.resetToDefaults')}
              </Button>
            ) : null}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {wb.draftMode !== 'raw' ? (
              <Button
                variant="secondary"
                size="sm"
                leftIcon={<CodeIcon size={14} />}
                data-testid="workbench-preview-btn"
                title={t('nodes.workbench.previewTooltip')}
                loading={wb.previewPending && wb.previewOpen}
                onClick={wb.openPreview}
              >
                {t('nodes.workbench.preview')}
              </Button>
            ) : null}
            <Button
              variant="secondary"
              size="sm"
              title={t('nodes.workbench.validateDryRunTooltip')}
              loading={wb.validatePending}
              onClick={wb.runValidate}
            >
              {t('nodes.workbench.validateDryRun')}
            </Button>
            {!wb.isInitialSetup ? (
              <Button variant="secondary" size="sm" data-testid="workbench-diff-btn" onClick={wb.openDiff}>
                {diffLabel}
              </Button>
            ) : null}
            {wb.isInitialSetup ? (
              <Button
                variant="primary"
                size="sm"
                leftIcon={<StatusOk size={14} />}
                title={t('nodes.workbench.saveAndApplyTooltip')}
                loading={wb.savePending}
                onClick={() => wb.requestSave(true)}
              >
                {t('nodes.coreTab.activateAndApply')}
              </Button>
            ) : (
              <>
                <Button
                  variant="secondary"
                  size="sm"
                  data-testid="workbench-save-btn"
                  title={t('nodes.workbench.saveOnlyTooltip')}
                  loading={wb.savePending && wb.savingApplyMode === false}
                  disabled={wb.savePending}
                  onClick={() => wb.requestSave(false)}
                >
                  {t('nodes.workbench.saveOnly')}
                </Button>
                <Button
                  variant="primary"
                  size="sm"
                  leftIcon={<StatusOk size={14} />}
                  data-testid="workbench-save-apply-btn"
                  title={t('nodes.workbench.saveAndApplyTooltip')}
                  loading={wb.savePending && wb.savingApplyMode === true}
                  disabled={wb.savePending}
                  onClick={() => wb.requestSave(true)}
                >
                  {t('nodes.workbench.saveAndApply')}
                </Button>
              </>
            )}
          </div>
        </div>
      </div>

      <NodeConfigWorkbenchDialogs
        nodeId={nodeId}
        nodeName={node?.name}
        agentAddr={agentAddr}
        savedCoreType={wb.savedCoreType}
        draftCoreType={wb.draftCoreType}
        configFormat={wb.configFormat}
        renderedFilename={wb.renderedFilename}
        candidateText={wb.candidateText}
        deployedText={wb.deployedText}
        candidateHash={wb.candidateHash}
        deployedHash={wb.deployedHash}
        deployedFetchError={wb.snapshot?.deployed_fetch_error}
        diffLines={wb.diffLines}
        sideBySideRows={wb.sideBySideRows}
        secretsMasked={wb.secretsMasked}
        revealSecrets={wb.revealSecrets}
        diffOpen={wb.diffOpen}
        previewOpen={wb.previewOpen}
        previewPending={wb.previewPending}
        subscriptionPreviews={wb.subscriptionPreviews}
        pendingCoreSwitchApply={wb.pendingCoreSwitchApply}
        resetConfirmOpen={wb.resetConfirmOpen}
        savePending={wb.savePending}
        resetPending={wb.resetPending}
        onDiffOpenChange={wb.setDiffOpen}
        onPreviewOpenChange={wb.setPreviewOpen}
        onCopyPreview={(text, isConfig) => void wb.handleCopyPreview(text, isConfig)}
        onToggleRevealSecrets={wb.handleToggleRevealSecrets}
        onCloseCoreSwitch={() => wb.setPendingCoreSwitchApply(null)}
        onConfirmCoreSwitch={wb.confirmCoreSwitchSave}
        onResetConfirmOpenChange={wb.setResetConfirmOpen}
        onConfirmReset={wb.runReset}
      />
    </div>
  );
}
