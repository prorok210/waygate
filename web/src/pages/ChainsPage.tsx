import { useCallback, useEffect, useState, type FormEvent } from "react";
import "../styles-infra.css";
import type { WaygateApiClient } from "../api/client";
import type {
  ChainDTO,
  ChainProbeResultDTO,
  CoreSpecDTO,
  GatewayDTO,
  NodeDTO
} from "../api/types";
import { ConfirmModal } from "../components/ConfirmModal";
import { executeConfirmedDelete } from "../components/confirmHelpers";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import {
  buildChainCreatePayload,
  buildChainPatchPayload,
  chainToFormState,
  emptyChainForm,
  parseChainsSubHash,
  validateChainForm,
  writeChainsSubHash,
  type ChainBuilderRoute,
  type ChainFormState
} from "./chainsHelpers";
import { ChainRouteBuilderView, ChainsTableSection } from "./ChainsSections";

interface ChainsPageProps {
  api: WaygateApiClient;
  initialChains?: ChainDTO[];
  initialNodes?: NodeDTO[];
  initialGateways?: GatewayDTO[];
  initialCores?: CoreSpecDTO[];
  initialModalOpen?: boolean;
  initialEditingChain?: ChainDTO | null;
  initialProbeResult?: ChainProbeResultDTO | null;
}

