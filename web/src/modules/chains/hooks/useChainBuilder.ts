import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { arrayMove } from '@dnd-kit/sortable';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { clusterKeys } from '@/modules/cluster';
import { useDirtyGuard } from '@/modules/live';
import { chainsApi, chainsKeys } from '../api/chains.queries';
import type { ChainDraft, ChainHopDraft } from '../model/chainDraft';
import {
  MAX_CHAIN_HOPS,
  buildCreateChainPayload,
  buildPatchChainPayload,
  draftFromChain,
  getNodeCoreType,
  isDraftDirty,
} from '../model/chainDraft';
import { resolveChainEntryPort } from '../model/chainEntryPort';
import { buildCatalogInsertedHop, validateCatalogInsert } from '../model/dragHelpers';
import { formatLocalizedChainIssue } from '../model/graphSummary';
import {
  CHAIN_QUICK_PRESETS,
  type ChainQuickPresetId,
  buildChainQuickPresetDraft,
} from '../model/chainQuickPresets';
import { formatEntryPortInput, parseChainEntryPortInput } from '../model/metadataValidation';
import {
  analyzeChainDraft,
  createEmptyDraft,
  getHopNodeOptions,
  resolveTerminatingHopIdx,
} from '../model/graphValidation';
import { applyHopsTransition } from '../model/hopTransitions';
import { useChainDnd } from './useChainDnd';

export { computeSlotReorderTarget } from '../model/dragHelpers';

export interface SubmitErrorState {
  status: number;
  code: string;
  message: string;
  rollbackDetail?: string;
}

export interface UseChainBuilderParams {
  ready: boolean;
  nodes: Schemas['NodeDTO'][];
  gateways: Schemas['GatewayDTO'][];
  existingChains: Schemas['ChainDTO'][];
  initialChain: Schemas['ChainDTO'] | null;
  onSuccess?: (saved: Schemas['ChainDTO'], opts: { applyAfterSave: boolean }) => void;
  onClusterMutated?: () => void;
}

