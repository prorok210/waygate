import {
  useEffect,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode
} from "react";
import { createPortal } from "react-dom";
import "../styles-infra.css";
import type { WaygateApiClient } from "../api/client";
import type {
  ChainDTO,
  CoreSpecDTO,
  IPFamily,
  MetricsTimeseriesDTO,
  NodeDTO,
  NodeDetailDTO,
  NodeHostInfoDTO,
  ProviderDTO
} from "../api/types";
import { CloseIcon, EditIcon, RefreshIcon } from "../components/Icons";
import {
  handleModalKeyDown,
  isModalFocusable,
  isTopmostDialog,
  MODAL_FOCUSABLE_SELECTOR
} from "../components/modalHelpers";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import { shortHash } from "../utils/format";
import { NodeCoreConfigTab } from "./NodeCoreConfigTab";
import { formatNodeCoreBadge, formatRotateIPToast } from "./nodeDetailHelpers";
import { resolveNodeHealthState } from "./nodesAuditHelpers";
import {
  NodeDetailSettingsSection,
  NodeHostInfoSection,
  NodeMetricsChartsSection,
  NodeNetworkRealityConfigSection,
  NodeProviderActionsSection,
  NodeVpnContextSection,
  RebootServerConfirmModal,
  RotateIPConfirmModal
} from "./NodeDetailSections";
import { useNodeDetailData } from "./useNodeDetailData";

export type NodeDetailTab = "overview" | "settings" | "core-config";

export interface NodeDetailModalProps {
  api: WaygateApiClient;
  node: NodeDTO | null;
  cores?: CoreSpecDTO[];
  chains?: ChainDTO[];
  nodes?: NodeDTO[];
  providers?: ProviderDTO[];
  initialTab?: NodeDetailTab;
  onClose: () => void;
  onNodeMutated: () => Promise<void>;
  onEditNode: (node: NodeDTO) => void;
  initialDetail?: NodeDetailDTO | null;
  initialHostInfo?: NodeHostInfoDTO | null;
  initialHostInfoError?: string | null;
  initialTimeseries?: MetricsTimeseriesDTO | null;
  initialRotateModalOpen?: boolean;
  initialRebootModalOpen?: boolean;
}

function getFocusableElements(container: HTMLElement): HTMLElement[] {
  return Array.from(container.querySelectorAll<HTMLElement>(MODAL_FOCUSABLE_SELECTOR)).filter(
    isModalFocusable
  );
}

function NodeInspectorDrawerShell({
  title,
  onClose,
  header,
  tabsBar,
  actionBar,
  children
}: {
  title: string;
  onClose: () => void;
  header: ReactNode;
  tabsBar: ReactNode;
  actionBar?: ReactNode;
  children: ReactNode;
}) {
  const dialogRef = useRef<HTMLDivElement | null>(null);
  const onCloseRef = useRef(onClose);

  useEffect(() => {
    onCloseRef.current = onClose;
  }, [onClose]);

  useEffect(() => {
    if (typeof window === "undefined") {
      return;
    }
    const previousActive =
      typeof document !== "undefined" ? (document.activeElement as HTMLElement | null) : null;

    if (
      dialogRef.current &&
      typeof document !== "undefined" &&
      !dialogRef.current.contains(document.activeElement)
    ) {
      dialogRef.current.focus();
    }

    const onKeyDown = (event: KeyboardEvent) => {
      if (!dialogRef.current || typeof document === "undefined") {
        return;
      }
      const topmost = isTopmostDialog(
        document.querySelectorAll('[role="dialog"]'),
        dialogRef.current
      );
      const active = document.activeElement as HTMLElement | null;
      handleModalKeyDown({
        event,
        dialog: dialogRef.current,
        topmost,
        getFocusables: () =>
          dialogRef.current ? getFocusableElements(dialogRef.current) : [],
        activeElement: active,
        dialogContainsActive: Boolean(active && dialogRef.current.contains(active)),
        onClose: () => onCloseRef.current(),
        focusTarget: (target) => target.focus()
      });
    };

    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      previousActive?.focus?.();
    };
  }, []);

  const content = (
    <div
      className="wg-drawer-backdrop wg-infra-drawer-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={title}
      onClick={(event) => {
        if (event.target === event.currentTarget) {
          onCloseRef.current();
        }
      }}
    >
      <div
        ref={dialogRef}
        tabIndex={-1}
        className="wg-infra-drawer wg-drawer-panel wg-modal-xl"
      >
        <div className="wg-infra-drawer-header">{header}</div>
        {tabsBar}
        {actionBar ? <div className="wg-infra-drawer-actionbar">{actionBar}</div> : null}
        <div className="wg-infra-drawer-body">{children}</div>
      </div>
    </div>
  );

  if (typeof document !== "undefined" && document.body) {
    return createPortal(content, document.body);
  }
  return content;
}