function useChainsData(
  api: WaygateApiClient,
  initialChains?: ChainDTO[],
  initialNodes?: NodeDTO[],
  initialGateways?: GatewayDTO[],
  initialCores?: CoreSpecDTO[]
) {
  const { t } = useI18n();
  const toast = useToast();
  const [chains, setChains] = useState<ChainDTO[]>(initialChains ?? []);
  const [nodes, setNodes] = useState<NodeDTO[]>(initialNodes ?? []);
  const [gateways, setGateways] = useState<GatewayDTO[]>(initialGateways ?? []);
  const [cores, setCores] = useState<CoreSpecDTO[]>(initialCores ?? []);
  const [boundSubscriptionsCount, setBoundSubscriptionsCount] = useState<number | null>(null);
  const [loading, setLoading] = useState(!initialChains);

  const loadAll = useCallback(async () => {
    setLoading(true);
    toast.dismiss("chains-load");
    try {
      const [chainsRes, nodesRes, gwRes, subsRes, coresRes] = await Promise.allSettled([
        api.listChains(),
        api.listNodes(),
        api.listGateways(),
        api.listSubscriptions(),
        api.listCores()
      ]);
      if (chainsRes.status !== "fulfilled") {
        throw chainsRes.reason;
      }
      if (nodesRes.status !== "fulfilled") {
        throw nodesRes.reason;
      }
      if (gwRes.status !== "fulfilled") {
        throw gwRes.reason;
      }
      setChains(chainsRes.value.items);
      setNodes(nodesRes.value.items);
      setGateways(gwRes.value.items);
      if (subsRes.status === "fulfilled") {
        setBoundSubscriptionsCount(
          subsRes.value.items.filter((sub) => sub.chain_ids.length > 0).length
        );
      }
      if (coresRes.status === "fulfilled" && Array.isArray(coresRes.value?.items)) {
        setCores(coresRes.value.items);
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("chains.loadError"), {
        id: "chains-load"
      });
    } finally {
      setLoading(false);
    }
  }, [api, t, toast]);

  useEffect(() => {
    if (initialChains && initialNodes && initialGateways) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const [chainsRes, nodesRes, gwRes, subsRes, coresRes] = await Promise.allSettled([
          initialChains ? Promise.resolve({ items: initialChains }) : api.listChains(),
          initialNodes ? Promise.resolve({ items: initialNodes }) : api.listNodes(),
          initialGateways ? Promise.resolve({ items: initialGateways }) : api.listGateways(),
          api.listSubscriptions(),
          initialCores ? Promise.resolve({ items: initialCores }) : api.listCores()
        ]);
        if (cancelled) {
          return;
        }
        if (chainsRes.status !== "fulfilled") {
          throw chainsRes.reason;
        }
        if (nodesRes.status !== "fulfilled") {
          throw nodesRes.reason;
        }
        if (gwRes.status !== "fulfilled") {
          throw gwRes.reason;
        }
        setChains(chainsRes.value.items);
        setNodes(nodesRes.value.items);
        setGateways(gwRes.value.items);
        if (subsRes.status === "fulfilled") {
          setBoundSubscriptionsCount(
            subsRes.value.items.filter((sub) => sub.chain_ids.length > 0).length
          );
        }
        if (coresRes.status === "fulfilled" && Array.isArray(coresRes.value?.items)) {
          setCores(coresRes.value.items);
        }
        toast.dismiss("chains-load");
      } catch (err) {
        if (!cancelled) {
          toast.error(err instanceof Error ? err.message : t("chains.loadError"), {
            id: "chains-load"
          });
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, initialChains, initialCores, initialGateways, initialNodes, t, toast]);

  return { chains, nodes, gateways, cores, boundSubscriptionsCount, loading, loadAll };
}

function resolveInitialBuilderRoute(
  initialModalOpen: boolean,
  initialEditingChain: ChainDTO | null
): ChainBuilderRoute {
  if (initialEditingChain) {
    return { mode: "edit", chainId: initialEditingChain.id };
  }
  if (initialModalOpen) {
    return { mode: "create" };
  }
  if (typeof window !== "undefined") {
    return parseChainsSubHash(window.location?.hash ?? "");
  }
  return { mode: "list" };
}

function useChainsProbeState(
  api: WaygateApiClient,
  chains: ChainDTO[],
  initialProbeResult: ChainProbeResultDTO | null
) {
  const { t } = useI18n();
  const toast = useToast();
  const [probingAll, setProbingAll] = useState(false);
  const [probingIds, setProbingIds] = useState<ReadonlySet<number>>(() => new Set());
  const [probeResults, setProbeResults] = useState<Record<number, ChainProbeResultDTO>>(() =>
    initialProbeResult ? { [initialProbeResult.chain_id]: initialProbeResult } : {}
  );

  const clearProbeResult = useCallback((chainId: number) => {
    setProbeResults((prev) => {
      if (!(chainId in prev)) {
        return prev;
      }
      const next = { ...prev };
      delete next[chainId];
      return next;
    });
  }, []);

  const handleProbe = useCallback(
    async (chain: ChainDTO, silent = false): Promise<ChainProbeResultDTO | null> => {
      setProbingIds((prev) => {
        const next = new Set(prev);
        next.add(chain.id);
        return next;
      });
      try {
        const res = await api.probeChain(chain.id);
        setProbeResults((prev) => ({ ...prev, [chain.id]: res }));
        if (!silent) {
          if (res.ok) {
            toast.success(t("chains.probeSuccessNotice", { name: chain.name }));
          } else {
            toast.warning(
              t("chains.probeFailNotice", { name: chain.name, error: res.error || "failed" })
            );
          }
        }
        return res;
      } catch (err) {
        if (!silent) {
          toast.error(err instanceof Error ? err.message : t("chains.probeError"));
        }
        return null;
      } finally {
        setProbingIds((prev) => {
          if (!prev.has(chain.id)) {
            return prev;
          }
          const next = new Set(prev);
          next.delete(chain.id);
          return next;
        });
      }
    },
    [api, t, toast]
  );

  const handleProbeAll = useCallback(async () => {
    if (chains.length === 0 || probingAll) {
      return;
    }
    const enabled = chains.filter((c) => c.enabled);
    const targets = enabled.length > 0 ? enabled : chains;
    setProbingAll(true);
    try {
      const results = await Promise.all(targets.map((chain) => handleProbe(chain, true)));
      const passed = results.filter((r) => r?.ok).length;
      if (passed === targets.length) {
        toast.success(t("chains.probeAllClean", { passed, total: targets.length }));
      } else {
        toast.warning(t("chains.probeAllPartial", { passed, total: targets.length }));
      }
    } finally {
      setProbingAll(false);
    }
  }, [chains, handleProbe, probingAll, t, toast]);

  return {
    probingAll,
    probingIds,
    probeResults,
    clearProbeResult,
    handleProbe,
    handleProbeAll
  };
}

function useChainsBuilderRoute(
  chains: ChainDTO[],
  initialModalOpen: boolean,
  initialEditingChain: ChainDTO | null
) {
  const [route, setRoute] = useState<ChainBuilderRoute>(() =>
    resolveInitialBuilderRoute(initialModalOpen, initialEditingChain)
  );
  const [editingOriginalChain, setEditingOriginalChain] = useState<ChainDTO | null>(
    initialEditingChain
  );
  const [formState, setFormState] = useState<ChainFormState>(() =>
    initialEditingChain ? chainToFormState(initialEditingChain) : emptyChainForm()
  );
  const [modalError, setModalError] = useState<string | null>(null);

  const openList = useCallback(() => {
    setModalError(null);
    setRoute({ mode: "list" });
    writeChainsSubHash({ mode: "list" });
  }, []);

  const openCreate = useCallback(() => {
    setEditingOriginalChain(null);
    setFormState(emptyChainForm());
    setModalError(null);
    setRoute({ mode: "create" });
    writeChainsSubHash({ mode: "create" });
  }, []);

  const openEdit = useCallback((chain: ChainDTO) => {
    setEditingOriginalChain(chain);
    setFormState(chainToFormState(chain));
    setModalError(null);
    setRoute({ mode: "edit", chainId: chain.id });
    writeChainsSubHash({ mode: "edit", chainId: chain.id });
  }, []);

  useEffect(() => {
    if (typeof window === "undefined") {
      return;
    }
    const onHashChange = () => {
      const next = parseChainsSubHash(window.location?.hash ?? "");
      setModalError(null);
      if (next.mode === "create") {
        setEditingOriginalChain(null);
        setFormState(emptyChainForm());
      } else if (next.mode === "edit") {
        const found = chains.find((c) => c.id === next.chainId) ?? null;
        setEditingOriginalChain(found);
        if (found) {
          setFormState(chainToFormState(found));
        }
      }
      setRoute(next);
    };
    window.addEventListener("hashchange", onHashChange);
    return () => window.removeEventListener("hashchange", onHashChange);
  }, [chains]);

  // Pure derived hydration for deep-linked #chains/<id>/edit when chains finish loading.
  const deepLinkedChain =
    route.mode === "edit" && formState.id !== route.chainId
      ? (chains.find((c) => c.id === route.chainId) ?? null)
      : null;
  const form = deepLinkedChain ? chainToFormState(deepLinkedChain) : formState;
  const resolvedOriginalChain = deepLinkedChain ?? editingOriginalChain;

  return {
    route,
    form,
    setForm: setFormState,
    editingOriginalChain: resolvedOriginalChain,
    modalError,
    setModalError,
    openList,
    openCreate,
    openEdit
  };
}

function useChainsActions(
  api: WaygateApiClient,
  data: ReturnType<typeof useChainsData>,
  initialModalOpen: boolean,
  initialEditingChain: ChainDTO | null,
  initialProbeResult: ChainProbeResultDTO | null
) {
  const { t, lang } = useI18n();
  const toast = useToast();
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const probe = useChainsProbeState(api, data.chains, initialProbeResult);
  const builder = useChainsBuilderRoute(data.chains, initialModalOpen, initialEditingChain);

  async function handleSave(event: FormEvent) {
    event.preventDefault();
    builder.setModalError(null);
    const validationErr = validateChainForm(builder.form, t, {
      nodes: data.nodes,
      lang,
      cores: data.cores
    });
    if (validationErr) {
      builder.setModalError(validationErr);
      return;
    }
    setBusyKey("save-chain");
    try {
      if (builder.form.id === null) {
        const created = await api.createChain(buildChainCreatePayload(builder.form));
        toast.success(t("chains.createSuccess", { name: created.name }));
      } else {
        const previousChain =
          builder.editingOriginalChain ??
          data.chains.find((c) => c.id === builder.form.id) ??
          null;
        const updated = await api.updateChain(
          builder.form.id,
          buildChainPatchPayload(builder.form, previousChain)
        );
        probe.clearProbeResult(builder.form.id);
        toast.success(t("chains.updateSuccess", { name: updated.name }));
      }
      builder.openList();
      await data.loadAll();
    } catch (err) {
      builder.setModalError(err instanceof Error ? err.message : t("chains.saveError"));
    } finally {
      setBusyKey(null);
    }
  }

  async function handleDelete(chain: ChainDTO) {
    setBusyKey(`del-${chain.id}`);
    try {
      await api.deleteChain(chain.id);
      probe.clearProbeResult(chain.id);
      toast.success(t("chains.deleteSuccess", { name: chain.name }));
      await data.loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("chains.deleteError"));
    } finally {
      setBusyKey(null);
    }
  }

  return {
    busyKey,
    ...probe,
    ...builder,
    handleSave,
    handleDelete
  };
}

