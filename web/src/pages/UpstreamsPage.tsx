import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { ProbeResultDTO, SlotDTO } from "../api/types";
import { PlusIcon, RefreshIcon } from "../components/Icons";
import { StatusBanners } from "../components/StatusBanners";
import { formatRtt } from "../utils/format";
import { AddUpstreamModal, SlotCard } from "./UpstreamsSections";

interface UpstreamsPageProps {
  api: WaygateApiClient;
  initialSlots?: SlotDTO[];
}

function useUpstreamsState(api: WaygateApiClient, initialSlots?: SlotDTO[]) {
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
      setError(err instanceof Error ? err.message : "Не удалось загрузить egress-слоты");
    } finally {
      setLoading(false);
    }
  }, [api]);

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
          setError(err instanceof Error ? err.message : "Не удалось загрузить egress-слоты");
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, initialSlots]);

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
  function handleSwitchMode(slotNum: number, mode: "direct" | "blackhole") {
    void state.runBusyAction(
      `mode-${slotNum}-${mode}`,
      async () => {
        await api.applySlot(slotNum, { mode });
        return `Слот ${slotNum} переведён в режим ${mode}.`;
      },
      `Не удалось переключить слот ${slotNum}`
    );
  }

  function handleRollback(slotNum: number) {
    void state.runBusyAction(
      `rollback-${slotNum}`,
      async () => {
        await api.rollbackSlot(slotNum);
        return `Слот ${slotNum} откачен к предыдущей версии.`;
      },
      `Ошибка отката слота ${slotNum}`
    );
  }

  function handleProbe(slotNum: number, upId: number) {
    void state.runBusyAction(
      `probe-${upId}`,
      async () => {
        const result = await api.probeUpstream(slotNum, upId);
        state.setProbeMap((prev) => ({ ...prev, [upId]: result }));
        return result.ok
          ? `Probe OK: ${formatRtt(result.rtt_ms)}, egress IP ${result.egress_ip || "—"}`
          : `Probe ошибка: ${result.error || "failed"}`;
      },
      "Ошибка проверки upstream"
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
        return `Слот ${slotNum} переключён на upstream #${upId}.`;
      },
      "Не удалось применить upstream"
    );
  }

  function handleDelete(slotNum: number, upId: number) {
    void state.runBusyAction(
      `del-${upId}`,
      async () => {
        await api.deleteUpstream(slotNum, upId);
        return `Upstream #${upId} удалён из слота ${slotNum}.`;
      },
      "Не удалось удалить upstream"
    );
  }

  return { handleSwitchMode, handleRollback, handleProbe, handleApply, handleDelete };
}

export function UpstreamsPage({ api, initialSlots }: UpstreamsPageProps) {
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
      state.setError(
        "Слот upstream должен быть целым числом >= 1 (слот 0 зарезервирован для Direct)."
      );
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
        return `Upstream «${created.name}» (${created.protocol}) добавлен в слот ${slotNum}.`;
      },
      "Ошибка добавления upstream"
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

      <section className="wg-card" aria-label="Управление выходами и Upstreams">
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">Выходы (Egress Slots) и Upstreams</h2>
            <p className="wg-card-subtitle">
              Слот 0 — прямой выход (Direct). Слоты 1..N — внешние прокси/VPN-цепочки с
              изолированной пробой и откатом в 1 клик.
            </p>
          </div>
          <div className="wg-btn-group">
            <label className="wg-checkbox wg-small">
              <input
                type="checkbox"
                checked={runProbeOnApply}
                onChange={(e) => setRunProbeOnApply(e.target.checked)}
              />
              Probe перед Apply
            </label>
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={state.loading}
              onClick={() => void state.loadSlots()}
            >
              <RefreshIcon size={14} />
              Обновить
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-primary wg-btn-sm"
              onClick={() => openAddUpstream(1)}
            >
              <PlusIcon size={14} />
              Добавить upstream
            </button>
          </div>
        </div>

        {state.slots.length === 0 ? (
          <div className="wg-empty">Egress-слоты не найдены.</div>
        ) : (
          <div className="wg-form">
            {state.slots.map((slot) => (
              <SlotCard
                key={slot.slot}
                slot={slot}
                probeMap={state.probeMap}
                busyKey={state.busyKey}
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
