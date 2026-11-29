import { useEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import "../styles-infra.css";
import type { WaygateApiClient } from "../api/client";
import type {
  IPFamily,
  MetricsTimeseriesDTO,
  NodeDTO,
  NodeDetailDTO,
  NodeHostInfoDTO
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
import { formatRotateIPToast } from "./nodeDetailHelpers";
import { resolveNodeHealthState } from "./nodesAuditHelpers";
import {
  NodeHostInfoSection,
  NodeMetricsChartsSection,
  NodeNetworkRealityConfigSection,
  NodeProviderActionsSection,
  NodeVpnContextSection,
  RebootServerConfirmModal,
  RotateIPConfirmModal
} from "./NodeDetailSections";
import { useNodeDetailData } from "./useNodeDetailData";

export interface NodeDetailModalProps {
  api: WaygateApiClient;
  node: NodeDTO | null;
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
  actionBar,
  children
}: {
  title: string;
  onClose: () => void;
  header: ReactNode;
  actionBar: ReactNode;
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
      className="wg-drawer-backdrop"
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
        <div className="wg-infra-drawer-actionbar">{actionBar}</div>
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
  title,
  refreshing,
  onRefreshAll,
  onClose
}: {
  node: NodeDTO;
  title: string;
  refreshing: boolean;
  onRefreshAll: () => void;
  onClose: () => void;
}) {
  const { t, lang } = useI18n();
  const health = resolveNodeHealthState(node, null);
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
      ? lang === "ru"
        ? "Онлайн"
        : "Online"
      : health === "degraded"
        ? lang === "ru"
          ? "Деградация"
          : "Degraded"
        : t("common.disabled");

  return (
    <>
      <div className="wg-infra-drawer-title-group">
        <div className="wg-infra-drawer-title-row">
          <h2>{title}</h2>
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

export function NodeDetailModal(props: NodeDetailModalProps) {
  const { node, onClose, onEditNode, api, onNodeMutated } = props;
  const { t } = useI18n();
  const data = useNodeDetailData(props);
  const activeNode = data.detail?.node ?? node;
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
            title={drawerTitle}
            refreshing={data.detailLoading || data.hostInfoLoading || data.chartsLoading}
            onRefreshAll={() => void data.refreshAll(activeNode.id, data.range)}
            onClose={safeParentClose}
          />
        }
        actionBar={
          <NodeDrawerActionBar
            detail={data.detail}
            busyAction={actions.busyAction}
            onSync={() => void actions.handleSync()}
            onRestart={() => void actions.handleRestart()}
            onEdit={handleEdit}
            onOpenRotateIp={() => actions.setRotateModalOpen(true)}
            onOpenReboot={() => actions.setRebootModalOpen(true)}
          />
        }
      >
        <div className="wg-node-detail-stack">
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

          <NodeNetworkRealityConfigSection node={activeNode} detail={data.detail} />

          {data.detailLoading && !data.detail ? (
            <div className="wg-small wg-muted">{t("nodes.detail.loadingDetail")}</div>
          ) : data.detail ? (
            <NodeVpnContextSection detail={data.detail} />
          ) : null}

          <NodeProviderActionsSection
            node={activeNode}
            detail={data.detail}
            busyAction={actions.busyAction}
            showQuickActions={false}
            onSync={() => void actions.handleSync()}
            onRestart={() => void actions.handleRestart()}
            onEdit={handleEdit}
            onOpenRotateIp={() => actions.setRotateModalOpen(true)}
            onOpenReboot={() => actions.setRebootModalOpen(true)}
          />
        </div>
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