export function ChainsPage({
  api,
  initialChains,
  initialNodes,
  initialGateways,
  initialCores,
  initialModalOpen = false,
  initialEditingChain = null,
  initialProbeResult = null
}: ChainsPageProps) {
  const { t } = useI18n();
  const data = useChainsData(api, initialChains, initialNodes, initialGateways, initialCores);
  const act = useChainsActions(
    api,
    data,
    initialModalOpen,
    initialEditingChain,
    initialProbeResult
  );
  const [pendingDeleteChain, setPendingDeleteChain] = useState<ChainDTO | null>(null);

  const isBuilderOpen = act.route.mode === "create" || act.route.mode === "edit";
  const activeChainForProbe =
    act.form.id !== null
      ? (data.chains.find((c) => c.id === act.form.id) ?? act.editingOriginalChain)
      : null;

  return (
    <>
      {isBuilderOpen ? (
        <ChainRouteBuilderView
          form={act.form}
          nodes={data.nodes}
          gateways={data.gateways}
          cores={data.cores}
          saving={act.busyKey === "save-chain"}
          probing={act.form.id !== null && act.probingIds.has(act.form.id)}
          probeResult={act.form.id !== null ? act.probeResults[act.form.id] : undefined}
          modalError={act.modalError}
          onChange={act.setForm}
          onRunProbe={
            activeChainForProbe ? () => void act.handleProbe(activeChainForProbe) : undefined
          }
          onClose={act.openList}
          onSubmit={(event) => void act.handleSave(event)}
        />
      ) : (
        <ChainsTableSection
          chains={data.chains}
          nodes={data.nodes}
          cores={data.cores}
          gateways={data.gateways}
          boundSubscriptionsCount={data.boundSubscriptionsCount}
          loading={data.loading}
          busyKey={act.busyKey}
          probingAll={act.probingAll}
          probingIds={act.probingIds}
          probeResults={act.probeResults}
          onRefresh={() => void data.loadAll()}
          onProbeAll={() => void act.handleProbeAll()}
          onCreate={act.openCreate}
          onProbe={(chain) => void act.handleProbe(chain)}
          onClearProbe={act.clearProbeResult}
          onEdit={act.openEdit}
          onDelete={setPendingDeleteChain}
        />
      )}

      <ConfirmModal
        open={pendingDeleteChain !== null}
        title={t("chains.deleteConfirmTitle")}
        message={
          pendingDeleteChain
            ? t("chains.deleteConfirmMessage", { name: pendingDeleteChain.name })
            : ""
        }
        busy={pendingDeleteChain !== null && act.busyKey === `del-${pendingDeleteChain.id}`}
        onClose={() => setPendingDeleteChain(null)}
        onConfirm={() =>
          void executeConfirmedDelete(
            pendingDeleteChain,
            () => setPendingDeleteChain(null),
            act.handleDelete
          )
        }
      />
    </>
  );
}
