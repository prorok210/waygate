import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { ProbeResultDTO, SlotDTO } from "../api/types";
import { PlusIcon, RefreshIcon } from "../components/Icons";
import { StatusBanners } from "../components/StatusBanners";
import { useI18n } from "../i18n";
import { formatRtt } from "../utils/format";
import { AddUpstreamModal, SlotCard } from "./UpstreamsSections";

interface UpstreamsPageProps {
  api: WaygateApiClient;
  initialSlots?: SlotDTO[];
}

function useUpstreamsState(api: WaygateApiClient, initialSlots?: SlotDTO[]) {
  const { t } = useI18n();
  const [slots, setSlots] = useState<SlotDTO[]>(initialSlots ?? []);
  const [loading, setLoading] = useState(false);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [probeMap, setProbeMap] = useState<Record<number, ProbeResultDTO>>({});

  const loadSlots = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      setSlots((await api.listSlots()).items);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("upstreams.loadError"));
    } finally {
      setLoading(false);
    }
  }, [api, t]);

  useEffect(() => {
    if (initialSlots) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const res = await api.listSlots();
        if (!cancelled) {
          setSlots(res.items);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : t("upstreams.loadError"));
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, initialSlots, t]);

  const runBusyAction = useCallback(
    async (key: string, action: () => Promise<string>, fallbackErr: string) => {
      setBusyKey(key);
      setError(null);
      try {
        setNotice(await action());
        await loadSlots();
      } catch (err) {
        setError(err instanceof Error ? err.message : fallbackErr);
      } finally {
        setBusyKey(null);
      }
    },
    [loadSlots]
  );

  return {
    slots,
    loading,
    busyKey,
    error,
    setError,
    notice,
    setNotice,
    probeMap,
    setProbeMap,
    loadSlots,
    runBusyAction
  };
}

function useSlotActions(
  api: WaygateApiClient,
  state: ReturnType<typeof useUpstreamsState>,
  runProbeOnApply: boolean
) {
  const { t } = useI18n();

  async function handleRenameLabel(slotNum: number, label: string) {
    await state.runBusyAction(
      `label-${slotNum}`,
      async () => {
        await api.updateSlotLabel(slotNum, label);
        return t("upstreams.labelUpdated");
      },
      t("upstreams.labelUpdateError")
    );
  }

  function handleSwitchMode(slotNum: number, mode: "direct" | "blackhole") {
    void state.runBusyAction(
      `mode-${slotNum}-${mode}`,
      async () => {
        await api.applySlot(slotNum, { mode });
        return t("upstreams.switchedNotice", { slot: slotNum, mode });
      },
      t("upstreams.loadError")
    );
  }

  function handleRollback(slotNum: number) {
    void state.runBusyAction(
      `rollback-${slotNum}`,
      async () => {
        await api.rollbackSlot(slotNum);
        return t("upstreams.rolledBackNotice", { slot: slotNum });
      },
      t("upstreams.loadError")
    );
  }

  function handleProbe(slotNum: number, upId: number) {
    void state.runBusyAction(
      `probe-${upId}`,
      async () => {
        const result = await api.probeUpstream(slotNum, upId);
        state.setProbeMap((prev) => ({ ...prev, [upId]: result }));
        return result.ok
          ? t("upstreams.probeOkNotice", {
              rtt: formatRtt(result.rtt_ms),
              ip: result.egress_ip || "—"
            })
          : t("upstreams.probeFailNotice", { error: result.error || "failed" });
      },
      t("upstreams.loadError")
    );
  }

  function handleApply(slotNum: number, upId: number) {
    void state.runBusyAction(
      `apply-${slotNum}-${upId}`,
      async () => {
        await api.applySlot(slotNum, {
          mode: "upstream",
          upstream_id: upId,
          run_probe: runProbeOnApply
        });
        return t("upstreams.appliedNotice", { id: upId, slot: slotNum });
      },
      t("upstreams.loadError")
    );
  }

  function handleDelete(slotNum: number, upId: number) {
    void state.runBusyAction(
      `del-${upId}`,
      async () => {
        await api.deleteUpstream(slotNum, upId);
        return t("upstreams.deletedNotice", { id: upId });
      },
      t("upstreams.loadError")
    );
  }

  return {
    handleRenameLabel,
    handleSwitchMode,
    handleRollback,
    handleProbe,
    handleApply,
    handleDelete
  };
}

