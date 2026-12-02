import { useEffect, useMemo, useRef, useState } from 'react';
import type { DragEvent } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { ChainDTO, ChainEgressMode, ChainHopKind, GatewayDTO, NodeDTO } from '@/api/types';
import { parseStrictPort } from '@/common/parsePort';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useDirtyGuard } from '@/modules/live';
import { chainsApi, chainsKeys } from '../api/chains.queries';
import type { ChainDraft, ChainHopDraft, PuzzleDragPayload } from '../model/chainDraft';
import {
  MAX_CHAIN_HOPS,
  buildCreateChainPayload,
  buildPatchChainPayload,
  draftFromChain,
  getNodeCoreType,
  isDraftDirty,
  isDropInvalidForIndex,
} from '../model/chainDraft';
import {
  PUZZLE_MIME,
  buildCatalogInsertedHop,
  computeSlotReorderTarget,
  parseDragPayload,
  validateCatalogInsert,
} from '../model/dragHelpers';
import { analyzeChainDraft, createEmptyDraft, getHopNodeOptions } from '../model/graphValidation';

export { computeSlotReorderTarget } from '../model/dragHelpers';

export interface SubmitErrorState {
  status: number;
  code: string;
  message: string;
  rollbackDetail?: string;
}

export interface UseChainBuilderParams {
  ready: boolean;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  existingChains: ChainDTO[];
  initialChain: ChainDTO | null;
  onSuccess?: (saved: ChainDTO) => void;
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
  const activeDragRef = useRef<PuzzleDragPayload | null>(null);

