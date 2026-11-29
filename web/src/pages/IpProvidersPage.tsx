import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import "../styles-ops.css";
import type { WaygateApiClient } from "../api/client";
import type {
  IPCheckDTO,
  IPRotationDTO,
  NodeDTO,
  ProviderCategory,
  ProviderDTO,
  ProviderDescriptorDTO,
  ProviderKind
} from "../api/types";
import { ConfirmModal } from "../components/ConfirmModal";
import { executeConfirmedDelete } from "../components/confirmHelpers";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import {
  BUILTIN_PROVIDER_CATALOG,
  buildLatestByNodeFamily,
  buildProviderCreatePayload,
  buildRotationPlanPayload,
  defaultKindForCategory,
  executeRotationAction,
  fetchIpChecksHistory,
  fetchIpProvidersBundle,
  isCloudIpAllocator,
  parseFilterNodeId,
  providerCategoryForKind,
  type IpRotationActionKind
} from "./ipProvidersHelpers";
import {
  ActiveRotationCard,
  ConfiguredProvidersOverviewCard,
  IpHealthSection,
  NodeIpStatusStrip,
  ProviderModal,
  ProvidersSection,
  RotationPlanForm,
  RotationsHistoryTable
} from "./IpProvidersSections";

export type IpSectionTab = "rotation" | "providers" | "health";

interface IpProvidersPageProps {
  api: WaygateApiClient;
  initialNodes?: NodeDTO[];
  initialChecks?: IPCheckDTO[];
  initialProviders?: ProviderDTO[];
  initialCatalog?: ProviderDescriptorDTO[];
  initialRotations?: IPRotationDTO[];
  initialPlanProviderId?: number | null;
  initialPlanDnsProviderId?: number | null;
  initialProviderModalOpen?: boolean;
  initialProviderKind?: ProviderKind;
  initialProviderTab?: ProviderCategory;
  initialSection?: IpSectionTab;
}