export function useChainBuilder({
  ready,
  nodes,
  gateways,
  existingChains,
  initialChain,
  onSuccess,
  onClusterMutated,
}: UseChainBuilderParams) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const hopSeqRef = useRef(1);

  const isEditMode = Boolean(initialChain);
  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);

  const computeBaseline = useMemo(
    () => () => (initialChain ? draftFromChain(initialChain) : createEmptyDraft(nodes, 1)),
    [initialChain, nodes],
  );

  const [baselineDraft, setBaselineDraft] = useState<ChainDraft>(computeBaseline);
  const [draft, setDraftState] = useState<ChainDraft>(computeBaseline);
  const latestDraftRef = useRef<ChainDraft>(draft);
  const updateDraft = useCallback((next: ChainDraft | ((prev: ChainDraft) => ChainDraft)) => {
    const resolved = typeof next === 'function' ? next(latestDraftRef.current) : next;
    latestDraftRef.current = resolved;
    setDraftState(resolved);
  }, []);
  const [entryPortInput, setEntryPortInput] = useState<string>(() =>
    formatEntryPortInput(baselineDraft.entryPort),
  );
  const [nameTouched, setNameTouchedState] = useState(false);
  const [hasInteracted, setHasInteracted] = useState(false);
  const [submitError, setSubmitError] = useState<SubmitErrorState | null>(null);

  const setNameTouched = useCallback((touched: boolean) => {
    setNameTouchedState(touched);
    if (touched) setHasInteracted(true);
  }, []);

  const updateDraftFromUser = useCallback(
    (next: ChainDraft | ((prev: ChainDraft) => ChainDraft)) => {
      setHasInteracted(true);
      updateDraft(next);
    },
    [updateDraft],
  );

  const initializedKeyRef = useRef<string | null>(null);

  const applyHopsUpdate = useCallback(
    (computeNextHops: (prev: ChainDraft) => ChainHopDraft[] | null) => {
      const prev = latestDraftRef.current;
      const rawNextHops = computeNextHops(prev);
      if (!rawNextHops) return;
      const { nextDraft, inboundReset, entryPortCleared, autoSelected } = applyHopsTransition(
        prev,
        rawNextHops,
        nodesById,
      );
      updateDraftFromUser(nextDraft);
      if (entryPortCleared) setEntryPortInput('');
      if (inboundReset) toast({ severity: 'info', title: t('chains.clientInboundResetNotice') });
      for (const item of autoSelected) {
        toast({
          severity: 'info',
          title: t('chains.transitInboundAutoSelectedNotice', {
            tag: item.tag,
            transport: item.transport,
          }),
        });
      }
    },
    [nodesById, t, toast, updateDraftFromUser],
  );

  const reorderHops = useCallback(
    (fromIdx: number, toIdx: number) => {
      setSubmitError(null);
      applyHopsUpdate((prev) => {
        if (
          fromIdx === toIdx ||
          fromIdx < 0 ||
          toIdx < 0 ||
          fromIdx >= prev.hops.length ||
          toIdx >= prev.hops.length
        ) {
          return null;
        }
        return arrayMove(prev.hops, fromIdx, toIdx);
      });
    },
    [applyHopsUpdate],
  );

  const handleInsertCatalogResource = useCallback(
    (kind: Schemas['ChainHopKind'], id: number, insertAt?: number) => {
      setSubmitError(null);
      const current = latestDraftRef.current;
      const targetIdx =
        insertAt !== undefined ? Math.max(0, Math.min(insertAt, current.hops.length)) : current.hops.length;
      const blockedReason = validateCatalogInsert(kind, id, targetIdx, current, nodesById);
      if (blockedReason) {
        toast({ severity: 'warning', title: t(blockedReason.key, blockedReason.vars) });
        return;
      }

      const seq = hopSeqRef.current + 1;
      hopSeqRef.current = seq;
      const { hop: newHop, preferIpv6 } = buildCatalogInsertedHop({
        kind,
        id,
        seq,
        targetIdx,
        draft: current,
        nodesById,
      });

      applyHopsUpdate((prev) => {
        if (
          kind === 'node' &&
          insertAt === undefined &&
          prev.hops.length === 1 &&
          prev.hops[0]?.kind === 'node' &&
          prev.hops[0]?.nodeId === null
        ) {
          return [{ ...prev.hops[0], nodeId: id, transitInboundTag: '', fallbackTransitInboundTag: '' }];
        }
        const next = [...prev.hops];
        next.splice(targetIdx, 0, newHop);
        return next;
      });

      if (preferIpv6) {
        toast({ severity: 'info', title: t('chains.recommendedIpv6Notice') });
      }
    },
    [applyHopsUpdate, nodesById, t, toast],
  );

  const dnd = useChainDnd({
    draft,
    nodesById,
    onReorderHops: reorderHops,
    onInsertCatalogResource: handleInsertCatalogResource,
  });

  const { resetDragState } = dnd;

  useEffect(() => {
    if (!ready) return;
    const syncKey = initialChain
      ? `edit:${initialChain.id}:${initialChain.updated_at}`
      : `create:${nodes.length > 0 ? 'loaded' : 'empty'}`;
    if (initializedKeyRef.current === syncKey) return;

    const currentlyDirty = initializedKeyRef.current !== null && isDraftDirty(draft, baselineDraft);
    const sameEntity =
      initialChain !== null &&
      initializedKeyRef.current !== null &&
      initializedKeyRef.current.startsWith(`edit:${initialChain.id}:`);

    if (currentlyDirty && sameEntity) return;

    const nextInitial = initialChain
      ? draftFromChain(initialChain)
      : createEmptyDraft(nodes, hopSeqRef.current);
    initializedKeyRef.current = syncKey;
    setBaselineDraft(nextInitial);
    updateDraft(nextInitial);
    setEntryPortInput(formatEntryPortInput(nextInitial.entryPort));
    setNameTouchedState(false);
    setHasInteracted(false);
    setSubmitError(null);
    resetDragState();
  }, [ready, initialChain, nodes, draft, baselineDraft, resetDragState, updateDraft]);

  const isDirty = ready && isDraftDirty(draft, baselineDraft);
  useDirtyGuard({ isDirty, scope: 'chain' });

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
    mutationFn: async ({ draft: currentDraft }: { draft: ChainDraft; applyAfterSave: boolean }) =>
      initialChain
        ? chainsApi.patch(initialChain.id, buildPatchChainPayload(currentDraft, initialChain))
        : chainsApi.create(buildCreateChainPayload(currentDraft)),
    onSuccess: (saved, variables) => {
      const savedDraft = draftFromChain(saved);
      initializedKeyRef.current = `edit:${saved.id}:${saved.updated_at}`;
      setBaselineDraft(savedDraft);
      updateDraft(savedDraft);
      setEntryPortInput(formatEntryPortInput(savedDraft.entryPort));
      setSubmitError(null);
      void queryClient.invalidateQueries({ queryKey: chainsKeys.all() });
      void queryClient.invalidateQueries({ queryKey: chainsKeys.detail(saved.id) });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      onClusterMutated?.();
      toast({
        severity: 'success',
        title: isEditMode
          ? t('chains.toastUpdated', { name: saved.name })
          : t('chains.toastCreated', { name: saved.name }),
        description: t('chains.toastSavedDesc'),
      });
      onSuccess?.(saved, { applyAfterSave: variables.applyAfterSave });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        let rollbackDetail: string | undefined;
        if (err.status === 502 || err.code === 'reconcile_failed') {
          rollbackDetail = err.error.toLowerCase().includes('rollback failed')
            ? t('chains.rollbackFailed')
            : t('chains.rollbackConfirmed');
        }
        setSubmitError({ status: err.status, code: err.code, message: err.error, rollbackDetail });
        return;
      }
      setSubmitError({
        status: 500,
        code: 'unexpected_error',
        message: err instanceof Error ? err.message : t('chains.saveErrorFallback'),
      });
    },
  });

  const handleEgressModeChange = (mode: Schemas['ChainEgressMode']) => {
    setSubmitError(null);
    updateDraftFromUser((prev) => ({
      ...prev,
      egressMode: mode,
      gatewayId: mode === 'gateway' ? (prev.gatewayId ?? gateways[0]?.id ?? null) : null,
    }));
  };

  const handleHopChange = (index: number, nextHop: ChainHopDraft) => {
    setSubmitError(null);
    applyHopsUpdate((prev) => prev.hops.map((h, i) => (i === index ? nextHop : h)));
  };

  const handleRemoveHop = (index: number) => {
    setSubmitError(null);
    applyHopsUpdate((prev) => {
      if (prev.hops.length <= 1) return null;
      return prev.hops.filter((_, i) => i !== index);
    });
  };

  const handleAddHop = () => {
    setSubmitError(null);
    const seq = hopSeqRef.current + 1;
    hopSeqRef.current = seq;
    applyHopsUpdate((prev) => {
      if (prev.hops.length >= MAX_CHAIN_HOPS) return null;
      const placeholderHop: ChainHopDraft = {
        clientKey: `new-hop-${seq}-${prev.hops.length}`,
        kind: 'node',
        nodeId: null,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitInboundTag: '',
        fallbackTransitInboundTag: '',
        transitUuid: '',
      };
      const nextDraft: ChainDraft = { ...prev, hops: [...prev.hops, placeholderHop] };
      const eligibleNodes = getHopNodeOptions(nextDraft.hops.length - 1, nextDraft, nodes)
        .filter((option) => !option.disabled)
        .map((option) => option.item);
      const candidate = eligibleNodes.find((n) => getNodeCoreType(n) === 'xray') ?? eligibleNodes[0] ?? null;
      return [...prev.hops, { ...placeholderHop, nodeId: candidate?.id ?? null }];
    });
  };

  const handleClientInboundTagChange = (nextTag: string) => {
    setSubmitError(null);
    const trimmed = nextTag.trim();
    const isDirect = resolveTerminatingHopIdx(latestDraftRef.current.hops, nodesById) === 0;
    if (trimmed !== '' && isDirect) setEntryPortInput('');
    updateDraftFromUser((prev) => ({
      ...prev,
      clientInboundTag: trimmed,
      entryPort: trimmed !== '' && isDirect ? 0 : prev.entryPort,
    }));
  };

  const handleEntryPortChange = (rawValue: string) => {
    setSubmitError(null);
    setEntryPortInput(rawValue);
    const check = parseChainEntryPortInput(rawValue);
    updateDraftFromUser((prev) => ({ ...prev, entryPort: check.value !== null ? check.value : Number.NaN }));
  };

  const defaultEntryPort = useMemo(
    () =>
      resolveChainEntryPort({
        entryPort: 0,
        hops: draft.hops,
        nodesById,
        clientInboundTag: '',
      }).port,
    [draft.hops, nodesById],
  );

  const entryPortCheck = parseChainEntryPortInput(entryPortInput);
  const fieldErr = (field: string) =>
    formatLocalizedChainIssue(
      analysis.issues.find((i) => i.field === field),
      t,
    );
  const rawNameError = fieldErr('name');
  const nameError = nameTouched || Boolean(submitError) || draft.name.length > 0 ? rawNameError : undefined;

  const resetDraft = useCallback(() => {
    updateDraft(baselineDraft);
    setEntryPortInput(formatEntryPortInput(baselineDraft.entryPort));
    setNameTouchedState(false);
    setHasInteracted(false);
    setSubmitError(null);
    resetDragState();
  }, [baselineDraft, resetDragState, updateDraft]);

  const applyPreset = useCallback(
    (preset: ChainQuickPresetId) => {
      const seq = hopSeqRef.current + 1;
      hopSeqRef.current = seq;
      const spec = CHAIN_QUICK_PRESETS.find((p) => p.id === preset);
      const presetDraft = buildChainQuickPresetDraft(preset, nodes, seq, spec ? t(spec.labelId) : undefined);
      setSubmitError(null);
      setNameTouchedState(false);
      setHasInteracted(true);
      setEntryPortInput('');
      updateDraft(presetDraft);
      resetDragState();
    },
    [nodes, resetDragState, t, updateDraft],
  );

  return {
    isEditMode,
    draft,
    setDraft: updateDraftFromUser,
    resetDraft,
    applyPreset,
    entryPortInput,
    defaultEntryPort,
    setNameTouched,
    hasInteracted,
    isDirty,
    analysis,
    submitError,
    setSubmitError,
    isSaving: saveMutation.isPending,
    savingApplyMode: saveMutation.isPending ? (saveMutation.variables?.applyAfterSave ?? null) : null,
    submit: () => {
      setHasInteracted(true);
      setSubmitError(null);
      saveMutation.mutate({ draft: latestDraftRef.current, applyAfterSave: false });
    },
    submitAndApply: () => {
      setHasInteracted(true);
      setSubmitError(null);
      saveMutation.mutate({ draft: latestDraftRef.current, applyAfterSave: true });
    },
    nameError,
    labelError: fieldErr('label'),
    portError: entryPortCheck.error ?? fieldErr('entryPort'),
    inboundError: fieldErr('clientInboundTag'),
    gatewayError: fieldErr('gatewayId'),
    dnd,
    handleEgressModeChange,
    handleEntryPortChange,
    handleClientInboundTagChange,
    handleHopChange,
    reorderHops,
    handleMoveLeft: (idx: number) => reorderHops(idx, idx - 1),
    handleMoveRight: (idx: number) => reorderHops(idx, idx + 1),
    handleRemoveHop,
    handleAddHop,
    handleInsertCatalogResource,
  };
}
