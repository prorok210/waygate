import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { ChainDTO, ChainProbeResultDTO, GatewayDTO, NodeDTO } from "../api/types";
import { ConfirmModal } from "../components/ConfirmModal";
import { executeConfirmedDelete } from "../components/confirmHelpers";
import { StatusBanners } from "../components/StatusBanners";
import { useI18n } from "../i18n";
import {
  buildChainCreatePayload,
  buildChainPatchPayload,
  chainToFormState,
  emptyChainForm,
  validateChainForm,
  type ChainFormState
} from "./chainsHelpers";
import { ChainFormModal, ChainProbeResultCard, ChainsTableSection } from "./ChainsSections";

interface ChainsPageProps {
  api: WaygateApiClient;
  initialChains?: ChainDTO[];
  initialNodes?: NodeDTO[];
  initialGateways?: GatewayDTO[];
  initialModalOpen?: boolean;
  initialEditingChain?: ChainDTO | null;
  initialProbeResult?: ChainProbeResultDTO | null;
}

function useChainsData(
  api: WaygateApiClient,
  initialChains?: ChainDTO[],
  initialNodes?: NodeDTO[],
  initialGateways?: GatewayDTO[]
) {
  const { t } = useI18n();
  const [chains, setChains] = useState<ChainDTO[]>(initialChains ?? []);
  const [nodes, setNodes] = useState<NodeDTO[]>(initialNodes ?? []);
  const [gateways, setGateways] = useState<GatewayDTO[]>(initialGateways ?? []);
  const [loading, setLoading] = useState(!initialChains);
  const [error, setError] = useState<string | null>(null);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [chainsRes, nodesRes, gwRes] = await Promise.all([
        api.listChains(),
        api.listNodes(),
        api.listGateways()
      ]);
      setChains(chainsRes.items);
      setNodes(nodesRes.items);
      setGateways(gwRes.items);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("chains.loadError"));
    } finally {
      setLoading(false);
    }
  }, [api, t]);

  useEffect(() => {
    if (initialChains && initialNodes && initialGateways) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const [chainsRes, nodesRes, gwRes] = await Promise.all([
          initialChains ? Promise.resolve({ items: initialChains }) : api.listChains(),
          initialNodes ? Promise.resolve({ items: initialNodes }) : api.listNodes(),
          initialGateways ? Promise.resolve({ items: initialGateways }) : api.listGateways()
        ]);
        if (!cancelled) {
          setChains(chainsRes.items);
          setNodes(nodesRes.items);
          setGateways(gwRes.items);
          setError(null);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : t("chains.loadError"));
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
  }, [api, initialChains, initialGateways, initialNodes, t]);

  return { chains, nodes, gateways, loading, error, setError, loadAll };
}

