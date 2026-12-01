import { useEffect, useMemo, useRef, useState } from 'react';
import type { DragEvent } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Dialog } from 'radix-ui';
import { ApiError } from '../../api/client';
import { chainsApi, queryKeys } from '../../api/queries';
import type { ChainDTO, ChainEgressMode, GatewayDTO, NodeDTO } from '../../api/types';
import { Plus } from '../../components/icons';
import {
  Button,
  CloseButton,
  FormField,
  InlineAlertBanner,
  Select,
  StatusBadge,
  TextInput,
  useToast,
} from '../../components/ui';
import { useDirtyGuard } from '../../hooks/useDirtyGuard';
import { cn } from '../../lib/cn';
import { parseStrictPort } from '../../lib/parsePort';
import type { ChainDraft, ChainHopDraft } from './graphValidation';
import {
  MAX_CHAIN_HOPS,
  analyzeChainDraft,
  buildCreateChainPayload,
  buildPatchChainPayload,
  createEmptyDraft,
  draftFromChain,
  getHopNodeOptions,
  getNodeCoreType,
  isDraftDirty,
} from './graphValidation';
import { HopBuilderRow } from './HopBuilderRow';
import { TransitPatchbay } from './TransitPatchbay';

export interface CreateChainModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  existingChains: ChainDTO[];
  initialChain?: ChainDTO | null;
  onSuccess?: (saved: ChainDTO) => void;
}

interface SubmitErrorState {
  status: number;
  code: string;
  message: string;
  rollbackDetail?: string;
}