export function UpstreamsPage({ api, initialSlots }: UpstreamsPageProps) {
  const { t } = useI18n();
  const state = useUpstreamsState(api, initialSlots);
  const [addOpen, setAddOpen] = useState(false);
  const [targetSlot, setTargetSlot] = useState("1");
  const [upstreamName, setUpstreamName] = useState("");
  const [rawConfig, setRawConfig] = useState("");
  const [runProbeOnApply, setRunProbeOnApply] = useState(true);
  const actions = useSlotActions(api, state, runProbeOnApply);

  function openAddUpstream(slotNum?: number) {
    setTargetSlot(String(slotNum && slotNum > 0 ? slotNum : 1));
    setUpstreamName("");
    setRawConfig("");
    setAddOpen(true);
  }

  async function handleAddUpstream(event: FormEvent) {
    event.preventDefault();
    const slotNum = Number(targetSlot);
    if (!Number.isInteger(slotNum) || slotNum < 1) {
      state.setError(t("upstreams.slotNumberError"));
      return;
    }
    await state.runBusyAction(
      "create",
      async () => {
        const created = await api.createUpstream(slotNum, {
          name: upstreamName.trim() || undefined,
          raw_config: rawConfig.trim()
        });
        setRawConfig("");
        setUpstreamName("");
        setAddOpen(false);
        return t("upstreams.createdNotice", {
          name: created.name,
          protocol: created.protocol
        });
      },
      t("upstreams.loadError")
    );
  }

  return (
    <>
      <StatusBanners
        error={state.error}
        notice={state.notice}
        onDismissError={() => state.setError(null)}
        onDismissNotice={() => state.setNotice(null)}
      />

      <section className="wg-card" aria-label={t("upstreams.title")}>
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">{t("upstreams.title")}</h2>
            <p className="wg-card-subtitle">{t("upstreams.subtitle")}</p>
          </div>
          <div className="wg-btn-group">
            <label className="wg-checkbox wg-small">
              <input
                type="checkbox"
                checked={runProbeOnApply}
                onChange={(e) => setRunProbeOnApply(e.target.checked)}
              />
              {t("upstreams.probeBeforeApply")}
            </label>
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={state.loading}
              onClick={() => void state.loadSlots()}
            >
              <RefreshIcon size={14} />
              {t("common.refresh")}
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-primary wg-btn-sm"
              onClick={() => openAddUpstream(1)}
            >
              <PlusIcon size={14} />
              {t("upstreams.addUpstream")}
            </button>
          </div>
        </div>

        {state.slots.length === 0 ? (
          <div className="wg-empty">{t("upstreams.noSlots")}</div>
        ) : (
          <div className="wg-form">
            {state.slots.map((slot) => (
              <SlotCard
                key={slot.slot}
                slot={slot}
                probeMap={state.probeMap}
                busyKey={state.busyKey}
                onRenameLabel={actions.handleRenameLabel}
                onAddUpstream={openAddUpstream}
                onSwitchMode={actions.handleSwitchMode}
                onRollback={actions.handleRollback}
                onProbe={actions.handleProbe}
                onApply={actions.handleApply}
                onDelete={actions.handleDelete}
              />
            ))}
          </div>
        )}
      </section>

      <AddUpstreamModal
        open={addOpen}
        targetSlot={targetSlot}
        upstreamName={upstreamName}
        rawConfig={rawConfig}
        submitting={state.busyKey === "create"}
        onTargetSlotChange={setTargetSlot}
        onUpstreamNameChange={setUpstreamName}
        onRawConfigChange={setRawConfig}
        onClose={() => setAddOpen(false)}
        onSubmit={(event) => void handleAddUpstream(event)}
      />
    </>
  );
}
