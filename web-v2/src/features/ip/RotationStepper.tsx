import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ipApi } from '../../api/queries';
import type { IPRotationDTO, IPRotationState } from '../../api/types';
import { Chevron, Rollback, StatusCrit, StatusOk, StatusWarn } from '../../components/icons';
import {
  BentoDrillButton,
  Button,
  ConfirmDialog,
  InlineAlertBanner,
  StatusBadge,
  useToast,
} from '../../components/ui';
import type { StatusVariant } from '../../components/ui';
import { cn } from '../../lib/cn';
import { ROLLBACK_ALLOWED_STATES, extractApiError, formatUtcTimestamp } from './ipUtils';

export interface RotationStepperProps {
  rotation: IPRotationDTO;
  onMutated?: () => void;
}

type StepVisualStatus = 'completed' | 'current' | 'upcoming' | 'failed' | 'rolled_back';

interface StepSpec {
  number: number;
  label: string;
  caption: string;
  status: StepVisualStatus;
}

function buildSteps(state: IPRotationState): StepSpec[] {
  const base = [
    { number: 1, label: 'Plan', caption: 'Allocate / Target' },
    { number: 2, label: 'Gate', caption: 'Pre-cutover check' },
    { number: 3, label: 'Cutover', caption: 'Apply IP & DNS' },
    { number: 4, label: 'Verify', caption: 'Probe new IP' },
    { number: 5, label: 'Complete', caption: 'Clean & done' },
  ];

  const statusFor = (num: number): StepVisualStatus => {
    switch (state) {
      case 'planned':
        if (num === 1) return 'completed';
        if (num === 2) return 'current';
        return 'upcoming';
      case 'gated':
        if (num <= 2) return 'completed';
        if (num === 3) return 'current';
        return 'upcoming';
      case 'cutting_over':
        if (num <= 2) return 'completed';
        if (num === 3) return 'current';
        return 'upcoming';
      case 'verifying':
        if (num <= 3) return 'completed';
        if (num === 4) return 'current';
        return 'upcoming';
      case 'completed':
        return 'completed';
      case 'failed':
        if (num <= 3) return 'completed';
        if (num === 4) return 'failed';
        return 'upcoming';
      case 'rolling_back':
      case 'rolled_back':
        if (num <= 3) return 'completed';
        if (num === 4) return 'rolled_back';
        return 'upcoming';
    }
  };

  return base.map((item) => ({
    ...item,
    status: statusFor(item.number),
  }));
}

function stepBadgeClasses(status: StepVisualStatus): string {
  switch (status) {
    case 'completed':
      return 'border-[#34D399]/60 bg-[#102C26] text-[#34D399]';
    case 'current':
      return 'waygate-cta-primary border-white/85 text-white ring-2 ring-white/40';
    case 'upcoming':
      return 'border-[#626780] bg-[#171721] text-[#A0A4B8]';
    case 'failed':
      return 'border-[#F87171]/60 bg-[#311B22] text-[#F87171]';
    case 'rolled_back':
      return 'border-[#FBBF24]/60 bg-[#2D2514] text-[#FBBF24]';
  }
}

function stepCardClasses(status: StepVisualStatus): string {
  switch (status) {
    case 'completed':
      return 'border-[#34D399]/30 bg-[#0D0D14]';
    case 'current':
      return 'border-[#9D86FF]/60 bg-[#18123A]';
    case 'upcoming':
      return 'border-white/8 bg-[#0D0D14] opacity-80';
    case 'failed':
      return 'border-[#F87171]/45 bg-[#311B22]/55';
    case 'rolled_back':
      return 'border-[#FBBF24]/45 bg-[#2D2514]/55';
  }
}

function rotationBadgeVariant(state: IPRotationState): StatusVariant {
  return state;
}