  const isEditMode = Boolean(initialChain);
  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);

  const computeBaseline = useMemo(
    () => () => (initialChain ? draftFromChain(initialChain) : createEmptyDraft(nodes, 1)),
    [initialChain, nodes],
  );

  const [baselineDraft, setBaselineDraft] = useState<ChainDraft>(computeBaseline);
  const [draft, setDraft] = useState<ChainDraft>(computeBaseline);
  const [entryPortInput, setEntryPortInput] = useState<string>(() => String(baselineDraft.entryPort));
  const [nameTouched, setNameTouched] = useState(false);
  const [submitError, setSubmitError] = useState<SubmitErrorState | null>(null);
  const [draggingHopIdx, setDraggingHopIdx] = useState<number | null>(null);
  const [paletteDragging, setPaletteDragging] = useState(false);
  const [dropSlot, setDropSlot] = useState<{ index: number; state: 'valid' | 'invalid' } | null>(null);
  const [dropCardIdx, setDropCardIdx] = useState<{ index: number; state: 'valid' | 'invalid' } | null>(null);

  const initializedKeyRef = useRef<string | null>(null);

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
    setDraft(nextInitial);
    setEntryPortInput(String(nextInitial.entryPort));
    setNameTouched(false);
    setSubmitError(null);
    setDraggingHopIdx(null);
    setPaletteDragging(false);
    setDropSlot(null);
    setDropCardIdx(null);
    activeDragRef.current = null;
  }, [ready, initialChain, nodes, draft, baselineDraft]);

  const isDirty = ready && isDraftDirty(draft, baselineDraft);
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
    mutationFn: async (currentDraft: ChainDraft) =>
      initialChain
        ? chainsApi.patch(initialChain.id, buildPatchChainPayload(currentDraft, initialChain))
        : chainsApi.create(buildCreateChainPayload(currentDraft)),
    onSuccess: (saved) => {
      const savedDraft = draftFromChain(saved);
      initializedKeyRef.current = `edit:${saved.id}:${saved.updated_at}`;
      setBaselineDraft(savedDraft);
      setDraft(savedDraft);
      setEntryPortInput(String(savedDraft.entryPort));
      setSubmitError(null);
      void queryClient.invalidateQueries({ queryKey: chainsKeys.all() });
      void queryClient.invalidateQueries({ queryKey: chainsKeys.detail(saved.id) });
      onClusterMutated?.();
      toast({
        severity: 'success',
        title: isEditMode
          ? t('chains.toastUpdated', { name: saved.name })
          : t('chains.toastCreated', { name: saved.name }),
        description: t('chains.toastSavedDesc'),
      });
      onSuccess?.(saved);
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
    setDraft((prev) => ({ ...prev, hops: prev.hops.map((h, i) => (i === index ? nextHop : h)) }));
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
      return { ...prev, hops: next };
    });
  };

  const handleRemoveHop = (index: number) => {
    if (draft.hops.length <= 1) return;
    setSubmitError(null);
    setDraft((prev) => ({ ...prev, hops: prev.hops.filter((_, i) => i !== index) }));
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
      const nextDraft: ChainDraft = { ...prev, hops: [...prev.hops, placeholderHop] };
      const eligibleNodes = getHopNodeOptions(nextDraft.hops.length - 1, nextDraft, nodes)
        .filter((option) => !option.disabled)
        .map((option) => option.item);
      const candidate = eligibleNodes.find((n) => getNodeCoreType(n) === 'xray') ?? eligibleNodes[0] ?? null;
      return {
        ...prev,
        hops: [...prev.hops, { ...placeholderHop, nodeId: candidate ? candidate.id : null }],
      };
    });
  };

  const handleInsertCatalogResource = (kind: ChainHopKind, id: number, insertAt?: number) => {
    setSubmitError(null);
    const targetIdx =
      insertAt !== undefined ? Math.max(0, Math.min(insertAt, draft.hops.length)) : draft.hops.length;
    const blockedReason = validateCatalogInsert(kind, id, targetIdx, draft);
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
      draft,
      nodesById,
    });

    setDraft((prev) => {
      if (
        kind === 'node' &&
        insertAt === undefined &&
        prev.hops.length === 1 &&
        prev.hops[0]?.kind === 'node' &&
        prev.hops[0]?.nodeId === null
      ) {
        return { ...prev, hops: [{ ...prev.hops[0], nodeId: id }] };
      }
      const next = [...prev.hops];
      next.splice(targetIdx, 0, newHop);
      return { ...prev, hops: next };
    });

    if (preferIpv6) {
      toast({ severity: 'info', title: t('chains.recommendedIpv6Notice') });
    }
  };

  const clearDrag = () => {
    activeDragRef.current = null;
    setDraggingHopIdx(null);
    setPaletteDragging(false);
    setDropSlot(null);
    setDropCardIdx(null);
  };

  const startDrag = (event: DragEvent<HTMLElement>, payload: PuzzleDragPayload) => {
    activeDragRef.current = payload;
    setDraggingHopIdx(payload.source === 'track' ? payload.index : null);
    setPaletteDragging(payload.source === 'palette');
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = payload.source === 'palette' ? 'copy' : 'move';
      event.dataTransfer.setData(PUZZLE_MIME, JSON.stringify(payload));
      event.dataTransfer.setData(
        'text/plain',
        payload.source === 'track' ? String(payload.index) : JSON.stringify(payload),
      );
    }
  };

  const handleDragOverSlot = (slotIdx: number, event: DragEvent<HTMLElement>) => {
    event.preventDefault();
    setDropCardIdx(null);
    const invalid = isDropInvalidForIndex(activeDragRef.current, slotIdx, draft, nodesById);
    setDropSlot({ index: slotIdx, state: invalid ? 'invalid' : 'valid' });
  };

  const handleDropOnSlot = (slotIdx: number, event: DragEvent<HTMLElement>) => {
    event.preventDefault();
    const payload = parseDragPayload(
      event.dataTransfer ? (type) => event.dataTransfer.getData(type) : undefined,
      activeDragRef.current,
    );
    clearDrag();
    if (!payload) return;
    if (payload.source === 'palette') {
      handleInsertCatalogResource(payload.kind, payload.id, slotIdx);
      return;
    }
    const targetIdx = computeSlotReorderTarget(payload.index, slotIdx, draft.hops.length);
    if (targetIdx !== null) reorderHops(payload.index, targetIdx);
  };

  const handleDragOverCard = (cardIdx: number, event: DragEvent<HTMLElement>) => {
    event.preventDefault();
    setDropSlot(null);
    const invalid = isDropInvalidForIndex(activeDragRef.current, cardIdx, draft, nodesById);
    setDropCardIdx({ index: cardIdx, state: invalid ? 'invalid' : 'valid' });
  };

  const handleDropOnCard = (cardIdx: number, event: DragEvent<HTMLElement>) => {
    event.preventDefault();
    const payload = parseDragPayload(
      event.dataTransfer ? (type) => event.dataTransfer.getData(type) : undefined,
      activeDragRef.current,
    );
    clearDrag();
    if (!payload) return;
    if (payload.source === 'palette') {
      handleInsertCatalogResource(payload.kind, payload.id, cardIdx);
      return;
    }
    reorderHops(payload.index, cardIdx);
  };

  const handleEntryPortChange = (rawValue: string) => {
    setSubmitError(null);
    setEntryPortInput(rawValue);
    const check = parseStrictPort(rawValue, { label: 'Entry port', allowZero: true });
    setDraft((prev) => ({ ...prev, entryPort: check.value !== null ? check.value : Number.NaN }));
  };

  const entryPortCheck = parseStrictPort(entryPortInput, { label: 'Entry port', allowZero: true });
  const rawNameError = analysis.issues.find((i) => i.field === 'name')?.message;
  const nameError = nameTouched || Boolean(submitError) || draft.name.length > 0 ? rawNameError : undefined;

  return {
    isEditMode,
    draft,
    setDraft,
    entryPortInput,
    setNameTouched,
    isDirty,
    analysis,
    submitError,
    setSubmitError,
    isSaving: saveMutation.isPending,
    submit: () => {
      setSubmitError(null);
      saveMutation.mutate(draft);
    },
    nameError,
    labelError: analysis.issues.find((i) => i.field === 'label')?.message,
    portError: entryPortCheck.error ?? analysis.issues.find((i) => i.field === 'entryPort')?.message,
    gatewayError: analysis.issues.find((i) => i.field === 'gatewayId')?.message,
    draggingHopIdx,
    isDragging: draggingHopIdx !== null || paletteDragging || dropSlot !== null || dropCardIdx !== null,
    dropSlot,
    dropCardIdx,
    handleEgressModeChange,
    handleEntryPortChange,
    handleHopChange,
    handleMoveLeft: (idx: number) => reorderHops(idx, idx - 1),
    handleMoveRight: (idx: number) => reorderHops(idx, idx + 1),
    handleRemoveHop,
    handleAddHop,
    handleInsertCatalogResource,
    startDrag,
    clearDrag,
    handleDragOverSlot,
    handleDropOnSlot,
    handleDragOverCard,
    handleDropOnCard,
  };
}