function useNodeDetailActions(params: {
  api: WaygateApiClient;
  activeNode: NodeDTO | null;
  onNodeMutated: () => Promise<void>;
  fetchDetail: (nodeId: number) => Promise<void>;
  fetchHostInfo: (nodeId: number) => Promise<void>;
  initialRotateModalOpen?: boolean;
  initialRebootModalOpen?: boolean;
}) {
  const { api, activeNode, onNodeMutated, fetchDetail, fetchHostInfo } = params;
  const { t } = useI18n();
  const toast = useToast();
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [rotateModalOpen, setRotateModalOpen] = useState(
    params.initialRotateModalOpen ?? false
  );
  const [rotateFamily, setRotateFamily] = useState<IPFamily>("ipv4");
  const [rebootModalOpen, setRebootModalOpen] = useState(
    params.initialRebootModalOpen ?? false
  );

  async function handleSync() {
    if (!activeNode) {
      return;
    }
    setBusyAction("sync");
    try {
      const res = await api.syncNode(activeNode.id);
      toast.success(
        t("nodes.syncSuccess", {
          name: activeNode.name,
          hash: res.config_hash ? shortHash(res.config_hash) : "—"
        })
      );
      await Promise.allSettled([fetchDetail(activeNode.id), onNodeMutated()]);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("nodes.syncError"));
    } finally {
      setBusyAction(null);
    }
  }

  async function handleRestart() {
    if (!activeNode) {
      return;
    }
    setBusyAction("restart");
    try {
      const res = await api.restartNode(activeNode.id);
      toast.success(
        t("nodes.restartSuccess", {
          name: activeNode.name,
          version: res.xray_version || "—"
        })
      );
      await Promise.allSettled([fetchDetail(activeNode.id), onNodeMutated()]);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("nodes.restartError"));
    } finally {
      setBusyAction(null);
    }
  }

  async function handleConfirmRotateIp() {
    if (!activeNode) {
      return;
    }
    setBusyAction("rotate-ip");
    try {
      const res = await api.rotateNodeIP(activeNode.id, { family: rotateFamily });
      const msg = formatRotateIPToast(res, t);
      if (msg.level === "warning") {
        toast.warning(msg.message);
      } else {
        toast.success(msg.message);
      }
      setRotateModalOpen(false);
      await Promise.allSettled([
        fetchDetail(activeNode.id),
        fetchHostInfo(activeNode.id),
        onNodeMutated()
      ]);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("nodes.detail.rotateIpError"));
    } finally {
      setBusyAction(null);
    }
  }

  async function handleConfirmReboot() {
    if (!activeNode) {
      return;
    }
    setBusyAction("reboot");
    try {
      const res = await api.rebootNode(activeNode.id);
      toast.success(
        t("nodes.detail.rebootSuccess", {
          name: activeNode.name,
          status: res.status || (res.rebooted ? "rebooting" : "ok")
        })
      );
      setRebootModalOpen(false);
      await Promise.allSettled([fetchDetail(activeNode.id), onNodeMutated()]);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("nodes.detail.rebootError"));
    } finally {
      setBusyAction(null);
    }
  }

  return {
    busyAction,
    rotateModalOpen,
    setRotateModalOpen,
    rotateFamily,
    setRotateFamily,
    rebootModalOpen,
    setRebootModalOpen,
    handleSync,
    handleRestart,
    handleConfirmRotateIp,
    handleConfirmReboot
  };
}