function useInitialIpProvidersLoad(
  props: IpProvidersPageProps,
  checkNodeFilterRef: { current: string },
  historyRequestIdRef: { current: number },
  applyBundle: (
    requestId: number,
    data: Awaited<ReturnType<typeof fetchIpProvidersBundle>>
  ) => void,
  onError: (err: string) => void
) {
  const { t } = useI18n();
  const {
    api,
    initialNodes,
    initialChecks,
    initialProviders,
    initialCatalog,
    initialRotations
  } = props;

  useEffect(() => {
    if (
      initialNodes ||
      initialChecks ||
      initialProviders ||
      initialRotations ||
      initialCatalog
    ) {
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
          onError(err instanceof Error ? err.message : t("ip.loadError"));
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [
    api,
    applyBundle,
    checkNodeFilterRef,
    historyRequestIdRef,
    initialCatalog,
    initialChecks,
    initialNodes,
    initialProviders,
    initialRotations,
    onError,
    t
  ]);
}

function useIpProvidersState(props: IpProvidersPageProps) {
  const { t } = useI18n();
  const toast = useToast();
  const {
    api,
    initialNodes,
    initialChecks,
    initialProviders,
    initialCatalog,
    initialRotations
  } = props;
  const [nodes, setNodes] = useState<NodeDTO[]>(initialNodes ?? []);
  const [checks, setChecks] = useState<IPCheckDTO[]>(initialChecks ?? []);
  const [latestChecks, setLatestChecks] = useState<IPCheckDTO[]>(initialChecks ?? []);
  const [vmProviders, setVmProviders] = useState<ProviderDTO[]>(
    () => initialProviders?.filter((p) => p.category !== "dns") ?? []
  );
  const [dnsProviders, setDnsProviders] = useState<ProviderDTO[]>(
    () => initialProviders?.filter((p) => p.category === "dns") ?? []
  );
  const [catalog, setCatalog] = useState<ProviderDescriptorDTO[]>(
    () => initialCatalog ?? BUILTIN_PROVIDER_CATALOG
  );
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

  const reportLoadError = useCallback(
    (msg: string) => toast.error(msg, { id: "ip-load" }),
    [toast]
  );

  const applyBundle = useCallback(
    (requestId: number, data: Awaited<ReturnType<typeof fetchIpProvidersBundle>>) => {
      toast.dismiss("ip-load");
      setNodes(data.nodes);
      if (historyRequestIdRef.current === requestId) {
        setChecks(data.historyItems);
      }
      setLatestChecks(data.latestItems);
      setVmProviders(data.vmProviders);
      setDnsProviders(data.dnsProviders);
      setCatalog(data.catalog);
      setRotations(data.rotations);
      setPlanNodeId((prev) => prev || (data.nodes[0] ? String(data.nodes[0].id) : ""));
      setActiveRotationId((prev) =>
        prev !== null && data.rotations.some((r) => r.id === prev)
          ? prev
          : (data.rotations[0]?.id ?? null)
      );
    },
    [toast]
  );

  const loadAll = useCallback(async () => {
    setLoading(true);
    toast.dismiss("ip-load");
    const requestId = ++historyRequestIdRef.current;
    try {
      const filterNodeId = parseFilterNodeId(checkNodeFilterRef.current);
      applyBundle(requestId, await fetchIpProvidersBundle(api, filterNodeId));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("ip.loadError"), { id: "ip-load" });
    } finally {
      setLoading(false);
    }
  }, [api, applyBundle, t, toast]);

  useInitialIpProvidersLoad(
    props,
    checkNodeFilterRef,
    historyRequestIdRef,
    applyBundle,
    reportLoadError
  );

  const handleCheckNodeFilterChange = useCallback(
    async (nextFilter: string) => {
      checkNodeFilterRef.current = nextFilter;
      setCheckNodeFilter(nextFilter);
      const requestId = ++historyRequestIdRef.current;
      toast.dismiss("ip-history");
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
          toast.error(err instanceof Error ? err.message : t("ip.historyError"), {
            id: "ip-history"
          });
        }
      }
    },
    [api, t, toast]
  );

  return {
    nodes,
    checks,
    latestChecks,
    vmProviders,
    dnsProviders,
    catalog,
    rotations,
    setRotations,
    activeRotationId,
    setActiveRotationId,
    planNodeId,
    setPlanNodeId,
    checkNodeFilter,
    loading,
    loadAll,
    handleCheckNodeFilterChange
  };
}

function useRotationPlanForm(
  api: WaygateApiClient,
  state: ReturnType<typeof useIpProvidersState>,
  runBusy: (key: string, fn: () => Promise<void>, fallbackErr: string) => Promise<void>,
  initialPlanProviderId: number | null,
  initialPlanDnsProviderId: number | null
) {
  const { t } = useI18n();
  const toast = useToast();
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

  const selectedIpProvider = useMemo(
    () => state.vmProviders.find((p) => String(p.id) === planProviderId) ?? null,
    [state.vmProviders, planProviderId]
  );
  const canAllocateCloudIp = isCloudIpAllocator(selectedIpProvider?.kind, state.catalog);

  function handleSelectIpProvider(nextId: string) {
    setPlanProviderId(nextId);
    const nextProv = state.vmProviders.find((p) => String(p.id) === nextId);
    if (!isCloudIpAllocator(nextProv?.kind, state.catalog)) {
      setPlanAllocateIpv4(false);
      setPlanAllocateIpv6(false);
    }
  }

  async function handlePlanRotation(event: FormEvent) {
    event.preventDefault();
    const nodeId = Number(state.planNodeId);
    if (!Number.isInteger(nodeId) || nodeId <= 0) {
      toast.warning(t("ip.selectNodeRequired"));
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
            canAllocateIp: canAllocateCloudIp,
            catalog: state.catalog,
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
        toast.success(
          t("ip.planCreated", {
            id: created.id,
            state: t(`ip.stateLabels.${created.state}`)
          })
        );
      },
      t("ip.planError")
    );
  }

  return {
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
  catalog: ProviderDescriptorDTO[],
  loadAll: () => Promise<void>,
  initialOpen: boolean,
  initialKind: ProviderKind
) {
  const { t } = useI18n();
  const toast = useToast();
  const [providerModalOpen, setProviderModalOpen] = useState(initialOpen);
  const [modalCategory, setModalCategory] = useState<ProviderCategory>(
    providerCategoryForKind(initialKind, catalog)
  );
  const [providerName, setProviderName] = useState("");
  const [providerKind, setProviderKind] = useState<ProviderKind>(initialKind);
  const [providerConfig, setProviderConfig] = useState<Record<string, string>>({});
  const [providerModalError, setProviderModalError] = useState<string | null>(null);
  const [providerSubmitting, setProviderSubmitting] = useState(false);

  function openForCategory(category: ProviderCategory) {
    setModalCategory(category);
    setProviderName("");
    setProviderKind(defaultKindForCategory(catalog, category));
    setProviderConfig({});
    setProviderModalError(null);
    setProviderModalOpen(true);
  }

  async function handleCreateProvider(event: FormEvent) {
    event.preventDefault();
    setProviderSubmitting(true);
    setProviderModalError(null);
    try {
      const created = await api.createProvider(
        buildProviderCreatePayload(providerName, providerKind, providerConfig)
      );
      setProviderName("");
      setProviderConfig({});
      setProviderModalOpen(false);
      toast.success(t("ip.providerAdded", { name: created.name }));
      await loadAll();
    } catch (err) {
      setProviderModalError(err instanceof Error ? err.message : t("ip.providerSaveError"));
    } finally {
      setProviderSubmitting(false);
    }
  }

  return {
    providerModalOpen,
    setProviderModalOpen,
    modalCategory,
    providerName,
    setProviderName,
    providerKind,
    setProviderKind,
    providerConfig,
    setProviderConfig,
    providerModalError,
    setProviderModalError,
    providerSubmitting,
    openForCategory,
    handleCreateProvider
  };
}

