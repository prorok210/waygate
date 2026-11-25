import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { ProbeResultDTO, SlotDTO, SlotMode } from "../api/types";
import { PlusIcon, RefreshIcon, UndoIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { formatDateTime, formatRtt, shortHash } from "../utils/format";

interface UpstreamsPageProps {
  api: WaygateApiClient;
  initialSlots?: SlotDTO[];
}

function slotModeBadge(mode: SlotMode): string {
  switch (mode) {
    case "direct":
      return "wg-badge-info";
    case "upstream":
      return "wg-badge-ok";
    case "blackhole":
      return "wg-badge-danger";
  }
}

export function UpstreamsPage({ api, initialSlots }: UpstreamsPageProps) {
  const [slots, setSlots] = useState<SlotDTO[]>(initialSlots ?? []);
  const [loading, setLoading] = useState(false);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [probeMap, setProbeMap] = useState<Record<number, ProbeResultDTO>>({});

  const [addOpen, setAddOpen] = useState(false);
  const [targetSlot, setTargetSlot] = useState("1");
  const [upstreamName, setUpstreamName] = useState("");
  const [rawConfig, setRawConfig] = useState("");
  const [runProbeOnApply, setRunProbeOnApply] = useState(true);

  const loadSlots = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await api.listSlots();
      setSlots(res.items);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось загрузить egress-слоты");
    } finally {
      setLoading(false);
    }
  }, [api]);

  useEffect(() => {
    if (!initialSlots) {
      void loadSlots();
    }
  }, [initialSlots, loadSlots]);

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
      setError("Слот upstream должен быть целым числом >= 1 (слот 0 зарезервирован для Direct).");
      return;
    }
    setBusyKey("create");
    setError(null);
    try {
      const created = await api.createUpstream(slotNum, {
        name: upstreamName.trim() || undefined,
        raw_config: rawConfig.trim()
      });
      setRawConfig("");
      setUpstreamName("");
      setAddOpen(false);
      setNotice(`Upstream «${created.name}» (${created.protocol}) добавлен в слот ${slotNum}.`);
      await loadSlots();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ошибка добавления upstream");
    } finally {
      setBusyKey(null);
    }
  }

  async function handleProbe(slotNum: number, upstreamId: number) {
    setBusyKey(`probe-${upstreamId}`);
    setError(null);
    try {
      const result = await api.probeUpstream(slotNum, upstreamId);
      setProbeMap((prev) => ({ ...prev, [upstreamId]: result }));
      setNotice(
        result.ok
          ? `Probe OK: ${formatRtt(result.rtt_ms)}, egress IP ${result.egress_ip || "—"}`
          : `Probe ошибка: ${result.error || "failed"}`
      );
      await loadSlots();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ошибка проверки upstream");
    } finally {
      setBusyKey(null);
    }
  }

  async function handleApplyUpstream(slotNum: number, upstreamId: number) {
    setBusyKey(`apply-${slotNum}-${upstreamId}`);
    setError(null);
    try {
      await api.applySlot(slotNum, {
        mode: "upstream",
        upstream_id: upstreamId,
        run_probe: runProbeOnApply
      });
      setNotice(`Слот ${slotNum} переключён на upstream #${upstreamId}.`);
      await loadSlots();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось применить upstream");
    } finally {
      setBusyKey(null);
    }
  }

  async function handleSwitchMode(slotNum: number, mode: "direct" | "blackhole") {
    setBusyKey(`mode-${slotNum}-${mode}`);
    setError(null);
    try {
      await api.applySlot(slotNum, { mode });
      setNotice(`Слот ${slotNum} переведён в режим ${mode}.`);
      await loadSlots();
    } catch (err) {
      setError(err instanceof Error ? err.message : `Не удалось переключить слот ${slotNum}`);
    } finally {
      setBusyKey(null);
    }
  }

  async function handleRollback(slotNum: number) {
    setBusyKey(`rollback-${slotNum}`);
    setError(null);
    try {
      await api.rollbackSlot(slotNum);
      setNotice(`Слот ${slotNum} откачен к предыдущей версии.`);
      await loadSlots();
    } catch (err) {
      setError(err instanceof Error ? err.message : `Ошибка отката слота ${slotNum}`);
    } finally {
      setBusyKey(null);
    }
  }

  async function handleDeleteUpstream(slotNum: number, upstreamId: number) {
    setBusyKey(`del-${upstreamId}`);
    setError(null);
    try {
      await api.deleteUpstream(slotNum, upstreamId);
      setNotice(`Upstream #${upstreamId} удалён из слота ${slotNum}.`);
      await loadSlots();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось удалить upstream");
    } finally {
      setBusyKey(null);
    }
  }

  return (
    <>
      {error ? (
        <div className="wg-banner wg-banner-error" role="alert">
          <span>{error}</span>
          <button type="button" className="wg-btn wg-btn-sm" onClick={() => setError(null)}>
            Скрыть
          </button>
        </div>
      ) : null}

      {notice ? (
        <div className="wg-banner wg-banner-ok" role="status">
          <span>{notice}</span>
          <button type="button" className="wg-btn wg-btn-sm" onClick={() => setNotice(null)}>
            OK
          </button>
        </div>
      ) : null}

      <section className="wg-card" aria-label="Управление выходами и Upstreams">
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">Выходы (Egress Slots) и Upstreams</h2>
            <p className="wg-card-subtitle">
              Слот 0 — прямой выход (Direct). Слоты 1..N — внешние прокси/VPN-цепочки с изолированной пробой и откатом в 1 клик.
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
              disabled={loading}
              onClick={() => void loadSlots()}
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

        {slots.length === 0 ? (
          <div className="wg-empty">Egress-слоты не найдены.</div>
        ) : (
          <div className="wg-form">
            {slots.map((slot) => {
              const isDirectReserved = slot.slot === 0;
              return (
                <article key={slot.slot} className="wg-card" style={{ padding: 16 }}>
                  <div className="wg-card-header">
                    <div>
                      <div className="wg-kv">
                        <strong>
                          {isDirectReserved ? "Slot 0 (Direct)" : `Slot ${slot.slot}`}
                        </strong>
                        {slot.label ? <span className="wg-muted">— {slot.label}</span> : null}
                        <span className={`wg-badge ${slotModeBadge(slot.mode)}`}>
                          mode: {slot.mode}
                        </span>
                        {slot.active_upstream_id !== null ? (
                          <span className="wg-badge wg-badge-ok">
                            active upstream #{slot.active_upstream_id}
                          </span>
                        ) : null}
                      </div>
                      <div className="wg-small wg-muted" style={{ marginTop: 4 }}>
                        transit UUID:{" "}
                        <span className="wg-mono">{shortHash(slot.transit_uuid, 16)}</span> ·
                        обновлён: {formatDateTime(slot.updated_at)}
                      </div>
                    </div>

                    {!isDirectReserved ? (
                      <div className="wg-btn-group">
                        <button
                          type="button"
                          className="wg-btn wg-btn-sm"
                          onClick={() => openAddUpstream(slot.slot)}
                        >
                          <PlusIcon size={14} />
                          Добавить
                        </button>
                        <button
                          type="button"
                          className="wg-btn wg-btn-sm"
                          disabled={busyKey === `mode-${slot.slot}-direct`}
                          onClick={() => void handleSwitchMode(slot.slot, "direct")}
                        >
                          Direct
                        </button>
                        <button
                          type="button"
                          className="wg-btn wg-btn-danger wg-btn-sm"
                          disabled={busyKey === `mode-${slot.slot}-blackhole`}
                          onClick={() => void handleSwitchMode(slot.slot, "blackhole")}
                        >
                          Blackhole
                        </button>
                        <button
                          type="button"
                          className="wg-btn wg-btn-sm"
                          disabled={busyKey === `rollback-${slot.slot}`}
                          onClick={() => void handleRollback(slot.slot)}
                        >
                          <UndoIcon size={14} />
                          Откатить
                        </button>
                      </div>
                    ) : null}
                  </div>

                  {!isDirectReserved ? (
                    <>
                      {slot.upstreams.length === 0 ? (
                        <div className="wg-empty" style={{ padding: "12px 8px" }}>
                          В этом слоте пока нет настроенных upstream-кандидатов.
                        </div>
                      ) : (
                        <div className="wg-table-wrap">
                          <table className="wg-table">
                            <thead>
                              <tr>
                                <th>Upstream</th>
                                <th>Назначение</th>
                                <th>Последняя проба (Probe)</th>
                                <th>Действия</th>
                              </tr>
                            </thead>
                            <tbody>
                              {slot.upstreams.map((up) => {
                                const isActive = slot.active_upstream_id === up.id && slot.mode === "upstream";
                                const liveProbe = probeMap[up.id];
                                const probeOk = liveProbe ? liveProbe.ok : up.last_probe_ok;
                                const probeRtt = liveProbe ? liveProbe.rtt_ms : up.last_probe_rtt_ms;
                                const probeIp = liveProbe
                                  ? liveProbe.egress_ip
                                  : up.last_probe_egress_ip;
                                const probeErr = liveProbe ? liveProbe.error : up.last_probe_error;

                                return (
                                  <tr key={up.id}>
                                    <td>
                                      <div className="wg-kv">
                                        <strong>{up.name}</strong>
                                        <span className="wg-badge wg-badge-info">
                                          {up.protocol}
                                        </span>
                                        {isActive ? (
                                          <span className="wg-badge wg-badge-ok">Активен</span>
                                        ) : null}
                                      </div>
                                      <div className="wg-small wg-muted">
                                        #{up.id} · создан {formatDateTime(up.created_at)}
                                      </div>
                                    </td>
                                    <td className="wg-small wg-mono">
                                      {up.summary?.host
                                        ? `${String(up.summary.host)}:${String(up.summary.port ?? "")}`
                                        : "—"}
                                      {up.summary?.transport || up.summary?.security ? (
                                        <div className="wg-muted">
                                          {String(up.summary.transport ?? "")}{" "}
                                          {up.summary.security ? `/ ${String(up.summary.security)}` : ""}
                                        </div>
                                      ) : null}
                                    </td>
                                    <td className="wg-small">
                                      {probeOk === null ? (
                                        <span className="wg-badge">Не проверен</span>
                                      ) : probeOk ? (
                                        <div>
                                          <span className="wg-badge wg-badge-ok">
                                            OK · {formatRtt(probeRtt)}
                                          </span>
                                          <div className="wg-mono wg-muted" style={{ marginTop: 3 }}>
                                            egress: {probeIp || "—"}
                                          </div>
                                        </div>
                                      ) : (
                                        <div>
                                          <span className="wg-badge wg-badge-danger">FAIL</span>
                                          {probeErr ? (
                                            <div className="wg-muted" style={{ marginTop: 3 }}>
                                              {probeErr}
                                            </div>
                                          ) : null}
                                        </div>
                                      )}
                                    </td>
                                    <td>
                                      <div className="wg-btn-group">
                                        <button
                                          type="button"
                                          className="wg-btn wg-btn-sm"
                                          disabled={busyKey === `probe-${up.id}`}
                                          onClick={() => void handleProbe(slot.slot, up.id)}
                                        >
                                          {busyKey === `probe-${up.id}`
                                            ? "Проверка…"
                                            : "Проверить (Probe)"}
                                        </button>
                                        <button
                                          type="button"
                                          className="wg-btn wg-btn-primary wg-btn-sm"
                                          disabled={
                                            isActive ||
                                            busyKey === `apply-${slot.slot}-${up.id}`
                                          }
                                          onClick={() =>
                                            void handleApplyUpstream(slot.slot, up.id)
                                          }
                                        >
                                          Применить
                                        </button>
                                        <button
                                          type="button"
                                          className="wg-btn wg-btn-danger wg-btn-sm"
                                          disabled={
                                            isActive || busyKey === `del-${up.id}`
                                          }
                                          onClick={() =>
                                            void handleDeleteUpstream(slot.slot, up.id)
                                          }
                                        >
                                          Удалить
                                        </button>
                                      </div>
                                    </td>
                                  </tr>
                                );
                              })}
                            </tbody>
                          </table>
                        </div>
                      )}

                      {slot.history.length > 0 ? (
                        <div style={{ marginTop: 12 }}>
                          <div className="wg-small wg-muted" style={{ marginBottom: 6 }}>
                            История версий слота ({slot.history.length}):
                          </div>
                          <div className="wg-kv">
                            {slot.history.slice(0, 6).map((h) => (
                              <span key={h.id} className="wg-badge">
                                #{h.id} {h.mode}
                                {h.upstream_id !== null ? ` (up #${h.upstream_id})` : ""} ·{" "}
                                {h.applied_by} · {formatDateTime(h.applied_at)}
                              </span>
                            ))}
                          </div>
                        </div>
                      ) : null}
                    </>
                  ) : null}
                </article>
              );
            })}
          </div>
        )}
      </section>

      <Modal
        open={addOpen}
        title="Добавить Upstream в egress-слот"
        onClose={() => setAddOpen(false)}
      >
        <form className="wg-form" onSubmit={handleAddUpstream}>
          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-up-slot">Номер слота (&gt;= 1)</label>
              <input
                id="wg-up-slot"
                className="wg-input"
                type="number"
                min={1}
                required
                value={targetSlot}
                onChange={(e) => setTargetSlot(e.target.value)}
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-up-name">Название (опционально)</label>
              <input
                id="wg-up-name"
                className="wg-input"
                value={upstreamName}
                onChange={(e) => setUpstreamName(e.target.value)}
                placeholder="NL Residential Exit"
              />
            </div>
          </div>

          <div className="wg-field">
            <label htmlFor="wg-up-raw">
              URI (<code>vless://</code>, <code>vmess://</code>, <code>trojan://</code>,{" "}
              <code>ss://</code>, <code>socks5://</code>, <code>http://</code>) или WireGuard INI
            </label>
            <textarea
              id="wg-up-raw"
              className="wg-textarea wg-mono"
              required
              value={rawConfig}
              onChange={(e) => setRawConfig(e.target.value)}
              placeholder="vless://... или [Interface] ..."
            />
          </div>

          <div className="wg-modal-footer">
            <button type="button" className="wg-btn" onClick={() => setAddOpen(false)}>
              Отмена
            </button>
            <button
              type="submit"
              className="wg-btn wg-btn-primary"
              disabled={busyKey === "create"}
            >
              {busyKey === "create" ? "Сохранение…" : "Сохранить upstream"}
            </button>
          </div>
        </form>
      </Modal>
    </>
  );
}