function NodeDrawerHeader({
  node,
  cores,
  title,
  refreshing,
  onRefreshAll,
  onClose
}: {
  node: NodeDTO;
  cores?: CoreSpecDTO[];
  title: string;
  refreshing: boolean;
  onRefreshAll: () => void;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const health = resolveNodeHealthState(node, null);
  const coreBadge = formatNodeCoreBadge(node, cores);
  const subtitleItems = [
    node.agent_addr,
    node.public_domain,
    node.public_ipv4 ? `v4: ${node.public_ipv4}` : "",
    node.public_ipv6 ? `v6: ${node.public_ipv6}` : ""
  ].filter(Boolean);
  const statusPillTone =
    health === "online" ? "is-healthy" : health === "degraded" ? "is-warn" : "";
  const statusPillLabel =
    health === "online"
      ? t("nodes.filterOnline")
      : health === "degraded"
        ? t("nodes.filterDegraded")
        : t("common.disabled");

  return (
    <>
      <div className="wg-infra-drawer-title-group">
        <div className="wg-infra-drawer-title-row">
          <h2>{title}</h2>
          <span
            className={`wg-core-type-badge ${coreBadge.isHaproxy ? "is-haproxy" : ""}`.trim()}
            data-testid="wg-node-detail-core-badge"
          >
            {coreBadge.label}
          </span>
          <span className={`wg-infra-pill ${statusPillTone}`.trim()}>
            <span className={`wg-infra-dot is-${health}`} aria-hidden="true" />
            {statusPillLabel}
          </span>
        </div>
        <div className="wg-infra-drawer-subtitle wg-mono">{subtitleItems.join(" · ")}</div>
      </div>
      <div className="wg-infra-drawer-head-actions">
        <button
          id="wg-node-detail-refresh-all"
          type="button"
          className="wg-btn wg-btn-sm"
          disabled={refreshing}
          onClick={onRefreshAll}
        >
          <RefreshIcon size={14} />
          {t("nodes.detail.refreshAll")}
        </button>
        <button
          type="button"
          className="wg-btn wg-btn-icon wg-btn-ghost"
          onClick={onClose}
          aria-label={t("common.close")}
        >
          <CloseIcon size={16} />
        </button>
      </div>
    </>
  );
}

function NodeDrawerActionBar({
  detail,
  busyAction,
  onSync,
  onRestart,
  onEdit,
  onOpenRotateIp,
  onOpenReboot
}: {
  detail: NodeDetailDTO | null;
  busyAction: string | null;
  onSync: () => void;
  onRestart: () => void;
  onEdit: () => void;
  onOpenRotateIp: () => void;
  onOpenReboot: () => void;
}) {
  const { t } = useI18n();
  const canRotateIp = detail?.ip_provider?.capabilities.can_rotate_ip === true;
  const canReboot = detail?.ip_provider?.capabilities.can_reboot_server === true;

  return (
    <>
      <button
        id="wg-node-detail-sync"
        type="button"
        className="wg-btn wg-btn-primary wg-infra-cta-primary wg-btn-sm"
        disabled={busyAction !== null}
        onClick={onSync}
      >
        <RefreshIcon size={13} />
        {t("nodes.syncButton")}
      </button>
      <button
        id="wg-node-detail-restart"
        type="button"
        className="wg-btn wg-btn-sm"
        disabled={busyAction !== null}
        onClick={onRestart}
      >
        {t("nodes.restartButton")}
      </button>
      <button
        id="wg-node-detail-edit"
        type="button"
        className="wg-btn wg-btn-sm"
        disabled={busyAction !== null}
        onClick={onEdit}
      >
        <EditIcon size={13} />
        {t("nodes.detail.editNodeBtn")}
      </button>
      {canRotateIp ? (
        <button
          id="wg-node-detail-rotate-ip"
          type="button"
          className="wg-btn wg-btn-sm"
          disabled={busyAction !== null}
          onClick={onOpenRotateIp}
        >
          {busyAction === "rotate-ip"
            ? t("nodes.detail.rotatingIpBtn")
            : t("nodes.detail.rotateIpBtn")}
        </button>
      ) : null}
      {canReboot ? (
        <button
          id="wg-node-detail-reboot"
          type="button"
          className="wg-btn wg-btn-danger wg-btn-sm"
          disabled={busyAction !== null}
          onClick={onOpenReboot}
        >
          {busyAction === "reboot"
            ? t("nodes.detail.rebootingBtn")
            : t("nodes.detail.rebootBtn")}
        </button>
      ) : null}
    </>
  );
}

function NodeDrawerTabsBar({
  activeTab,
  onSelectTab
}: {
  activeTab: NodeDetailTab;
  onSelectTab: (tab: NodeDetailTab) => void;
}) {
  const { t } = useI18n();
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);
  const tabs: Array<{ id: NodeDetailTab; domId: string; label: string }> = [
    {
      id: "overview",
      domId: "wg-node-detail-tab-overview",
      label: t("nodes.detail.tabOverview")
    },
    {
      id: "settings",
      domId: "wg-node-detail-tab-settings",
      label: t("nodes.detail.tabSettings")
    },
    {
      id: "core-config",
      domId: "wg-node-detail-tab-core",
      label: t("nodes.detail.tabCoreConfig")
    }
  ];

  function handleKeyDown(event: ReactKeyboardEvent<HTMLButtonElement>, idx: number) {
    let nextIdx: number | null = null;
    if (event.key === "ArrowRight") {
      nextIdx = (idx + 1) % tabs.length;
    } else if (event.key === "ArrowLeft") {
      nextIdx = (idx - 1 + tabs.length) % tabs.length;
    } else if (event.key === "Home") {
      nextIdx = 0;
    } else if (event.key === "End") {
      nextIdx = tabs.length - 1;
    }
    if (nextIdx !== null) {
      event.preventDefault();
      onSelectTab(tabs[nextIdx].id);
      tabRefs.current[nextIdx]?.focus();
    }
  }

  return (
    <div
      className="wg-tabs wg-infra-drawer-tabs"
      role="tablist"
      aria-label={t("nodes.detail.tabsAria")}
    >
      {tabs.map((tab, idx) => {
        const active = activeTab === tab.id;
        return (
          <button
            key={tab.id}
            ref={(el) => {
              tabRefs.current[idx] = el;
            }}
            id={tab.domId}
            type="button"
            role="tab"
            aria-selected={active}
            tabIndex={active ? 0 : -1}
            className={`wg-tab-btn ${active ? "is-active" : ""}`.trim()}
            onClick={() => onSelectTab(tab.id)}
            onKeyDown={(e) => handleKeyDown(e, idx)}
          >
            {tab.label}
          </button>
        );
      })}
    </div>
  );
}