function useIpOpsHandlers(
  api: WaygateApiClient,
  state: ReturnType<typeof useIpProvidersState>,
  plan: ReturnType<typeof useRotationPlanForm>,
  runBusy: (key: string, fn: () => Promise<void>, fallbackErr: string) => Promise<void>
) {
  const { t } = useI18n();
  const toast = useToast();

  function handleRunChecks(nodeId?: number) {
    void runBusy(
      nodeId ? `check-${nodeId}` : "check-all",
      async () => {
        const res = await api.runIpChecks(nodeId);
        toast.success(t("ip.checksComplete", { count: res.items.length }));
        await state.loadAll();
      },
      t("ip.checkError")
    );
  }

  function handleRotationAction(rot: IPRotationDTO, action: IpRotationActionKind) {
    void runBusy(
      `rot-${action}-${rot.id}`,
      async () => {
        await executeRotationAction(api, rot, action, {
          setRotations: state.setRotations,
          setActiveRotationId: state.setActiveRotationId,
          setNotice: (msg) => {
            if (msg) {
              toast.success(msg);
            }
          },
          loadAll: state.loadAll,
          t
        });
      },
      t("ip.planError")
    );
  }

  function handleDeleteProvider(provider: ProviderDTO): Promise<void> {
    return runBusy(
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
        toast.success(t("ip.providerDeleted", { name: provider.name }));
        await state.loadAll();
      },
      t("ip.providerDeleteError")
    );
  }

  return { handleRunChecks, handleRotationAction, handleDeleteProvider };
}

function RotationWizardSection({
  state,
  plan,
  activeRotation,
  busyKey,
  onRotationAction
}: {
  state: ReturnType<typeof useIpProvidersState>;
  plan: ReturnType<typeof useRotationPlanForm>;
  activeRotation: IPRotationDTO | null;
  busyKey: string | null;
  onRotationAction: (
    rot: IPRotationDTO,
    action: "gate" | "cutover" | "verify" | "rollback"
  ) => void;
}) {
  const { t } = useI18n();
  return (
    <section className="wg-card wg-ops-card" aria-label={t("ip.wizardTitle")}>
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <h2 className="wg-card-title">{t("ip.wizardTitle")}</h2>
          <p className="wg-card-subtitle">{t("ip.wizardSubtitle")}</p>
        </div>
      </div>
      {activeRotation ? (
        <ActiveRotationCard
          rotation={activeRotation}
          busyKey={busyKey}
          onAction={onRotationAction}
        />
      ) : null}
      <RotationPlanForm
        nodes={state.nodes}
        ipProviders={state.vmProviders}
        dnsProviders={state.dnsProviders}
        catalog={state.catalog}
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
      <RotationsHistoryTable
        rotations={state.rotations}
        onSelect={state.setActiveRotationId}
      />
    </section>
  );
}