export function CreateChainModal({
  open,
  onOpenChange,
  nodes,
  gateways,
  existingChains,
  initialChain = null,
  onSuccess,
}: CreateChainModalProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const hopSeqRef = useRef(1);
  const titleRef = useRef<HTMLHeadingElement | null>(null);

  const isEditMode = Boolean(initialChain);

  const initialDraft = useMemo(
    () => (initialChain ? draftFromChain(initialChain) : createEmptyDraft(nodes, 1)),
    [initialChain, nodes],
  );

  const [draft, setDraft] = useState<ChainDraft>(initialDraft);
  const [entryPortInput, setEntryPortInput] = useState<string>(() => String(initialDraft.entryPort));
  const [nameTouched, setNameTouched] = useState(false);
  const [confirmDiscardOpen, setConfirmDiscardOpen] = useState(false);
  const [submitError, setSubmitError] = useState<SubmitErrorState | null>(null);
  const [draggingHopIdx, setDraggingHopIdx] = useState<number | null>(null);
  const [dropTargetHopIdx, setDropTargetHopIdx] = useState<number | null>(null);

  // Reset draft only when modal opens or switches target chain
  const prevOpenRef = useRef(false);
  const prevChainIdRef = useRef<number | null>(initialChain?.id ?? null);

  useEffect(() => {
    const currentChainId = initialChain?.id ?? null;
    if (open && (!prevOpenRef.current || prevChainIdRef.current !== currentChainId)) {
      const nextInitial = initialChain
        ? draftFromChain(initialChain)
        : createEmptyDraft(nodes, hopSeqRef.current);
      setDraft(nextInitial);
      setEntryPortInput(String(nextInitial.entryPort));
      setNameTouched(false);
      setConfirmDiscardOpen(false);
      setSubmitError(null);
      setDraggingHopIdx(null);
      setDropTargetHopIdx(null);
    }
    prevOpenRef.current = open;
    prevChainIdRef.current = currentChainId;
  }, [open, initialChain, nodes]);

  const isDirty = open && isDraftDirty(draft, initialDraft);
  useDirtyGuard({ isDirty });

  const analysis = useMemo(
    () =>
      analyzeChainDraft(draft, {
        nodes,
        gateways,
        existingChains,
        editingChainId: initialChain?.id ?? null,
      }),
    [draft, nodes, gateways, existingChains, initialChain?.id],
  );

  const saveMutation = useMutation({
    mutationFn: async (currentDraft: ChainDraft) => {
      if (initialChain) {
        const patch = buildPatchChainPayload(currentDraft, initialChain);
        return chainsApi.patch(initialChain.id, patch);
      }
      const createPayload = buildCreateChainPayload(currentDraft);
      return chainsApi.create(createPayload);
    },
    onSuccess: (saved) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.chains.all() });
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });
      toast({
        severity: 'success',
        title: isEditMode ? `Chain "${saved.name}" updated` : `Chain "${saved.name}" created`,
        description: 'Cluster nodes reconciled in reverse topological order.',
      });
      setSubmitError(null);
      setConfirmDiscardOpen(false);
      onOpenChange(false);
      onSuccess?.(saved);
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        let rollbackDetail: string | undefined;
        if (err.status === 502 || err.code === 'reconcile_failed') {
          const lowerErr = err.error.toLowerCase();
          rollbackDetail = lowerErr.includes('rollback failed')
            ? 'Critical: cluster reconcile failed AND automatic rollback failed. Inspect node sync status immediately; your draft is preserved.'
            : 'Rollback confirmed: database changes were reverted so live cluster state remains consistent. Adjust hops or node health and retry.';
        }
        setSubmitError({
          status: err.status,
          code: err.code,
          message: err.error,
          rollbackDetail,
        });
        return;
      }
      setSubmitError({
        status: 500,
        code: 'unexpected_error',
        message: err instanceof Error ? err.message : 'Failed to save chain.',
      });
    },
  });

  const attemptClose = () => {
    if (saveMutation.isPending) return;
    if (isDirty) {
      setConfirmDiscardOpen(true);
      return;
    }
    onOpenChange(false);
  };

  const handleDiscard = () => {
    setConfirmDiscardOpen(false);
    setSubmitError(null);
    onOpenChange(false);
  };

  const handleEgressModeChange = (mode: ChainEgressMode) => {
    setSubmitError(null);
    setDraft((prev) => ({
      ...prev,
      egressMode: mode,
      gatewayId: mode === 'gateway' ? (prev.gatewayId ?? gateways[0]?.id ?? null) : null,
    }));
  };

  const handleHopChange = (index: number, nextHop: ChainHopDraft) => {
    setSubmitError(null);
    setDraft((prev) => ({
      ...prev,
      hops: prev.hops.map((h, i) => (i === index ? nextHop : h)),
    }));
  };

  const reorderHops = (fromIdx: number, toIdx: number) => {
    if (
      fromIdx === toIdx ||
      fromIdx < 0 ||
      toIdx < 0 ||
      fromIdx >= draft.hops.length ||
      toIdx >= draft.hops.length
    ) {
      return;
    }
    setSubmitError(null);
    setDraft((prev) => {
      const next = [...prev.hops];
      const [moved] = next.splice(fromIdx, 1);
      if (!moved) return prev;
      next.splice(toIdx, 0, moved);
      return {
        ...prev,
        hops: next,
      };
    });
  };

  const handleMoveUp = (index: number) => {
    if (index <= 0) return;
    reorderHops(index, index - 1);
  };

  const handleMoveDown = (index: number) => {
    if (index >= draft.hops.length - 1) return;
    reorderHops(index, index + 1);
  };

  const handleRemoveHop = (index: number) => {
    if (draft.hops.length <= 1) return;
    setSubmitError(null);
    setDraft((prev) => ({
      ...prev,
      hops: prev.hops.filter((_, i) => i !== index),
    }));
  };

  const handleAddHop = () => {
    setSubmitError(null);
    const seq = hopSeqRef.current + 1;
    hopSeqRef.current = seq;
    setDraft((prev) => {
      if (prev.hops.length >= MAX_CHAIN_HOPS) return prev;

      const placeholderHop: ChainHopDraft = {
        clientKey: `new-hop-${seq}-${prev.hops.length}`,
        kind: 'node',
        nodeId: null,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitUuid: '',
      };

      const nextDraft: ChainDraft = {
        ...prev,
        hops: [...prev.hops, placeholderHop],
      };

      const eligibleNodes = getHopNodeOptions(nextDraft.hops.length - 1, nextDraft, nodes)
        .filter((option) => !option.disabled)
        .map((option) => option.item);

      const candidate = eligibleNodes.find((n) => getNodeCoreType(n) === 'xray') ?? eligibleNodes[0] ?? null;

      return {
        ...prev,
        hops: [
          ...prev.hops,
          {
            ...placeholderHop,
            nodeId: candidate ? candidate.id : null,
          },
        ],
      };
    });
  };

  const handleDragStart = (index: number, event: DragEvent<HTMLDivElement>) => {
    setDraggingHopIdx(index);
    setDropTargetHopIdx(index);
    event.dataTransfer.effectAllowed = 'move';
    event.dataTransfer.setData('text/plain', String(index));
  };

  const handleDragOver = (index: number, event: DragEvent<HTMLDivElement>) => {
    event.preventDefault();
    event.dataTransfer.dropEffect = 'move';
    if (dropTargetHopIdx !== index) {
      setDropTargetHopIdx(index);
    }
  };

  const handleDrop = (index: number, event: DragEvent<HTMLDivElement>) => {
    event.preventDefault();
    const raw = event.dataTransfer.getData('text/plain').trim();
    const sourceIdx = draggingHopIdx ?? (/^\d+$/.test(raw) ? Number(raw) : Number.NaN);
    if (Number.isInteger(sourceIdx) && sourceIdx >= 0 && sourceIdx < draft.hops.length) {
      reorderHops(sourceIdx, index);
    }
    setDraggingHopIdx(null);
    setDropTargetHopIdx(null);
  };

  const handleDragEnd = () => {
    setDraggingHopIdx(null);
    setDropTargetHopIdx(null);
  };

  const entryPortCheck = parseStrictPort(entryPortInput, { label: 'Entry port', allowZero: true });
  const rawNameError = analysis.issues.find((i) => i.field === 'name')?.message;
  const nameError = nameTouched || Boolean(submitError) || draft.name.length > 0 ? rawNameError : undefined;
  const labelError = analysis.issues.find((i) => i.field === 'label')?.message;
  const portError = entryPortCheck.error ?? analysis.issues.find((i) => i.field === 'entryPort')?.message;
  const gatewayError = analysis.issues.find((i) => i.field === 'gatewayId')?.message;

  const selectedEgressGw =
    draft.egressMode === 'gateway' && draft.gatewayId !== null
      ? gateways.find((g) => g.id === draft.gatewayId)
      : undefined;

  const footerSummary = !draft.enabled
    ? `Saves disabled chain (${draft.hops.length} ${draft.hops.length === 1 ? 'hop' : 'hops'}) without live node reconcile`
    : draft.egressMode === 'blackhole'
      ? `Reconciles blackhole sink across ${draft.hops.length} ${draft.hops.length === 1 ? 'hop' : 'hops'}`
      : `Reconciles egress-first across ${draft.hops.length} ${draft.hops.length === 1 ? 'hop' : 'hops'}${
          selectedEgressGw ? ` + ${selectedEgressGw.name}` : ''
        }`;

  return (
    <Dialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          attemptClose();
        } else {
          onOpenChange(true);
        }
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-[rgba(4,4,8,0.72)] backdrop-blur-[2px]" />
        <Dialog.Content
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            titleRef.current?.focus();
          }}
          onEscapeKeyDown={(event) => {
            if (isDirty || saveMutation.isPending) {
              event.preventDefault();
              attemptClose();
            }
          }}
          onPointerDownOutside={(event) => {
            if (isDirty || saveMutation.isPending) {
              event.preventDefault();
              attemptClose();
            }
          }}
          className={cn(
            'fixed z-50 flex flex-col bg-[#171721] shadow-[0_16px_40px_rgba(0,0,0,0.68)]',
            'inset-0 h-dvh w-screen max-w-none rounded-none border-0',
            'md:inset-auto md:top-1/2 md:left-1/2 md:h-auto md:max-h-[90vh] md:w-[calc(100vw-32px)] md:max-w-[880px] md:-translate-x-1/2 md:-translate-y-1/2 md:rounded-[20px] md:border md:border-white/14',
            'overscroll-contain focus-visible:outline-none',
          )}
        >
          {/* Header */}
          <header className="flex shrink-0 items-start justify-between gap-3 border-b border-white/8 px-6 py-4">
            <div className="flex min-w-0 flex-col gap-1">
              <div className="flex flex-wrap items-center gap-2.5">
                <Dialog.Title
                  ref={titleRef}
                  tabIndex={-1}
                  className="type-display text-[#F8FAFC] focus-visible:outline-none"
                >
                  {isEditMode ? `Edit Chain · ${initialChain?.name}` : 'Create Chain'}
                </Dialog.Title>
                {isDirty ? (
                  <StatusBadge variant="warning" label="Modified (Not Reconciled)" size="sm" />
                ) : null}
              </div>
              <Dialog.Description className="type-mono-sm text-[#A0A4B8]">
                {isEditMode
                  ? `PATCH /api/v1/chains/${initialChain?.id} · Reverse-topological egress-first reconcile`
                  : 'POST /api/v1/chains · Reverse-topological egress-first reconcile'}
              </Dialog.Description>
            </div>
            <CloseButton aria-label="Close chain composer" onClick={attemptClose} />
          </header>

          {/* Dirty Discard Guard */}
          {confirmDiscardOpen ? (
            <div
              role="alert"
              className="mx-6 mt-4 flex flex-wrap items-center justify-between gap-3 rounded-[12px] border border-[#FBBF24]/40 bg-[#2D2514] p-3"
            >
              <span className="type-table text-[#F8FAFC]">You have unsaved chain changes. Discard them?</span>
              <div className="flex items-center gap-2">
                <Button variant="secondary" size="sm" onClick={() => setConfirmDiscardOpen(false)}>
                  Keep Editing
                </Button>
                <Button variant="danger" size="sm" onClick={handleDiscard}>
                  Discard Changes
                </Button>
              </div>
            </div>
          ) : null}

          {/* Scrollable Body */}
          <div className="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto px-6 py-5">
            {/* Metadata 2-Column Grid */}
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              <FormField id="chain-name-input" label="Chain Name" required error={nameError}>
                <TextInput
                  id="chain-name-input"
                  monospace
                  hasError={Boolean(nameError)}
                  value={draft.name}
                  placeholder="eu-xhttp-relay"
                  onBlur={() => setNameTouched(true)}
                  onChange={(e) => {
                    setNameTouched(true);
                    setSubmitError(null);
                    setDraft((prev) => ({ ...prev, name: e.target.value }));
                  }}
                />
              </FormField>

              <FormField id="chain-label-input" label="Display Label" optional error={labelError}>
                <TextInput
                  id="chain-label-input"
                  hasError={Boolean(labelError)}
                  value={draft.label}
                  placeholder="EU Relay -> Exit"
                  onChange={(e) => {
                    setSubmitError(null);
                    setDraft((prev) => ({ ...prev, label: e.target.value }));
                  }}
                />
              </FormField>

              <FormField
                id="chain-entry-port-input"
                label="Entry Port"
                helperText="0 = auto-assign listen port"
                error={portError}
              >
                <TextInput
                  id="chain-entry-port-input"
                  type="text"
                  inputMode="numeric"
                  monospace
                  hasError={Boolean(portError)}
                  value={entryPortInput}
                  onChange={(e) => {
                    const rawValue = e.target.value;
                    setSubmitError(null);
                    setEntryPortInput(rawValue);
                    const check = parseStrictPort(rawValue, { label: 'Entry port', allowZero: true });
                    setDraft((prev) => ({
                      ...prev,
                      entryPort: check.value !== null ? check.value : Number.NaN,
                    }));
                  }}
                />
              </FormField>

              <div className="flex flex-col gap-1.5">
                <div className="flex items-center justify-between gap-2">
                  <span className="type-table text-[#F8FAFC]">
                    Egress Mode<span className="ml-1 text-[#F87171]">*</span>
                  </span>
                  <label className="inline-flex cursor-pointer items-center gap-2 text-[0.75rem] text-[#A0A4B8]">
                    <input
                      type="checkbox"
                      checked={draft.enabled}
                      onChange={(e) => {
                        setSubmitError(null);
                        setDraft((prev) => ({ ...prev, enabled: e.target.checked }));
                      }}
                      className="size-4 accent-[#7B61FF]"
                    />
                    <span>Enabled</span>
                  </label>
                </div>

                <div
                  role="group"
                  aria-label="Egress Mode"
                  className="grid grid-cols-3 gap-1 rounded-[12px] border border-[#626780] bg-[#0D0D14] p-1"
                >
                  {(['direct', 'gateway', 'blackhole'] as const).map((mode) => {
                    const active = draft.egressMode === mode;
                    const label = mode === 'direct' ? 'Direct' : mode === 'gateway' ? 'Gateway' : 'Blackhole';
                    return (
                      <button
                        key={mode}
                        type="button"
                        aria-pressed={active}
                        onClick={() => handleEgressModeChange(mode)}
                        className={cn(
                          'h-8 rounded-[8px] px-2.5 text-[0.8125rem] font-medium transition-[background-color,color,border-color] duration-150 ease-out',
                          active
                            ? 'waygate-pill-active border border-[#9D86FF]/45 text-[#F8FAFC]'
                            : 'border border-transparent text-[#A0A4B8] hover:text-[#F8FAFC]',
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
                label="Egress Gateway"
                required
                error={gatewayError}
              >
                <Select
                  id="chain-egress-gateway-select"
                  hasError={Boolean(gatewayError)}
                  value={draft.gatewayId !== null ? String(draft.gatewayId) : ''}
                  onChange={(e) => {
                    setSubmitError(null);
                    const rawVal = e.target.value.trim();
                    setDraft((prev) => ({
                      ...prev,
                      gatewayId: /^\d+$/.test(rawVal) ? Number(rawVal) : null,
                    }));
                  }}
                >
                  <option value="">Select egress gateway…</option>
                  {gateways.map((gw) => (
                    <option key={gw.id} value={String(gw.id)}>
                      {gw.name} ({gw.protocol} · {gw.summary?.host ?? '—'}:{gw.summary?.port ?? 443})
                    </option>
                  ))}
                </Select>
              </FormField>
            ) : null}

            {/* Ordered Hop Pipeline */}
            <section
              aria-label="Ordered Hop Pipeline"
              className="flex flex-col gap-3 rounded-[16px] border border-white/8 bg-[#111118] p-4"
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-col gap-0.5">
                  <h3 className="type-heading text-[#F8FAFC]">
                    Ordered Hop Pipeline ({draft.hops.length} / {MAX_CHAIN_HOPS} hops)
                  </h3>
                  <p className="type-meta text-[#A0A4B8]">
                    Select nodes in transit order · First non-HAProxy Xray hop terminates client sessions
                  </p>
                </div>

                <Button
                  variant="secondary"
                  size="sm"
                  leftIcon={<Plus size={14} />}
                  disabled={draft.hops.length >= MAX_CHAIN_HOPS}
                  onClick={handleAddHop}
                >
                  Add Hop
                </Button>
              </div>

              <div className="flex flex-col gap-2.5">
                {draft.hops.map((hop, idx) => (
                  <HopBuilderRow
                    key={hop.clientKey}
                    hop={hop}
                    index={idx}
                    totalHops={draft.hops.length}
                    draft={draft}
                    role={analysis.hopRoles[idx] ?? 'egress'}
                    nodes={nodes}
                    gateways={gateways}
                    issues={analysis.issues}
                    isDragging={draggingHopIdx === idx}
                    isDropOver={dropTargetHopIdx === idx && draggingHopIdx !== idx}
                    onChange={handleHopChange}
                    onMoveUp={handleMoveUp}
                    onMoveDown={handleMoveDown}
                    onRemove={handleRemoveHop}
                    onDragStart={handleDragStart}
                    onDragOver={handleDragOver}
                    onDrop={handleDrop}
                    onDragEnd={handleDragEnd}
                  />
                ))}
              </div>
            </section>

            {/* Live Topology Preview */}
            <TransitPatchbay
              draft={draft}
              nodes={nodes}
              gateways={gateways}
              analysis={analysis}
              title="Live Topology Preview"
              maxPerRowOverride={4}
              draggingHopIndex={draggingHopIdx}
              dropTargetHopIndex={
                dropTargetHopIdx !== null && dropTargetHopIdx !== draggingHopIdx ? dropTargetHopIdx : null
              }
            />

            {/* Preventative Graph Validation Banner */}
            <InlineAlertBanner
              severity={analysis.hasErrors ? 'error' : draft.enabled ? 'success' : 'info'}
              message={analysis.summary}
            />

            {/* Server / Reconcile Failure Banner (preserves draft) */}
            {submitError ? (
              <div className="flex flex-col gap-2" data-testid="create-chain-submit-error">
                <InlineAlertBanner severity="error" code={submitError.code} message={submitError.message} />
                {submitError.rollbackDetail ? (
                  <InlineAlertBanner
                    severity="warning"
                    code="rollback"
                    message={submitError.rollbackDetail}
                  />
                ) : null}
              </div>
            ) : null}
          </div>

          {/* Footer */}
          <footer className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-t border-white/8 px-6 py-4">
            <span className="type-mono-sm text-[#8B8FA3]">{footerSummary}</span>
            <div className="flex items-center gap-2">
              <Button variant="secondary" size="md" disabled={saveMutation.isPending} onClick={attemptClose}>
                Cancel
              </Button>
              <Button
                variant="primary"
                size="md"
                loading={saveMutation.isPending}
                disabled={analysis.hasErrors}
                onClick={() => {
                  setSubmitError(null);
                  saveMutation.mutate(draft);
                }}
              >
                {saveMutation.isPending
                  ? 'Reconciling nodes…'
                  : isEditMode
                    ? 'Save & Reconcile'
                    : 'Create & Reconcile'}
              </Button>
            </div>
          </footer>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