function useChainsActions(
  api: WaygateApiClient,
  data: ReturnType<typeof useChainsData>,
  initialModalOpen: boolean,
  initialEditingChain: ChainDTO | null,
  initialProbeResult: ChainProbeResultDTO | null
) {
  const { t } = useI18n();
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [probeResult, setProbeResult] = useState<ChainProbeResultDTO | null>(
    initialProbeResult
  );
  const [modalOpen, setModalOpen] = useState(initialModalOpen || initialEditingChain !== null);
  const [editingOriginalChain, setEditingOriginalChain] = useState<ChainDTO | null>(
    initialEditingChain
  );
  const [form, setForm] = useState<ChainFormState>(
    initialEditingChain ? chainToFormState(initialEditingChain) : emptyChainForm()
  );
  const [modalError, setModalError] = useState<string | null>(null);

  async function handleSave(event: FormEvent) {
    event.preventDefault();
    setModalError(null);
    data.setError(null);
    const validationErr = validateChainForm(form, t);
    if (validationErr) {
      setModalError(validationErr);
      return;
    }
    setBusyKey("save-chain");
    try {
      if (form.id === null) {
        const created = await api.createChain(buildChainCreatePayload(form));
        setNotice(t("chains.createSuccess", { name: created.name }));
      } else {
        const previousChain =
          editingOriginalChain ?? data.chains.find((c) => c.id === form.id) ?? null;
        const updated = await api.updateChain(
          form.id,
          buildChainPatchPayload(form, previousChain)
        );
        setNotice(t("chains.updateSuccess", { name: updated.name }));
      }
      setModalOpen(false);
      await data.loadAll();
    } catch (err) {
      setModalError(err instanceof Error ? err.message : t("chains.saveError"));
    } finally {
      setBusyKey(null);
    }
  }

  async function handleProbe(chain: ChainDTO) {
    setBusyKey(`probe-${chain.id}`);
    data.setError(null);
    setNotice(null);
    try {
      const res = await api.probeChain(chain.id);
      setProbeResult(res);
      setNotice(
        res.ok
          ? t("chains.probeSuccessNotice", { name: chain.name })
          : t("chains.probeFailNotice", { name: chain.name, error: res.error || "failed" })
      );
    } catch (err) {
      data.setError(err instanceof Error ? err.message : t("chains.probeError"));
    } finally {
      setBusyKey(null);
    }
  }

  async function handleDelete(chain: ChainDTO) {
    setBusyKey(`del-${chain.id}`);
    data.setError(null);
    setNotice(null);
    try {
      await api.deleteChain(chain.id);
      if (probeResult?.chain_id === chain.id) {
        setProbeResult(null);
      }
      setNotice(t("chains.deleteSuccess", { name: chain.name }));
      await data.loadAll();
    } catch (err) {
      data.setError(err instanceof Error ? err.message : t("chains.deleteError"));
    } finally {
      setBusyKey(null);
    }
  }

  return {
    busyKey,
    notice,
    setNotice,
    probeResult,
    setProbeResult,
    modalOpen,
    setModalOpen,
    setEditingOriginalChain,
    form,
    setForm,
    modalError,
    setModalError,
    handleSave,
    handleProbe,
    handleDelete
  };
}

export function ChainsPage({
  api,
  initialChains,
  initialNodes,
  initialGateways,
  initialModalOpen = false,
  initialEditingChain = null,
  initialProbeResult = null
}: ChainsPageProps) {
  const { t } = useI18n();
  const data = useChainsData(api, initialChains, initialNodes, initialGateways);
  const act = useChainsActions(
    api,
    data,
    initialModalOpen,
    initialEditingChain,
    initialProbeResult
  );
  const [pendingDeleteChain, setPendingDeleteChain] = useState<ChainDTO | null>(null);

  return (
    <>
      <StatusBanners
        error={data.error}
        notice={act.notice}
        onDismissError={() => data.setError(null)}
        onDismissNotice={() => act.setNotice(null)}
      />

      <ChainProbeResultCard
        result={act.probeResult}
        chains={data.chains}
        onClose={() => act.setProbeResult(null)}
      />

      <ChainsTableSection
        chains={data.chains}
        gateways={data.gateways}
        loading={data.loading}
        busyKey={act.busyKey}
        onRefresh={() => void data.loadAll()}
        onCreate={() => {
          act.setEditingOriginalChain(null);
          act.setForm(emptyChainForm());
          act.setModalError(null);
          act.setModalOpen(true);
        }}
        onProbe={(chain) => void act.handleProbe(chain)}
        onEdit={(chain) => {
          act.setEditingOriginalChain(chain);
          act.setForm(chainToFormState(chain));
          act.setModalError(null);
          act.setModalOpen(true);
        }}
        onDelete={setPendingDeleteChain}
      />

      <ChainFormModal
        open={act.modalOpen}
        form={act.form}
        nodes={data.nodes}
        gateways={data.gateways}
        saving={act.busyKey === "save-chain"}
        modalError={act.modalError}
        onChange={act.setForm}
        onClose={() => {
          act.setModalError(null);
          act.setModalOpen(false);
        }}
        onSubmit={(event) => void act.handleSave(event)}
      />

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