function IpSectionTabsBar({
  activeSection,
  rotationsCount,
  providersCount,
  checksCount,
  onSelect
}: {
  activeSection: IpSectionTab;
  rotationsCount: number;
  providersCount: number;
  checksCount: number;
  onSelect: (tab: IpSectionTab) => void;
}) {
  const { t } = useI18n();
  const tabs: Array<{ id: IpSectionTab; label: string; count: number }> = [
    { id: "rotation", label: t("ip.tabRotation"), count: rotationsCount },
    { id: "providers", label: t("ip.tabProviders"), count: providersCount },
    { id: "health", label: t("ip.tabHealth"), count: checksCount }
  ];

  return (
    <div className="wg-tabs" role="tablist" aria-label={t("ip.tabsAria")}>
      {tabs.map((tab) => (
        <button
          key={tab.id}
          type="button"
          role="tab"
          aria-selected={activeSection === tab.id}
          className={`wg-tab-btn ${activeSection === tab.id ? "is-active" : ""}`}
          onClick={() => onSelect(tab.id)}
        >
          <span>{tab.label}</span>
          {tab.count > 0 ? <span className="wg-tab-count wg-tabular">{tab.count}</span> : null}
        </button>
      ))}
    </div>
  );
}

function IpSectionContent({
  activeSection,
  activeProviderTab,
  state,
  plan,
  ops,
  provModal,
  latestByNodeFamily,
  filteredChecks,
  activeRotation,
  busyKey,
  onSelectSection,
  onSelectProviderTab,
  onRequestDeleteProvider
}: {
  activeSection: IpSectionTab;
  activeProviderTab: ProviderCategory;
  state: ReturnType<typeof useIpProvidersState>;
  plan: ReturnType<typeof useRotationPlanForm>;
  ops: ReturnType<typeof useIpOpsHandlers>;
  provModal: ReturnType<typeof useProviderModal>;
  latestByNodeFamily: Map<string, IPCheckDTO>;
  filteredChecks: IPCheckDTO[];
  activeRotation: IPRotationDTO | null;
  busyKey: string | null;
  onSelectSection: (tab: IpSectionTab) => void;
  onSelectProviderTab: (tab: ProviderCategory) => void;
  onRequestDeleteProvider: (provider: ProviderDTO) => void;
}) {
  if (activeSection === "providers") {
    return (
      <ProvidersSection
        vmProviders={state.vmProviders}
        dnsProviders={state.dnsProviders}
        catalog={state.catalog}
        activeProviderTab={activeProviderTab}
        busyKey={busyKey}
        onTabChange={onSelectProviderTab}
        onOpenCreate={provModal.openForCategory}
        onDelete={onRequestDeleteProvider}
      />
    );
  }
  if (activeSection === "health") {
    return (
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
    );
  }
  return (
    <div className="wg-ops-stack">
      <NodeIpStatusStrip
        nodes={state.nodes}
        latestByNodeFamily={latestByNodeFamily}
        checksCount={state.checks.length}
        busyKey={busyKey}
        onRunChecks={ops.handleRunChecks}
        onOpenHistory={() => onSelectSection("health")}
      />
      <div className="wg-ops-ip-split">
        <ConfiguredProvidersOverviewCard
          vmProviders={state.vmProviders}
          dnsProviders={state.dnsProviders}
          catalog={state.catalog}
          selectedVmProviderId={plan.planProviderId}
          selectedDnsProviderId={plan.planDnsProviderId}
          busyKey={busyKey}
          onSelectProvider={(prov) => {
            if (prov.category === "dns") {
              plan.setPlanDnsProviderId(String(prov.id));
            } else {
              plan.handleSelectIpProvider(String(prov.id));
            }
          }}
          onOpenProvidersTab={(category) => {
            onSelectProviderTab(category);
            onSelectSection("providers");
          }}
          onOpenCreate={provModal.openForCategory}
          onDelete={onRequestDeleteProvider}
        />
        <RotationWizardSection
          state={state}
          plan={plan}
          activeRotation={activeRotation}
          busyKey={busyKey}
          onRotationAction={ops.handleRotationAction}
        />
      </div>
    </div>
  );
}

