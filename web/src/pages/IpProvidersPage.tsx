import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  IPCheckDTO,
  IPRotationDTO,
  NodeDTO,
  ProviderDTO,
  ProviderKind
} from "../api/types";
import { StatusBanners } from "../components/StatusBanners";
import {
  buildLatestByNodeFamily,
  buildRotationPlanPayload,
  fetchIpChecksHistory,
  fetchLatestIpChecksForNodes,
  isCloudIpAllocator,
  parseFilterNodeId
} from "./ipProvidersHelpers";
import {
  ActiveRotationCard,
  IpHealthSection,
  ProviderModal,
  ProvidersSection,
  RotationPlanForm,
  RotationsHistoryTable
} from "./IpProvidersSections";

interface IpProvidersPageProps {
  api: WaygateApiClient;
  initialNodes?: NodeDTO[];
  initialChecks?: IPCheckDTO[];
  initialProviders?: ProviderDTO[];
  initialRotations?: IPRotationDTO[];
  initialPlanProviderId?: number | null;
  initialPlanDnsProviderId?: number | null;
  initialProviderModalOpen?: boolean;
  initialProviderKind?: ProviderKind;
}

async function fetchIpProvidersBundle(api: WaygateApiClient, filterNodeId?: number) {
  const [nodesRes, historyItems, providersRes, rotationsRes] = await Promise.all([
    api.listNodes(),
    fetchIpChecksHistory(api, filterNodeId),
    api.listProviders(),
    api.listIpRotations()
  ]);
  const latestItems = await fetchLatestIpChecksForNodes(
    api,
    nodesRes.items,
    historyItems,
    filterNodeId === undefined
  );
  return {
    nodes: nodesRes.items,
    historyItems,
    latestItems,
    providers: providersRes.items,
    rotations: rotationsRes.items
  };
}