function useNodeDetailAuxResources(params: {
  api: WaygateApiClient;
  activeTab: NodeDetailTab;
  coresProp?: CoreSpecDTO[];
  chainsProp?: ChainDTO[];
  nodesProp?: NodeDTO[];
  providersProp?: ProviderDTO[];
}) {
  const { api, activeTab, coresProp, chainsProp, nodesProp, providersProp } = params;
  const [fetchedCores, setFetchedCores] = useState<CoreSpecDTO[]>([]);
  const [fetchedChains, setFetchedChains] = useState<ChainDTO[]>([]);
  const [fetchedNodes, setFetchedNodes] = useState<NodeDTO[]>([]);
  const [fetchedProviders, setFetchedProviders] = useState<ProviderDTO[]>([]);

  useEffect(() => {
    if (activeTab === "overview") {
      return;
    }
    let cancelled = false;
    const jobs: Array<Promise<void>> = [];
    if (coresProp === undefined) {
      jobs.push(
        api
          .listCores()
          .then((res) => {
            if (!cancelled) {
              setFetchedCores(res.items ?? []);
            }
          })
          .catch(() => undefined)
      );
    }
    if (chainsProp === undefined) {
      jobs.push(
        api
          .listChains()
          .then((res) => {
            if (!cancelled) {
              setFetchedChains(res.items ?? []);
            }
          })
          .catch(() => undefined)
      );
    }
    if (nodesProp === undefined && activeTab === "settings") {
      jobs.push(
        api
          .listNodes()
          .then((res) => {
            if (!cancelled) {
              setFetchedNodes(res.items ?? []);
            }
          })
          .catch(() => undefined)
      );
    }
    if (providersProp === undefined && activeTab === "settings") {
      jobs.push(
        api
          .listProviders()
          .then((res) => {
            if (!cancelled) {
              setFetchedProviders(res.items ?? []);
            }
          })
          .catch(() => undefined)
      );
    }
    void Promise.allSettled(jobs);
    return () => {
      cancelled = true;
    };
  }, [activeTab, api, chainsProp, coresProp, nodesProp, providersProp]);

  return {
    effectiveCores: coresProp ?? fetchedCores,
    effectiveChains: chainsProp ?? fetchedChains,
    effectiveNodes: nodesProp ?? fetchedNodes,
    effectiveProviders: providersProp ?? fetchedProviders
  };
}

