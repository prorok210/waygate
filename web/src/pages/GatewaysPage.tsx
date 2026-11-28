import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { GatewayDTO, NodeDTO, ProbeResultDTO } from "../api/types";
import { ConfirmModal } from "../components/ConfirmModal";
import { executeConfirmedDelete } from "../components/confirmHelpers";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import { formatRtt } from "../utils/format";
import {
  buildGatewayCreatePayload,
  buildGatewayPatchPayload,
  emptyGatewayForm,
  gatewayToFormState,
  type GatewayFormState
} from "./gatewaysHelpers";
import { GatewayFormModal, GatewaysTableSection } from "./GatewaysSections";

interface GatewaysPageProps {
  api: WaygateApiClient;
  initialGateways?: GatewayDTO[];
  initialNodes?: NodeDTO[];
  initialModalOpen?: boolean;
  initialEditingGateway?: GatewayDTO | null;
}

function useGatewaysData(
  api: WaygateApiClient,
  initialGateways?: GatewayDTO[],
  initialNodes?: NodeDTO[]
) {
  const { t } = useI18n();
  const toast = useToast();
  const [gateways, setGateways] = useState<GatewayDTO[]>(initialGateways ?? []);
  const [nodes, setNodes] = useState<NodeDTO[]>(initialNodes ?? []);
  const [loading, setLoading] = useState(!initialGateways);

  const loadAll = useCallback(async () => {
    setLoading(true);
    toast.dismiss("gateways-load");
    try {
      const [gwRes, nodesRes] = await Promise.all([api.listGateways(), api.listNodes()]);
      setGateways(gwRes.items);
      setNodes(nodesRes.items);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("gateways.loadError"), {
        id: "gateways-load"
      });
    } finally {
      setLoading(false);
    }
  }, [api, t, toast]);

  useEffect(() => {
    if (initialGateways && initialNodes) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const [gwRes, nodesRes] = await Promise.all([
          initialGateways ? Promise.resolve({ items: initialGateways }) : api.listGateways(),
          initialNodes ? Promise.resolve({ items: initialNodes }) : api.listNodes()
        ]);
        if (!cancelled) {
          setGateways(gwRes.items);
          setNodes(nodesRes.items);
          toast.dismiss("gateways-load");
        }
      } catch (err) {
        if (!cancelled) {
          toast.error(err instanceof Error ? err.message : t("gateways.loadError"), {
            id: "gateways-load"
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
  }, [api, initialGateways, initialNodes, t, toast]);

  return { gateways, nodes, loading, loadAll };
}

function useGatewaysActions(
  api: WaygateApiClient,
  data: ReturnType<typeof useGatewaysData>,
  initialModalOpen: boolean,
  initialEditingGateway: GatewayDTO | null
) {
  const { t } = useI18n();
  const toast = useToast();
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [probeNodeId, setProbeNodeId] = useState("");
  const [probeMap, setProbeMap] = useState<Record<number, ProbeResultDTO>>({});
  const [modalOpen, setModalOpen] = useState(
    initialModalOpen || initialEditingGateway !== null
  );
  const [form, setForm] = useState<GatewayFormState>(
    initialEditingGateway ? gatewayToFormState(initialEditingGateway) : emptyGatewayForm()
  );
  const [modalError, setModalError] = useState<string | null>(null);

  async function handleSave(event: FormEvent) {
    event.preventDefault();
    setBusyKey("save-gw");
    setModalError(null);
    try {
      if (form.id === null) {
        const created = await api.createGateway(buildGatewayCreatePayload(form));
        toast.success(t("gateways.createSuccess", { name: created.name }));
      } else {
        const updated = await api.updateGateway(form.id, buildGatewayPatchPayload(form));
        toast.success(t("gateways.updateSuccess", { name: updated.name }));
      }
      setModalOpen(false);
      await data.loadAll();
    } catch (err) {
      setModalError(err instanceof Error ? err.message : t("gateways.saveError"));
    } finally {
      setBusyKey(null);
    }
  }

  async function handleProbe(gw: GatewayDTO) {
    setBusyKey(`probe-${gw.id}`);
    try {
      const nodeIdNum = Number(probeNodeId);
      const input =
        probeNodeId && Number.isInteger(nodeIdNum) && nodeIdNum > 0
          ? { node_id: nodeIdNum }
          : {};
      const res = await api.probeGateway(gw.id, input);
      setProbeMap((prev) => ({ ...prev, [gw.id]: res }));
      if (res.ok) {
        toast.success(
          t("gateways.probeOkNotice", {
            rtt: formatRtt(res.rtt_ms),
            ip: res.egress_ip || "—"
          })
        );
      } else {
        toast.warning(t("gateways.probeFailNotice", { error: res.error || "failed" }));
      }
      await data.loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("gateways.probeError"));
    } finally {
      setBusyKey(null);
    }
  }

  async function handleDelete(gw: GatewayDTO) {
    setBusyKey(`del-${gw.id}`);
    try {
      await api.deleteGateway(gw.id);
      toast.success(t("gateways.deleteSuccess", { name: gw.name }));
      await data.loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("gateways.deleteError"));
    } finally {
      setBusyKey(null);
    }
  }

  return {
    busyKey,
    probeNodeId,
    setProbeNodeId,
    probeMap,
    modalOpen,
    setModalOpen,
    form,
    setForm,
    modalError,
    setModalError,
    handleSave,
    handleProbe,
    handleDelete
  };
}

export function GatewaysPage({
  api,
  initialGateways,
  initialNodes,
  initialModalOpen = false,
  initialEditingGateway = null
}: GatewaysPageProps) {
  const { t } = useI18n();
  const data = useGatewaysData(api, initialGateways, initialNodes);
  const act = useGatewaysActions(api, data, initialModalOpen, initialEditingGateway);
  const [pendingDeleteGateway, setPendingDeleteGateway] = useState<GatewayDTO | null>(null);

  return (
    <>
      <GatewaysTableSection
        gateways={data.gateways}
        nodes={data.nodes}
        probeNodeId={act.probeNodeId}
        probeMap={act.probeMap}
        loading={data.loading}
        busyKey={act.busyKey}
        onProbeNodeChange={act.setProbeNodeId}
        onRefresh={() => void data.loadAll()}
        onCreate={() => {
          act.setForm(emptyGatewayForm());
          act.setModalError(null);
          act.setModalOpen(true);
        }}
        onProbe={(gw) => void act.handleProbe(gw)}
        onEdit={(gw) => {
          act.setForm(gatewayToFormState(gw));
          act.setModalError(null);
          act.setModalOpen(true);
        }}
        onDelete={setPendingDeleteGateway}
      />

      <GatewayFormModal
        open={act.modalOpen}
        form={act.form}
        saving={act.busyKey === "save-gw"}
        modalError={act.modalError}
        onChange={act.setForm}
        onClose={() => {
          act.setModalError(null);
          act.setModalOpen(false);
        }}
        onSubmit={(event) => void act.handleSave(event)}
      />

      <ConfirmModal
        open={pendingDeleteGateway !== null}
        title={t("gateways.deleteConfirmTitle")}
        message={
          pendingDeleteGateway
            ? t("gateways.deleteConfirmMessage", { name: pendingDeleteGateway.name })
            : ""
        }
        busy={
          pendingDeleteGateway !== null && act.busyKey === `del-${pendingDeleteGateway.id}`
        }
        onClose={() => setPendingDeleteGateway(null)}
        onConfirm={() =>
          void executeConfirmedDelete(
            pendingDeleteGateway,
            () => setPendingDeleteGateway(null),
            act.handleDelete
          )
        }
      />
    </>
  );
}
