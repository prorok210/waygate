import { useState } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  IPFamily,
  MetricsTimeseriesDTO,
  NodeDTO,
  NodeDetailDTO,
  NodeHostInfoDTO
} from "../api/types";
import { RefreshIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import { shortHash } from "../utils/format";
import { formatRotateIPToast } from "./nodeDetailHelpers";
import {
  NodeHostInfoSection,
  NodeMetricsChartsSection,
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
  initialChartsError?: string | null;
  initialRotateModalOpen?: boolean;
  initialRebootModalOpen?: boolean;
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

  return (
    <>
      <Modal
        open={true}
        extraWide
        title={t("nodes.detail.title", { name: activeNode.name })}
        onClose={safeParentClose}
      >
        <div className="wg-node-detail-stack">
          <div className="wg-card-header" style={{ marginBottom: 0 }}>
            <div className="wg-kv">
              <span
                className={`wg-badge ${activeNode.enabled ? "wg-badge-ok" : "wg-badge-warn"}`}
              >
                {activeNode.enabled ? t("common.enabled") : t("common.disabled")}
              </span>
              <span className="wg-mono wg-small">{activeNode.agent_addr}</span>
              {activeNode.public_ipv4 ? (
                <span className="wg-badge wg-mono">v4: {activeNode.public_ipv4}</span>
              ) : null}
              {activeNode.public_ipv6 ? (
                <span className="wg-badge wg-mono">v6: {activeNode.public_ipv6}</span>
              ) : null}
              {activeNode.public_domain ? (
                <span className="wg-badge wg-badge-info wg-mono">
                  {activeNode.public_domain}
                </span>
              ) : null}
            </div>
            <button
              id="wg-node-detail-refresh-all"
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={data.detailLoading || data.hostInfoLoading || data.chartsLoading}
              onClick={() => void data.refreshAll(activeNode.id, data.range)}
            >
              <RefreshIcon size={14} />
              {t("nodes.detail.refreshAll")}
            </button>
          </div>

          {data.detailError ? (
            <div className="wg-banner wg-banner-error" role="alert">
              <span>{data.detailError}</span>
            </div>
          ) : null}

          <NodeHostInfoSection
            hostInfo={data.hostInfo}
            loading={data.hostInfoLoading}
            error={data.hostInfoError}
            onRefresh={() => void data.fetchHostInfo(activeNode.id)}
          />

          <NodeMetricsChartsSection
            range={data.range}
            timeseries={data.timeseries}
            loading={data.chartsLoading}
            error={data.chartsError}
            onSelectRange={(nextRange) => {
              data.setRange(nextRange);
              void data.fetchTimeseries(activeNode.id, nextRange);
            }}
          />

          {data.detailLoading && !data.detail ? (
            <div className="wg-small wg-muted">{t("nodes.detail.loadingDetail")}</div>
          ) : data.detail ? (
            <NodeVpnContextSection detail={data.detail} />
          ) : null}

          <NodeProviderActionsSection
            node={activeNode}
            detail={data.detail}
            busyAction={actions.busyAction}
            onSync={() => void actions.handleSync()}
            onRestart={() => void actions.handleRestart()}
            onEdit={() => {
              onClose();
              onEditNode(activeNode);
            }}
            onOpenRotateIp={() => actions.setRotateModalOpen(true)}
            onOpenReboot={() => actions.setRebootModalOpen(true)}
          />
        </div>
      </Modal>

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