function NodeOverviewTabPanel({
  activeNode,
  data,
  actions,
  effectiveCores,
  onEdit
}: {
  activeNode: NodeDTO;
  data: ReturnType<typeof useNodeDetailData>;
  actions: ReturnType<typeof useNodeDetailActions>;
  effectiveCores?: CoreSpecDTO[];
  onEdit: () => void;
}) {
  const { t } = useI18n();
  return (
    <div
      className="wg-node-detail-stack"
      role="tabpanel"
      aria-label={t("nodes.detail.tabOverview")}
    >
      <NodeHostInfoSection
        hostInfo={data.hostInfo}
        loading={data.hostInfoLoading}
        offlineMessage={data.hostInfoOfflineMessage}
        detail={data.detail}
        timeseries={data.timeseries}
        onRefresh={() => void data.fetchHostInfo(activeNode.id)}
      />

      <NodeMetricsChartsSection
        range={data.range}
        timeseries={data.timeseries}
        loading={data.chartsLoading}
        onSelectRange={(nextRange) => {
          data.setRange(nextRange);
          void data.fetchTimeseries(activeNode.id, nextRange);
        }}
      />

      <NodeNetworkRealityConfigSection
        node={activeNode}
        detail={data.detail}
        cores={effectiveCores}
      />

      {data.detailLoading && !data.detail ? (
        <div className="wg-small wg-muted">{t("nodes.detail.loadingDetail")}</div>
      ) : data.detail ? (
        <NodeVpnContextSection detail={data.detail} cores={effectiveCores} />
      ) : null}

      <NodeProviderActionsSection
        node={activeNode}
        detail={data.detail}
        busyAction={actions.busyAction}
        showQuickActions={false}
        onSync={() => void actions.handleSync()}
        onRestart={() => void actions.handleRestart()}
        onEdit={onEdit}
        onOpenRotateIp={() => actions.setRotateModalOpen(true)}
        onOpenReboot={() => actions.setRebootModalOpen(true)}
      />
    </div>
  );
}

