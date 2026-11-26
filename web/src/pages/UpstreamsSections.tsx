import type { FormEvent } from "react";
import type { ProbeResultDTO, SlotDTO, SlotMode, UpstreamDTO } from "../api/types";
import { PlusIcon, UndoIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { formatDateTime, formatRtt, shortHash } from "../utils/format";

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

function ProbeStatusCell({
  probeOk,
  probeRtt,
  probeIp,
  probeErr
}: {
  probeOk: boolean | null;
  probeRtt: number;
  probeIp: string | undefined;
  probeErr: string | undefined;
}) {
  if (probeOk === null) {
    return <span className="wg-badge">Не проверен</span>;
  }
  if (probeOk) {
    return (
      <div>
        <span className="wg-badge wg-badge-ok">OK · {formatRtt(probeRtt)}</span>
        <div className="wg-mono wg-muted" style={{ marginTop: 3 }}>
          egress: {probeIp || "—"}
        </div>
      </div>
    );
  }
  return (
    <div>
      <span className="wg-badge wg-badge-danger">FAIL</span>
      {probeErr ? (
        <div className="wg-muted" style={{ marginTop: 3 }}>
          {probeErr}
        </div>
      ) : null}
    </div>
  );
}

interface UpstreamRowProps {
  slotNum: number;
  upstream: UpstreamDTO;
  isActive: boolean;
  liveProbe?: ProbeResultDTO;
  busyKey: string | null;
  onProbe: (slotNum: number, upstreamId: number) => void;
  onApply: (slotNum: number, upstreamId: number) => void;
  onDelete: (slotNum: number, upstreamId: number) => void;
}

function UpstreamRow({
  slotNum,
  upstream,
  isActive,
  liveProbe,
  busyKey,
  onProbe,
  onApply,
  onDelete
}: UpstreamRowProps) {
  const probeOk = liveProbe ? liveProbe.ok : upstream.last_probe_ok;
  const probeRtt = liveProbe ? liveProbe.rtt_ms : upstream.last_probe_rtt_ms;
  const probeIp = liveProbe ? liveProbe.egress_ip : upstream.last_probe_egress_ip;
  const probeErr = liveProbe ? liveProbe.error : upstream.last_probe_error;

  return (
    <tr>
      <td>
        <div className="wg-kv">
          <strong>{upstream.name}</strong>
          <span className="wg-badge wg-badge-info">{upstream.protocol}</span>
          {isActive ? <span className="wg-badge wg-badge-ok">Активен</span> : null}
        </div>
        <div className="wg-small wg-muted">
          #{upstream.id} · создан {formatDateTime(upstream.created_at)}
        </div>
      </td>
      <td className="wg-small wg-mono">
        {upstream.summary?.host
          ? `${String(upstream.summary.host)}:${String(upstream.summary.port ?? "")}`
          : "—"}
        {upstream.summary?.transport || upstream.summary?.security ? (
          <div className="wg-muted">
            {String(upstream.summary.transport ?? "")}{" "}
            {upstream.summary.security ? `/ ${String(upstream.summary.security)}` : ""}
          </div>
        ) : null}
      </td>
      <td className="wg-small">
        <ProbeStatusCell
          probeOk={probeOk}
          probeRtt={probeRtt}
          probeIp={probeIp}
          probeErr={probeErr}
        />
      </td>
      <td>
        <div className="wg-btn-group">
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={busyKey === `probe-${upstream.id}`}
            onClick={() => onProbe(slotNum, upstream.id)}
          >
            {busyKey === `probe-${upstream.id}` ? "Проверка…" : "Проверить (Probe)"}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-primary wg-btn-sm"
            disabled={isActive || busyKey === `apply-${slotNum}-${upstream.id}`}
            onClick={() => onApply(slotNum, upstream.id)}
          >
            Применить
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-danger wg-btn-sm"
            disabled={isActive || busyKey === `del-${upstream.id}`}
            onClick={() => onDelete(slotNum, upstream.id)}
          >
            Удалить
          </button>
        </div>
      </td>
    </tr>
  );
}

interface SlotCardProps {
  slot: SlotDTO;
  probeMap: Record<number, ProbeResultDTO>;
  busyKey: string | null;
  onAddUpstream: (slotNum: number) => void;
  onSwitchMode: (slotNum: number, mode: "direct" | "blackhole") => void;
  onRollback: (slotNum: number) => void;
  onProbe: (slotNum: number, upstreamId: number) => void;
  onApply: (slotNum: number, upstreamId: number) => void;
  onDelete: (slotNum: number, upstreamId: number) => void;
}

export function SlotCard({
  slot,
  probeMap,
  busyKey,
  onAddUpstream,
  onSwitchMode,
  onRollback,
  onProbe,
  onApply,
  onDelete
}: SlotCardProps) {
  const isDirectReserved = slot.slot === 0;

  return (
    <article className="wg-card" style={{ padding: 16 }}>
      <div className="wg-card-header">
        <div>
          <div className="wg-kv">
            <strong>{isDirectReserved ? "Slot 0 (Direct)" : `Slot ${slot.slot}`}</strong>
            {slot.label ? <span className="wg-muted">— {slot.label}</span> : null}
            <span className={`wg-badge ${slotModeBadge(slot.mode)}`}>mode: {slot.mode}</span>
            {slot.active_upstream_id !== null ? (
              <span className="wg-badge wg-badge-ok">
                active upstream #{slot.active_upstream_id}
              </span>
            ) : null}
          </div>
          <div className="wg-small wg-muted" style={{ marginTop: 4 }}>
            transit UUID: <span className="wg-mono">{shortHash(slot.transit_uuid, 16)}</span> ·
            обновлён: {formatDateTime(slot.updated_at)}
          </div>
        </div>

        {!isDirectReserved ? (
          <div className="wg-btn-group">
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              onClick={() => onAddUpstream(slot.slot)}
            >
              <PlusIcon size={14} />
              Добавить
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={busyKey === `mode-${slot.slot}-direct`}
              onClick={() => onSwitchMode(slot.slot, "direct")}
            >
              Direct
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-danger wg-btn-sm"
              disabled={busyKey === `mode-${slot.slot}-blackhole`}
              onClick={() => onSwitchMode(slot.slot, "blackhole")}
            >
              Blackhole
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={busyKey === `rollback-${slot.slot}`}
              onClick={() => onRollback(slot.slot)}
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
                  {slot.upstreams.map((up) => (
                    <UpstreamRow
                      key={up.id}
                      slotNum={slot.slot}
                      upstream={up}
                      isActive={slot.active_upstream_id === up.id && slot.mode === "upstream"}
                      liveProbe={probeMap[up.id]}
                      busyKey={busyKey}
                      onProbe={onProbe}
                      onApply={onApply}
                      onDelete={onDelete}
                    />
                  ))}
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
                    {h.upstream_id !== null ? ` (up #${h.upstream_id})` : ""} · {h.applied_by}{" "}
                    · {formatDateTime(h.applied_at)}
                  </span>
                ))}
              </div>
            </div>
          ) : null}
        </>
      ) : null}
    </article>
  );
}