export function IpProvidersPage(props: IpProvidersPageProps) {
  const {
    api,
    initialPlanProviderId = null,
    initialPlanDnsProviderId = null,
    initialProviderModalOpen = false,
    initialProviderKind = "hetzner",
    initialProviderTab = "vm",
    initialSection = "rotation"
  } = props;

  const { t } = useI18n();
  const toast = useToast();
  const state = useIpProvidersState(props);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [pendingDeleteProvider, setPendingDeleteProvider] = useState<ProviderDTO | null>(null);
  const [activeSection, setActiveSection] = useState<IpSectionTab>(initialSection);
  const [activeProviderTab, setActiveProviderTab] =
    useState<ProviderCategory>(initialProviderTab);

  const runBusy = useCallback(
    async (key: string, fn: () => Promise<void>, fallbackErr: string) => {
      setBusyKey(key);
      try {
        await fn();
      } catch (err) {
        toast.error(err instanceof Error ? err.message : fallbackErr);
      } finally {
        setBusyKey(null);
      }
    },
    [toast]
  );

  const plan = useRotationPlanForm(
    api,
    state,
    runBusy,
    initialPlanProviderId,
    initialPlanDnsProviderId
  );
  const provModal = useProviderModal(
    api,
    state.catalog,
    state.loadAll,
    initialProviderModalOpen,
    initialProviderKind
  );
  const ops = useIpOpsHandlers(api, state, plan, runBusy);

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
      <IpSectionTabsBar
        activeSection={activeSection}
        rotationsCount={state.rotations.length}
        providersCount={state.vmProviders.length + state.dnsProviders.length}
        checksCount={state.checks.length}
        onSelect={setActiveSection}
      />

      <IpSectionContent
        activeSection={activeSection}
        activeProviderTab={activeProviderTab}
        state={state}
        plan={plan}
        ops={ops}
        provModal={provModal}
        latestByNodeFamily={latestByNodeFamily}
        filteredChecks={filteredChecks}
        activeRotation={activeRotation}
        busyKey={busyKey}
        onSelectSection={setActiveSection}
        onSelectProviderTab={setActiveProviderTab}
        onRequestDeleteProvider={setPendingDeleteProvider}
      />

      <ProviderModal
        open={provModal.providerModalOpen}
        category={provModal.modalCategory}
        catalog={state.catalog}
        providerName={provModal.providerName}
        providerKind={provModal.providerKind}
        providerConfig={provModal.providerConfig}
        submitting={provModal.providerSubmitting || busyKey === "create-provider"}
        modalError={provModal.providerModalError}
        onNameChange={provModal.setProviderName}
        onKindChange={provModal.setProviderKind}
        setProviderConfig={provModal.setProviderConfig}
        onClose={() => {
          provModal.setProviderConfig({});
          provModal.setProviderModalError(null);
          provModal.setProviderModalOpen(false);
        }}
        onSubmit={(event) => void provModal.handleCreateProvider(event)}
      />

      <ConfirmModal
        open={pendingDeleteProvider !== null}
        title={t("ip.deleteProviderConfirmTitle")}
        message={
          pendingDeleteProvider
            ? t("ip.deleteProviderConfirmMessage", { name: pendingDeleteProvider.name })
            : ""
        }
        busy={
          pendingDeleteProvider !== null && busyKey === `del-prov-${pendingDeleteProvider.id}`
        }
        onClose={() => setPendingDeleteProvider(null)}
        onConfirm={() =>
          void executeConfirmedDelete(
            pendingDeleteProvider,
            () => setPendingDeleteProvider(null),
            ops.handleDeleteProvider
          )
        }
      />
    </>
  );
}
