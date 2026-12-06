import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import type { IPRotationDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { formatUtcTimestamp } from '@/common/format';
import {
  BentoDrillButton,
  Button,
  ConfirmDialog,
  InlineAlertBanner,
  Rollback,
  StatusBadge,
  StatusCrit,
  StatusOk,
  StatusWarn,
  useToast,
} from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import { ipApi, ipKeys } from '../api/ip.queries';
import { ROLLBACK_ALLOWED_STATES, buildRotationStepStates, extractIpApiError } from '../model/ipUtils';
import type { RotationStepStatus } from '../model/ipUtils';
import { RotationDiffSection } from './RotationDiffSection';

export interface RotationStepperProps {
  rotation: IPRotationDTO;
  onMutated?: () => void;
  showNodeLink?: boolean;
}

function stepBadgeClasses(status: RotationStepStatus): string {
  switch (status) {
    case 'completed':
      return 'border-ok/60 bg-ok-tint text-ok';
    case 'current':
      return 'waygate-cta-primary border-white/85 text-btn-primary-text ring-2 ring-white/40';
    case 'upcoming':
      return 'border-line-control bg-elevated text-fg-secondary';
    case 'failed':
      return 'border-crit/60 bg-crit-tint text-crit';
    case 'rolled_back':
      return 'border-warn/60 bg-warn-tint text-warn';
  }
}

function stepCardClasses(status: RotationStepStatus): string {
  switch (status) {
    case 'completed':
      return 'border-ok/30 bg-input';
    case 'current':
      return 'border-accent-signal/60 bg-violet-tint';
    case 'upcoming':
      return 'border-line-hairline bg-input opacity-80';
    case 'failed':
      return 'border-crit/45 bg-crit-tint';
    case 'rolled_back':
      return 'border-warn/45 bg-warn-tint';
  }
}

export function RotationStepper({ rotation, onMutated, showNodeLink = true }: RotationStepperProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const statusLabel = useStatusLabel();

  const [prevRotationId, setPrevRotationId] = useState(rotation.id);
  const [cutoverConfirmOpen, setCutoverConfirmOpen] = useState(false);
  const [rollbackConfirmOpen, setRollbackConfirmOpen] = useState(false);
  const [jsonExpanded, setJsonExpanded] = useState(false);
  const [actionError, setActionError] = useState<{ code?: string; message: string } | null>(null);

  if (rotation.id !== prevRotationId) {
    setPrevRotationId(rotation.id);
    setCutoverConfirmOpen(false);
    setRollbackConfirmOpen(false);
    setJsonExpanded(false);
    setActionError(null);
  }

  const syncRotations = () => {
    void queryClient.invalidateQueries({ queryKey: ipKeys.all() });
    onMutated?.();
  };

  const gateMutation = useMutation({
    mutationFn: () => ipApi.gateRotation(rotation.id),
    onSuccess: (updated) => {
      setActionError(null);
      syncRotations();
      toast({
        severity: 'success',
        title: t('ip.stepper.toastGatedTitle', { id: updated.id }),
        description: t('ip.stepper.toastGatedDesc'),
      });
    },
    onError: (err) => {
      syncRotations();
      const parsed = extractIpApiError(err);
      setActionError({ code: parsed.code, message: parsed.message });
      toast({ severity: 'error', title: t('ip.stepper.toastGateFailed'), description: parsed.message });
    },
  });

  const cutoverMutation = useMutation({
    mutationFn: () => ipApi.cutoverRotation(rotation.id),
    onSuccess: (updated) => {
      setActionError(null);
      setCutoverConfirmOpen(false);
      syncRotations();
      toast({
        severity: 'success',
        title: t('ip.stepper.toastCutoverTitle', { id: updated.id }),
        description: t('ip.stepper.toastCutoverDesc'),
      });
    },
    onError: (err) => {
      setCutoverConfirmOpen(false);
      syncRotations();
      const parsed = extractIpApiError(err);
      setActionError({ code: parsed.code, message: parsed.message });
      toast({ severity: 'error', title: t('ip.stepper.toastCutoverFailed'), description: parsed.message });
    },
  });

  const verifyMutation = useMutation({
    mutationFn: () => ipApi.verifyRotation(rotation.id),
    onSuccess: (updated) => {
      setActionError(null);
      syncRotations();
      toast({
        severity: 'success',
        title: t('ip.stepper.toastVerifiedTitle', { id: updated.id }),
        description: t('ip.stepper.toastVerifiedDesc'),
      });
    },
    onError: (err) => {
      syncRotations();
      const parsed = extractIpApiError(err);
      setActionError({ code: parsed.code, message: parsed.message });
      toast({ severity: 'error', title: t('ip.stepper.toastVerifyFailed'), description: parsed.message });
    },
  });

  const rollbackMutation = useMutation({
    mutationFn: () => ipApi.rollbackRotation(rotation.id),
    onSuccess: (updated) => {
      setActionError(null);
      setRollbackConfirmOpen(false);
      syncRotations();
      toast({
        severity: 'warning',
        title: t('ip.stepper.toastRolledBackTitle', { id: updated.id }),
        description: t('ip.stepper.toastRolledBackDesc'),
      });
    },
    onError: (err) => {
      setRollbackConfirmOpen(false);
      syncRotations();
      const parsed = extractIpApiError(err);
      setActionError({ code: parsed.code, message: parsed.message });
      toast({ severity: 'error', title: t('ip.stepper.toastRollbackFailed'), description: parsed.message });
    },
  });

  const stepLabels = [
    { label: t('ip.stepper.stepPlanLabel'), caption: t('ip.stepper.stepPlanCaption') },
    { label: t('ip.stepper.stepGateLabel'), caption: t('ip.stepper.stepGateCaption') },
    { label: t('ip.stepper.stepCutoverLabel'), caption: t('ip.stepper.stepCutoverCaption') },
    { label: t('ip.stepper.stepVerifyLabel'), caption: t('ip.stepper.stepVerifyCaption') },
    { label: t('ip.stepper.stepCompleteLabel'), caption: t('ip.stepper.stepCompleteCaption') },
  ];

  const steps = buildRotationStepStates(rotation.state).map((s, idx) => ({
    ...s,
    label: stepLabels[idx]?.label ?? String(s.number),
    caption: stepLabels[idx]?.caption ?? '',
  }));

  const canRollback = ROLLBACK_ALLOWED_STATES.has(rotation.state);
  const showDisabledGatedRollback = rotation.state === 'gated';
  const isBusy =
    gateMutation.isPending ||
    cutoverMutation.isPending ||
    verifyMutation.isPending ||
    rollbackMutation.isPending;

  const nodeDisplay = rotation.node_name || t('ip.checks.nodeFallback', { id: rotation.node_id });

  const renderStepIcon = (status: RotationStepStatus, num: number) => {
    if (status === 'completed') return <StatusOk size={14} />;
    if (status === 'failed') return <StatusCrit size={14} />;
    if (status === 'rolled_back') return <Rollback size={14} />;
    return <span className="type-mono-sm">{num}</span>;
  };

  return (
    <section
      aria-label={t('ip.stepper.sectionLabel', { id: rotation.id })}
      className="waygate-card flex flex-col gap-4 rounded-xl border border-line-rim bg-surface p-5"
    >
      {/* Header */}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 translate="no" className="type-heading-display text-fg">
              {t('ip.stepper.heading', { id: rotation.id, node: nodeDisplay })}
            </h2>
            <StatusBadge variant={rotation.state} label={statusLabel(rotation.state)} />
          </div>
          <span className="type-mono-sm text-fg-muted">
            {t('ip.stepper.updatedAt', { time: formatUtcTimestamp(rotation.updated_at) })}
            {rotation.provider_id ? t('ip.stepper.providerSuffix', { id: rotation.provider_id }) : ''}
          </span>
        </div>

        {showNodeLink ? (
          <BentoDrillButton
            to={`/nodes/${rotation.node_id}?tab=ip`}
            aria-label={t('ip.stepper.inspectNodeAria', { node: nodeDisplay })}
          />
        ) : null}
      </div>

      {/* Desktop / Tablet 5-Step Horizontal Stepper */}
      <ol aria-label={t('ip.stepper.stepsAriaDesktop')} className="hidden gap-2 md:grid md:grid-cols-5">
        {steps.map((step) => (
          <li
            key={step.number}
            aria-current={step.status === 'current' ? 'step' : undefined}
            className={cn(
              'flex flex-col gap-2 rounded-md border p-3 transition-[border-color,background-color] duration-150 ease-out',
              stepCardClasses(step.status),
            )}
          >
            <div className="flex items-center gap-2">
              <span
                className={cn(
                  'grid size-7 shrink-0 place-items-center rounded-full border font-semibold',
                  stepBadgeClasses(step.status),
                )}
              >
                {renderStepIcon(step.status, step.number)}
              </span>
              <span className="type-table text-fg">
                {step.number}. {step.label}
              </span>
            </div>
            <span className="type-meta text-fg-secondary">{step.caption}</span>
          </li>
        ))}
      </ol>

      {/* Mobile Vertical 5-Step Stepper */}
      <ol aria-label={t('ip.stepper.stepsAriaMobile')} className="flex flex-col gap-2 md:hidden">
        {steps.map((step) => (
          <li
            key={step.number}
            aria-current={step.status === 'current' ? 'step' : undefined}
            className={cn(
              'flex items-center justify-between gap-3 rounded-md border px-3 py-2.5',
              stepCardClasses(step.status),
            )}
          >
            <div className="flex items-center gap-2.5">
              <span
                className={cn(
                  'grid size-7 shrink-0 place-items-center rounded-full border font-semibold',
                  stepBadgeClasses(step.status),
                )}
              >
                {renderStepIcon(step.status, step.number)}
              </span>
              <div className="flex flex-col">
                <span className="type-table text-fg">
                  {step.number}. {step.label}
                </span>
                <span className="type-meta text-fg-secondary">{step.caption}</span>
              </div>
            </div>
            <span className="type-mono-sm capitalize text-fg-secondary">{step.status.replace('_', ' ')}</span>
          </li>
        ))}
      </ol>

      <RotationDiffSection
        rotation={rotation}
        jsonExpanded={jsonExpanded}
        onToggleJson={() => setJsonExpanded((prev) => !prev)}
      />

      {rotation.error ? (
        <InlineAlertBanner severity="error" code="rotation_error" message={rotation.error} />
      ) : null}
      {actionError && actionError.message !== rotation.error ? (
        <InlineAlertBanner severity="error" code={actionError.code} message={actionError.message} />
      ) : null}

      {/* Action Guard Bar */}
      <div className="sticky bottom-2 z-20 flex flex-col gap-2 rounded-lg border border-line-rim bg-elevated/95 p-3 backdrop-blur-sm md:static md:flex-row md:items-center md:justify-between md:border-line-divider md:bg-input md:p-3">
        <div className="flex flex-wrap items-center gap-2">
          {canRollback ? (
            <Button
              variant="danger"
              leftIcon={<Rollback size={14} />}
              disabled={isBusy}
              loading={rollbackMutation.isPending}
              onClick={() => setRollbackConfirmOpen(true)}
            >
              {t('ip.stepper.actionRollback')}
            </Button>
          ) : showDisabledGatedRollback ? (
            <div className="flex flex-wrap items-center gap-2">
              <Button
                variant="danger"
                leftIcon={<Rollback size={14} />}
                disabled
                title={t('ip.stepper.rollbackGatedHint')}
              >
                {t('ip.stepper.actionRollback')}
              </Button>
              <span className="type-meta inline-flex items-center gap-1 text-fg-secondary">
                <StatusWarn size={13} className="shrink-0 text-warn" />
                <span>{t('ip.stepper.rollbackGatedHint')}</span>
              </span>
            </div>
          ) : (
            <span className="type-meta text-fg-muted">
              {rotation.state === 'completed'
                ? t('ip.stepper.statusCompleted')
                : rotation.state === 'rolled_back'
                  ? t('ip.stepper.statusRolledBack')
                  : t('ip.stepper.statusPlanned')}
            </span>
          )}
        </div>

        <div className="flex flex-wrap items-center justify-end gap-2">
          {rotation.state === 'planned' ? (
            <Button
              variant="primary"
              disabled={isBusy}
              loading={gateMutation.isPending}
              onClick={() => gateMutation.mutate()}
            >
              {t('ip.stepper.actionGate')}
            </Button>
          ) : null}

          {rotation.state === 'gated' || rotation.state === 'cutting_over' ? (
            <Button
              variant="primary"
              disabled={isBusy}
              loading={cutoverMutation.isPending}
              onClick={() => setCutoverConfirmOpen(true)}
            >
              {t('ip.stepper.actionCutover')}
            </Button>
          ) : null}

          {rotation.state === 'verifying' ? (
            <Button
              variant="primary"
              disabled={isBusy}
              loading={verifyMutation.isPending}
              onClick={() => verifyMutation.mutate()}
            >
              {t('ip.stepper.actionVerify')}
            </Button>
          ) : null}
        </div>
      </div>

      <ConfirmDialog
        open={cutoverConfirmOpen}
        onOpenChange={setCutoverConfirmOpen}
        variant="destructive"
        title={t('ip.stepper.confirmCutoverTitle', { id: rotation.id })}
        description={t('ip.stepper.confirmCutoverDesc')}
        confirmLabel={t('ip.stepper.confirmCutoverLabel')}
        loading={cutoverMutation.isPending}
        onConfirm={() => cutoverMutation.mutate()}
      />

      <ConfirmDialog
        open={rollbackConfirmOpen}
        onOpenChange={setRollbackConfirmOpen}
        variant="destructive"
        title={t('ip.stepper.confirmRollbackTitle', { id: rotation.id })}
        description={t('ip.stepper.confirmRollbackDesc')}
        confirmLabel={t('ip.stepper.confirmRollbackLabel')}
        loading={rollbackMutation.isPending}
        onConfirm={() => rollbackMutation.mutate()}
      />
    </section>
  );
}
