import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { ProbeResultDTO, SlotDTO, UpstreamDTO } from "../api/types";
import { ConfirmModal } from "../components/ConfirmModal";
import { executeConfirmedDelete } from "../components/confirmHelpers";
import { PlusIcon, RefreshIcon } from "../components/Icons";
import { StatusBanners } from "../components/StatusBanners";
import { useI18n } from "../i18n";
import { formatRtt } from "../utils/format";
import { AddUpstreamModal, SlotCard } from "./UpstreamsSections";
import { computeNextProfileSlot, NEW_PROFILE_VALUE } from "./upstreamsHelpers";

interface UpstreamsPageProps {
  api: WaygateApiClient;
  initialSlots?: SlotDTO[];
  initialAddModalOpen?: boolean;
}

function useUpstreamsState(api: WaygateApiClient, initialSlots?: SlotDTO[]) {
  const { t } = useI18n();
  const [slots, setSlots] = useState<SlotDTO[]>(initialSlots ?? []);
  const [loading, setLoading] = useState(!initialSlots);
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
      } finally {
        if (!cancelled) {
          setLoading(false);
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

  function handleDelete(slotNum: number, upId: number): Promise<void> {
    return state.runBusyAction(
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

async function createUpstreamInProfile(
  api: WaygateApiClient,
  params: {
    isNewProfile: boolean;
    targetProfile: string;
    knownSlots: SlotDTO[];
    profileName: string;
    upstreamName: string;
    rawConfig: string;
  }
) {
  let slotNum = Number(params.targetProfile);
  if (params.isNewProfile) {
    let currentSlots = params.knownSlots;
    try {
      currentSlots = (await api.listSlots()).items;
    } catch {
      // Fall back to loaded slots if pre-check refresh fails.
    }
    slotNum = computeNextProfileSlot(currentSlots);
  }
  const created = await api.createUpstream(slotNum, {
    name: params.upstreamName.trim() || undefined,
    raw_config: params.rawConfig.trim()
  });
  let labelFailed = false;
  if (params.isNewProfile) {
    const autoLabel = (
      params.profileName.trim() ||
      params.upstreamName.trim() ||
      created.name
    ).slice(0, 64);
    if (autoLabel) {
      try {
        await api.updateSlotLabel(slotNum, autoLabel);
      } catch {
        labelFailed = true;
      }
    }
  }
  return { created, labelFailed };
}

function useAddUpstreamModal(
  api: WaygateApiClient,
  state: ReturnType<typeof useUpstreamsState>,
  initialAddModalOpen: boolean
) {
  const { t } = useI18n();
  const [addOpen, setAddOpen] = useState(initialAddModalOpen);
  const [addModalError, setAddModalError] = useState<string | null>(null);
  const [targetProfile, setTargetProfile] = useState(NEW_PROFILE_VALUE);
  const [profileName, setProfileName] = useState("");
  const [upstreamName, setUpstreamName] = useState("");
  const [rawConfig, setRawConfig] = useState("");
  const [creating, setCreating] = useState(false);

  function openAddUpstream(slotNum?: number) {
    setTargetProfile(slotNum && slotNum > 0 ? String(slotNum) : NEW_PROFILE_VALUE);
    setProfileName("");
    setUpstreamName("");
    setRawConfig("");
    setAddModalError(null);
    setAddOpen(true);
  }

  async function handleAddUpstream(event: FormEvent) {
    event.preventDefault();
    setAddModalError(null);
    const isNewProfile = targetProfile === NEW_PROFILE_VALUE;
    if (!isNewProfile) {
      const targetNum = Number(targetProfile);
      if (!Number.isInteger(targetNum) || targetNum < 1) {
        setAddModalError(t("upstreams.slotNumberError"));
        return;
      }
    }
    setCreating(true);
    state.setError(null);
    try {
      const { created, labelFailed } = await createUpstreamInProfile(api, {
        isNewProfile,
        targetProfile,
        knownSlots: state.slots,
        profileName,
        upstreamName,
        rawConfig
      });
      setProfileName("");
      setRawConfig("");
      setUpstreamName("");
      setAddOpen(false);
      state.setNotice(
        t(labelFailed ? "upstreams.createdLabelWarn" : "upstreams.createdNotice", {
          name: created.name,
          protocol: created.protocol
        })
      );
      await state.loadSlots();
    } catch (err) {
      setAddModalError(err instanceof Error ? err.message : t("upstreams.loadError"));
    } finally {
      setCreating(false);
    }
  }

  return {
    addOpen,
    setAddOpen,
    addModalError,
    setAddModalError,
    targetProfile,
    setTargetProfile,
    profileName,
    setProfileName,
    upstreamName,
    setUpstreamName,
    rawConfig,
    setRawConfig,
    creating,
    openAddUpstream,
    handleAddUpstream
  };
}

export function UpstreamsPage({
  api,
  initialSlots,
  initialAddModalOpen = false
}: UpstreamsPageProps) {
  const { t } = useI18n();
  const state = useUpstreamsState(api, initialSlots);
  const [runProbeOnApply, setRunProbeOnApply] = useState(true);
  const [pendingDeleteUpstream, setPendingDeleteUpstream] = useState<{
    slotNum: number;
    upstream: UpstreamDTO;
  } | null>(null);
  const actions = useSlotActions(api, state, runProbeOnApply);
  const modal = useAddUpstreamModal(api, state, initialAddModalOpen);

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
              disabled={state.loading}
              onClick={() => modal.openAddUpstream()}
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
                onAddUpstream={modal.openAddUpstream}
                onSwitchMode={actions.handleSwitchMode}
                onRollback={actions.handleRollback}
                onProbe={actions.handleProbe}
                onApply={actions.handleApply}
                onDelete={(slotNum, upstream) =>
                  setPendingDeleteUpstream({ slotNum, upstream })
                }
              />
            ))}
          </div>
        )}
      </section>

      <AddUpstreamModal
        open={modal.addOpen}
        slots={state.slots}
        targetProfile={modal.targetProfile}
        profileName={modal.profileName}
        upstreamName={modal.upstreamName}
        rawConfig={modal.rawConfig}
        submitting={modal.creating || state.busyKey === "create"}
        modalError={modal.addModalError}
        onTargetProfileChange={modal.setTargetProfile}
        onProfileNameChange={modal.setProfileName}
        onUpstreamNameChange={modal.setUpstreamName}
        onRawConfigChange={modal.setRawConfig}
        onClose={() => {
          modal.setAddModalError(null);
          modal.setAddOpen(false);
        }}
        onSubmit={(event) => void modal.handleAddUpstream(event)}
      />

      <ConfirmModal
        open={pendingDeleteUpstream !== null}
        title={t("upstreams.deleteConfirmTitle")}
        message={
          pendingDeleteUpstream
            ? t("upstreams.deleteConfirmMessage", {
                name:
                  pendingDeleteUpstream.upstream.name ||
                  `#${pendingDeleteUpstream.upstream.id}`,
                slot: pendingDeleteUpstream.slotNum
              })
            : ""
        }
        busy={
          pendingDeleteUpstream !== null &&
          state.busyKey === `del-${pendingDeleteUpstream.upstream.id}`
        }
        onClose={() => setPendingDeleteUpstream(null)}
        onConfirm={() =>
          void executeConfirmedDelete(
            pendingDeleteUpstream,
            () => setPendingDeleteUpstream(null),
            (target) => actions.handleDelete(target.slotNum, target.upstream.id)
          )
        }
      />
    </>
  );
}
