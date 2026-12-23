import { Button, Probe, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface ChainDetailHeaderActionsProps {
  enabled: boolean;
  isCreate: boolean;
  isDirty: boolean;
  canMutate: boolean;
  hasChain: boolean;
  canSave: boolean;
  isSaving: boolean;
  savingApplyMode: boolean | null;
  isProbing: boolean;
  onRequestBack: () => void;
  onProbe: () => void;
  onSubmitAndApply: () => void;
  onSubmit: () => void;
  onRequestDelete: () => void;
}

export function ChainDetailHeaderActions({
  enabled,
  isCreate,
  isDirty,
  canMutate,
  hasChain,
  canSave,
  isSaving,
  savingApplyMode,
  isProbing,
  onRequestBack,
  onProbe,
  onSubmitAndApply,
  onSubmit,
  onRequestDelete,
}: ChainDetailHeaderActionsProps) {
  const { t } = useI18n();

  return (
    <div className="flex flex-wrap items-center gap-2">
      <StatusBadge
        variant={enabled ? 'active' : 'disabled'}
        label={enabled ? t('common.enabled') : t('common.disabled')}
        size="sm"
      />
      {isDirty ? <StatusBadge variant="warning" label={t('chains.dialogModifiedBadge')} size="sm" /> : null}

      {canMutate && (isCreate || isDirty) ? (
        <Button variant="ghost" size="md" disabled={isSaving} onClick={onRequestBack}>
          {t('common.cancel')}
        </Button>
      ) : null}

      {canMutate && hasChain ? (
        <Button
          variant="secondary"
          size="md"
          loading={isProbing}
          leftIcon={<Probe size={15} />}
          onClick={onProbe}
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
            loading={isSaving && savingApplyMode === true}
            disabled={!canSave || isSaving}
            onClick={onSubmitAndApply}
          >
            {isSaving && savingApplyMode === true ? t('chains.savingBtn') : t('chains.saveAndApply')}
          </Button>

          <Button
            variant="primary"
            size="md"
            data-testid="chain-save-plan-btn"
            loading={isSaving && savingApplyMode === false}
            disabled={!canSave || isSaving}
            onClick={onSubmit}
          >
            {isSaving && savingApplyMode === false ? t('chains.savingBtn') : t('chains.saveToPlan')}
          </Button>
        </>
      ) : null}

      {canMutate && hasChain ? (
        <Button variant="danger-outline" size="md" disabled={isSaving} onClick={onRequestDelete}>
          {t('common.delete')}
        </Button>
      ) : null}
    </div>
  );
}