interface AddUpstreamModalProps {
  open: boolean;
  targetSlot: string;
  upstreamName: string;
  rawConfig: string;
  submitting: boolean;
  onTargetSlotChange: (val: string) => void;
  onUpstreamNameChange: (val: string) => void;
  onRawConfigChange: (val: string) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}

export function AddUpstreamModal({
  open,
  targetSlot,
  upstreamName,
  rawConfig,
  submitting,
  onTargetSlotChange,
  onUpstreamNameChange,
  onRawConfigChange,
  onClose,
  onSubmit
}: AddUpstreamModalProps) {
  return (
    <Modal open={open} title="Добавить Upstream в egress-слот" onClose={onClose}>
      <form className="wg-form" onSubmit={onSubmit}>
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
              onChange={(e) => onTargetSlotChange(e.target.value)}
            />
          </div>
          <div className="wg-field">
            <label htmlFor="wg-up-name">Название (опционально)</label>
            <input
              id="wg-up-name"
              className="wg-input"
              value={upstreamName}
              onChange={(e) => onUpstreamNameChange(e.target.value)}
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
            onChange={(e) => onRawConfigChange(e.target.value)}
            placeholder="vless://... или [Interface] ..."
          />
        </div>

        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            Отмена
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={submitting}>
            {submitting ? "Сохранение…" : "Сохранить upstream"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