export function RotationStepper({ rotation, onMutated }: RotationStepperProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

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
    void queryClient.invalidateQueries({ queryKey: ['ip', 'rotations'] });
    onMutated?.();
  };

  const gateMutation = useMutation({
    mutationFn: () => ipApi.gateRotation(rotation.id),
    onSuccess: (updated) => {
      setActionError(null);
      syncRotations();
      toast({
        severity: 'success',
        title: `Rotation #${updated.id} gated`,
        description: 'Pre-cutover gate checks passed. Ready for Cutover.',
      });
    },
    onError: (err) => {
      // 409 persists error on rotation in planned state — refetch immediately!
      syncRotations();
      const parsed = extractApiError(err);
      setActionError({ code: parsed.code, message: parsed.message });
      toast({ severity: 'error', title: 'Pre-cutover gate failed', description: parsed.message });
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
        title: `Rotation #${updated.id} cutover executed`,
        description: 'New IP and DNS applied. Proceed to Verify.',
      });
    },
    onError: (err) => {
      setCutoverConfirmOpen(false);
      syncRotations();
      const parsed = extractApiError(err);
      setActionError({ code: parsed.code, message: parsed.message });
      toast({ severity: 'error', title: 'Cutover failed', description: parsed.message });
    },
  });

  const verifyMutation = useMutation({
    mutationFn: () => ipApi.verifyRotation(rotation.id),
    onSuccess: (updated) => {
      setActionError(null);
      syncRotations();
      toast({
        severity: 'success',
        title: `Rotation #${updated.id} completed`,
        description: 'New IP verified reachable and cluster reconciled.',
      });
    },
    onError: (err) => {
      // 502 ip_rotation_failed persists error & updates state to failed or rolled_back — refetch!
      syncRotations();
      const parsed = extractApiError(err);
      setActionError({ code: parsed.code, message: parsed.message });
      toast({ severity: 'error', title: 'IP verification failed', description: parsed.message });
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
        title: `Rotation #${updated.id} rolled back`,
        description: 'Original IP addresses and DNS records were restored.',
      });
    },
    onError: (err) => {
      setRollbackConfirmOpen(false);
      syncRotations();
      const parsed = extractApiError(err);
      setActionError({ code: parsed.code, message: parsed.message });
      toast({ severity: 'error', title: 'Rollback failed', description: parsed.message });
    },
  });

  const steps = buildSteps(rotation.state);
  const canRollback = ROLLBACK_ALLOWED_STATES.has(rotation.state);
  const showDisabledGatedRollback = rotation.state === 'gated';
  const isBusy =
    gateMutation.isPending ||
    cutoverMutation.isPending ||
    verifyMutation.isPending ||
    rollbackMutation.isPending;

  const renderStepIcon = (step: StepSpec) => {
    if (step.status === 'completed') return <StatusOk size={14} />;
    if (step.status === 'failed') return <StatusCrit size={14} />;
    if (step.status === 'rolled_back') return <Rollback size={14} />;
    return <span className="type-mono-sm">{step.number}</span>;
  };

  return (
    <section
      aria-label={`IP Rotation #${rotation.id} stepper`}
      className="waygate-card flex flex-col gap-4 rounded-[20px] border border-white/10 bg-[#111118] p-5"
    >
      {/* Header */}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 translate="no" className="type-heading-display text-[#F8FAFC]">
              Rotation #{rotation.id} · {rotation.node_name || `Node #${rotation.node_id}`}
            </h2>
            <StatusBadge variant={rotationBadgeVariant(rotation.state)} />
          </div>
          <span className="type-mono-sm text-[#8B8FA3]">
            Updated {formatUtcTimestamp(rotation.updated_at)}
            {rotation.provider_id ? ` · Provider #${rotation.provider_id}` : ''}
          </span>
        </div>

        <BentoDrillButton
          to={`/nodes/${rotation.node_id}?tab=ip`}
          aria-label={`Inspect ${rotation.node_name || `node ${rotation.node_id}`} IP settings`}
        />
      </div>

      {/* Desktop / Tablet 5-Step Horizontal Stepper */}
      <ol aria-label="Rotation progress steps" className="hidden gap-2 md:grid md:grid-cols-5">
        {steps.map((step) => (
          <li
            key={step.number}
            aria-current={step.status === 'current' ? 'step' : undefined}
            className={cn(
              'flex flex-col gap-2 rounded-[12px] border p-3 transition-[border-color,background-color] duration-150 ease-out',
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
                {renderStepIcon(step)}
              </span>
              <span className="type-table text-[#F8FAFC]">
                {step.number}. {step.label}
              </span>
            </div>
            <span className="type-meta text-[#A0A4B8]">{step.caption}</span>
          </li>
        ))}
      </ol>

      {/* Mobile Vertical 5-Step Stepper */}
      <ol aria-label="Rotation progress timeline" className="flex flex-col gap-2 md:hidden">
        {steps.map((step) => (
          <li
            key={step.number}
            aria-current={step.status === 'current' ? 'step' : undefined}
            className={cn(
              'flex items-center justify-between gap-3 rounded-[12px] border px-3 py-2.5',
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
                {renderStepIcon(step)}
              </span>
              <div className="flex flex-col">
                <span className="type-table text-[#F8FAFC]">
                  {step.number}. {step.label}
                </span>
                <span className="type-meta text-[#A0A4B8]">{step.caption}</span>
              </div>
            </div>
            <span className="type-mono-sm capitalize text-[#A0A4B8]">{step.status.replace('_', ' ')}</span>
          </li>
        ))}
      </ol>

      {/* IP Diff Well */}
      <div
        className="flex flex-col gap-2.5 rounded-[12px] border border-white/8 bg-[#0D0D14] p-3.5"
        style={rotation.state === 'verifying' ? { backgroundImage: 'var(--hatch-pattern-teal)' } : undefined}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="type-header text-[#A0A4B8]">IP Transition Diff</span>
          {rotation.state === 'verifying' ? (
            <span className="type-mono-sm text-[#4FD1C5]">Awaiting reachability probe</span>
          ) : null}
        </div>

        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <div className="flex items-center justify-between gap-2 rounded-[8px] border border-white/6 bg-[#111118]/90 px-3 py-2">
            <span className="type-meta text-[#8B8FA3]">IPv4</span>
            <span translate="no" className="type-mono-sm num text-[#F8FAFC]">
              {rotation.old_ipv4 || '—'} <span className="text-[#626780]">→</span>{' '}
              <span className={rotation.new_ipv4 ? 'text-[#4FD1C5]' : 'text-[#8B8FA3]'}>
                {rotation.new_ipv4 || '—'}
              </span>
            </span>
          </div>
          <div className="flex items-center justify-between gap-2 rounded-[8px] border border-white/6 bg-[#111118]/90 px-3 py-2">
            <span className="type-meta text-[#8B8FA3]">IPv6</span>
            <span translate="no" className="type-mono-sm num text-[#F8FAFC]">
              {rotation.old_ipv6 || '—'} <span className="text-[#626780]">→</span>{' '}
              <span className={rotation.new_ipv6 ? 'text-[#4FD1C5]' : 'text-[#8B8FA3]'}>
                {rotation.new_ipv6 || '—'}
              </span>
            </span>
          </div>
        </div>
      </div>

      {/* Persisted Error or Immediate Action Error */}
      {rotation.error ? (
        <InlineAlertBanner severity="error" code="rotation_error" message={rotation.error} />
      ) : null}
      {actionError && actionError.message !== rotation.error ? (
        <InlineAlertBanner severity="error" code={actionError.code} message={actionError.message} />
      ) : null}

      {/* Collapsible Plan & Rollback JSON Snapshot */}
      <div>
        <button
          type="button"
          aria-expanded={jsonExpanded}
          onClick={() => setJsonExpanded((prev) => !prev)}
          className="inline-flex items-center gap-1.5 text-[0.75rem] font-medium text-[#A0A4B8] hover:text-[#F8FAFC]"
        >
          <Chevron size={14} direction={jsonExpanded ? 'down' : 'right'} />
          <span>{jsonExpanded ? 'Hide Plan & Rollback JSON' : 'Inspect Plan & Rollback JSON'}</span>
        </button>

        {jsonExpanded ? (
          <div className="mt-2 grid grid-cols-1 gap-3 lg:grid-cols-2">
            <div className="flex flex-col gap-1">
              <span className="type-header text-[#A0A4B8]">Plan Snapshot</span>
              <pre
                translate="no"
                className="type-mono max-h-60 overflow-auto rounded-[12px] border border-white/8 bg-[#0D0D14] p-3 text-[#A5B4FC]"
              >
                <code>{JSON.stringify(rotation.plan ?? {}, null, 2)}</code>
              </pre>
            </div>
            <div className="flex flex-col gap-1">
              <span className="type-header text-[#A0A4B8]">Rollback Snapshot</span>
              <pre
                translate="no"
                className="type-mono max-h-60 overflow-auto rounded-[12px] border border-white/8 bg-[#0D0D14] p-3 text-[#FCD34D]"
              >
                <code>{JSON.stringify(rotation.rollback ?? {}, null, 2)}</code>
              </pre>
            </div>
          </div>
        ) : null}
      </div>

      {/* Action Guard Bar (sticky at bottom on mobile, inline on desktop) */}
      <div className="sticky bottom-2 z-20 flex flex-col gap-2 rounded-[16px] border border-white/10 bg-[#171721]/95 p-3 backdrop-blur-sm md:static md:flex-row md:items-center md:justify-between md:border-white/6 md:bg-[#0D0D14] md:p-3">
        <div className="flex flex-wrap items-center gap-2">
          {canRollback ? (
            <Button
              variant="danger"
              leftIcon={<Rollback size={14} />}
              disabled={isBusy}
              loading={rollbackMutation.isPending}
              onClick={() => setRollbackConfirmOpen(true)}
            >
              Rollback Rotation
            </Button>
          ) : showDisabledGatedRollback ? (
            <div className="flex flex-wrap items-center gap-2">
              <Button
                variant="danger"
                leftIcon={<Rollback size={14} />}
                disabled
                title="Rollback becomes available once Cutover starts (nothing mutated yet in Gated)"
              >
                Rollback Rotation
              </Button>
              <span className="type-meta inline-flex items-center gap-1 text-[#A0A4B8]">
                <StatusWarn size={13} className="shrink-0 text-[#FBBF24]" />
                <span>Rollback becomes available once Cutover starts (nothing mutated yet in Gated)</span>
              </span>
            </div>
          ) : (
            <span className="type-meta text-[#8B8FA3]">
              {rotation.state === 'completed'
                ? 'Rotation verified and completed.'
                : rotation.state === 'rolled_back'
                  ? 'Rotation rolled back to original IP configuration.'
                  : 'Run Pre-Cutover Gate to validate targets before live cutover.'}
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
              Run Pre-Cutover Gate
            </Button>
          ) : null}

          {rotation.state === 'gated' || rotation.state === 'cutting_over' ? (
            <Button
              variant="primary"
              disabled={isBusy}
              loading={cutoverMutation.isPending}
              onClick={() => setCutoverConfirmOpen(true)}
            >
              Execute Cutover
            </Button>
          ) : null}

          {rotation.state === 'verifying' ? (
            <Button
              variant="primary"
              disabled={isBusy}
              loading={verifyMutation.isPending}
              onClick={() => verifyMutation.mutate()}
            >
              Verify New IP & Complete
            </Button>
          ) : null}
        </div>
      </div>

      {/* Confirm Cutover */}
      <ConfirmDialog
        open={cutoverConfirmOpen}
        onOpenChange={setCutoverConfirmOpen}
        variant="destructive"
        title={`Execute Cutover on Rotation #${rotation.id}?`}
        description="This allocates/assigns the target IP on the node provider, updates DNS records, reconfigures the node, and reconciles dependent chains."
        confirmLabel="Execute Cutover"
        loading={cutoverMutation.isPending}
        onConfirm={() => cutoverMutation.mutate()}
      />

      {/* Confirm Rollback */}
      <ConfirmDialog
        open={rollbackConfirmOpen}
        onOpenChange={setRollbackConfirmOpen}
        variant="destructive"
        title={`Rollback Rotation #${rotation.id}?`}
        description="This restores the previous IPv4/IPv6 addresses, reverts DNS records, reconciles affected cluster nodes, and releases newly allocated IPs."
        confirmLabel="Confirm Rollback"
        loading={rollbackMutation.isPending}
        onConfirm={() => rollbackMutation.mutate()}
      />
    </section>
  );
}