export function NodeDetailModal(props: NodeDetailModalProps) {
  const { node, onClose, onEditNode, api, onNodeMutated } = props;
  const { t } = useI18n();
  const [activeTab, setActiveTab] = useState<NodeDetailTab>(props.initialTab ?? "overview");
  const data = useNodeDetailData(props);
  const activeNode = data.detail?.node ?? node;
  const aux = useNodeDetailAuxResources({
    api,
    activeTab,
    coresProp: props.cores,
    chainsProp: props.chains,
    nodesProp: props.nodes,
    providersProp: props.providers
  });
  const actions = useNodeDetailActions({
    api,
    activeNode,
    onNodeMutated,
    fetchDetail: data.fetchDetail,
    fetchHostInfo: data.fetchHostInfo,
    initialRotateModalOpen: props.initialRotateModalOpen,
    initialRebootModalOpen: props.initialRebootModalOpen
  });

  if (!activeNode) {
    return null;
  }

  const childModalOpen = actions.rotateModalOpen || actions.rebootModalOpen;
  const safeParentClose = childModalOpen ? () => undefined : onClose;
  const drawerTitle = t("nodes.detail.title", { name: activeNode.name });
  const handleEdit = () => {
    onClose();
    onEditNode(activeNode);
  };

  return (
    <>
      <NodeInspectorDrawerShell
        title={drawerTitle}
        onClose={safeParentClose}
        header={
          <NodeDrawerHeader
            node={activeNode}
            cores={aux.effectiveCores}
            title={drawerTitle}
            refreshing={data.detailLoading || data.hostInfoLoading || data.chartsLoading}
            onRefreshAll={() => void data.refreshAll(activeNode.id, data.range)}
            onClose={safeParentClose}
          />
        }
        tabsBar={<NodeDrawerTabsBar activeTab={activeTab} onSelectTab={setActiveTab} />}
        actionBar={
          activeTab === "overview" ? (
            <NodeDrawerActionBar
              detail={data.detail}
              busyAction={actions.busyAction}
              onSync={() => void actions.handleSync()}
              onRestart={() => void actions.handleRestart()}
              onEdit={handleEdit}
              onOpenRotateIp={() => actions.setRotateModalOpen(true)}
              onOpenReboot={() => actions.setRebootModalOpen(true)}
            />
          ) : undefined
        }
      >
        {activeTab === "overview" ? (
          <NodeOverviewTabPanel
            activeNode={activeNode}
            data={data}
            actions={actions}
            effectiveCores={aux.effectiveCores}
            onEdit={handleEdit}
          />
        ) : null}

        {activeTab === "settings" ? (
          <div role="tabpanel" aria-label={t("nodes.detail.tabSettings")}>
            <NodeDetailSettingsSection
              key={`${activeNode.id}-${activeNode.updated_at}`}
              api={api}
              node={activeNode}
              cores={aux.effectiveCores}
              chains={aux.effectiveChains}
              nodes={aux.effectiveNodes}
              providers={aux.effectiveProviders}
              onSaved={async () => {
                await Promise.allSettled([data.fetchDetail(activeNode.id), onNodeMutated()]);
              }}
              onOpenCoreConfig={() => setActiveTab("core-config")}
            />
          </div>
        ) : null}

        {activeTab === "core-config" ? (
          <div role="tabpanel" aria-label={t("nodes.detail.tabCoreConfig")}>
            <NodeCoreConfigTab
              api={api}
              node={activeNode}
              cores={aux.effectiveCores}
              chains={aux.effectiveChains}
              onApplied={() => {
                void Promise.allSettled([data.fetchDetail(activeNode.id), onNodeMutated()]);
              }}
            />
          </div>
        ) : null}
      </NodeInspectorDrawerShell>

      <RotateIPConfirmModal
        open={actions.rotateModalOpen}
        node={activeNode}
        detail={data.detail}
        family={actions.rotateFamily}
        busy={actions.busyAction === "rotate-ip"}
        onSelectFamily={actions.setRotateFamily}
        onConfirm={() => void actions.handleConfirmRotateIp()}
        onClose={() => actions.setRotateModalOpen(false)}
      />

      <RebootServerConfirmModal
        open={actions.rebootModalOpen}
        node={activeNode}
        detail={data.detail}
        busy={actions.busyAction === "reboot"}
        onConfirm={() => void actions.handleConfirmReboot()}
        onClose={() => actions.setRebootModalOpen(false)}
      />
    </>
  );
}
