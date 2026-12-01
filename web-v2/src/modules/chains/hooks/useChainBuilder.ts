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
import { PUZZLE_MIME, buildCatalogInsertedHop, parseDragPayload } from '../model/dragHelpers';
import { analyzeChainDraft, createEmptyDraft, getHopNodeOptions } from '../model/graphValidation';

export interface SubmitErrorState {
  status: number;
  code: string;
  message: string;
  rollbackDetail?: string;
}

export interface UseChainBuilderParams {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  existingChains: ChainDTO[];
  initialChain: ChainDTO | null;
  onSuccess?: (saved: ChainDTO) => void;
  onClusterMutated?: () => void;
}

export function useChainBuilder({
  open,
  onOpenChange,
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

  const initialDraft = useMemo(
    () => (initialChain ? draftFromChain(initialChain) : createEmptyDraft(nodes, 1)),
    [initialChain, nodes],
  );

  const [draft, setDraft] = useState<ChainDraft>(initialDraft);
  const [entryPortInput, setEntryPortInput] = useState<string>(() => String(initialDraft.entryPort));
  const [nameTouched, setNameTouched] = useState(false);
  const [submitError, setSubmitError] = useState<SubmitErrorState | null>(null);
  const [draggingHopIdx, setDraggingHopIdx] = useState<number | null>(null);
  const [dropIndicator, setDropIndicator] = useState<{ idx: number; state: 'valid' | 'invalid' } | null>(
    null,
  );
  const [endDropActive, setEndDropActive] = useState(false);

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
      setSubmitError(null);
      setDraggingHopIdx(null);
      setDropIndicator(null);
      setEndDropActive(false);
      activeDragRef.current = null;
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
        return chainsApi.patch(initialChain.id, buildPatchChainPayload(currentDraft, initialChain));
      }
      return chainsApi.create(buildCreateChainPayload(currentDraft));
    },
    onSuccess: (saved) => {
      void queryClient.invalidateQueries({ queryKey: chainsKeys.all() });
      onClusterMutated?.();
      toast({
        severity: 'success',
        title: isEditMode
          ? t('chains.toastUpdated', { name: saved.name })
          : t('chains.toastCreated', { name: saved.name }),
        description: t('chains.toastSavedDesc'),
      });
      setSubmitError(null);
      onOpenChange(false);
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
        message: err instanceof Error ? err.message : 'Failed to save chain.',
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
      return { ...prev, hops: next };
    });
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
    if (draft.hops.length >= MAX_CHAIN_HOPS) {
      toast({ severity: 'warning', title: `Maximum ${MAX_CHAIN_HOPS} hops reached.` });
      return;
    }
    const targetIdx =
      insertAt !== undefined ? Math.max(0, Math.min(insertAt, draft.hops.length)) : draft.hops.length;

    if (kind === 'gateway') {
      if (targetIdx === 0) {
        toast({ severity: 'warning', title: 'Hop 0 must be a managed node.' });
        return;
      }
      if (draft.hops.some((h) => h.kind === 'gateway' && h.gatewayId === id)) {
        toast({ severity: 'warning', title: 'Gateway is already used in this chain.' });
        return;
      }
      if (draft.egressMode === 'gateway' && draft.gatewayId === id) {
        toast({ severity: 'warning', title: 'Gateway is already selected as chain egress.' });
        return;
      }
    } else if (draft.hops.some((h) => h.kind === 'node' && h.nodeId === id)) {
      toast({ severity: 'warning', title: 'Node is already used in this chain.' });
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
    setDropIndicator(null);
    setEndDropActive(false);
  };

  const startDrag = (event: DragEvent<HTMLElement>, payload: PuzzleDragPayload) => {
    activeDragRef.current = payload;
    if (payload.source === 'track') {
      setDraggingHopIdx(payload.index);
    }
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = payload.source === 'palette' ? 'copy' : 'move';
      event.dataTransfer.setData(PUZZLE_MIME, JSON.stringify(payload));
      event.dataTransfer.setData(
        'text/plain',
        payload.source === 'track' ? String(payload.index) : JSON.stringify(payload),
      );
    }
  };

  const handleDragOverRow = (index: number, event: DragEvent<HTMLElement>) => {
    event.preventDefault();
    setEndDropActive(false);
    const invalid = isDropInvalidForIndex(activeDragRef.current, index, draft, nodesById);
    setDropIndicator({ idx: index, state: invalid ? 'invalid' : 'valid' });
  };

  const handleDropOnRow = (index: number, event: DragEvent<HTMLElement>) => {
    event.preventDefault();
    const payload = parseDragPayload(
      event.dataTransfer ? (type) => event.dataTransfer.getData(type) : undefined,
      activeDragRef.current,
    );
    clearDrag();
    if (!payload) return;
    if (payload.source === 'palette') {
      handleInsertCatalogResource(payload.kind, payload.id, index);
      return;
    }
    reorderHops(payload.index, index);
  };

  const handleDragOverEnd = (event: DragEvent<HTMLElement>) => {
    event.preventDefault();
    setDropIndicator(null);
    setEndDropActive(true);
  };

  const handleDropOnEnd = (event: DragEvent<HTMLElement>) => {
    event.preventDefault();
    const payload = parseDragPayload(
      event.dataTransfer ? (type) => event.dataTransfer.getData(type) : undefined,
      activeDragRef.current,
    );
    clearDrag();
    if (!payload) return;
    if (payload.source === 'palette') {
      handleInsertCatalogResource(payload.kind, payload.id, undefined);
      return;
    }
    reorderHops(payload.index, draft.hops.length - 1);
  };

  const handleEntryPortChange = (rawValue: string) => {
    setSubmitError(null);
    setEntryPortInput(rawValue);
    const check = parseStrictPort(rawValue, { label: 'Entry port', allowZero: true });
    setDraft((prev) => ({
      ...prev,
      entryPort: check.value !== null ? check.value : Number.NaN,
    }));
  };

  const entryPortCheck = parseStrictPort(entryPortInput, { label: 'Entry port', allowZero: true });
  const rawNameError = analysis.issues.find((i) => i.field === 'name')?.message;
  const nameError = nameTouched || Boolean(submitError) || draft.name.length > 0 ? rawNameError : undefined;
  const labelError = analysis.issues.find((i) => i.field === 'label')?.message;
  const portError = entryPortCheck.error ?? analysis.issues.find((i) => i.field === 'entryPort')?.message;
  const gatewayError = analysis.issues.find((i) => i.field === 'gatewayId')?.message;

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
    labelError,
    portError,
    gatewayError,
    draggingHopIdx,
    dropIndicator,
    endDropActive,
    setEndDropActive,
    handleEgressModeChange,
    handleEntryPortChange,
    handleHopChange,
    handleMoveUp: (idx: number) => reorderHops(idx, idx - 1),
    handleMoveDown: (idx: number) => reorderHops(idx, idx + 1),
    handleRemoveHop,
    handleAddHop,
    handleInsertCatalogResource,
    startDrag,
    clearDrag,
    handleDragOverRow,
    handleDropOnRow,
    handleDragOverEnd,
    handleDropOnEnd,
  };
}
