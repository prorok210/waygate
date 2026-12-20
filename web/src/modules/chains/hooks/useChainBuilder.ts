import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { arrayMove } from '@dnd-kit/sortable';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { ChainDTO, ChainEgressMode, ChainHopKind, GatewayDTO, NodeDTO } from '@/api/types';
import { parseStrictPort } from '@/common/parsePort';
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
import {
  analyzeChainDraft,
  createEmptyDraft,
  getHopNodeOptions,
  resolveTerminatingHopIdx,
} from '../model/graphValidation';
import {
  type AutoSelectedTransitInbound,
  autoSelectCompatibleTransitInbounds,
  sanitizeHopTransitInboundTags,
} from '../model/transitInboundValidation';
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
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  existingChains: ChainDTO[];
  initialChain: ChainDTO | null;
  onSuccess?: (saved: ChainDTO) => void;
  onClusterMutated?: () => void;
}

function formatEntryPortInput(port: number): string {
  return port > 0 ? String(port) : '';
}

function applyHopsTransition(
  prev: ChainDraft,
  rawNextHops: ChainHopDraft[],
  nodesById: ReadonlyMap<number, NodeDTO>,
): {
  nextDraft: ChainDraft;
  inboundReset: boolean;
  entryPortCleared: boolean;
  autoSelected: AutoSelectedTransitInbound[];
} {
  const sanitizedHops = sanitizeHopTransitInboundTags(rawNextHops, nodesById);
  const { hops: nextHops, autoSelected } = autoSelectCompatibleTransitInbounds(
    prev.hops,
    sanitizedHops,
    nodesById,
  );
  let nextInboundTag = prev.clientInboundTag;
  let nextEntryPort = prev.entryPort;
  let inboundReset = false;
  let entryPortCleared = false;

  if (prev.clientInboundTag.trim() !== '') {
    const prevTermIdx = resolveTerminatingHopIdx(prev.hops, nodesById);
    const nextTermIdx = resolveTerminatingHopIdx(nextHops, nodesById);
    const prevTermNodeId = prevTermIdx >= 0 ? (prev.hops[prevTermIdx]?.nodeId ?? null) : null;
    const nextTermNodeId = nextTermIdx >= 0 ? (nextHops[nextTermIdx]?.nodeId ?? null) : null;

    if (prevTermNodeId !== nextTermNodeId) {
      nextInboundTag = '';
      inboundReset = true;
    } else if (prevTermIdx > 0 && nextTermIdx === 0 && prev.entryPort !== 0) {
      nextEntryPort = 0;
      entryPortCleared = true;
    }
  }

  return {
    nextDraft: {
      ...prev,
      hops: nextHops,
      clientInboundTag: nextInboundTag,
      entryPort: nextEntryPort,
    },
    inboundReset,
    entryPortCleared,
    autoSelected,
  };
}

function parseChainEntryPortInput(raw: string): { value: number | null; error: string | null } {
  if (raw.trim() === '') return { value: 0, error: null };
  return parseStrictPort(raw, { label: 'Entry port', allowZero: true });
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
  const [nameTouched, setNameTouched] = useState(false);
  const [submitError, setSubmitError] = useState<SubmitErrorState | null>(null);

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
      updateDraft(nextDraft);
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
    [nodesById, t, toast, updateDraft],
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
    (kind: ChainHopKind, id: number, insertAt?: number) => {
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
    setNameTouched(false);
    setSubmitError(null);
    resetDragState();
  }, [ready, initialChain, nodes, draft, baselineDraft, resetDragState, updateDraft]);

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
    updateDraft((prev) => ({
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
    updateDraft((prev) => ({
      ...prev,
      clientInboundTag: trimmed,
      entryPort: trimmed !== '' && isDirect ? 0 : prev.entryPort,
    }));
  };

  const handleEntryPortChange = (rawValue: string) => {
    setSubmitError(null);
    setEntryPortInput(rawValue);
    const check = parseChainEntryPortInput(rawValue);
    updateDraft((prev) => ({ ...prev, entryPort: check.value !== null ? check.value : Number.NaN }));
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
  const rawNameError = analysis.issues.find((i) => i.field === 'name')?.message;
  const nameError = nameTouched || Boolean(submitError) || draft.name.length > 0 ? rawNameError : undefined;

  return {
    isEditMode,
    draft,
    setDraft: updateDraft,
    entryPortInput,
    defaultEntryPort,
    setNameTouched,
    isDirty,
    analysis,
    submitError,
    setSubmitError,
    isSaving: saveMutation.isPending,
    submit: () => {
      setSubmitError(null);
      saveMutation.mutate(latestDraftRef.current);
    },
    nameError,
    labelError: analysis.issues.find((i) => i.field === 'label')?.message,
    portError: entryPortCheck.error ?? analysis.issues.find((i) => i.field === 'entryPort')?.message,
    inboundError: analysis.issues.find((i) => i.field === 'clientInboundTag')?.message,
    gatewayError: analysis.issues.find((i) => i.field === 'gatewayId')?.message,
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