function useIpProvidersState(props: IpProvidersPageProps) {
  const { api, initialNodes, initialChecks, initialProviders, initialRotations } = props;
  const [nodes, setNodes] = useState<NodeDTO[]>(initialNodes ?? []);
  const [checks, setChecks] = useState<IPCheckDTO[]>(initialChecks ?? []);
  const [latestChecks, setLatestChecks] = useState<IPCheckDTO[]>(initialChecks ?? []);
  const [providers, setProviders] = useState<ProviderDTO[]>(initialProviders ?? []);
  const [rotations, setRotations] = useState<IPRotationDTO[]>(initialRotations ?? []);
  const [activeRotationId, setActiveRotationId] = useState<number | null>(
    initialRotations?.[0]?.id ?? null
  );
  const [planNodeId, setPlanNodeId] = useState<string>(
    initialNodes?.[0] ? String(initialNodes[0].id) : ""
  );
  const [checkNodeFilter, setCheckNodeFilter] = useState<string>("all");
  const checkNodeFilterRef = useRef<string>("all");
  const historyRequestIdRef = useRef(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const applyBundle = useCallback(
    (requestId: number, data: Awaited<ReturnType<typeof fetchIpProvidersBundle>>) => {
      setNodes(data.nodes);
      if (historyRequestIdRef.current === requestId) {
        setChecks(data.historyItems);
      }
      setLatestChecks(data.latestItems);
      setProviders(data.providers);
      setRotations(data.rotations);
      setPlanNodeId((prev) => prev || (data.nodes[0] ? String(data.nodes[0].id) : ""));
      setActiveRotationId((prev) =>
        prev !== null && data.rotations.some((r) => r.id === prev)
          ? prev
          : (data.rotations[0]?.id ?? null)
      );
    },
    []
  );

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError(null);
    const requestId = ++historyRequestIdRef.current;
    try {
      const filterNodeId = parseFilterNodeId(checkNodeFilterRef.current);
      applyBundle(requestId, await fetchIpProvidersBundle(api, filterNodeId));
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Не удалось загрузить состояние IP и провайдеров"
      );
    } finally {
      setLoading(false);
    }
  }, [api, applyBundle]);

  useEffect(() => {
    if (initialNodes || initialChecks || initialProviders || initialRotations) {
      return;
    }
    let cancelled = false;
    const requestId = ++historyRequestIdRef.current;
    void (async () => {
      try {
        const filterNodeId = parseFilterNodeId(checkNodeFilterRef.current);
        const data = await fetchIpProvidersBundle(api, filterNodeId);
        if (!cancelled) {
          applyBundle(requestId, data);
        }
      } catch (err) {
        if (!cancelled) {
          setError(
            err instanceof Error
              ? err.message
              : "Не удалось загрузить состояние IP и провайдеров"
          );
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, applyBundle, initialChecks, initialNodes, initialProviders, initialRotations]);

  const handleCheckNodeFilterChange = useCallback(
    async (nextFilter: string) => {
      checkNodeFilterRef.current = nextFilter;
      setCheckNodeFilter(nextFilter);
      const requestId = ++historyRequestIdRef.current;
      setError(null);
      try {
        const items = await fetchIpChecksHistory(api, parseFilterNodeId(nextFilter));
        if (historyRequestIdRef.current === requestId) {
          setChecks(items);
          setLatestChecks((prev) =>
            Array.from(buildLatestByNodeFamily([...prev, ...items]).values())
          );
        }
      } catch (err) {
        if (historyRequestIdRef.current === requestId) {
          setError(
            err instanceof Error ? err.message : "Не удалось загрузить историю проверок IP"
          );
        }
      }
    },
    [api]
  );

  return {
    nodes,
    checks,
    latestChecks,
    providers,
    rotations,
    setRotations,
    activeRotationId,
    setActiveRotationId,
    planNodeId,
    setPlanNodeId,
    checkNodeFilter,
    loading,
    error,
    setError,
    loadAll,
    handleCheckNodeFilterChange
  };
}

function useRotationPlanForm(
  api: WaygateApiClient,
  state: ReturnType<typeof useIpProvidersState>,
  runBusy: (key: string, fn: () => Promise<void>, fallbackErr: string) => Promise<void>,
  setNotice: (msg: string | null) => void,
  initialPlanProviderId: number | null,
  initialPlanDnsProviderId: number | null
) {
  const [planProviderId, setPlanProviderId] = useState<string>(
    initialPlanProviderId !== null ? String(initialPlanProviderId) : ""
  );
  const [planDnsProviderId, setPlanDnsProviderId] = useState<string>(
    initialPlanDnsProviderId !== null ? String(initialPlanDnsProviderId) : ""
  );
  const [planNewIpv4, setPlanNewIpv4] = useState("");
  const [planNewIpv6, setPlanNewIpv6] = useState("");
  const [planAllocateIpv4, setPlanAllocateIpv4] = useState(false);
  const [planAllocateIpv6, setPlanAllocateIpv6] = useState(false);
  const [planDomain, setPlanDomain] = useState("");

  const ipProviders = useMemo(
    () => state.providers.filter((p) => p.kind !== "cloudflare"),
    [state.providers]
  );
  const dnsProviders = useMemo(
    () => state.providers.filter((p) => p.kind === "cloudflare"),
    [state.providers]
  );
  const selectedIpProvider = useMemo(
    () => ipProviders.find((p) => String(p.id) === planProviderId) ?? null,
    [ipProviders, planProviderId]
  );
  const canAllocateCloudIp = isCloudIpAllocator(selectedIpProvider?.kind);

  function handleSelectIpProvider(nextId: string) {
    setPlanProviderId(nextId);
    const nextProv = ipProviders.find((p) => String(p.id) === nextId);
    if (!isCloudIpAllocator(nextProv?.kind)) {
      setPlanAllocateIpv4(false);
      setPlanAllocateIpv6(false);
    }
  }

  async function handlePlanRotation(event: FormEvent) {
    event.preventDefault();
    const nodeId = Number(state.planNodeId);
    if (!Number.isInteger(nodeId) || nodeId <= 0) {
      state.setError("Выберите целевой узел для ротации IP.");
      return;
    }
    await runBusy(
      "rot-plan",
      async () => {
        const created = await api.planIpRotation(
          buildRotationPlanPayload({
            nodeId,
            providerId: planProviderId,
            providerKind: selectedIpProvider?.kind ?? null,
            dnsProviderId: planDnsProviderId,
            newIpv4: planNewIpv4,
            newIpv6: planNewIpv6,
            allocateIpv4: planAllocateIpv4,
            allocateIpv6: planAllocateIpv6,
            domain: planDomain
          })
        );
        state.setRotations((prev) => [created, ...prev.filter((r) => r.id !== created.id)]);
        state.setActiveRotationId(created.id);
        setPlanNewIpv4("");
        setPlanNewIpv6("");
        setPlanAllocateIpv4(false);
        setPlanAllocateIpv6(false);
        setPlanDomain("");
        setNotice(`План замены IP #${created.id} создан (${created.state}).`);
      },
      "Не удалось создать план ротации"
    );
  }

  return {
    ipProviders,
    dnsProviders,
    planProviderId,
    setPlanProviderId,
    planDnsProviderId,
    setPlanDnsProviderId,
    planNewIpv4,
    setPlanNewIpv4,
    planNewIpv6,
    setPlanNewIpv6,
    planAllocateIpv4,
    setPlanAllocateIpv4,
    planAllocateIpv6,
    setPlanAllocateIpv6,
    planDomain,
    setPlanDomain,
    canAllocateCloudIp,
    handleSelectIpProvider,
    handlePlanRotation
  };
}

function useProviderModal(
  api: WaygateApiClient,
  loadAll: () => Promise<void>,
  runBusy: (key: string, fn: () => Promise<void>, fallbackErr: string) => Promise<void>,
  setNotice: (msg: string | null) => void,
  initialOpen: boolean,
  initialKind: ProviderKind
) {
  const [providerModalOpen, setProviderModalOpen] = useState(initialOpen);
  const [providerName, setProviderName] = useState("");
  const [providerKind, setProviderKind] = useState<ProviderKind>(initialKind);
  const [providerConfig, setProviderConfig] = useState<Record<string, string>>({});

  async function handleCreateProvider(event: FormEvent) {
    event.preventDefault();
    const cleanedConfig: Record<string, string> = {};
    for (const [k, v] of Object.entries(providerConfig)) {
      if (v.trim()) {
        cleanedConfig[k] = v.trim();
      }
    }
    await runBusy(
      "create-provider",
      async () => {
        const created = await api.createProvider({
          name: providerName.trim(),
          kind: providerKind,
          config: cleanedConfig
        });
        setProviderName("");
        setProviderConfig({});
        setProviderModalOpen(false);
        setNotice(`Провайдер «${created.name}» (${created.kind}) добавлен.`);
        await loadAll();
      },
      "Ошибка добавления провайдера"
    );
  }

  return {
    providerModalOpen,
    setProviderModalOpen,
    providerName,
    setProviderName,
    providerKind,
    setProviderKind,
    providerConfig,
    setProviderConfig,
    handleCreateProvider
  };
}

function useIpOpsHandlers(
  api: WaygateApiClient,
  state: ReturnType<typeof useIpProvidersState>,
  plan: ReturnType<typeof useRotationPlanForm>,
  runBusy: (key: string, fn: () => Promise<void>, fallbackErr: string) => Promise<void>,
  setNotice: (msg: string | null) => void
) {
  function handleRunChecks(nodeId?: number) {
    void runBusy(
      nodeId ? `check-${nodeId}` : "check-all",
      async () => {
        const res = await api.runIpChecks(nodeId);
        setNotice(`Выполнено проверок IP: ${res.items.length}.`);
        await state.loadAll();
      },
      "Не удалось запустить проверку IP"
    );
  }

  function handleRotationAction(
    rot: IPRotationDTO,
    action: "gate" | "cutover" | "verify" | "rollback"
  ) {
    const runners = {
      gate: () => api.gateIpRotation(rot.id),
      cutover: () => api.cutoverIpRotation(rot.id),
      verify: () => api.verifyIpRotation(rot.id),
      rollback: () => api.rollbackIpRotation(rot.id)
    };
    void runBusy(
      `rot-${action}-${rot.id}`,
      async () => {
        const updated = await runners[action]();
        state.setRotations((prev) =>
          prev.map((item) => (item.id === updated.id ? updated : item))
        );
        state.setActiveRotationId(updated.id);
        setNotice(`Ротация #${updated.id}: шаг ${action} -> состояние ${updated.state}.`);
      },
      `Ошибка шага ${action}`
    );
  }

  function handleDeleteProvider(provider: ProviderDTO) {
    void runBusy(
      `del-prov-${provider.id}`,
      async () => {
        await api.deleteProvider(provider.id);
        if (plan.planProviderId === String(provider.id)) {
          plan.setPlanProviderId("");
          plan.setPlanAllocateIpv4(false);
          plan.setPlanAllocateIpv6(false);
        }
        if (plan.planDnsProviderId === String(provider.id)) {
          plan.setPlanDnsProviderId("");
        }
        setNotice(`Провайдер «${provider.name}» удалён.`);
        await state.loadAll();
      },
      "Не удалось удалить провайдер"
    );
  }

  return { handleRunChecks, handleRotationAction, handleDeleteProvider };
}

function RotationWizardSection(props: {
  state: ReturnType<typeof useIpProvidersState>;
  plan: ReturnType<typeof useRotationPlanForm>;
  activeRotation: IPRotationDTO | null;
  busyKey: string | null;
  onRotationAction: (
    rot: IPRotationDTO,
    action: "gate" | "cutover" | "verify" | "rollback"
  ) => void;
}) {
  const { state, plan, activeRotation, busyKey, onRotationAction } = props;
  return (
    <section className="wg-card" aria-label="Мастер замены IP">
      <div className="wg-card-header">
        <div>
          <h2 className="wg-card-title">Пошаговый мастер замены IP</h2>
          <p className="wg-card-subtitle">
            Plan → Gate pre-check → Cutover → Verify → Completed (с откатом на каждом шаге)
          </p>
        </div>
      </div>
      <RotationPlanForm
        nodes={state.nodes}
        ipProviders={plan.ipProviders}
        dnsProviders={plan.dnsProviders}
        planNodeId={state.planNodeId}
        planProviderId={plan.planProviderId}
        planDnsProviderId={plan.planDnsProviderId}
        planNewIpv4={plan.planNewIpv4}
        planNewIpv6={plan.planNewIpv6}
        planAllocateIpv4={plan.planAllocateIpv4}
        planAllocateIpv6={plan.planAllocateIpv6}
        planDomain={plan.planDomain}
        canAllocateCloudIp={plan.canAllocateCloudIp}
        submitting={busyKey === "rot-plan"}
        onPlanNodeIdChange={state.setPlanNodeId}
        onPlanProviderIdChange={plan.handleSelectIpProvider}
        onPlanDnsProviderIdChange={plan.setPlanDnsProviderId}
        onPlanNewIpv4Change={plan.setPlanNewIpv4}
        onPlanNewIpv6Change={plan.setPlanNewIpv6}
        onToggleAllocateIpv4={(checked) => {
          plan.setPlanAllocateIpv4(checked);
          if (checked) {
            plan.setPlanNewIpv4("");
          }
        }}
        onToggleAllocateIpv6={(checked) => {
          plan.setPlanAllocateIpv6(checked);
          if (checked) {
            plan.setPlanNewIpv6("");
          }
        }}
        onPlanDomainChange={plan.setPlanDomain}
        onSubmit={(event) => void plan.handlePlanRotation(event)}
      />
      {activeRotation ? (
        <ActiveRotationCard
          rotation={activeRotation}
          busyKey={busyKey}
          onAction={onRotationAction}
        />
      ) : null}
      <RotationsHistoryTable
        rotations={state.rotations}
        onSelect={state.setActiveRotationId}
      />
    </section>
  );
}

export function IpProvidersPage(props: IpProvidersPageProps) {
  const {
    api,
    initialPlanProviderId = null,
    initialPlanDnsProviderId = null,
    initialProviderModalOpen = false,
    initialProviderKind = "manual"
  } = props;

  const state = useIpProvidersState(props);
  const { setError } = state;
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const runBusy = useCallback(
    async (key: string, fn: () => Promise<void>, fallbackErr: string) => {
      setBusyKey(key);
      setError(null);
      try {
        await fn();
      } catch (err) {
        setError(err instanceof Error ? err.message : fallbackErr);
      } finally {
        setBusyKey(null);
      }
    },
    [setError]
  );

  const plan = useRotationPlanForm(
    api,
    state,
    runBusy,
    setNotice,
    initialPlanProviderId,
    initialPlanDnsProviderId
  );
  const provModal = useProviderModal(
    api,
    state.loadAll,
    runBusy,
    setNotice,
    initialProviderModalOpen,
    initialProviderKind
  );
  const ops = useIpOpsHandlers(api, state, plan, runBusy, setNotice);

  const latestByNodeFamily = useMemo(
    () => buildLatestByNodeFamily(state.latestChecks),
    [state.latestChecks]
  );
  const filteredChecks = useMemo(
    () =>
      state.checkNodeFilter === "all"
        ? state.checks
        : state.checks.filter((chk) => String(chk.node_id) === state.checkNodeFilter),
    [state.checkNodeFilter, state.checks]
  );
  const activeRotation = useMemo(
    () => state.rotations.find((r) => r.id === state.activeRotationId) ?? null,
    [state.activeRotationId, state.rotations]
  );

  return (
    <>
      <StatusBanners
        error={state.error}
        notice={notice}
        onDismissError={() => state.setError(null)}
        onDismissNotice={() => setNotice(null)}
      />

      <IpHealthSection
        nodes={state.nodes}
        latestByNodeFamily={latestByNodeFamily}
        filteredChecks={filteredChecks}
        checkNodeFilter={state.checkNodeFilter}
        loading={state.loading}
        busyKey={busyKey}
        onRunChecks={ops.handleRunChecks}
        onRefresh={() => void state.loadAll()}
        onFilterChange={(next) => void state.handleCheckNodeFilterChange(next)}
      />

      <RotationWizardSection
        state={state}
        plan={plan}
        activeRotation={activeRotation}
        busyKey={busyKey}
        onRotationAction={ops.handleRotationAction}
      />

      <ProvidersSection
        providers={state.providers}
        busyKey={busyKey}
        onOpenCreate={() => {
          provModal.setProviderName("");
          provModal.setProviderKind("manual");
          provModal.setProviderConfig({});
          provModal.setProviderModalOpen(true);
        }}
        onDelete={ops.handleDeleteProvider}
      />

      <ProviderModal
        open={provModal.providerModalOpen}
        providerName={provModal.providerName}
        providerKind={provModal.providerKind}
        providerConfig={provModal.providerConfig}
        submitting={busyKey === "create-provider"}
        onNameChange={provModal.setProviderName}
        onKindChange={provModal.setProviderKind}
        setProviderConfig={provModal.setProviderConfig}
        onClose={() => {
          provModal.setProviderConfig({});
          provModal.setProviderModalOpen(false);
        }}
        onSubmit={(event) => void provModal.handleCreateProvider(event)}
      />
    </>
  );
}
